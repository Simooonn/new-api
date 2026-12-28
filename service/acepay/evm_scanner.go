package acepay

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/ace_pay_setting"
)

const (
	evmTransferTopic = "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"
	ethPublicRPC     = "https://ethereum-rpc.publicnode.com"
	bscPublicRPC     = "https://bsc-dataseed.bnbchain.org"
)

// evmChunkSpans remembers provider limits across polls. Keys are RPC host+path;
// values are inclusive-range spans, so a span of 9 requests 10 blocks.
var evmChunkSpans sync.Map

type evmRPCRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  []any  `json:"params"`
}

type evmRPCResponse struct {
	JSONRPC string            `json:"jsonrpc"`
	ID      int               `json:"id"`
	Result  common.RawMessage `json:"result"`
	Error   *evmRPCError      `json:"error"`
}

type evmRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *evmRPCError) Error() string {
	return fmt.Sprintf("EVM RPC error %d: %s", e.Code, e.Message)
}

type evmScanner struct {
	client     *http.Client
	getCursor  func(string) (*model.AcePayScanCursor, error)
	saveCursor func(*model.AcePayScanCursor) error
	settle     func(model.AcePayChainTransfer) (bool, bool, error)
}

type evmRPCClient struct {
	url        string
	expectedID int64
	httpClient *http.Client
}

type evmLog struct {
	Address          string   `json:"address"`
	Topics           []string `json:"topics"`
	Data             string   `json:"data"`
	BlockNumber      string   `json:"blockNumber"`
	BlockHash        string   `json:"blockHash"`
	TransactionHash  string   `json:"transactionHash"`
	TransactionIndex string   `json:"transactionIndex"`
	LogIndex         string   `json:"logIndex"`
	Removed          bool     `json:"removed"`
}

type evmBlock struct {
	Timestamp string `json:"timestamp"`
	Hash      string `json:"hash"`
}

type evmReceipt struct {
	Status string `json:"status"`
}

type evmLogFilter struct {
	FromBlock string   `json:"fromBlock"`
	ToBlock   string   `json:"toBlock"`
	Address   []string `json:"address"`
	Topics    []any    `json:"topics"`
}

// ScanEVMChain scans one configured EVM chain and settles canonical token
// transfer events. It only advances the persisted cursor after every RPC and
// database operation for the scan window succeeds.
func ScanEVMChain(ctx context.Context, cfg ace_pay_setting.Snapshot, chain string) (map[string]any, error) {
	return scanEVMChain(ctx, cfg, chain, common.GetTimestamp())
}

func scanEVMChain(ctx context.Context, cfg ace_pay_setting.Snapshot, chain string, now int64) (map[string]any, error) {
	scanner := evmScanner{
		client:     &http.Client{Timeout: 30 * time.Second},
		getCursor:  model.GetAcePayScanCursor,
		saveCursor: model.SaveAcePayScanCursor,
		settle:     model.SettleAcePayChainTransfer,
	}
	return scanner.scan(ctx, cfg, chain, now)
}

func (s *evmScanner) scan(ctx context.Context, cfg ace_pay_setting.Snapshot, chain string, now int64) (map[string]any, error) {
	var enabled bool
	var address, rpcURL string
	var confirmations int
	var expectedID int64
	switch chain {
	case ChainETH:
		enabled, address, rpcURL, confirmations, expectedID = cfg.ETHEnabled, cfg.ETHAddress, cfg.ETHRPCURL, cfg.ETHConfirmations, 1
		if rpcURL == "" {
			rpcURL = ethPublicRPC
		}
	case ChainBSC:
		enabled, address, rpcURL, confirmations, expectedID = cfg.BSCEnabled, cfg.BSCAddress, cfg.BSCRPCURL, cfg.BSCConfirmations, 56
		if rpcURL == "" {
			rpcURL = bscPublicRPC
		}
	default:
		return nil, fmt.Errorf("unsupported EVM chain %q", chain)
	}
	if !enabled || strings.TrimSpace(address) == "" || strings.TrimSpace(rpcURL) == "" {
		return map[string]any{"chain": chain, "enabled": false}, nil
	}
	if confirmations < 1 {
		confirmations = 1
	}
	address = strings.ToLower(strings.TrimSpace(address))
	if _, err := ValidateChainAddress(chain, address); err != nil {
		return nil, fmt.Errorf("invalid %s recipient address: %w", chain, err)
	}

	client := &evmRPCClient{url: rpcURL, expectedID: expectedID, httpClient: s.client}
	if err := client.checkChainID(ctx); err != nil {
		return nil, err
	}
	latestHex, err := client.callString(ctx, "eth_blockNumber", nil)
	if err != nil {
		return nil, err
	}
	latest, err := parseEVMQuantity(latestHex)
	if err != nil {
		return nil, fmt.Errorf("parse latest block: %w", err)
	}
	safeHead := latest - int64(confirmations) + 1
	if safeHead < 0 {
		return map[string]any{"chain": chain, "latest_block": latest, "safe_head": safeHead, "logs": 0, "matched": 0, "already_done": 0}, nil
	}

	cursorKey := fmt.Sprintf("%s:%s", chain, address)
	cursor, err := s.getCursor(cursorKey)
	if err != nil {
		return nil, err
	}
	start := safeHead - 20
	if start < 0 {
		start = 0
	}
	if cursor != nil {
		start = 0
		if cursor.LastBlock > 2 {
			start = cursor.LastBlock - 2
		}
	}
	stats := map[string]any{"chain": chain, "latest_block": latest, "safe_head": safeHead, "from_block": start, "to_block": safeHead, "logs": 0, "matched": 0, "already_done": 0}
	if start > safeHead {
		return stats, nil
	}

	specs := ChainSpecs(chain)
	if len(specs) == 0 {
		return stats, fmt.Errorf("no token contracts configured for %s", chain)
	}
	contracts := make([]string, 0, len(specs))
	specByAddress := make(map[string]TokenSpec, len(specs))
	for _, spec := range specs {
		contract := strings.ToLower(spec.Contract)
		contracts = append(contracts, contract)
		specByAddress[contract] = spec
	}
	recipientTopic := "0x" + strings.Repeat("0", 24) + address[2:]
	filter := evmLogFilter{Address: contracts, Topics: []any{evmTransferTopic, nil, recipientTopic}}
	blockTimes := make(map[int64]int64)
	blockHashes := make(map[int64]string)
	receipts := make(map[string]string)
	rpcEndpoint, err := url.Parse(rpcURL)
	if err != nil {
		return stats, fmt.Errorf("invalid %s RPC URL", chain)
	}
	endpointKey := strings.ToLower(rpcEndpoint.Host) + rpcEndpoint.EscapedPath()
	chunkSpan := int64(199)
	if cached, ok := evmChunkSpans.Load(endpointKey); ok {
		chunkSpan = cached.(int64)
	}

	for from := start; from <= safeHead; {
		to := from + min(chunkSpan, safeHead-from)
		logs, actualTo, err := client.getLogsAdaptive(ctx, filter, from, to)
		if err != nil {
			return stats, err
		}
		// A short final batch is not a provider limit. Learn only when the
		// requested window actually had to shrink, and never overwrite a
		// smaller limit learned by a concurrent poll.
		if actualTo < to {
			chunkSpan = actualTo - from
			for {
				cached, loaded := evmChunkSpans.LoadOrStore(endpointKey, chunkSpan)
				if !loaded {
					break
				}
				if cached.(int64) <= chunkSpan {
					chunkSpan = cached.(int64)
					break
				}
				if evmChunkSpans.CompareAndSwap(endpointKey, cached, chunkSpan) {
					break
				}
			}
		}
		stats["logs"] = stats["logs"].(int) + len(logs)
		for _, entry := range logs {
			if entry.Removed {
				continue
			}
			spec, ok := specByAddress[strings.ToLower(entry.Address)]
			if !ok || len(entry.Topics) != 3 || !strings.EqualFold(entry.Topics[0], evmTransferTopic) {
				continue
			}
			if !validEVMTopic(entry.Topics[1]) || !validEVMTopic(entry.Topics[2]) || !validEVMData(entry.Data) {
				continue
			}
			if !strings.EqualFold(entry.Topics[1][2:26], strings.Repeat("0", 24)) || !strings.EqualFold(entry.Topics[2], recipientTopic) {
				continue
			}
			amount, ok := new(big.Int).SetString(strings.TrimPrefix(entry.Data, "0x"), 16)
			if !ok || amount.Sign() < 0 {
				continue
			}
			txHash := strings.ToLower(entry.TransactionHash)
			if !validEVMTopic(txHash) {
				continue
			}
			blockNumber, err := parseEVMQuantity(entry.BlockNumber)
			if err != nil || blockNumber < from || blockNumber > actualTo || blockNumber > safeHead {
				continue
			}
			logIndex, err := parseEVMQuantity(entry.LogIndex)
			if err != nil {
				continue
			}
			status, seen := receipts[txHash]
			if !seen {
				status, err = client.transactionStatus(ctx, txHash)
				if err != nil {
					return stats, err
				}
				receipts[txHash] = status
			}
			if status == "0x0" || status == "0x00" {
				continue
			}
			if status != "0x1" && status != "0x01" {
				return stats, fmt.Errorf("EVM transaction receipt has invalid status %q", status)
			}
			blockTime, ok := blockTimes[blockNumber]
			if !ok {
				blockTime, blockHashes[blockNumber], err = client.blockTimestamp(ctx, blockNumber)
				if err != nil {
					return stats, err
				}
				blockTimes[blockNumber] = blockTime
			}
			// A transfer is only admissible when the log carries a canonical
			// block hash that matches the separately fetched block header. A
			// missing hash cannot prove that the event survived a reorg, so fail
			// closed instead of crediting from incomplete RPC evidence.
			if !validEVMTopic(entry.BlockHash) || !strings.EqualFold(entry.BlockHash, blockHashes[blockNumber]) {
				return stats, fmt.Errorf("EVM log block hash is missing or changed while scanning block %d", blockNumber)
			}
			fromAddress := "0x" + strings.ToLower(entry.Topics[1][26:])
			ev := model.AcePayChainTransfer{
				Chain:       chain,
				Token:       spec.Token,
				Contract:    spec.Contract,
				ToAddress:   address,
				FromAddress: fromAddress,
				AmountRaw:   amount.String(),
				TxHash:      txHash,
				EventKey:    fmt.Sprintf("%s#%d", txHash, logIndex),
				BlockNumber: blockNumber,
				BlockTime:   blockTime,
			}
			matched, alreadyDone, err := s.settle(ev)
			if err != nil {
				return stats, err
			}
			if matched {
				stats["matched"] = stats["matched"].(int) + 1
			}
			if alreadyDone {
				stats["already_done"] = stats["already_done"].(int) + 1
			}
		}
		newCursor := &model.AcePayScanCursor{CursorKey: cursorKey, Chain: chain, Address: address, LastBlock: actualTo, UpdatedAt: now}
		if err := s.saveCursor(newCursor); err != nil {
			return stats, err
		}
		if actualTo == safeHead {
			break
		}
		from = actualTo + 1
	}
	return stats, nil
}

func (c *evmRPCClient) call(ctx context.Context, method string, params []any, result any) error {
	if params == nil {
		params = []any{}
	}
	body, err := common.Marshal(evmRPCRequest{JSONRPC: "2.0", ID: 1, Method: method, Params: params})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	const maxResponseBytes = 32 << 20
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return err
	}
	if len(responseBody) > maxResponseBytes {
		return errors.New("EVM RPC response exceeds size limit")
	}
	var envelope evmRPCResponse
	decodeErr := common.Unmarshal(responseBody, &envelope)
	validEnvelope := decodeErr == nil && envelope.JSONRPC == "2.0" && envelope.ID == 1
	if validEnvelope && envelope.Error != nil {
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("EVM RPC HTTP status %d: %w", resp.StatusCode, envelope.Error)
		}
		return envelope.Error
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("EVM RPC HTTP status %d: %.512s", resp.StatusCode, responseBody)
	}
	if decodeErr != nil {
		return decodeErr
	}
	if !validEnvelope {
		return errors.New("EVM RPC response has an invalid version or request ID")
	}
	if strings.TrimSpace(string(envelope.Result)) == "null" {
		return fmt.Errorf("EVM RPC %s returned null", method)
	}
	if result == nil {
		return nil
	}
	return common.Unmarshal(envelope.Result, result)
}

func (c *evmRPCClient) callString(ctx context.Context, method string, params []any) (string, error) {
	var result string
	if err := c.call(ctx, method, params, &result); err != nil {
		return "", err
	}
	return result, nil
}

func (c *evmRPCClient) checkChainID(ctx context.Context) error {
	idHex, err := c.callString(ctx, "eth_chainId", nil)
	if err != nil {
		return err
	}
	id, err := parseEVMQuantity(idHex)
	if err != nil {
		return fmt.Errorf("parse eth_chainId: %w", err)
	}
	if id != c.expectedID {
		return fmt.Errorf("EVM RPC chain id mismatch: got %d, expected %d", id, c.expectedID)
	}
	return nil
}

func (c *evmRPCClient) getLogsAdaptive(ctx context.Context, filter evmLogFilter, from, to int64) ([]evmLog, int64, error) {
	filter.FromBlock = evmQuantity(from)
	for {
		filter.ToBlock = evmQuantity(to)
		var logs []evmLog
		err := c.call(ctx, "eth_getLogs", []any{filter}, &logs)
		if err == nil {
			return logs, to, nil
		}
		if to <= from || !isEVMRangeError(err) {
			return nil, from, err
		}
		message := strings.ToLower(err.Error())
		if strings.Contains(message, "10 block range") || strings.Contains(message, "up to a 10 block") {
			to = from + min(to-from-1, int64(9))
		} else {
			to = from + (to-from)/2
		}
	}
}

func (c *evmRPCClient) transactionStatus(ctx context.Context, txHash string) (string, error) {
	var receipt *evmReceipt
	if err := c.call(ctx, "eth_getTransactionReceipt", []any{txHash}, &receipt); err != nil {
		return "", err
	}
	if receipt == nil || receipt.Status == "" {
		return "", errors.New("eth_getTransactionReceipt returned no mined receipt")
	}
	return strings.ToLower(receipt.Status), nil
}

func (c *evmRPCClient) blockTimestamp(ctx context.Context, number int64) (int64, string, error) {
	var block *evmBlock
	if err := c.call(ctx, "eth_getBlockByNumber", []any{evmQuantity(number), false}, &block); err != nil {
		return 0, "", err
	}
	if block == nil {
		return 0, "", errors.New("eth_getBlockByNumber returned null")
	}
	timestamp, err := parseEVMQuantity(block.Timestamp)
	if err != nil {
		return 0, "", fmt.Errorf("parse block timestamp: %w", err)
	}
	return timestamp, block.Hash, nil
}

func parseEVMQuantity(value string) (int64, error) {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "0x") {
		return 0, fmt.Errorf("invalid EVM quantity %q", value)
	}
	value = value[2:]
	if value == "" {
		return 0, errors.New("empty EVM quantity")
	}
	for _, char := range value {
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
			return 0, fmt.Errorf("invalid EVM quantity %q", value)
		}
	}
	parsed, ok := new(big.Int).SetString(value, 16)
	if !ok || parsed.Sign() < 0 || !parsed.IsInt64() {
		return 0, fmt.Errorf("invalid EVM quantity %q", value)
	}
	return parsed.Int64(), nil
}

func evmQuantity(value int64) string {
	if value <= 0 {
		return "0x0"
	}
	return fmt.Sprintf("0x%x", value)
}

func validEVMTopic(value string) bool {
	if len(value) != 66 || !strings.HasPrefix(value, "0x") {
		return false
	}
	_, err := hex.DecodeString(value[2:])
	return err == nil
}

func validEVMData(value string) bool {
	return validEVMTopic(value)
}

func isEVMRangeError(err error) bool {
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "rate limit") || strings.Contains(message, "too many requests") || strings.Contains(message, "status 429") {
		return false
	}
	for _, marker := range []string{"range", "too many", "query returned", "limit", "block range", "up to a 10 block", "more than", "status 413", "size limit"} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
}
