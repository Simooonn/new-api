package acepay

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/ace_pay_setting"
)

const (
	solanaTokenProgram = "TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA"
	solanaATAProgram   = "ATokenGPvbdGVxr1b2hvZbsiqW5xWH25efTNsLJA8knL"
	solanaDefaultRPC   = "https://api.mainnet-beta.solana.com"
)

// FindProgramAddress derives a Solana PDA with the canonical descending bump.
// The compressed Edwards point check needs no private keys or native library.
func FindProgramAddress(seeds [][]byte, programID []byte) ([]byte, byte, error) {
	if len(programID) != 32 || len(seeds) >= 16 {
		return nil, 0, errors.New("invalid Solana PDA seeds or program ID")
	}
	for _, seed := range seeds {
		if len(seed) > 32 {
			return nil, 0, errors.New("Solana PDA seed exceeds 32 bytes")
		}
	}
	for bump := 255; bump >= 0; bump-- {
		h := sha256.New()
		for _, seed := range seeds {
			h.Write(seed)
		}
		h.Write([]byte{byte(bump)})
		h.Write(programID)
		h.Write([]byte("ProgramDerivedAddress"))
		address := h.Sum(nil)
		if !solanaCompressedPointOnCurve(address) {
			return address, byte(bump), nil
		}
	}
	return nil, 0, errors.New("no viable Solana PDA bump")
}

func solanaCompressedPointOnCurve(encoded []byte) bool {
	if len(encoded) != 32 {
		return false
	}
	// Compressed Edwards-Y stores y little-endian and the sign of x in bit 255.
	xSign := encoded[31]&0x80 != 0
	var reversed [32]byte
	for i, b := range encoded {
		reversed[31-i] = b
	}
	reversed[0] &= 0x7f
	p := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 255), big.NewInt(19))
	y := new(big.Int).SetBytes(reversed[:])
	// Edwards25519 decompression rejects non-canonical y encodings instead of
	// reducing them modulo p. This matters for the exact off-curve test used by
	// Solana's create_program_address implementation.
	if y.Cmp(p) >= 0 {
		return false
	}
	y2 := new(big.Int).Mul(y, y)
	y2.Mod(y2, p)
	// -x² + y² = 1 + d*x²*y², d = -121665/121666.
	d := new(big.Int).ModInverse(big.NewInt(121666), p)
	d.Mul(d, big.NewInt(-121665)).Mod(d, p)
	numerator := new(big.Int).Sub(y2, big.NewInt(1))
	denominator := new(big.Int).Mul(d, y2)
	denominator.Add(denominator, big.NewInt(1)).Mod(denominator, p)
	inverse := new(big.Int).ModInverse(denominator, p)
	if inverse == nil {
		return false
	}
	x2 := new(big.Int).Mul(numerator, inverse)
	x2.Mod(x2, p)
	x := new(big.Int).ModSqrt(x2, p)
	if x == nil {
		return false
	}
	// The identity x=0 has only the positive compressed sign encoding.
	return x.Sign() != 0 || !xSign
}

// DeriveSolanaATA returns the legacy SPL Token associated token account.
func DeriveSolanaATA(owner, mint string) (string, error) {
	ownerKey, err := DecodeBase58(owner)
	if err != nil || len(ownerKey) != 32 {
		return "", errors.New("invalid Solana owner address")
	}
	mintKey, err := DecodeBase58(mint)
	if err != nil || len(mintKey) != 32 {
		return "", errors.New("invalid Solana mint address")
	}
	tokenProgram, err := DecodeBase58(solanaTokenProgram)
	if err != nil {
		return "", err
	}
	ataProgram, err := DecodeBase58(solanaATAProgram)
	if err != nil {
		return "", err
	}
	address, _, err := FindProgramAddress([][]byte{ownerKey, tokenProgram, mintKey}, ataProgram)
	if err != nil {
		return "", err
	}
	return EncodeBase58(address), nil
}

type solanaScanner struct {
	client     *http.Client
	rpcURL     string
	getCursor  func(string) (*model.AcePayScanCursor, error)
	saveCursor func(*model.AcePayScanCursor) error
	settle     func(model.AcePayChainTransfer) (bool, bool, error)
}

type solanaScanStats struct {
	Signatures  int `json:"signatures"`
	Transfers   int `json:"transfers"`
	Matched     int `json:"matched"`
	AlreadyDone int `json:"already_done"`
}

func scanSolanaChain(ctx context.Context, cfg ace_pay_setting.Snapshot, now int64) (map[string]any, error) {
	orders, err := model.ListMatchableAcePayOrders(ChainSOL, now)
	if err != nil {
		return nil, err
	}
	if len(orders) == 0 {
		return map[string]any{"signatures": 0, "transfers": 0, "matched": 0, "already_done": 0}, nil
	}
	earliestTime := orders[0].CreatedAt - 60
	for _, order := range orders[1:] {
		earliestTime = min(earliestTime, order.CreatedAt-60)
	}
	owner, err := ValidateChainAddress(ChainSOL, cfg.SOLAddress)
	if err != nil {
		return nil, err
	}
	rpcURL := strings.TrimSpace(cfg.SOLRPCURL)
	if rpcURL == "" {
		rpcURL = solanaDefaultRPC
	}
	scanner := solanaScanner{
		client:     &http.Client{Timeout: 30 * time.Second},
		rpcURL:     rpcURL,
		getCursor:  model.GetAcePayScanCursor,
		saveCursor: model.SaveAcePayScanCursor,
		settle:     model.SettleAcePayChainTransfer,
	}
	stats := solanaScanStats{}
	for _, spec := range ChainSpecs(ChainSOL) {
		ata, err := DeriveSolanaATA(owner, spec.Contract)
		if err != nil {
			return solanaStatsMap(stats), err
		}
		result, err := scanner.scanToken(ctx, spec, owner, ata, earliestTime)
		stats.Signatures += result.Signatures
		stats.Transfers += result.Transfers
		stats.Matched += result.Matched
		stats.AlreadyDone += result.AlreadyDone
		if err != nil {
			return solanaStatsMap(stats), fmt.Errorf("Solana %s scan: %w", spec.Token, err)
		}
	}
	return solanaStatsMap(stats), nil
}

func solanaStatsMap(stats solanaScanStats) map[string]any {
	return map[string]any{"signatures": stats.Signatures, "transfers": stats.Transfers, "matched": stats.Matched, "already_done": stats.AlreadyDone}
}

func (s *solanaScanner) call(ctx context.Context, method string, params any, result any) error {
	body, err := common.Marshal(struct {
		JSONRPC string `json:"jsonrpc"`
		ID      int    `json:"id"`
		Method  string `json:"method"`
		Params  any    `json:"params"`
	}{"2.0", 1, method, params})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.rpcURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create Solana RPC request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("Solana RPC %s: %w", method, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Solana RPC %s returned HTTP %d", method, resp.StatusCode)
	}
	const maxResponseBytes = 16 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return err
	}
	if len(data) > maxResponseBytes {
		return errors.New("Solana RPC response exceeds size limit")
	}
	var envelope struct {
		Result common.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := common.Unmarshal(data, &envelope); err != nil {
		return fmt.Errorf("decode Solana RPC %s: %w", method, err)
	}
	if envelope.Error != nil {
		return fmt.Errorf("Solana RPC %s error %d: %s", method, envelope.Error.Code, envelope.Error.Message)
	}
	if len(envelope.Result) == 0 || bytes.Equal(bytes.TrimSpace(envelope.Result), []byte("null")) {
		return fmt.Errorf("Solana RPC %s result unavailable", method)
	}
	return common.Unmarshal(envelope.Result, result)
}

type solanaSignature struct {
	Signature string            `json:"signature"`
	Slot      int64             `json:"slot"`
	BlockTime *int64            `json:"blockTime"`
	Err       common.RawMessage `json:"err"`
}

func solanaSucceeded(raw common.RawMessage) bool {
	return len(raw) > 0 && bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func (s *solanaScanner) scanToken(ctx context.Context, spec TokenSpec, owner, ata string, earliestTime int64) (solanaScanStats, error) {
	stats := solanaScanStats{}
	cursorKey := ChainSOL + ":" + ata
	cursor, err := s.getCursor(cursorKey)
	if err != nil {
		return stats, err
	}
	if cursor == nil {
		cursor = &model.AcePayScanCursor{CursorKey: cursorKey, Chain: ChainSOL, Address: ata}
	}
	// Work on a copy: a failed scan must not mutate a cached cursor in memory.
	nextCursor := *cursor
	var signatures []solanaSignature
	seen := make(map[string]bool)
	before := ""
	for {
		options := map[string]any{"limit": 100, "commitment": "finalized"}
		if cursor.LastSig != "" {
			options["until"] = cursor.LastSig
		}
		if before != "" {
			options["before"] = before
		}
		var page []solanaSignature
		if err := s.call(ctx, "getSignaturesForAddress", []any{ata, options}, &page); err != nil {
			return stats, err
		}
		if len(page) == 0 {
			break
		}
		stop := false
		for _, signature := range page {
			if signature.Signature == "" || signature.Slot < 0 || len(signature.Err) == 0 {
				return stats, errors.New("invalid Solana signature response")
			}
			if signature.Signature == cursor.LastSig {
				stop = true
				break
			}
			if seen[signature.Signature] {
				return stats, errors.New("Solana signature pagination did not advance")
			}
			seen[signature.Signature] = true
			if nextCursor.LastSig == cursor.LastSig {
				nextCursor.LastSig = signature.Signature
				nextCursor.LastBlock = signature.Slot
			}
			if signature.BlockTime != nil && *signature.BlockTime < earliestTime {
				stop = true
				break
			}
			signatures = append(signatures, signature)
		}
		if stop || len(page) < 100 {
			break
		}
		before = page[len(page)-1].Signature
	}
	for i := len(signatures) - 1; i >= 0; i-- {
		signature := signatures[i]
		stats.Signatures++
		if !solanaSucceeded(signature.Err) {
			continue
		}
		var transaction solanaTransaction
		if err := s.call(ctx, "getTransaction", []any{signature.Signature, map[string]any{
			"encoding": "jsonParsed", "commitment": "finalized", "maxSupportedTransactionVersion": 0,
		}}, &transaction); err != nil {
			return stats, err
		}
		if transaction.Meta == nil || transaction.BlockTime == nil || transaction.Slot != signature.Slot || len(transaction.Meta.Err) == 0 {
			return stats, errors.New("incomplete or inconsistent Solana transaction")
		}
		if !solanaSucceeded(transaction.Meta.Err) || *transaction.BlockTime < earliestTime {
			continue
		}
		transfers, err := transaction.transfers(spec, owner, ata, signature.Signature)
		if err != nil {
			return stats, err
		}
		for _, transfer := range transfers {
			stats.Transfers++
			matched, alreadyDone, err := s.settle(transfer)
			if err != nil {
				return stats, err
			}
			if matched {
				stats.Matched++
			}
			if alreadyDone {
				stats.AlreadyDone++
			}
		}
	}
	if nextCursor.LastSig != cursor.LastSig {
		nextCursor.UpdatedAt = time.Now().Unix()
		if err := s.saveCursor(&nextCursor); err != nil {
			return stats, err
		}
	}
	return stats, nil
}

type solanaInstruction struct {
	ProgramID string `json:"programId"`
	Parsed    struct {
		Type string `json:"type"`
		Info struct {
			Source      string `json:"source"`
			Destination string `json:"destination"`
			Mint        string `json:"mint"`
			Amount      string `json:"amount"`
			TokenAmount struct {
				Amount   string `json:"amount"`
				Decimals int    `json:"decimals"`
			} `json:"tokenAmount"`
		} `json:"info"`
	} `json:"parsed"`
}

type solanaTokenBalance struct {
	AccountIndex  int    `json:"accountIndex"`
	Mint          string `json:"mint"`
	Owner         string `json:"owner"`
	ProgramID     string `json:"programId"`
	UITokenAmount struct {
		Amount   string `json:"amount"`
		Decimals int    `json:"decimals"`
	} `json:"uiTokenAmount"`
}

type solanaTransaction struct {
	Slot      int64  `json:"slot"`
	BlockTime *int64 `json:"blockTime"`
	Meta      *struct {
		Err               common.RawMessage    `json:"err"`
		PreTokenBalances  []solanaTokenBalance `json:"preTokenBalances"`
		PostTokenBalances []solanaTokenBalance `json:"postTokenBalances"`
		InnerInstructions []struct {
			Index        int                 `json:"index"`
			Instructions []solanaInstruction `json:"instructions"`
		} `json:"innerInstructions"`
	} `json:"meta"`
	Transaction struct {
		Message struct {
			AccountKeys  []common.RawMessage `json:"accountKeys"`
			Instructions []solanaInstruction `json:"instructions"`
		} `json:"message"`
	} `json:"transaction"`
}

func solanaRawAmount(value string) (*big.Int, bool) {
	if value == "" {
		return nil, false
	}
	for _, c := range value {
		if c < '0' || c > '9' {
			return nil, false
		}
	}
	amount, ok := new(big.Int).SetString(value, 10)
	return amount, ok && amount.Sign() >= 0 && amount.BitLen() <= 64
}

func (tx *solanaTransaction) transfers(spec TokenSpec, owner, ata, signature string) ([]model.AcePayChainTransfer, error) {
	accountKeys := make([]string, len(tx.Transaction.Message.AccountKeys))
	for i, raw := range tx.Transaction.Message.AccountKeys {
		if len(raw) > 0 && raw[0] == '"' {
			if err := common.Unmarshal(raw, &accountKeys[i]); err != nil {
				return nil, err
			}
			continue
		}
		var account struct {
			Pubkey string `json:"pubkey"`
		}
		if err := common.Unmarshal(raw, &account); err != nil {
			return nil, err
		}
		accountKeys[i] = account.Pubkey
	}
	targetIndex := -1
	for _, balance := range tx.Meta.PostTokenBalances {
		if balance.AccountIndex < 0 || balance.AccountIndex >= len(accountKeys) || accountKeys[balance.AccountIndex] != ata {
			continue
		}
		if targetIndex >= 0 || balance.Owner != owner || balance.Mint != spec.Contract || balance.UITokenAmount.Decimals != spec.Decimals || (balance.ProgramID != "" && balance.ProgramID != solanaTokenProgram) {
			return nil, nil
		}
		targetIndex = balance.AccountIndex
	}
	if targetIndex < 0 {
		return nil, nil
	}
	base := model.AcePayChainTransfer{
		Chain: ChainSOL, Token: spec.Token, Contract: spec.Contract, ToAddress: owner,
		TxHash: signature, BlockNumber: tx.Slot, BlockTime: *tx.BlockTime,
	}
	var transfers []model.AcePayChainTransfer
	standardTransferSeen := false
	for i, instruction := range tx.Transaction.Message.Instructions {
		if instruction.ProgramID == solanaTokenProgram && instruction.Parsed.Info.Destination == ata && (instruction.Parsed.Type == "transfer" || instruction.Parsed.Type == "transferChecked") {
			standardTransferSeen = true
		}
		if transfer, ok := solanaInstructionTransfer(instruction, spec, ata, base, fmt.Sprintf("%d", i)); ok {
			transfers = append(transfers, transfer)
		}
	}
	for _, inner := range tx.Meta.InnerInstructions {
		if inner.Index < 0 || inner.Index >= len(tx.Transaction.Message.Instructions) {
			return nil, errors.New("invalid Solana inner instruction index")
		}
		for i, instruction := range inner.Instructions {
			if instruction.ProgramID == solanaTokenProgram && instruction.Parsed.Info.Destination == ata && (instruction.Parsed.Type == "transfer" || instruction.Parsed.Type == "transferChecked") {
				standardTransferSeen = true
			}
			if transfer, ok := solanaInstructionTransfer(instruction, spec, ata, base, fmt.Sprintf("%d.%d", inner.Index, i)); ok {
				transfers = append(transfers, transfer)
			}
		}
	}
	if len(transfers) > 0 {
		delta, ok := tx.tokenBalanceDelta(targetIndex, spec, owner)
		if !ok {
			return nil, errors.New("incomplete Solana recipient token balances")
		}
		total := new(big.Int)
		for _, transfer := range transfers {
			amount, _ := solanaRawAmount(transfer.AmountRaw)
			total.Add(total, amount)
		}
		if delta.Sign() <= 0 || delta.Cmp(total) != 0 {
			return nil, errors.New("Solana recipient balance does not prove the incoming transfer amounts")
		}
		return transfers, nil
	}
	if standardTransferSeen {
		return nil, nil
	}
	// A nonstandard instruction is usable only when the recipient/mint has one
	// unambiguous positive account delta, and that account is the derived ATA.
	var positive *big.Int
	positiveCount := 0
	for _, balance := range tx.Meta.PostTokenBalances {
		if balance.Owner != owner || balance.Mint != spec.Contract {
			continue
		}
		amount, ok := tx.tokenBalanceDelta(balance.AccountIndex, spec, owner)
		if !ok {
			return nil, nil
		}
		if amount.Sign() > 0 {
			positiveCount++
			if balance.AccountIndex == targetIndex {
				positive = amount
			}
		}
	}
	if positiveCount == 1 && positive != nil {
		base.AmountRaw = positive.String()
		base.EventKey = signature + "#balance:" + fmt.Sprint(targetIndex)
		return []model.AcePayChainTransfer{base}, nil
	}
	return nil, nil
}

func (tx *solanaTransaction) tokenBalanceDelta(accountIndex int, spec TokenSpec, owner string) (*big.Int, bool) {
	var postAmount *big.Int
	for _, balance := range tx.Meta.PostTokenBalances {
		if balance.AccountIndex != accountIndex {
			continue
		}
		if postAmount != nil || balance.Owner != owner || balance.Mint != spec.Contract || balance.UITokenAmount.Decimals != spec.Decimals || (balance.ProgramID != "" && balance.ProgramID != solanaTokenProgram) {
			return nil, false
		}
		var ok bool
		postAmount, ok = solanaRawAmount(balance.UITokenAmount.Amount)
		if !ok {
			return nil, false
		}
	}
	if postAmount == nil {
		return nil, false
	}
	preSeen := false
	for _, balance := range tx.Meta.PreTokenBalances {
		if balance.AccountIndex != accountIndex {
			continue
		}
		if preSeen || balance.Owner != owner || balance.Mint != spec.Contract || balance.UITokenAmount.Decimals != spec.Decimals || (balance.ProgramID != "" && balance.ProgramID != solanaTokenProgram) {
			return nil, false
		}
		preSeen = true
		amount, ok := solanaRawAmount(balance.UITokenAmount.Amount)
		if !ok {
			return nil, false
		}
		postAmount.Sub(postAmount, amount)
	}
	return postAmount, true
}

func solanaInstructionTransfer(instruction solanaInstruction, spec TokenSpec, ata string, base model.AcePayChainTransfer, path string) (model.AcePayChainTransfer, bool) {
	if instruction.ProgramID != solanaTokenProgram || instruction.Parsed.Info.Destination != ata || instruction.Parsed.Info.Source == ata {
		return base, false
	}
	amountText := instruction.Parsed.Info.Amount
	switch instruction.Parsed.Type {
	case "transfer":
	case "transferChecked":
		if instruction.Parsed.Info.Mint != spec.Contract || instruction.Parsed.Info.TokenAmount.Decimals != spec.Decimals {
			return base, false
		}
		amountText = instruction.Parsed.Info.TokenAmount.Amount
	default:
		return base, false
	}
	amount, ok := solanaRawAmount(amountText)
	if !ok || amount.Sign() <= 0 {
		return base, false
	}
	base.FromAddress = instruction.Parsed.Info.Source
	base.AmountRaw = amount.String()
	base.EventKey = base.TxHash + "#" + path
	return base, true
}
