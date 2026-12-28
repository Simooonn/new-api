package acepay

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/ace_pay_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type scannerRPCRequest struct {
	Method string              `json:"method"`
	Params []common.RawMessage `json:"params"`
}

func scannerRPCReply(t *testing.T, w http.ResponseWriter, result any) {
	t.Helper()
	body, err := common.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "result": result})
	if !assert.NoError(t, err) {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, err = w.Write(body)
	assert.NoError(t, err)
}

func scannerRPCRead(t *testing.T, w http.ResponseWriter, r *http.Request) (scannerRPCRequest, bool) {
	t.Helper()
	var request scannerRPCRequest
	if !assert.NoError(t, common.DecodeJson(r.Body, &request)) {
		w.WriteHeader(http.StatusBadRequest)
		return request, false
	}
	return request, true
}

func TestEVMScannerPreservesRawAmountsAndConfirmedEvents(t *testing.T) {
	const address = "0x1111111111111111111111111111111111111111"
	const txHash = "0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	for _, tc := range []struct {
		chain  string
		id     string
		amount string
		hex    string
	}{
		{ChainETH, "0x1", "12345600", "bc6100"},
		{ChainBSC, "0x38", "12345600000000000000", "ab5461ca4b100000"},
	} {
		t.Run(tc.chain, func(t *testing.T) {
			specs := ChainSpecs(tc.chain)
			require.Len(t, specs, 2)
			recipient := "0x" + strings.Repeat("0", 24) + address[2:]
			from := "0x" + strings.Repeat("0", 24) + strings.Repeat("2", 40)
			base := evmLog{Address: specs[0].Contract, Topics: []string{evmTransferTopic, from, recipient}, Data: "0x" + strings.Repeat("0", 64-len(tc.hex)) + tc.hex, BlockNumber: "0x5e", BlockHash: "0x" + strings.Repeat("b", 64), TransactionHash: txHash, LogIndex: "0x0"}
			second := base
			second.Address, second.LogIndex = specs[1].Contract, "0x1"
			removed, unconfirmed, malformed, outsider := base, base, base, base
			removed.Removed = true
			unconfirmed.BlockNumber = "0x60"
			malformed.Data = "0x01"
			outsider.Address = address
			var filters []evmLogFilter
			blockCalls, receiptCalls := 0, 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				request, ok := scannerRPCRead(t, w, r)
				if !ok {
					return
				}
				switch request.Method {
				case "eth_chainId":
					scannerRPCReply(t, w, tc.id)
				case "eth_blockNumber":
					scannerRPCReply(t, w, "0x64")
				case "eth_getLogs":
					var filter evmLogFilter
					assert.NoError(t, common.Unmarshal(request.Params[0], &filter))
					filters = append(filters, filter)
					scannerRPCReply(t, w, []evmLog{base, second, removed, unconfirmed, malformed, outsider})
				case "eth_getTransactionReceipt":
					receiptCalls++
					scannerRPCReply(t, w, map[string]string{"status": "0x1"})
				case "eth_getBlockByNumber":
					blockCalls++
					scannerRPCReply(t, w, map[string]string{"timestamp": "0x6553f100", "hash": "0x" + strings.Repeat("b", 64)})
				default:
					t.Errorf("unexpected method %s", request.Method)
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer server.Close()
			cfg := ace_pay_setting.Snapshot{ETHEnabled: true, ETHAddress: address, ETHRPCURL: server.URL, ETHConfirmations: 6, BSCEnabled: true, BSCAddress: address, BSCRPCURL: server.URL, BSCConfirmations: 6}
			var transfers []model.AcePayChainTransfer
			var saved *model.AcePayScanCursor
			scanner := evmScanner{client: server.Client(), getCursor: func(key string) (*model.AcePayScanCursor, error) {
				assert.Equal(t, tc.chain+":"+address, key)
				return &model.AcePayScanCursor{LastBlock: 90}, nil
			}, saveCursor: func(cursor *model.AcePayScanCursor) error { saved = cursor; return nil }, settle: func(ev model.AcePayChainTransfer) (bool, bool, error) {
				transfers = append(transfers, ev)
				return true, false, nil
			}}
			stats, err := scanner.scan(context.Background(), cfg, tc.chain, 1700000000)
			require.NoError(t, err)
			require.Len(t, filters, 1)
			assert.Equal(t, "0x58", filters[0].FromBlock)
			assert.Equal(t, "0x5f", filters[0].ToBlock)
			assert.Equal(t, []any{evmTransferTopic, nil, recipient}, filters[0].Topics)
			assert.Len(t, filters[0].Address, 2)
			require.Len(t, transfers, 2)
			for i, ev := range transfers {
				assert.Equal(t, tc.amount, ev.AmountRaw)
				assert.Equal(t, tc.chain, ev.Chain)
				assert.Equal(t, specs[i].Token, ev.Token)
				assert.Equal(t, address, ev.ToAddress)
				assert.Equal(t, "0x"+strings.Repeat("2", 40), ev.FromAddress)
				assert.Equal(t, fmt.Sprintf("%s#%d", txHash, i), ev.EventKey)
				assert.Equal(t, int64(94), ev.BlockNumber)
				assert.Equal(t, int64(1700000000), ev.BlockTime)
			}
			assert.Equal(t, 1, blockCalls)
			assert.Equal(t, 1, receiptCalls)
			assert.Equal(t, 2, stats["matched"])
			require.NotNil(t, saved)
			assert.Equal(t, int64(95), saved.LastBlock)
		})
	}
}

func TestEVMRPCAdaptiveWindow(t *testing.T) {
	var attempts, completed [][2]int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request, ok := scannerRPCRead(t, w, r)
		if !ok {
			return
		}
		var filter evmLogFilter
		assert.NoError(t, common.Unmarshal(request.Params[0], &filter))
		from, fromErr := parseEVMQuantity(filter.FromBlock)
		to, toErr := parseEVMQuantity(filter.ToBlock)
		assert.NoError(t, fromErr)
		assert.NoError(t, toErr)
		attempts = append(attempts, [2]int64{from, to})
		if to-from+1 > 50 {
			_, err := w.Write([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32005,"message":"block range limit exceeded"}}`))
			assert.NoError(t, err)
			return
		}
		completed = append(completed, [2]int64{from, to})
		scannerRPCReply(t, w, []evmLog{})
	}))
	defer server.Close()
	client := evmRPCClient{url: server.URL, httpClient: server.Client()}
	logs, last, err := client.getLogsAdaptive(context.Background(), evmLogFilter{}, 0, 199)
	require.NoError(t, err)
	assert.Empty(t, logs)
	assert.Equal(t, int64(49), last)
	assert.Equal(t, [][2]int64{{0, 199}, {0, 99}, {0, 49}}, attempts)
	assert.Equal(t, [][2]int64{{0, 49}}, completed)
}

func TestEVMRPCErrorEnvelopePreservesHTTPStatus(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.WriteHeader(status)
				body, err := common.Marshal(evmRPCResponse{JSONRPC: "2.0", ID: 1, Error: &evmRPCError{
					Code: -32600, Message: "Under the Free tier plan, you can make eth_getLogs requests with up to a 10 block range", Data: "provider details",
				}})
				if assert.NoError(t, err) {
					_, err = w.Write(body)
					assert.NoError(t, err)
				}
			}))
			defer server.Close()
			client := evmRPCClient{url: server.URL, httpClient: server.Client()}
			err := client.call(context.Background(), "eth_getLogs", nil, nil)
			var rpcError *evmRPCError
			require.ErrorAs(t, err, &rpcError)
			assert.Equal(t, -32600, rpcError.Code)
			assert.Equal(t, "provider details", rpcError.Data)
			if status != http.StatusOK {
				assert.Contains(t, err.Error(), fmt.Sprintf("HTTP status %d", status))
			}
			if status == http.StatusTooManyRequests {
				_, _, err = client.getLogsAdaptive(context.Background(), evmLogFilter{}, 0, 34)
				require.Error(t, err)
				assert.Equal(t, 2, calls, "rate limiting must not trigger smaller-window retries")
			}
		})
	}
}

func TestEVMScannerRemembersAlchemyFreeTierWindow(t *testing.T) {
	const address = "0x1111111111111111111111111111111111111111"
	for _, message := range []string{
		"Under the Free tier plan, you can make eth_getLogs requests with up to a 10 block range",
		"eth_getLogs supports a 10 block range on this plan",
	} {
		t.Run(message, func(t *testing.T) {
			latest := int64(34)
			failures := 0
			var windows [][2]int64
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				request, ok := scannerRPCRead(t, w, r)
				if !ok {
					return
				}
				switch request.Method {
				case "eth_chainId":
					scannerRPCReply(t, w, "0x1")
				case "eth_blockNumber":
					scannerRPCReply(t, w, evmQuantity(latest))
				case "eth_getLogs":
					var filter evmLogFilter
					if !assert.NoError(t, common.Unmarshal(request.Params[0], &filter)) {
						return
					}
					from, fromErr := parseEVMQuantity(filter.FromBlock)
					to, toErr := parseEVMQuantity(filter.ToBlock)
					if !assert.NoError(t, fromErr) || !assert.NoError(t, toErr) {
						return
					}
					windows = append(windows, [2]int64{from, to})
					if to-from+1 > 10 {
						failures++
						body, err := common.Marshal(evmRPCResponse{JSONRPC: "2.0", ID: 1, Error: &evmRPCError{Code: -32600, Message: message}})
						if assert.NoError(t, err) {
							w.WriteHeader(http.StatusBadRequest)
							_, err = w.Write(body)
							assert.NoError(t, err)
						}
						return
					}
					scannerRPCReply(t, w, []evmLog{})
				default:
					t.Errorf("unexpected method %s", request.Method)
				}
			}))
			defer server.Close()
			// Only this local mock receives requests. Query changes must not
			// discard a provider limit learned for the same host and path.
			rpcURL := server.URL + "/v2/mock-api-key?poll=first"
			endpoint, err := url.Parse(rpcURL)
			require.NoError(t, err)
			cacheKey := endpoint.Host + endpoint.EscapedPath()
			evmChunkSpans.Delete(cacheKey)
			t.Cleanup(func() { evmChunkSpans.Delete(cacheKey) })
			cursor := &model.AcePayScanCursor{LastBlock: 0}
			var saved []int64
			scanner := evmScanner{
				client: server.Client(),
				getCursor: func(string) (*model.AcePayScanCursor, error) {
					return cursor, nil
				},
				saveCursor: func(next *model.AcePayScanCursor) error {
					cursor = next
					saved = append(saved, next.LastBlock)
					return nil
				},
				settle: func(model.AcePayChainTransfer) (bool, bool, error) {
					t.Error("empty block range must not settle")
					return false, false, nil
				},
			}
			cfg := ace_pay_setting.Snapshot{ETHEnabled: true, ETHAddress: address, ETHRPCURL: rpcURL, ETHConfirmations: 1}
			_, err = scanner.scan(context.Background(), cfg, ChainETH, 1700000000)
			require.NoError(t, err)
			assert.Equal(t, [][2]int64{{0, 34}, {0, 9}, {10, 19}, {20, 29}, {30, 34}}, windows)
			assert.Equal(t, []int64{9, 19, 29, 34}, saved)
			assert.Equal(t, 1, failures)

			windows = nil
			saved = nil
			latest = 64
			cfg.ETHRPCURL = server.URL + "/v2/mock-api-key?poll=second"
			_, err = scanner.scan(context.Background(), cfg, ChainETH, 1700000015)
			require.NoError(t, err)
			assert.Equal(t, [][2]int64{{32, 41}, {42, 51}, {52, 61}, {62, 64}}, windows)
			assert.Equal(t, []int64{41, 51, 61, 64}, saved)
			assert.Equal(t, 1, failures, "later polls must reuse the learned 10-block limit")
		})
	}
}

func TestEVMScannerRejectsMissingEvidenceAndFailedTransactions(t *testing.T) {
	const address = "0x1111111111111111111111111111111111111111"
	for _, failure := range []string{"chain mismatch", "rpc", "null logs", "null receipt", "failed receipt", "settlement"} {
		t.Run(failure, func(t *testing.T) {
			spec, ok := LookupTokenSpec(ChainETH, TokenUSDT)
			require.True(t, ok)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				request, ok := scannerRPCRead(t, w, r)
				if !ok {
					return
				}
				switch request.Method {
				case "eth_chainId":
					id := "0x1"
					if failure == "chain mismatch" {
						id = "0x38"
					}
					scannerRPCReply(t, w, id)
				case "eth_blockNumber":
					scannerRPCReply(t, w, "0x64")
				case "eth_getLogs":
					if failure == "rpc" {
						w.WriteHeader(http.StatusServiceUnavailable)
						return
					}
					if failure == "null logs" {
						scannerRPCReply(t, w, nil)
						return
					}
					scannerRPCReply(t, w, []evmLog{{Address: spec.Contract, Topics: []string{evmTransferTopic, "0x" + strings.Repeat("0", 64), "0x" + strings.Repeat("0", 24) + address[2:]}, Data: "0x" + strings.Repeat("0", 63) + "1", BlockNumber: "0x5e", BlockHash: "0x" + strings.Repeat("b", 64), TransactionHash: "0x" + strings.Repeat("a", 64), LogIndex: "0x0"}})
				case "eth_getTransactionReceipt":
					if failure == "null receipt" {
						scannerRPCReply(t, w, nil)
						return
					}
					status := "0x1"
					if failure == "failed receipt" {
						status = "0x0"
					}
					scannerRPCReply(t, w, map[string]string{"status": status})
				case "eth_getBlockByNumber":
					scannerRPCReply(t, w, map[string]string{"timestamp": "0x6553f100", "hash": "0x" + strings.Repeat("b", 64)})
				default:
					t.Errorf("unexpected method %s", request.Method)
				}
			}))
			defer server.Close()
			cursor := &model.AcePayScanCursor{LastBlock: 90}
			saves, settlements := 0, 0
			scanner := evmScanner{client: server.Client(), getCursor: func(string) (*model.AcePayScanCursor, error) { return cursor, nil }, saveCursor: func(*model.AcePayScanCursor) error { saves++; return nil }, settle: func(model.AcePayChainTransfer) (bool, bool, error) {
				settlements++
				return false, false, errors.New("database unavailable")
			}}
			_, err := scanner.scan(context.Background(), ace_pay_setting.Snapshot{ETHEnabled: true, ETHAddress: address, ETHRPCURL: server.URL, ETHConfirmations: 6}, ChainETH, 1700000000)
			if failure == "failed receipt" {
				require.NoError(t, err)
				assert.Equal(t, 1, saves)
				assert.Zero(t, settlements)
			} else {
				require.Error(t, err)
				assert.Zero(t, saves)
			}
			assert.Equal(t, int64(90), cursor.LastBlock)
		})
	}
}

func TestEVMScannerRejectsMissingLogBlockHash(t *testing.T) {
	const address = "0x1111111111111111111111111111111111111111"
	spec, ok := LookupTokenSpec(ChainETH, TokenUSDT)
	require.True(t, ok)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request, ok := scannerRPCRead(t, w, r)
		if !ok {
			return
		}
		switch request.Method {
		case "eth_chainId":
			scannerRPCReply(t, w, "0x1")
		case "eth_blockNumber":
			scannerRPCReply(t, w, "0x64")
		case "eth_getLogs":
			scannerRPCReply(t, w, []evmLog{{
				Address: spec.Contract,
				Topics: []string{
					evmTransferTopic,
					"0x" + strings.Repeat("0", 64),
					"0x" + strings.Repeat("0", 24) + address[2:],
				},
				Data:            "0x" + strings.Repeat("0", 63) + "1",
				BlockNumber:     "0x5e",
				TransactionHash: "0x" + strings.Repeat("a", 64),
				LogIndex:        "0x0",
			}})
		case "eth_getTransactionReceipt":
			scannerRPCReply(t, w, map[string]string{"status": "0x1"})
		case "eth_getBlockByNumber":
			scannerRPCReply(t, w, map[string]string{"timestamp": "0x6553f100", "hash": "0x" + strings.Repeat("b", 64)})
		default:
			t.Errorf("unexpected method %s", request.Method)
		}
	}))
	defer server.Close()
	saves := 0
	scanner := evmScanner{
		client: server.Client(),
		getCursor: func(string) (*model.AcePayScanCursor, error) {
			return &model.AcePayScanCursor{LastBlock: 90}, nil
		},
		saveCursor: func(*model.AcePayScanCursor) error {
			saves++
			return nil
		},
		settle: func(model.AcePayChainTransfer) (bool, bool, error) {
			t.Fatal("missing block hash must not reach settlement")
			return false, false, nil
		},
	}
	_, err := scanner.scan(context.Background(), ace_pay_setting.Snapshot{
		ETHEnabled: true, ETHAddress: address, ETHRPCURL: server.URL, ETHConfirmations: 6,
	}, ChainETH, 1700000000)
	require.Error(t, err)
	assert.Zero(t, saves)
}

func TestSolanaATAVectors(t *testing.T) {
	// Fixed addresses cross-checked with solders Pubkey.find_program_address.
	for _, tc := range []struct{ owner, mint, want string }{
		{"11111111111111111111111111111111", "Es9vMFrzaCERmJfrF4H2FYD4KCoNkY11McCe8BenwNYB", "8rnaGxt5r69eGeZw8geGVcQnJaRBDJQQGd1qd8PZQZVM"},
		{"11111111111111111111111111111111", "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v", "HJt8Tjdsc9ms9i4WCZEzhzr4oyf3ANcdzXrNdLPFqm3M"},
		{"So11111111111111111111111111111111111111112", "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v", "DHe62eeQVEnNK7vg5xUpDkJm7tuqHadjhvmPRFBG9UPo"},
	} {
		got, err := DeriveSolanaATA(tc.owner, tc.mint)
		require.NoError(t, err)
		assert.Equal(t, tc.want, got)
	}
	_, err := DeriveSolanaATA("invalid-owner", "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v")
	require.Error(t, err)
}

func solanaTransactionFixture(spec TokenSpec, owner, ata string, slot int64, failed bool) map[string]any {
	var transactionError any
	if failed {
		transactionError = map[string]any{"InstructionError": []any{0, "Custom"}}
	}
	instruction := map[string]any{"programId": solanaTokenProgram, "parsed": map[string]any{"type": "transferChecked", "info": map[string]any{"source": "source-token-account", "destination": ata, "mint": spec.Contract, "tokenAmount": map[string]any{"amount": "12345600", "decimals": spec.Decimals}}}}
	return map[string]any{
		"slot": slot, "blockTime": int64(1700000000),
		"transaction": map[string]any{"message": map[string]any{"accountKeys": []any{map[string]any{"pubkey": owner}, map[string]any{"pubkey": ata}}, "instructions": []any{map[string]any{"programId": "NonTokenProgram"}}}},
		"meta":        map[string]any{"err": transactionError, "preTokenBalances": []any{map[string]any{"accountIndex": 1, "owner": owner, "mint": spec.Contract, "uiTokenAmount": map[string]any{"amount": "0", "decimals": spec.Decimals}}}, "postTokenBalances": []any{map[string]any{"accountIndex": 1, "owner": owner, "mint": spec.Contract, "uiTokenAmount": map[string]any{"amount": "12345600", "decimals": spec.Decimals}}}, "innerInstructions": []any{map[string]any{"index": 0, "instructions": []any{instruction}}}},
	}
}

func TestSolanaScannerPaginatesCPIAndSkipsFailedTransactions(t *testing.T) {
	const owner = "11111111111111111111111111111111"
	spec, ok := LookupTokenSpec(ChainSOL, TokenUSDC)
	require.True(t, ok)
	ata, err := DeriveSolanaATA(owner, spec.Contract)
	require.NoError(t, err)
	var requests []string
	pages := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request, ok := scannerRPCRead(t, w, r)
		if !ok {
			return
		}
		switch request.Method {
		case "getSignaturesForAddress":
			var account string
			var options map[string]any
			assert.NoError(t, common.Unmarshal(request.Params[0], &account))
			assert.NoError(t, common.Unmarshal(request.Params[1], &options))
			assert.Equal(t, ata, account)
			assert.Equal(t, "finalized", options["commitment"])
			assert.Equal(t, "watermark", options["until"])
			assert.Equal(t, float64(100), options["limit"])
			pages++
			if pages == 1 {
				page := []map[string]any{{"signature": "newest", "slot": 103, "blockTime": 1700000000, "err": nil}}
				for i := range 99 {
					page = append(page, map[string]any{"signature": fmt.Sprintf("failed-signature-%d", i), "slot": 102, "blockTime": 1700000000, "err": "failed"})
				}
				scannerRPCReply(t, w, page)
			} else {
				assert.Equal(t, "failed-signature-98", options["before"])
				scannerRPCReply(t, w, []map[string]any{{"signature": "oldest", "slot": 101, "blockTime": 1700000000, "err": nil}, {"signature": "watermark", "slot": 100, "blockTime": 1700000000, "err": nil}})
			}
		case "getTransaction":
			var signature string
			assert.NoError(t, common.Unmarshal(request.Params[0], &signature))
			requests = append(requests, signature)
			var options map[string]any
			assert.NoError(t, common.Unmarshal(request.Params[1], &options))
			assert.Equal(t, "jsonParsed", options["encoding"])
			assert.Equal(t, "finalized", options["commitment"])
			assert.Equal(t, float64(0), options["maxSupportedTransactionVersion"])
			if signature == "oldest" {
				scannerRPCReply(t, w, solanaTransactionFixture(spec, owner, ata, 101, false))
			} else {
				scannerRPCReply(t, w, solanaTransactionFixture(spec, owner, ata, 103, true))
			}
		default:
			t.Errorf("unexpected method %s", request.Method)
		}
	}))
	defer server.Close()
	cursor := &model.AcePayScanCursor{CursorKey: ChainSOL + ":" + ata, Chain: ChainSOL, Address: ata, LastSig: "watermark", LastBlock: 100}
	var saved *model.AcePayScanCursor
	var transfers []model.AcePayChainTransfer
	scanner := solanaScanner{client: server.Client(), rpcURL: server.URL, getCursor: func(string) (*model.AcePayScanCursor, error) { return cursor, nil }, saveCursor: func(c *model.AcePayScanCursor) error { saved = c; return nil }, settle: func(ev model.AcePayChainTransfer) (bool, bool, error) {
		transfers = append(transfers, ev)
		return true, false, nil
	}}
	stats, err := scanner.scanToken(context.Background(), spec, owner, ata, 1699999000)
	require.NoError(t, err)
	assert.Equal(t, 2, pages)
	assert.Equal(t, []string{"oldest", "newest"}, requests)
	require.Len(t, transfers, 1)
	assert.Equal(t, "oldest#0.0", transfers[0].EventKey)
	assert.Equal(t, "12345600", transfers[0].AmountRaw)
	assert.Equal(t, owner, transfers[0].ToAddress)
	assert.Equal(t, 1, stats.Matched)
	require.NotNil(t, saved)
	assert.Equal(t, "newest", saved.LastSig)
	assert.Equal(t, int64(103), saved.LastBlock)
	assert.Equal(t, "watermark", cursor.LastSig)
}

func TestSolanaScannerTransientFailureKeepsWatermark(t *testing.T) {
	const owner = "11111111111111111111111111111111"
	spec, ok := LookupTokenSpec(ChainSOL, TokenUSDT)
	require.True(t, ok)
	ata, err := DeriveSolanaATA(owner, spec.Contract)
	require.NoError(t, err)
	for _, failure := range []string{"rpc", "settlement"} {
		t.Run(failure, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				request, ok := scannerRPCRead(t, w, r)
				if !ok {
					return
				}
				if request.Method == "getSignaturesForAddress" {
					scannerRPCReply(t, w, []map[string]any{{"signature": "new", "slot": 101, "blockTime": 1700000000, "err": nil}})
					return
				}
				if failure == "rpc" {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				scannerRPCReply(t, w, solanaTransactionFixture(spec, owner, ata, 101, false))
			}))
			defer server.Close()
			cursor := &model.AcePayScanCursor{LastSig: "watermark", LastBlock: 100}
			saves := 0
			scanner := solanaScanner{client: server.Client(), rpcURL: server.URL, getCursor: func(string) (*model.AcePayScanCursor, error) { return cursor, nil }, saveCursor: func(*model.AcePayScanCursor) error { saves++; return nil }, settle: func(model.AcePayChainTransfer) (bool, bool, error) {
				return false, false, errors.New("database unavailable")
			}}
			_, err := scanner.scanToken(context.Background(), spec, owner, ata, 1699999000)
			require.Error(t, err)
			assert.Zero(t, saves)
			assert.Equal(t, "watermark", cursor.LastSig)
			assert.Equal(t, int64(100), cursor.LastBlock)
		})
	}
}

func TestSolanaTransferProofAndFallback(t *testing.T) {
	const owner = "11111111111111111111111111111111"
	spec, ok := LookupTokenSpec(ChainSOL, TokenUSDC)
	require.True(t, ok)
	ata, err := DeriveSolanaATA(owner, spec.Contract)
	require.NoError(t, err)
	for _, mode := range []string{"unique fallback", "wrong owner", "missing pre owner", "ambiguous fallback", "self transfer", "instruction amount mismatch"} {
		t.Run(mode, func(t *testing.T) {
			data, err := common.Marshal(solanaTransactionFixture(spec, owner, ata, 101, false))
			require.NoError(t, err)
			var tx solanaTransaction
			require.NoError(t, common.Unmarshal(data, &tx))
			if mode != "instruction amount mismatch" && mode != "self transfer" {
				tx.Meta.InnerInstructions = nil
			}
			switch mode {
			case "wrong owner":
				tx.Meta.PostTokenBalances[0].Owner = "another-owner"
			case "missing pre owner":
				tx.Meta.PreTokenBalances[0].Owner = ""
			case "self transfer":
				tx.Meta.InnerInstructions[0].Instructions[0].Parsed.Info.Source = ata
			case "ambiguous fallback":
				other := tx.Meta.PostTokenBalances[0]
				other.AccountIndex = 2
				tx.Meta.PostTokenBalances = append(tx.Meta.PostTokenBalances, other)
				key, err := common.Marshal("another-token-account")
				require.NoError(t, err)
				tx.Transaction.Message.AccountKeys = append(tx.Transaction.Message.AccountKeys, key)
			case "instruction amount mismatch":
				tx.Meta.PostTokenBalances[0].UITokenAmount.Amount = "12345601"
			}
			transfers, err := tx.transfers(spec, owner, ata, "signature")
			if mode == "instruction amount mismatch" {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			if mode != "unique fallback" {
				assert.Empty(t, transfers)
				return
			}
			require.Len(t, transfers, 1)
			assert.Equal(t, "signature#balance:1", transfers[0].EventKey)
			assert.Equal(t, "12345600", transfers[0].AmountRaw)
		})
	}
}

func TestEVMScannerLookbackAndBatchBoundaries(t *testing.T) {
	const address = "0x1111111111111111111111111111111111111111"
	for _, tc := range []struct {
		name          string
		cursor        *model.AcePayScanCursor
		latest        string
		confirmations int
		windows       [][2]int64
	}{
		{"initial lookback", nil, "0x64", 6, [][2]int64{{75, 95}}},
		{"bounded catchup", &model.AcePayScanCursor{LastBlock: 0}, "0x1f4", 1, [][2]int64{{0, 199}, {200, 399}, {400, 500}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var windows [][2]int64
			var saved []int64
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				request, ok := scannerRPCRead(t, w, r)
				if !ok {
					return
				}
				switch request.Method {
				case "eth_chainId":
					scannerRPCReply(t, w, "0x1")
				case "eth_blockNumber":
					scannerRPCReply(t, w, tc.latest)
				case "eth_getLogs":
					var filter evmLogFilter
					assert.NoError(t, common.Unmarshal(request.Params[0], &filter))
					from, fromErr := parseEVMQuantity(filter.FromBlock)
					to, toErr := parseEVMQuantity(filter.ToBlock)
					assert.NoError(t, fromErr)
					assert.NoError(t, toErr)
					windows = append(windows, [2]int64{from, to})
					scannerRPCReply(t, w, []evmLog{})
				default:
					t.Errorf("unexpected method %s", request.Method)
				}
			}))
			defer server.Close()
			scanner := evmScanner{client: server.Client(), getCursor: func(string) (*model.AcePayScanCursor, error) { return tc.cursor, nil }, saveCursor: func(cursor *model.AcePayScanCursor) error { saved = append(saved, cursor.LastBlock); return nil }, settle: func(model.AcePayChainTransfer) (bool, bool, error) {
				t.Error("empty block range must not settle")
				return false, false, nil
			}}
			_, err := scanner.scan(context.Background(), ace_pay_setting.Snapshot{ETHEnabled: true, ETHAddress: address, ETHRPCURL: server.URL, ETHConfirmations: tc.confirmations}, ChainETH, 1700000000)
			require.NoError(t, err)
			assert.Equal(t, tc.windows, windows)
			require.Len(t, saved, len(tc.windows))
			for i, window := range tc.windows {
				assert.Equal(t, window[1], saved[i])
			}
		})
	}
}
