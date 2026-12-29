package model

import (
	crand "crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	AcePayOrderStatusPending   = "pending"
	AcePayOrderStatusSuccess   = "success"
	AcePayOrderStatusExpired   = "expired"
	AcePayOrderStatusManual    = "manual"
	AcePayOrderStatusCancelled = "cancelled"

	AcePayLateGraceSeconds        = int64(300)
	AcePayCreateClockSkewSeconds  = int64(60)
	AcePayMaxPendingOrdersPerUser = 3
	AcePayTailMaxSeq              = 999 // 0.0001 .. 0.0999 (< 0.1000)
	acePayTailStepPrime           = 733 // prime, coprime with 999 (3^3 * 37)

	AcePayCNYRedemptionMaxAmount = 1_000_000
	AcePayCNYRedemptionMaxCount  = 5_000
	acePayCNYRedemptionBatchSize = 200
)

var (
	ErrAcePayOrderNotFound      error = common.NewMessage("Order does not exist")
	ErrAcePayOrderStatusInvalid error = common.NewMessage("Order status does not allow this operation")
	ErrAcePayPendingLimit       error = common.NewMessage("You have reached the maximum of 3 pending crypto orders. Please pay or cancel an existing order first.")
	ErrAcePayTailPoolExhausted  error = common.NewMessage("No payment identification tail is available for this amount right now. Please try another amount or retry shortly.")
	ErrAcePayComplianceRequired error = common.NewMessage("Payment, redemption, subscription, and invitation reward features are disabled. The administrator must confirm compliance terms before enabling them.")
	ErrAcePayDuplicateTxEvent   error = common.NewMessage("This transaction hash has already been used to settle an order")
)

type AcePayOrder struct {
	Id             int     `json:"id" gorm:"primaryKey"`
	TradeNo        string  `json:"trade_no" gorm:"type:varchar(64);not null;uniqueIndex"`
	UserId         int     `json:"user_id" gorm:"not null;index"`
	Username       string  `json:"username,omitempty" gorm:"type:varchar(64);not null;default:''"`
	Status         string  `json:"status" gorm:"type:varchar(24);not null;index"`
	Token          string  `json:"token" gorm:"type:varchar(16);not null"`
	Chain          string  `json:"chain" gorm:"type:varchar(16);not null;index"`
	ChainName      string  `json:"chain_name" gorm:"type:varchar(32);not null;default:''"`
	TokenContract  string  `json:"token_contract" gorm:"type:varchar(128);not null"`
	TokenDecimals  int     `json:"-" gorm:"not null;default:6"`
	ToAddress      string  `json:"to_address" gorm:"type:varchar(128);not null;index"`
	FromAddress    string  `json:"from_address,omitempty" gorm:"type:varchar(128);not null;default:''"`
	BaseUnits      int64   `json:"-" gorm:"type:bigint;not null"`
	BaseAmount     string  `json:"base_amount" gorm:"type:varchar(32);not null"`
	TailSeq        int     `json:"-" gorm:"not null"`
	TailSuffix     string  `json:"tail_suffix" gorm:"type:varchar(16);not null"`
	PayAmountMicro int64   `json:"-" gorm:"type:bigint;not null"`
	PayAmount      string  `json:"pay_amount" gorm:"type:varchar(32);not null"`
	PayAmountRaw   string  `json:"-" gorm:"type:varchar(80);not null;index"`
	ExchangeRate   string  `json:"exchange_rate" gorm:"type:varchar(32);not null"`
	CreditTail     int     `json:"-" gorm:"not null;default:1"`
	EstimatedUSD   string  `json:"estimated_usd" gorm:"type:varchar(32);not null"`
	CreditQuota    int     `json:"credit_quota" gorm:"type:bigint;not null"`
	TxHash         string  `json:"tx_hash,omitempty" gorm:"type:varchar(128);not null;default:'';index"`
	TxChain        *string `json:"-" gorm:"type:varchar(16);uniqueIndex:uk_ace_pay_chain_event,priority:1"`
	TxEventKey     *string `json:"-" gorm:"type:varchar(160);uniqueIndex:uk_ace_pay_chain_event,priority:2"`
	BlockNumber    int64   `json:"-" gorm:"type:bigint;not null;default:0"`
	BlockTime      int64   `json:"-" gorm:"type:bigint;not null;default:0"`
	Note           string  `json:"note,omitempty" gorm:"type:varchar(512);not null;default:''"`
	CreatedAt      int64   `json:"created_at" gorm:"type:bigint;not null;index"`
	ExpiresAt      int64   `json:"expires_at" gorm:"type:bigint;not null;index"`
	CompletedAt    int64   `json:"completed_at,omitempty" gorm:"type:bigint;not null;default:0"`
	UpdatedAt      int64   `json:"-" gorm:"type:bigint;not null;default:0"`

	QRContent string `json:"qr_content,omitempty" gorm:"-"`
	ServerNow int64  `json:"server_now,omitempty" gorm:"-"`
}

type AcePayTailSlot struct {
	SlotKey     string `json:"slot_key" gorm:"type:varchar(191);primaryKey"`
	Chain       string `json:"chain" gorm:"type:varchar(16);not null;index:idx_ace_pay_slot_lookup,priority:1"`
	Token       string `json:"token" gorm:"type:varchar(16);not null;index:idx_ace_pay_slot_lookup,priority:2"`
	ToAddress   string `json:"to_address" gorm:"type:varchar(128);not null;index:idx_ace_pay_slot_lookup,priority:3"`
	BaseUnits   int64  `json:"base_units" gorm:"type:bigint;not null;index:idx_ace_pay_slot_lookup,priority:4"`
	TailSeq     int    `json:"tail_seq" gorm:"not null"`
	TradeNo     string `json:"trade_no" gorm:"type:varchar(64);not null;index"`
	LockedUntil int64  `json:"locked_until" gorm:"type:bigint;not null;index"`
	UpdatedAt   int64  `json:"updated_at" gorm:"type:bigint;not null"`
}

type AcePayScanCursor struct {
	CursorKey     string `json:"cursor_key" gorm:"type:varchar(191);primaryKey"`
	Chain         string `json:"chain" gorm:"type:varchar(16);not null;index"`
	Address       string `json:"address" gorm:"type:varchar(128);not null"`
	LastBlock     int64  `json:"last_block" gorm:"type:bigint;default:0"`
	LastBlockHash string `json:"last_block_hash" gorm:"type:varchar(128);default:''"`
	LastSig       string `json:"last_sig" gorm:"type:varchar(128);default:''"`
	UpdatedAt     int64  `json:"updated_at" gorm:"type:bigint;not null"`
}

type AcePayChainTransfer struct {
	Chain       string
	Token       string
	Contract    string
	ToAddress   string
	FromAddress string
	AmountRaw   string // 十进制无符号整数字符串
	TxHash      string // 原始 txHash (EVM 小写 0x...) 或 Solana signature
	EventKey    string // EVM: "<txHash>#<logIndex>", SOL: "<sig>#<ixPath>"
	BlockNumber int64
	BlockTime   int64
}

type CreateAcePayOrderParams struct {
	UserId             int
	Chain              string
	ChainName          string
	Token              string
	TokenContract      string
	TokenDecimals      int
	ToAddress          string
	BaseUnits          int64
	ExchangeRate       string
	CreditTail         bool
	OrderExpireSeconds int
	Now                int64
	RawAmountBuilder   func(amountMicro int64, decimals int) (string, error)
}

func (o *AcePayOrder) DecorateTransient(now int64) *AcePayOrder {
	if o == nil {
		return nil
	}
	o.QRContent = o.ToAddress
	o.ServerNow = now
	return o
}

func acePaySlotKey(chain, token, toAddress string, baseUnits int64, tailSeq int) string {
	addr := strings.TrimSpace(toAddress)
	if chain == "ETH" || chain == "BSC" {
		addr = strings.ToLower(addr)
	}
	return fmt.Sprintf("%s:%s:%s:%d:%04d", chain, token, addr, baseUnits, tailSeq)
}

func generateAcePayTradeNo(now int64) (string, error) {
	randomPart, err := common.GenerateRandomCharsKey(12)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("AP%d%s", now, strings.ToUpper(randomPart)), nil
}

var acePayTailOffsetFunc = randomTailOffset

func randomTailOffset() int {
	var buf [8]byte
	if _, err := crand.Read(buf[:]); err != nil {
		return int(common.GetTimestamp() % AcePayTailMaxSeq)
	}
	return int(binary.LittleEndian.Uint64(buf[:]) % uint64(AcePayTailMaxSeq))
}

// AcePayMicroToRawAmount converts micro-units (1e-6) to raw on-chain integer units using big.Int.
func AcePayMicroToRawAmount(amountMicro int64, decimals int) (string, error) {
	if amountMicro <= 0 {
		return "", errors.New("amountMicro must be positive")
	}
	if decimals < 6 || decimals > 30 {
		return "", fmt.Errorf("unsupported token decimals %d", decimals)
	}
	factor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals-6)), nil)
	raw := new(big.Int).Mul(big.NewInt(amountMicro), factor)
	return raw.String(), nil
}

// ComputeAcePayOrderQuote calculates the exact USD estimate and wallet quota
// using shopspring/decimal and common.WalletQuotaFromDecimalStrict.
func ComputeAcePayOrderQuote(baseUnits int64, tailSeq int, exchangeRate string, creditTail bool) (payAmountMicro int64, payAmount string, tailSuffix string, estimatedUSD string, creditQuota int, err error) {
	if baseUnits <= 0 {
		return 0, "", "", "", 0, common.NewMessage("Invalid top-up amount")
	}
	if tailSeq < 1 || tailSeq > AcePayTailMaxSeq {
		return 0, "", "", "", 0, errors.New("invalid tail sequence")
	}
	const microPerBaseUnit = int64(1_000_000)
	maxBaseUnits := (math.MaxInt64 - int64(AcePayTailMaxSeq)*100) / microPerBaseUnit
	if baseUnits > maxBaseUnits {
		return 0, "", "", "", 0, common.NewMessage("Invalid top-up amount")
	}
	rateDec, parseErr := decimal.NewFromString(strings.TrimSpace(exchangeRate))
	if parseErr != nil || !rateDec.IsPositive() {
		return 0, "", "", "", 0, common.NewMessage("Invalid exchange rate")
	}
	qpu := common.QuotaPerUnit
	if !(qpu > 0) || math.IsNaN(qpu) || math.IsInf(qpu, 0) {
		return 0, "", "", "", 0, ErrInvalidTopUpQuota
	}

	payAmountMicro = baseUnits*microPerBaseUnit + int64(tailSeq)*100
	tailSuffix = fmt.Sprintf("%04d", tailSeq)
	payAmount = fmt.Sprintf("%d.%04d", baseUnits, tailSeq)

	var creditedTokens decimal.Decimal
	if creditTail {
		creditedTokens = decimal.New(payAmountMicro, -6)
	} else {
		creditedTokens = decimal.NewFromInt(baseUnits)
	}
	usdDec := creditedTokens.Mul(rateDec)
	estimatedUSD = usdDec.Round(4).StringFixed(4)

	quotaDec := usdDec.Mul(decimal.NewFromFloat(qpu))
	quota, quotaErr := common.WalletQuotaFromDecimalStrict(quotaDec)
	if quotaErr != nil || quota <= 0 {
		return 0, "", "", "", 0, ErrTopUpQuotaLimitExceeded
	}
	return payAmountMicro, payAmount, tailSuffix, estimatedUSD, quota, nil
}

// CreateAcePayCryptoOrder atomically enforces the per-user active pending limit,
// wallet quota capacity, and concurrent 4-digit tail slot allocation.
func CreateAcePayCryptoOrder(params CreateAcePayOrderParams) (*AcePayOrder, error) {
	if !operation_setting.IsPaymentComplianceConfirmed() {
		return nil, ErrAcePayComplianceRequired
	}
	if params.UserId <= 0 || params.BaseUnits <= 0 {
		return nil, common.NewMessage("Invalid parameters")
	}
	rawBuilder := params.RawAmountBuilder
	if rawBuilder == nil {
		rawBuilder = AcePayMicroToRawAmount
	}
	chain := strings.ToUpper(strings.TrimSpace(params.Chain))
	token := strings.ToUpper(strings.TrimSpace(params.Token))
	toAddress := strings.TrimSpace(params.ToAddress)
	if chain == "ETH" || chain == "BSC" {
		toAddress = strings.ToLower(toAddress)
	}
	if chain == "" || token == "" || toAddress == "" || strings.TrimSpace(params.TokenContract) == "" {
		return nil, common.NewMessage("Selected network or receiving address is not configured")
	}

	now := params.Now
	if now <= 0 {
		now = common.GetTimestamp()
	}
	expireSeconds := params.OrderExpireSeconds
	if expireSeconds < 60 {
		expireSeconds = 1800
	}

	// Pre-check worst-case quota (tail=AcePayTailMaxSeq when creditTail is true) before opening a write tx.
	maxTailForCheck := 1
	if params.CreditTail {
		maxTailForCheck = AcePayTailMaxSeq
	}
	_, _, _, _, maxPossibleQuota, err := ComputeAcePayOrderQuote(params.BaseUnits, maxTailForCheck, params.ExchangeRate, params.CreditTail)
	if err != nil {
		return nil, err
	}
	if err := ValidateTopUpQuotaCapacity(params.UserId, maxPossibleQuota); err != nil {
		return nil, err
	}

	tradeNo, err := generateAcePayTradeNo(now)
	if err != nil {
		return nil, err
	}
	expiresAt := now + int64(expireSeconds)
	lockedUntil := expiresAt + AcePayLateGraceSeconds
	startOffset := ((acePayTailOffsetFunc() % AcePayTailMaxSeq) + AcePayTailMaxSeq) % AcePayTailMaxSeq

	var created *AcePayOrder
	for attempt := range 6 {
		err = DB.Transaction(func(tx *gorm.DB) error {
			var user User
			if err := lockForUpdate(tx).Select("id", "username", "quota").Where("id = ?", params.UserId).First(&user).Error; err != nil {
				return err
			}

			// Expire any stale pending orders of this user first so expired countdowns do not block re-ordering.
			if err := tx.Model(&AcePayOrder{}).
				Where("user_id = ? AND status = ? AND expires_at < ?", params.UserId, AcePayOrderStatusPending, now).
				Updates(map[string]any{"status": AcePayOrderStatusExpired, "updated_at": now}).Error; err != nil {
				return err
			}

			var pendingCount int64
			if err := tx.Model(&AcePayOrder{}).
				Where("user_id = ? AND status = ? AND expires_at >= ?", params.UserId, AcePayOrderStatusPending, now).
				Count(&pendingCount).Error; err != nil {
				return err
			}
			if pendingCount >= AcePayMaxPendingOrdersPerUser {
				return ErrAcePayPendingLimit
			}

			var busySeqs []int
			if err := tx.Model(&AcePayTailSlot{}).
				Where("chain = ? AND token = ? AND to_address = ? AND base_units = ? AND locked_until >= ?",
					chain, token, toAddress, params.BaseUnits, now).
				Pluck("tail_seq", &busySeqs).Error; err != nil {
				return err
			}
			busyMap := make(map[int]bool, len(busySeqs))
			for _, seq := range busySeqs {
				busyMap[seq] = true
			}

			claimedSeq := 0
			for i := range AcePayTailMaxSeq {
				candidate := ((startOffset + i*acePayTailStepPrime) % AcePayTailMaxSeq) + 1
				if busyMap[candidate] {
					continue
				}
				slotKey := acePaySlotKey(chain, token, toAddress, params.BaseUnits, candidate)
				slot := AcePayTailSlot{
					SlotKey:     slotKey,
					Chain:       chain,
					Token:       token,
					ToAddress:   toAddress,
					BaseUnits:   params.BaseUnits,
					TailSeq:     candidate,
					TradeNo:     tradeNo,
					LockedUntil: lockedUntil,
					UpdatedAt:   now,
				}
				if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&slot).Error; err != nil {
					return err
				}
				var owner AcePayTailSlot
				if err := lockForUpdate(tx).Select("trade_no", "locked_until").Where("slot_key = ?", slotKey).First(&owner).Error; err != nil {
					if errors.Is(err, gorm.ErrRecordNotFound) {
						continue
					}
					return err
				}
				if owner.TradeNo == tradeNo {
					claimedSeq = candidate
					break
				}
				if owner.LockedUntil < now {
					cas := tx.Model(&AcePayTailSlot{}).
						Where("slot_key = ? AND locked_until < ?", slotKey, now).
						Updates(map[string]any{
							"trade_no":     tradeNo,
							"locked_until": lockedUntil,
							"updated_at":   now,
						})
					if cas.Error != nil {
						return cas.Error
					}
					if cas.RowsAffected == 1 {
						claimedSeq = candidate
						break
					}
				}
			}
			if claimedSeq == 0 {
				return ErrAcePayTailPoolExhausted
			}

			payMicro, payAmount, tailSuffix, estUSD, creditQuota, err := ComputeAcePayOrderQuote(
				params.BaseUnits, claimedSeq, params.ExchangeRate, params.CreditTail,
			)
			if err != nil {
				return err
			}
			maxCurrent, err := topUpQuotaMaxCurrent(creditQuota)
			if err != nil {
				return err
			}
			if user.Quota > maxCurrent {
				return ErrTopUpQuotaLimitExceeded
			}
			rawAmount, err := rawBuilder(payMicro, params.TokenDecimals)
			if err != nil {
				return err
			}

			creditTailFlag := 0
			if params.CreditTail {
				creditTailFlag = 1
			}
			order := &AcePayOrder{
				TradeNo:        tradeNo,
				UserId:         params.UserId,
				Username:       user.Username,
				Status:         AcePayOrderStatusPending,
				Token:          token,
				Chain:          chain,
				ChainName:      params.ChainName,
				TokenContract:  strings.TrimSpace(params.TokenContract),
				TokenDecimals:  params.TokenDecimals,
				ToAddress:      toAddress,
				BaseUnits:      params.BaseUnits,
				BaseAmount:     strconv.FormatInt(params.BaseUnits, 10),
				TailSeq:        claimedSeq,
				TailSuffix:     tailSuffix,
				PayAmountMicro: payMicro,
				PayAmount:      payAmount,
				PayAmountRaw:   rawAmount,
				ExchangeRate:   strings.TrimSpace(params.ExchangeRate),
				CreditTail:     creditTailFlag,
				EstimatedUSD:   estUSD,
				CreditQuota:    creditQuota,
				CreatedAt:      now,
				ExpiresAt:      expiresAt,
				UpdatedAt:      now,
			}
			if err := tx.Create(order).Error; err != nil {
				return err
			}
			created = order.DecorateTransient(now)
			return nil
		})
		if err == nil || !acePayRetryableTransactionError(err) || attempt == 5 {
			break
		}
		time.Sleep(time.Duration(attempt+1) * 10 * time.Millisecond)
	}
	if err != nil {
		return nil, err
	}
	return created, nil
}

// ExpireStaleAcePayOrders marks pending orders with expires_at < now as expired,
// leaving AcePayTailSlot.LockedUntil at expires_at + 300s for the grace period.
func ExpireStaleAcePayOrders(now int64) (int64, error) {
	if now <= 0 {
		now = common.GetTimestamp()
	}
	result := DB.Model(&AcePayOrder{}).
		Where("status = ? AND expires_at < ?", AcePayOrderStatusPending, now).
		Updates(map[string]any{
			"status":     AcePayOrderStatusExpired,
			"updated_at": now,
		})
	return result.RowsAffected, result.Error
}

// HasActiveAcePayCryptoWork reports whether any order is pending or still within
// its 300-second post-expiry grace window.
func HasActiveAcePayCryptoWork(now int64) (bool, error) {
	if now <= 0 {
		now = common.GetTimestamp()
	}
	graceFloor := now - AcePayLateGraceSeconds
	var count int64
	err := DB.Model(&AcePayOrder{}).
		Where("status = ? OR (status = ? AND expires_at >= ?)", AcePayOrderStatusPending, AcePayOrderStatusExpired, graceFloor).
		Limit(1).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// ListMatchableAcePayOrders returns orders on chain that are pending or within
// the 300-second late-transfer grace period.
func ListMatchableAcePayOrders(chain string, now int64) ([]*AcePayOrder, error) {
	if now <= 0 {
		now = common.GetTimestamp()
	}
	c := strings.ToUpper(strings.TrimSpace(chain))
	graceFloor := now - AcePayLateGraceSeconds
	var orders []*AcePayOrder
	err := DB.Where(
		"chain = ? AND ((status = ? AND expires_at >= ?) OR (status = ? AND expires_at >= ?))",
		c,
		AcePayOrderStatusPending, graceFloor,
		AcePayOrderStatusExpired, graceFloor,
	).Order("id asc").Find(&orders).Error
	return orders, err
}

func acePayAddressEqual(chain, a, b string) bool {
	if chain == "ETH" || chain == "BSC" {
		return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
	}
	return strings.TrimSpace(a) == strings.TrimSpace(b)
}

func acePayRetryableTransactionError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	for _, marker := range []string{
		"deadlock",
		"lock wait timeout",
		"database is locked",
		"sqlstate 40p01",
		"sqlstate 40001",
		"error 1213",
		"error 1205",
	} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
}

// SettleAcePayChainTransfer atomically matches a confirmed on-chain transfer
// against active/grace orders, prevents replay via uk_ace_pay_chain_event, and
// credits the user's wallet quota.
func SettleAcePayChainTransfer(ev AcePayChainTransfer) (matched bool, alreadyDone bool, err error) {
	if !operation_setting.IsPaymentComplianceConfirmed() {
		return false, false, ErrAcePayComplianceRequired
	}
	chain := strings.ToUpper(strings.TrimSpace(ev.Chain))
	contract := strings.TrimSpace(ev.Contract)
	toAddr := strings.TrimSpace(ev.ToAddress)
	amountRaw := strings.TrimSpace(ev.AmountRaw)
	txHash := strings.TrimSpace(ev.TxHash)
	eventKey := strings.TrimSpace(ev.EventKey)
	if chain == "" || contract == "" || toAddr == "" || amountRaw == "" || txHash == "" || eventKey == "" {
		return false, false, errors.New("incomplete AcePay chain transfer event")
	}
	if chain == "ETH" || chain == "BSC" {
		toAddr = strings.ToLower(toAddr)
		txHash = strings.ToLower(txHash)
		eventKey = strings.ToLower(eventKey)
	}
	manualEventKey := strings.ToLower(txHash) + "#manual"

	var settledOrder *AcePayOrder
	err = DB.Transaction(func(tx *gorm.DB) error {
		var existing AcePayOrder
		existErr := lockForUpdate(tx).
			Where("tx_chain = ? AND (tx_event_key = ? OR tx_event_key = ?)", chain, eventKey, manualEventKey).
			First(&existing).Error
		if existErr == nil {
			matched = true
			alreadyDone = true
			return nil
		}
		if !errors.Is(existErr, gorm.ErrRecordNotFound) {
			return existErr
		}

		var candidates []AcePayOrder
		if err := lockForUpdate(tx).
			Where("chain = ? AND pay_amount_raw = ? AND status IN ?",
				chain, amountRaw, []string{AcePayOrderStatusPending, AcePayOrderStatusExpired}).
			Order("id asc").
			Find(&candidates).Error; err != nil {
			return err
		}

		matches := make([]AcePayOrder, 0, 1)
		for _, c := range candidates {
			if !acePayAddressEqual(chain, c.TokenContract, contract) || !acePayAddressEqual(chain, c.ToAddress, toAddr) {
				continue
			}
			if ev.BlockTime < c.CreatedAt-AcePayCreateClockSkewSeconds || ev.BlockTime > c.ExpiresAt+AcePayLateGraceSeconds {
				continue
			}
			matches = append(matches, c)
		}
		if len(matches) == 0 {
			return nil
		}
		if len(matches) > 1 {
			common.SysError(common.LogText("AcePay transfer matched %d orders ambiguously: chain=%s tx=%s event=%s amount_raw=%s",
				len(matches), chain, txHash, eventKey, amountRaw))
			return nil
		}

		target := matches[0]
		if target.CreditQuota <= 0 || target.CreditQuota > common.MaxWalletQuota {
			return ErrInvalidTopUpQuota
		}

		completedAt := common.GetTimestamp()
		txChainVal := chain
		txEventVal := eventKey
		upd := tx.Model(&AcePayOrder{}).
			Where("id = ? AND status IN ? AND tx_event_key IS NULL",
				target.Id, []string{AcePayOrderStatusPending, AcePayOrderStatusExpired}).
			Updates(map[string]any{
				"status":       AcePayOrderStatusSuccess,
				"from_address": strings.TrimSpace(ev.FromAddress),
				"tx_hash":      txHash,
				"tx_chain":     &txChainVal,
				"tx_event_key": &txEventVal,
				"block_number": ev.BlockNumber,
				"block_time":   ev.BlockTime,
				"completed_at": completedAt,
				"updated_at":   completedAt,
			})
		if upd.Error != nil {
			return upd.Error
		}
		if upd.RowsAffected != 1 {
			return nil
		}

		if err := creditTopUpQuota(tx, target.UserId, target.CreditQuota, nil); err != nil {
			return err
		}

		target.Status = AcePayOrderStatusSuccess
		target.TxHash = txHash
		target.CompletedAt = completedAt
		settledOrder = &target
		matched = true
		return nil
	})
	if err != nil {
		// Handle concurrent race on uk_ace_pay_chain_event idempotently.
		var raced AcePayOrder
		if DB.Where("tx_chain = ? AND (tx_event_key = ? OR tx_event_key = ?)", chain, eventKey, manualEventKey).First(&raced).Error == nil {
			return true, true, nil
		}
		return false, false, err
	}

	if settledOrder != nil {
		syncCreditUserQuotaCache(settledOrder.UserId, settledOrder.CreditQuota, common.LogText("acepay crypto topup"))
		RecordTopupLog(
			settledOrder.UserId,
			common.NewMessage("Online top-up succeeded, amount added: {{quota}}, payment amount: {{amount}}", map[string]any{
				"quota":  logger.FormatQuota(settledOrder.CreditQuota),
				"amount": fmt.Sprintf("%s %s (%s)", settledOrder.PayAmount, settledOrder.Token, settledOrder.Chain),
			}),
			"",
			fmt.Sprintf("acepay_%s_%s", strings.ToLower(settledOrder.Chain), strings.ToLower(settledOrder.Token)),
			"acepay",
		)
	}
	return matched, alreadyDone, nil
}

// ManualCompleteAcePayOrder settles a non-completed order by root administrator
// action, protecting against double-spending via row locking, status CAS, and
// optional tx_event_key uniqueness.
func ManualCompleteAcePayOrder(tradeNo, txHash, note, callerIp string) (*AcePayOrder, error) {
	if !operation_setting.IsPaymentComplianceConfirmed() {
		return nil, ErrAcePayComplianceRequired
	}
	tradeNo = strings.TrimSpace(tradeNo)
	if tradeNo == "" {
		return nil, common.NewMessage("Invalid parameters")
	}
	txHash = strings.TrimSpace(txHash)
	if len(txHash) > 128 {
		return nil, common.NewMessage("Transaction hash is too long")
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 500 {
		return nil, common.NewMessage("Audit note cannot exceed 500 characters")
	}

	now := common.GetTimestamp()
	var completed *AcePayOrder
	err := DB.Transaction(func(tx *gorm.DB) error {
		var order AcePayOrder
		if err := lockForUpdate(tx).Where("trade_no = ?", tradeNo).First(&order).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrAcePayOrderNotFound
			}
			return err
		}
		if order.Status == AcePayOrderStatusSuccess || order.Status == AcePayOrderStatusManual {
			return common.NewMessage("Order has already been completed")
		}
		if order.Status != AcePayOrderStatusPending &&
			order.Status != AcePayOrderStatusExpired &&
			order.Status != AcePayOrderStatusCancelled {
			return ErrAcePayOrderStatusInvalid
		}
		if order.CreditQuota <= 0 || order.CreditQuota > common.MaxWalletQuota {
			return ErrInvalidTopUpQuota
		}

		updates := map[string]any{
			"status":       AcePayOrderStatusManual,
			"note":         note,
			"completed_at": now,
			"updated_at":   now,
		}
		if txHash != "" {
			normalizedDisplayHash := txHash
			if order.Chain == "ETH" || order.Chain == "BSC" {
				normalizedDisplayHash = strings.ToLower(txHash)
			}
			eventKey := strings.ToLower(txHash) + "#manual"
			var dup AcePayOrder
			dupErr := tx.Where(
				"id <> ? AND chain = ? AND status IN ? AND (tx_event_key = ? OR LOWER(tx_hash) = ?)",
				order.Id, order.Chain, []string{AcePayOrderStatusSuccess, AcePayOrderStatusManual}, eventKey, strings.ToLower(txHash),
			).First(&dup).Error
			if dupErr == nil {
				return ErrAcePayDuplicateTxEvent
			}
			if !errors.Is(dupErr, gorm.ErrRecordNotFound) {
				return dupErr
			}
			txChainVal := order.Chain
			updates["tx_hash"] = normalizedDisplayHash
			updates["tx_chain"] = &txChainVal
			updates["tx_event_key"] = &eventKey
			order.TxHash = normalizedDisplayHash
		}

		cas := tx.Model(&AcePayOrder{}).
			Where("id = ? AND status = ? AND tx_event_key IS NULL", order.Id, order.Status).
			Updates(updates)
		if cas.Error != nil {
			return cas.Error
		}
		if cas.RowsAffected != 1 {
			return ErrAcePayOrderStatusInvalid
		}

		if err := creditTopUpQuota(tx, order.UserId, order.CreditQuota, nil); err != nil {
			return err
		}

		order.Status = AcePayOrderStatusManual
		order.Note = note
		order.CompletedAt = now
		completed = order.DecorateTransient(now)
		return nil
	})
	if err != nil {
		if txHash != "" {
			manualKey := strings.ToLower(txHash) + "#manual"
			var raced AcePayOrder
			if DB.Where("tx_event_key = ?", manualKey).First(&raced).Error == nil {
				return nil, ErrAcePayDuplicateTxEvent
			}
		}
		return nil, err
	}

	syncCreditUserQuotaCache(completed.UserId, completed.CreditQuota, common.LogText("acepay manual topup"))
	RecordTopupLog(
		completed.UserId,
		common.NewMessage("Administrator completed the order, amount added: {{quota}}, payment amount: {{amount}}", map[string]any{
			"quota":  logger.FormatQuota(completed.CreditQuota),
			"amount": fmt.Sprintf("%s %s (%s)", completed.PayAmount, completed.Token, completed.Chain),
		}),
		callerIp,
		fmt.Sprintf("acepay_%s_%s", strings.ToLower(completed.Chain), strings.ToLower(completed.Token)),
		"admin",
	)
	return completed, nil
}

// CancelAcePayOrder cancels a user's pending order and releases its tail slot.
func CancelAcePayOrder(userId int, tradeNo string) (*AcePayOrder, error) {
	tradeNo = strings.TrimSpace(tradeNo)
	if userId <= 0 || tradeNo == "" {
		return nil, common.NewMessage("Invalid parameters")
	}
	now := common.GetTimestamp()
	var cancelled *AcePayOrder
	err := DB.Transaction(func(tx *gorm.DB) error {
		var order AcePayOrder
		if err := lockForUpdate(tx).Where("trade_no = ? AND user_id = ?", tradeNo, userId).First(&order).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrAcePayOrderNotFound
			}
			return err
		}
		if order.Status == AcePayOrderStatusCancelled {
			cancelled = order.DecorateTransient(now)
			return nil
		}
		if order.Status != AcePayOrderStatusPending {
			return common.NewMessage("Only pending orders can be cancelled")
		}
		cas := tx.Model(&AcePayOrder{}).
			Where("id = ? AND status = ?", order.Id, AcePayOrderStatusPending).
			Updates(map[string]any{
				"status":     AcePayOrderStatusCancelled,
				"updated_at": now,
			})
		if cas.Error != nil {
			return cas.Error
		}
		if cas.RowsAffected != 1 {
			return ErrAcePayOrderStatusInvalid
		}
		slotKey := acePaySlotKey(order.Chain, order.Token, order.ToAddress, order.BaseUnits, order.TailSeq)
		if err := tx.Model(&AcePayTailSlot{}).
			Where("slot_key = ? AND trade_no = ?", slotKey, order.TradeNo).
			Updates(map[string]any{"locked_until": int64(0), "updated_at": now}).Error; err != nil {
			return err
		}
		order.Status = AcePayOrderStatusCancelled
		cancelled = order.DecorateTransient(now)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return cancelled, nil
}

// GetUserAcePayOrderByTradeNo loads a single user order and refreshes expired pending status on read.
func GetUserAcePayOrderByTradeNo(userId int, tradeNo string) (*AcePayOrder, error) {
	tradeNo = strings.TrimSpace(tradeNo)
	if userId <= 0 || tradeNo == "" {
		return nil, ErrAcePayOrderNotFound
	}
	now := common.GetTimestamp()
	var order AcePayOrder
	if err := DB.Where("trade_no = ? AND user_id = ?", tradeNo, userId).First(&order).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAcePayOrderNotFound
		}
		return nil, err
	}
	if order.Status == AcePayOrderStatusPending && order.ExpiresAt < now {
		upd := DB.Model(&AcePayOrder{}).
			Where("id = ? AND status = ?", order.Id, AcePayOrderStatusPending).
			Updates(map[string]any{"status": AcePayOrderStatusExpired, "updated_at": now})
		if upd.Error == nil && upd.RowsAffected == 1 {
			order.Status = AcePayOrderStatusExpired
		} else {
			_ = DB.Where("id = ?", order.Id).First(&order).Error
		}
	}
	return order.DecorateTransient(now), nil
}

// ListUserAcePayOrders queries paginated crypto orders for a user.
func ListUserAcePayOrders(userId int, status string, startIdx, limit int) ([]*AcePayOrder, int64, error) {
	now := common.GetTimestamp()
	_ = DB.Model(&AcePayOrder{}).
		Where("user_id = ? AND status = ? AND expires_at < ?", userId, AcePayOrderStatusPending, now).
		Updates(map[string]any{"status": AcePayOrderStatusExpired, "updated_at": now}).Error

	query := DB.Model(&AcePayOrder{}).Where("user_id = ?", userId)
	status = strings.TrimSpace(status)
	if status != "" && status != "all" {
		query = query.Where("status = ?", status)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var orders []*AcePayOrder
	if err := query.Order("id desc").Offset(startIdx).Limit(limit).Find(&orders).Error; err != nil {
		return nil, 0, err
	}
	for _, o := range orders {
		o.DecorateTransient(now)
	}
	return orders, total, nil
}

// ListAdminAcePayOrders queries paginated crypto orders across all users.
func ListAdminAcePayOrders(keyword, status, chain string, startIdx, limit int) ([]*AcePayOrder, int64, error) {
	now := common.GetTimestamp()
	_, _ = ExpireStaleAcePayOrders(now)

	query := DB.Model(&AcePayOrder{})
	status = strings.TrimSpace(status)
	if status != "" && status != "all" {
		query = query.Where("status = ?", status)
	}
	chain = strings.ToUpper(strings.TrimSpace(chain))
	if chain != "" && chain != "ALL" {
		query = query.Where("chain = ?", chain)
	}
	keyword = strings.TrimSpace(keyword)
	if keyword != "" {
		like := "%" + keyword + "%"
		if uid, err := strconv.Atoi(keyword); err == nil {
			query = query.Where(
				"user_id = ? OR trade_no LIKE ? OR username LIKE ? OR tx_hash LIKE ? OR to_address LIKE ? OR pay_amount LIKE ?",
				uid, like, like, like, like, like,
			)
		} else {
			query = query.Where(
				"trade_no LIKE ? OR username LIKE ? OR tx_hash LIKE ? OR to_address LIKE ? OR pay_amount LIKE ?",
				like, like, like, like, like,
			)
		}
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var orders []*AcePayOrder
	if err := query.Order("id desc").Offset(startIdx).Limit(limit).Find(&orders).Error; err != nil {
		return nil, 0, err
	}
	for _, o := range orders {
		o.DecorateTransient(now)
	}
	return orders, total, nil
}

// GetAcePayScanCursor loads the persisted chain scan watermark, returning (nil, nil) if none exists yet.
func GetAcePayScanCursor(cursorKey string) (*AcePayScanCursor, error) {
	cursorKey = strings.TrimSpace(cursorKey)
	if cursorKey == "" {
		return nil, nil
	}
	var cursor AcePayScanCursor
	err := DB.Where("cursor_key = ?", cursorKey).First(&cursor).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &cursor, nil
}

// SaveAcePayScanCursor inserts or updates a chain scan watermark.
func SaveAcePayScanCursor(cursor *AcePayScanCursor) error {
	if cursor == nil || strings.TrimSpace(cursor.CursorKey) == "" {
		return errors.New("invalid AcePay scan cursor")
	}
	if cursor.UpdatedAt == 0 {
		cursor.UpdatedAt = common.GetTimestamp()
	}
	return DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "cursor_key"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"chain",
			"address",
			"last_block",
			"last_block_hash",
			"last_sig",
			"updated_at",
		}),
	}).Create(cursor).Error
}

type AcePayCNYRedemptionBatchParams struct {
	AdminUserId  int
	CNYAmount    int
	Count        int
	ExchangeRate string
	Name         string
	Now          int64
}

type AcePayCNYRedemptionBatchResult struct {
	Name         string   `json:"name"`
	CNYAmount    int      `json:"cny_amount"`
	ExchangeRate string   `json:"exchange_rate"`
	EstimatedUSD string   `json:"estimated_usd"`
	Quota        int      `json:"quota"`
	Count        int      `json:"count"`
	Keys         []string `json:"keys"`
}

// BatchCreateAcePayCNYRedemptions computes exact wallet quota from CNY amount
// and exchange rate using shopspring/decimal and atomically inserts 1..5000
// Redemption rows in chunks of 200 inside a single DB transaction.
func BatchCreateAcePayCNYRedemptions(params AcePayCNYRedemptionBatchParams) (*AcePayCNYRedemptionBatchResult, error) {
	if !operation_setting.IsPaymentComplianceConfirmed() {
		return nil, ErrAcePayComplianceRequired
	}
	if params.AdminUserId <= 0 {
		return nil, common.NewMessage("Invalid parameters")
	}
	if params.CNYAmount < 1 || params.CNYAmount > AcePayCNYRedemptionMaxAmount {
		return nil, common.NewMessage("CNY amount must be between 1 and 1000000")
	}
	if params.Count < 1 || params.Count > AcePayCNYRedemptionMaxCount {
		return nil, common.NewMessage("Redemption batch count must be between 1 and 5000")
	}

	rateStr := strings.TrimSpace(params.ExchangeRate)
	if rateStr == "" {
		return nil, common.NewMessage("Exchange rate must be a positive number")
	}
	rateDec, err := decimal.NewFromString(rateStr)
	if err != nil || !rateDec.IsPositive() {
		return nil, common.NewMessage("Exchange rate must be a positive number")
	}

	name := strings.TrimSpace(params.Name)
	if name == "" {
		name = fmt.Sprintf("AcePay-CNY%d", params.CNYAmount)
	}
	if nameLen := utf8.RuneCountInString(name); nameLen < 1 || nameLen > 20 {
		return nil, common.NewMessage("Redemption code name length must be between 1-20")
	}

	qpu := common.QuotaPerUnit
	if !(qpu > 0) || math.IsNaN(qpu) || math.IsInf(qpu, 0) {
		return nil, ErrInvalidTopUpQuota
	}

	usd := decimal.NewFromInt(int64(params.CNYAmount)).Div(rateDec)
	quotaDec := usd.Mul(decimal.NewFromFloat(qpu))
	quota, quotaErr := common.WalletQuotaFromDecimalStrict(quotaDec)
	if quotaErr != nil {
		return nil, ErrTopUpQuotaLimitExceeded
	}
	if quota <= 0 {
		return nil, common.NewMessage("Redemption quota must be positive")
	}
	if err := common.ValidateWalletQuota(quota); err != nil {
		return nil, ErrTopUpQuotaLimitExceeded
	}

	now := params.Now
	if now <= 0 {
		now = common.GetTimestamp()
	}

	var keys []string
	err = DB.Transaction(func(tx *gorm.DB) error {
		rows := make([]Redemption, params.Count)
		batchKeys := make([]string, params.Count)
		for i := range params.Count {
			key := common.GetUUID()
			batchKeys[i] = key
			rows[i] = Redemption{
				UserId:      params.AdminUserId,
				Name:        name,
				Key:         key,
				Status:      common.RedemptionCodeStatusEnabled,
				CreatedTime: now,
				Quota:       quota,
				ExpiredTime: 0,
			}
		}
		if err := tx.CreateInBatches(rows, acePayCNYRedemptionBatchSize).Error; err != nil {
			return err
		}
		keys = batchKeys
		return nil
	})
	if err != nil {
		common.SysError(common.LogText("failed to batch insert AcePay CNY redemptions: %s", err.Error()))
		return nil, common.NewMessage("Failed to create redemption code, please try again later")
	}

	return &AcePayCNYRedemptionBatchResult{
		Name:         name,
		CNYAmount:    params.CNYAmount,
		ExchangeRate: rateStr,
		EstimatedUSD: usd.StringFixed(2),
		Quota:        quota,
		Count:        params.Count,
		Keys:         keys,
	}, nil
}
