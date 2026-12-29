package model

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func setupAcePayTestFixture(t *testing.T) {
	t.Helper()
	require.NoError(t, DB.AutoMigrate(
		&User{},
		&Log{},
		&Option{},
		&AcePayOrder{},
		&AcePayTailSlot{},
		&AcePayScanCursor{},
	))
	clean := func() {
		_ = DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&AcePayOrder{}).Error
		_ = DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&AcePayTailSlot{}).Error
		_ = DB.Session(&gorm.Session{AllowGlobalUpdate: true}).Unscoped().Delete(&AcePayScanCursor{}).Error
		_ = DB.Exec("DELETE FROM users").Error
		_ = DB.Exec("DELETE FROM logs").Error
	}
	clean()

	ps := operation_setting.GetPaymentSetting()
	oldConfirmed := ps.ComplianceConfirmed
	oldVersion := ps.ComplianceTermsVersion
	oldQPU := common.QuotaPerUnit
	oldOffsetFn := acePayTailOffsetFunc

	ps.ComplianceConfirmed = true
	ps.ComplianceTermsVersion = operation_setting.CurrentComplianceTermsVersion
	common.QuotaPerUnit = 500000

	t.Cleanup(func() {
		ps.ComplianceConfirmed = oldConfirmed
		ps.ComplianceTermsVersion = oldVersion
		common.QuotaPerUnit = oldQPU
		acePayTailOffsetFunc = oldOffsetFn
		clean()
	})
}

func createAcePayTestUser(t *testing.T, id int, username string, quota int) *User {
	t.Helper()
	u := &User{
		Id:       id,
		Username: username,
		AffCode:  fmt.Sprintf("aff_%d", id),
		Status:   common.UserStatusEnabled,
		Quota:    quota,
	}
	require.NoError(t, DB.Create(u).Error)
	return u
}

func TestAcePayOrderDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var driver gorm.Dialector
			var databaseType common.DatabaseType
			switch dialect {
			case "sqlite":
				driver = sqlite.Open(filepath.Join(t.TempDir(), "ace_pay.db"))
				databaseType = common.DatabaseTypeSQLite
			case "mysql":
				dsn := os.Getenv("TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_MYSQL_DSN is not configured")
				}
				driver = mysql.Open(dsn)
				databaseType = common.DatabaseTypeMySQL
			case "postgres":
				dsn := os.Getenv("TEST_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN is not configured")
				}
				driver = postgres.Open(dsn)
				databaseType = common.DatabaseTypePostgreSQL
			}

			prefix := fmt.Sprintf("ace_pay_verify_%d_", time.Now().UnixNano())
			db, err := gorm.Open(driver, &gorm.Config{
				NamingStrategy: schema.NamingStrategy{TablePrefix: prefix},
			})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			if dialect == "sqlite" {
				sqlDB.SetMaxOpenConns(1)
			} else {
				sqlDB.SetMaxOpenConns(8)
			}
			t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })

			previousDB, previousLogDB := DB, LOG_DB
			previousDatabaseType := common.MainDatabaseType()
			previousQuotaPerUnit := common.QuotaPerUnit
			previousCompliance := operation_setting.GetPaymentSetting().ComplianceConfirmed
			previousComplianceVersion := operation_setting.GetPaymentSetting().ComplianceTermsVersion
			previousOffset := acePayTailOffsetFunc
			DB, LOG_DB = db, db
			common.SetMainDatabaseType(databaseType)
			common.QuotaPerUnit = 500000
			operation_setting.GetPaymentSetting().ComplianceConfirmed = true
			operation_setting.GetPaymentSetting().ComplianceTermsVersion = operation_setting.CurrentComplianceTermsVersion
			acePayTailOffsetFunc = func() int { return 0 }
			t.Cleanup(func() {
				acePayTailOffsetFunc = previousOffset
				operation_setting.GetPaymentSetting().ComplianceConfirmed = previousCompliance
				operation_setting.GetPaymentSetting().ComplianceTermsVersion = previousComplianceVersion
				common.QuotaPerUnit = previousQuotaPerUnit
				common.SetMainDatabaseType(previousDatabaseType)
				DB, LOG_DB = previousDB, previousLogDB
			})

			require.NoError(t, db.AutoMigrate(&User{}, &Log{}, &Option{}, &AcePayOrder{}, &AcePayTailSlot{}, &AcePayScanCursor{}))
			require.NoError(t, db.AutoMigrate(&User{}, &Log{}, &Option{}, &AcePayOrder{}, &AcePayTailSlot{}, &AcePayScanCursor{}))
			t.Cleanup(func() {
				assert.NoError(t, db.Migrator().DropTable(&AcePayOrder{}, &AcePayTailSlot{}, &AcePayScanCursor{}, &Log{}, &Option{}, &User{}))
			})
			var version string
			versionQuery := "SELECT version()"
			if dialect == "sqlite" {
				versionQuery = "SELECT sqlite_version()"
			}
			require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
			t.Logf("database version: %s", version)

			baseOrder := func(tradeNo string) AcePayOrder {
				return AcePayOrder{
					TradeNo: tradeNo, UserId: 1, Username: "matrix", Status: AcePayOrderStatusPending,
					Token: "USDC", Chain: "ETH", ChainName: "Ethereum", TokenContract: "0xcontract",
					TokenDecimals: 6, ToAddress: "0xrecipient", BaseUnits: 1, BaseAmount: "1", TailSeq: 1,
					TailSuffix: "0001", PayAmountMicro: 1_000_100, PayAmount: "1.0001", PayAmountRaw: "1000100",
					ExchangeRate: "1", CreditTail: 1, EstimatedUSD: "1.0001", CreditQuota: 500050,
					CreatedAt: 1_700_000_000, ExpiresAt: 1_700_000_600, UpdatedAt: 1_700_000_000,
				}
			}
			nilEventA := baseOrder("matrix-null-a")
			nilEventB := baseOrder("matrix-null-b")
			require.NoError(t, db.Create(&nilEventA).Error)
			require.NoError(t, db.Create(&nilEventB).Error, "multiple NULL tx event keys must coexist")
			eventKey := "matrix-tx#0"
			chainValue := "ETH"
			uniqueA := baseOrder("matrix-unique-a")
			uniqueA.TxChain, uniqueA.TxEventKey = &chainValue, &eventKey
			require.NoError(t, db.Create(&uniqueA).Error)
			uniqueB := baseOrder("matrix-unique-b")
			uniqueB.TxChain, uniqueB.TxEventKey = &chainValue, &eventKey
			require.Error(t, db.Create(&uniqueB).Error, "tx_event_key must reject replay rows")

			for i := range 4 {
				createAcePayTestUser(t, 100+i, fmt.Sprintf("matrix-user-%d", i), 0)
			}
			orders := make([]*AcePayOrder, 4)
			errs := make([]error, 4)
			var wg sync.WaitGroup
			for i := range orders {
				i := i
				wg.Go(func() {
					orders[i], errs[i] = CreateAcePayCryptoOrder(CreateAcePayOrderParams{
						UserId: 100 + i, Chain: "ETH", ChainName: "Ethereum", Token: "USDC",
						TokenContract: "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48", TokenDecimals: 6,
						ToAddress: "0x1111111111111111111111111111111111111111", BaseUnits: 10,
						ExchangeRate: "1", CreditTail: true, OrderExpireSeconds: 600, Now: 1_700_000_000,
					})
				})
			}
			wg.Wait()
			seen := make(map[string]struct{}, len(orders))
			for i := range orders {
				require.NoError(t, errs[i])
				require.NotNil(t, orders[i])
				_, duplicate := seen[orders[i].PayAmount]
				require.False(t, duplicate, "concurrent tail allocation collided")
				seen[orders[i].PayAmount] = struct{}{}
			}

			settleUser := createAcePayTestUser(t, 200, "matrix-settle", 0)
			settleOrder, err := CreateAcePayCryptoOrder(CreateAcePayOrderParams{
				UserId: settleUser.Id, Chain: "ETH", ChainName: "Ethereum", Token: "USDC",
				TokenContract: "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48", TokenDecimals: 6,
				ToAddress: "0x2222222222222222222222222222222222222222", BaseUnits: 11,
				ExchangeRate: "1", CreditTail: false, OrderExpireSeconds: 600, Now: 1_700_000_000,
			})
			require.NoError(t, err)
			event := AcePayChainTransfer{
				Chain: "ETH", Token: "USDC", Contract: settleOrder.TokenContract,
				ToAddress: settleOrder.ToAddress, AmountRaw: settleOrder.PayAmountRaw,
				TxHash: "0x" + strings.Repeat("a", 64), EventKey: "0x" + strings.Repeat("a", 64) + "#0",
				BlockNumber: 100, BlockTime: 1_700_000_010,
			}
			matched, alreadyDone, err := SettleAcePayChainTransfer(event)
			require.NoError(t, err)
			assert.True(t, matched)
			assert.False(t, alreadyDone)
			matched, alreadyDone, err = SettleAcePayChainTransfer(event)
			require.NoError(t, err)
			assert.True(t, matched)
			assert.True(t, alreadyDone)
			var settledUser User
			require.NoError(t, db.First(&settledUser, settleUser.Id).Error)
			assert.Equal(t, settleOrder.CreditQuota, settledUser.Quota)
		})
	}
}

func TestAcePayPrecisionAndQuoteConversion(t *testing.T) {
	setupAcePayTestFixture(t)
	require.Equal(t, 999, AcePayTailMaxSeq)

	_, _, _, _, _, err := ComputeAcePayOrderQuote(math.MaxInt64, 1, "1", true)
	require.Error(t, err, "micro-unit conversion must reject int64 overflow")

	for _, invalidTail := range []int{-1, 0, 1000, 3130, 9999} {
		_, _, _, _, _, err = ComputeAcePayOrderQuote(10, invalidTail, "1", true)
		require.Error(t, err, "tailSeq=%d must be rejected when tail range is 1..999", invalidTail)
	}

	testCases := []struct {
		name             string
		baseUnits        int64
		tailSeq          int
		rate             string
		creditTail       bool
		decimals         int
		wantPayAmount    string
		wantPayMicro     int64
		wantRawAmount    string
		wantEstimatedUSD string
		wantQuota        int
	}{
		{
			name:             "ETH/SOL 6 decimals with tail credited",
			baseUnits:        10,
			tailSeq:          128,
			rate:             "1",
			creditTail:       true,
			decimals:         6,
			wantPayAmount:    "10.0128",
			wantPayMicro:     10_012_800,
			wantRawAmount:    "10012800",
			wantEstimatedUSD: "10.0128",
			wantQuota:        5_006_400,
		},
		{
			name:             "BSC 18 decimals exact big.Int raw amount at max tail 0.0999 without tail credit",
			baseUnits:        10000,
			tailSeq:          999,
			rate:             "0.995",
			creditTail:       false,
			decimals:         18,
			wantPayAmount:    "10000.0999",
			wantPayMicro:     10_000_099_900,
			wantRawAmount:    "10000099900000000000000",
			wantEstimatedUSD: "9950.0000",
			wantQuota:        4_975_000_000,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			micro, payAmount, suffix, estUSD, quota, err := ComputeAcePayOrderQuote(tc.baseUnits, tc.tailSeq, tc.rate, tc.creditTail)
			require.NoError(t, err)
			assert.Equal(t, tc.wantPayMicro, micro)
			assert.Equal(t, tc.wantPayAmount, payAmount)
			assert.Equal(t, fmt.Sprintf("%04d", tc.tailSeq), suffix)
			assert.Equal(t, tc.wantEstimatedUSD, estUSD)
			assert.Equal(t, tc.wantQuota, quota)

			raw, err := AcePayMicroToRawAmount(micro, tc.decimals)
			require.NoError(t, err)
			assert.Equal(t, tc.wantRawAmount, raw)
		})
	}
}

func TestAcePayTailStepPermutationAndLegacyOrderCompatibility(t *testing.T) {
	setupAcePayTestFixture(t)

	// 1) Verify acePayTailStepPrime is coprime with AcePayTailMaxSeq (999) so probing visits 1..999 bijectively.
	for _, startOffset := range []int{0, 1, 27, 37, 512, AcePayTailMaxSeq - 1} {
		seen := make([]bool, AcePayTailMaxSeq+1)
		for i := range AcePayTailMaxSeq {
			candidate := ((startOffset + i*acePayTailStepPrime) % AcePayTailMaxSeq) + 1
			require.GreaterOrEqual(t, candidate, 1)
			require.LessOrEqual(t, candidate, AcePayTailMaxSeq)
			require.False(t, seen[candidate], "duplicate candidate %d at step %d (offset=%d)", candidate, i, startOffset)
			seen[candidate] = true
		}
		for seq := 1; seq <= AcePayTailMaxSeq; seq++ {
			require.True(t, seen[seq], "missing tail sequence %d (offset=%d)", seq, startOffset)
		}
	}

	// 2) Sample order creation across varied offsets and assert PayAmount is strictly in (base, base + 0.1000).
	const now = int64(1_700_100_000)
	const ethAddr = "0x4444444444444444444444444444444444444444"
	const usdcContract = "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48"
	pointOne := decimal.RequireFromString("0.1")

	sampleOffsets := []int{0, 7, 36, 99, 250, 500, 732, 888, 998}
	for idx, offset := range sampleOffsets {
		u := createAcePayTestUser(t, 6000+idx, fmt.Sprintf("tail_bound_user_%d", idx), 0)
		acePayTailOffsetFunc = func() int { return offset }
		for _, baseUnits := range []int64{1, 10} {
			ord, err := CreateAcePayCryptoOrder(CreateAcePayOrderParams{
				UserId:             u.Id,
				Chain:              "ETH",
				ChainName:          "Ethereum",
				Token:              "USDC",
				TokenContract:      usdcContract,
				TokenDecimals:      6,
				ToAddress:          ethAddr,
				BaseUnits:          baseUnits,
				ExchangeRate:       "1",
				CreditTail:         true,
				OrderExpireSeconds: 600,
				Now:                now,
			})
			require.NoError(t, err)
			assert.GreaterOrEqual(t, ord.TailSeq, 1)
			assert.LessOrEqual(t, ord.TailSeq, 999)
			assert.Len(t, ord.TailSuffix, 4)
			assert.True(t, strings.HasPrefix(ord.TailSuffix, "0"), "first decimal digit must be 0, got suffix %s", ord.TailSuffix)

			payDec, err := decimal.NewFromString(ord.PayAmount)
			require.NoError(t, err)
			baseDec := decimal.NewFromInt(baseUnits)
			assert.True(t, payDec.GreaterThan(baseDec), "pay_amount %s must exceed base %d", ord.PayAmount, baseUnits)
			assert.True(t, payDec.LessThan(baseDec.Add(pointOne)), "pay_amount %s must be < %s", ord.PayAmount, baseDec.Add(pointOne).StringFixed(4))
		}
	}

	// 3) Backward compatibility: historical orders created before the <0.1000 cap (e.g. TailSeq=3130 -> 10.3130)
	// must continue to query, cancel, manual-complete, expire, and on-chain settle without error.
	legacyUser := createAcePayTestUser(t, 6100, "legacy_tail_user", 1_000)
	insertLegacy3130Order := func(tradeNo, toAddress string, createdAt, expiresAt int64) *AcePayOrder {
		const legacyTail = 3130
		ord := &AcePayOrder{
			TradeNo:        tradeNo,
			UserId:         legacyUser.Id,
			Username:       legacyUser.Username,
			Status:         AcePayOrderStatusPending,
			Token:          "USDC",
			Chain:          "ETH",
			ChainName:      "Ethereum",
			TokenContract:  usdcContract,
			TokenDecimals:  6,
			ToAddress:      toAddress,
			BaseUnits:      10,
			BaseAmount:     "10",
			TailSeq:        legacyTail,
			TailSuffix:     "3130",
			PayAmountMicro: 10_313_000,
			PayAmount:      "10.3130",
			PayAmountRaw:   "10313000",
			ExchangeRate:   "1",
			CreditTail:     1,
			EstimatedUSD:   "10.3130",
			CreditQuota:    5_156_500,
			CreatedAt:      createdAt,
			ExpiresAt:      expiresAt,
			UpdatedAt:      createdAt,
		}
		require.NoError(t, DB.Create(ord).Error)
		slot := &AcePayTailSlot{
			SlotKey:     acePaySlotKey("ETH", "USDC", toAddress, 10, legacyTail),
			Chain:       "ETH",
			Token:       "USDC",
			ToAddress:   toAddress,
			BaseUnits:   10,
			TailSeq:     legacyTail,
			TradeNo:     tradeNo,
			LockedUntil: expiresAt + AcePayLateGraceSeconds,
			UpdatedAt:   createdAt,
		}
		require.NoError(t, DB.Create(slot).Error)
		return ord
	}

	realNow := common.GetTimestamp()

	// 3a) Read + Cancel + ManualComplete on legacy TailSeq=3130 order.
	legacyCancelAddr := "0x5555555555555555555555555555555555555555"
	legacyCancelOrd := insertLegacy3130Order("AP_LEGACY_3130_CANCEL", legacyCancelAddr, realNow-30, realNow+600)

	loadedLegacy, err := GetUserAcePayOrderByTradeNo(legacyUser.Id, legacyCancelOrd.TradeNo)
	require.NoError(t, err)
	assert.Equal(t, AcePayOrderStatusPending, loadedLegacy.Status)
	assert.Equal(t, "10.3130", loadedLegacy.PayAmount)
	assert.Equal(t, "3130", loadedLegacy.TailSuffix)

	cancelledLegacy, err := CancelAcePayOrder(legacyUser.Id, legacyCancelOrd.TradeNo)
	require.NoError(t, err)
	assert.Equal(t, AcePayOrderStatusCancelled, cancelledLegacy.Status)

	var unlockedSlot AcePayTailSlot
	require.NoError(t, DB.Where("slot_key = ?", acePaySlotKey("ETH", "USDC", legacyCancelAddr, 10, 3130)).First(&unlockedSlot).Error)
	assert.Equal(t, int64(0), unlockedSlot.LockedUntil)

	manualLegacy, err := ManualCompleteAcePayOrder(
		legacyCancelOrd.TradeNo,
		"0xdddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd",
		"legacy 10.3130 manual completion",
		"127.0.0.1",
	)
	require.NoError(t, err)
	assert.Equal(t, AcePayOrderStatusManual, manualLegacy.Status)

	// 3b) Expire + On-chain grace-period settlement on legacy TailSeq=3130 order.
	legacySettleAddr := "0x6666666666666666666666666666666666666666"
	legacySettleOrd := insertLegacy3130Order("AP_LEGACY_3130_SETTLE", legacySettleAddr, realNow-700, realNow-50)

	expiredRows, err := ExpireStaleAcePayOrders(realNow)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, expiredRows, int64(1))

	matchable, err := ListMatchableAcePayOrders("ETH", realNow)
	require.NoError(t, err)
	foundLegacyMatchable := false
	for _, m := range matchable {
		if m.TradeNo == legacySettleOrd.TradeNo {
			foundLegacyMatchable = true
			break
		}
	}
	assert.True(t, foundLegacyMatchable, "expired legacy TailSeq=3130 order within grace window must remain matchable")

	const legacyChainTx = "0xeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	matched, alreadyDone, err := SettleAcePayChainTransfer(AcePayChainTransfer{
		Chain:       "ETH",
		Token:       "USDC",
		Contract:    usdcContract,
		ToAddress:   legacySettleAddr,
		FromAddress: "0x7777777777777777777777777777777777777777",
		AmountRaw:   legacySettleOrd.PayAmountRaw,
		TxHash:      legacyChainTx,
		EventKey:    legacyChainTx + "#0",
		BlockNumber: 88888,
		BlockTime:   realNow - 10,
	})
	require.NoError(t, err)
	assert.True(t, matched)
	assert.False(t, alreadyDone)

	var reloadedLegacyUser User
	require.NoError(t, DB.First(&reloadedLegacyUser, legacyUser.Id).Error)
	assert.Equal(t, 1_000+legacyCancelOrd.CreditQuota+legacySettleOrd.CreditQuota, reloadedLegacyUser.Quota)
}

func TestAcePayConcurrentTailAllocationNoCollisionAndSlotReuse(t *testing.T) {
	setupAcePayTestFixture(t)
	// Force every concurrent goroutine to probe from the exact same starting offset (0)
	// so tail slot contention is 100% deterministic.
	acePayTailOffsetFunc = func() int { return 0 }

	const workers = 16
	const now = int64(1700000000)
	const ethAddr = "0x1111111111111111111111111111111111111111"
	const usdcContract = "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48"

	for i := range workers {
		createAcePayTestUser(t, 1000+i, fmt.Sprintf("ace_user_%d", i), 0)
	}

	orders := make([]*AcePayOrder, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := range workers {
		idx := i
		wg.Go(func() {
			orders[idx], errs[idx] = CreateAcePayCryptoOrder(CreateAcePayOrderParams{
				UserId:             1000 + idx,
				Chain:              "ETH",
				ChainName:          "Ethereum",
				Token:              "USDC",
				TokenContract:      usdcContract,
				TokenDecimals:      6,
				ToAddress:          ethAddr,
				BaseUnits:          10,
				ExchangeRate:       "1",
				CreditTail:         true,
				OrderExpireSeconds: 1800,
				Now:                now,
			})
		})
	}
	wg.Wait()

	seenPayAmounts := make(map[string]bool, workers)
	for i := range workers {
		require.NoError(t, errs[i])
		require.NotNil(t, orders[i])
		assert.False(t, seenPayAmounts[orders[i].PayAmount], "duplicate pay_amount allocated: %s", orders[i].PayAmount)
		seenPayAmounts[orders[i].PayAmount] = true
	}
	assert.Len(t, seenPayAmounts, workers)

	// Per-user active pending limit (max 3 pending orders per user).
	uLimit := createAcePayTestUser(t, 2000, "limit_user", 0)
	var firstTradeNo string
	for i := range AcePayMaxPendingOrdersPerUser {
		ord, err := CreateAcePayCryptoOrder(CreateAcePayOrderParams{
			UserId:             uLimit.Id,
			Chain:              "ETH",
			ChainName:          "Ethereum",
			Token:              "USDC",
			TokenContract:      usdcContract,
			TokenDecimals:      6,
			ToAddress:          ethAddr,
			BaseUnits:          20,
			ExchangeRate:       "1",
			CreditTail:         true,
			OrderExpireSeconds: 1800,
			Now:                now,
		})
		require.NoError(t, err)
		if i == 0 {
			firstTradeNo = ord.TradeNo
		}
	}
	_, err := CreateAcePayCryptoOrder(CreateAcePayOrderParams{
		UserId:             uLimit.Id,
		Chain:              "ETH",
		ChainName:          "Ethereum",
		Token:              "USDC",
		TokenContract:      usdcContract,
		TokenDecimals:      6,
		ToAddress:          ethAddr,
		BaseUnits:          20,
		ExchangeRate:       "1",
		CreditTail:         true,
		OrderExpireSeconds: 1800,
		Now:                now,
	})
	require.ErrorIs(t, err, ErrAcePayPendingLimit)

	// Cancelling a pending order frees both the user's pending quota and the tail slot (seq=1).
	cancelled, err := CancelAcePayOrder(uLimit.Id, firstTradeNo)
	require.NoError(t, err)
	assert.Equal(t, AcePayOrderStatusCancelled, cancelled.Status)

	reused, err := CreateAcePayCryptoOrder(CreateAcePayOrderParams{
		UserId:             uLimit.Id,
		Chain:              "ETH",
		ChainName:          "Ethereum",
		Token:              "USDC",
		TokenContract:      usdcContract,
		TokenDecimals:      6,
		ToAddress:          ethAddr,
		BaseUnits:          20,
		ExchangeRate:       "1",
		CreditTail:         true,
		OrderExpireSeconds: 1800,
		Now:                now + 1,
	})
	require.NoError(t, err)
	assert.Equal(t, "20.0001", reused.PayAmount)
}

func TestAcePaySettlementIdempotencyBatchEventsAndGraceWindow(t *testing.T) {
	setupAcePayTestFixture(t)
	acePayTailOffsetFunc = func() int { return 0 }

	const now = int64(1700000000)
	const bscAddr = "0x2222222222222222222222222222222222222222"
	const bscUsdt = "0x55d398326f99059fF775485246999027B3197955"

	userA := createAcePayTestUser(t, 3001, "batch_user_a", 100)
	userB := createAcePayTestUser(t, 3002, "batch_user_b", 200)

	orderA, err := CreateAcePayCryptoOrder(CreateAcePayOrderParams{
		UserId:             userA.Id,
		Chain:              "BSC",
		ChainName:          "BNB Smart Chain",
		Token:              "USDT",
		TokenContract:      bscUsdt,
		TokenDecimals:      18,
		ToAddress:          bscAddr,
		BaseUnits:          10,
		ExchangeRate:       "1",
		CreditTail:         true,
		OrderExpireSeconds: 600,
		Now:                now,
	})
	require.NoError(t, err)
	assert.Equal(t, "10.0001", orderA.PayAmount)
	assert.Equal(t, "10000100000000000000", orderA.PayAmountRaw)

	orderB, err := CreateAcePayCryptoOrder(CreateAcePayOrderParams{
		UserId:             userB.Id,
		Chain:              "BSC",
		ChainName:          "BNB Smart Chain",
		Token:              "USDT",
		TokenContract:      bscUsdt,
		TokenDecimals:      18,
		ToAddress:          bscAddr,
		BaseUnits:          10,
		ExchangeRate:       "1",
		CreditTail:         true,
		OrderExpireSeconds: 600,
		Now:                now,
	})
	require.NoError(t, err)
	assert.NotEqual(t, orderA.PayAmountRaw, orderB.PayAmountRaw)

	// Expire orderB first, then verify late arrival within the 300s grace window still settles!
	expiredCount, err := ExpireStaleAcePayOrders(now + 650)
	require.NoError(t, err)
	assert.Equal(t, int64(2), expiredCount)

	active, err := HasActiveAcePayCryptoWork(now + 650)
	require.NoError(t, err)
	assert.True(t, active)

	// Same txHash with two distinct log indexes (#0 and #1) settles both orders once.
	const sharedTx = "0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	evA := AcePayChainTransfer{
		Chain:       "BSC",
		Token:       "USDT",
		Contract:    bscUsdt,
		ToAddress:   bscAddr,
		FromAddress: "0x3333333333333333333333333333333333333333",
		AmountRaw:   orderA.PayAmountRaw,
		TxHash:      sharedTx,
		EventKey:    sharedTx + "#0",
		BlockNumber: 12345,
		BlockTime:   now + 120,
	}
	matched, alreadyDone, err := SettleAcePayChainTransfer(evA)
	require.NoError(t, err)
	assert.True(t, matched)
	assert.False(t, alreadyDone)

	// Replaying the exact same eventKey is idempotent and does NOT double-credit.
	matched, alreadyDone, err = SettleAcePayChainTransfer(evA)
	require.NoError(t, err)
	assert.True(t, matched)
	assert.True(t, alreadyDone)

	// Second log index in the same batch tx settles orderB inside its 300s grace period.
	evB := evA
	evB.AmountRaw = orderB.PayAmountRaw
	evB.EventKey = sharedTx + "#1"
	evB.BlockTime = now + 700 // 100s after expiry, within 300s grace
	matched, alreadyDone, err = SettleAcePayChainTransfer(evB)
	require.NoError(t, err)
	assert.True(t, matched)
	assert.False(t, alreadyDone)

	var reloadedA, reloadedB User
	require.NoError(t, DB.First(&reloadedA, userA.Id).Error)
	require.NoError(t, DB.First(&reloadedB, userB.Id).Error)
	assert.Equal(t, 100+orderA.CreditQuota, reloadedA.Quota)
	assert.Equal(t, 200+orderB.CreditQuota, reloadedB.Quota)

	// Manual completion cannot reuse a txHash already settled on the same chain.
	orderC, err := CreateAcePayCryptoOrder(CreateAcePayOrderParams{
		UserId:             userA.Id,
		Chain:              "BSC",
		ChainName:          "BNB Smart Chain",
		Token:              "USDT",
		TokenContract:      bscUsdt,
		TokenDecimals:      18,
		ToAddress:          bscAddr,
		BaseUnits:          15,
		ExchangeRate:       "1",
		CreditTail:         false,
		OrderExpireSeconds: 600,
		Now:                now + 800,
	})
	require.NoError(t, err)
	_, err = ManualCompleteAcePayOrder(orderC.TradeNo, sharedTx, "attempt duplicate tx", "127.0.0.1")
	require.ErrorIs(t, err, ErrAcePayDuplicateTxEvent)

	// Manual completion with a fresh txHash credits once and blocks second completion.
	const manualTx = "0xcccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	doneOrder, err := ManualCompleteAcePayOrder(orderC.TradeNo, manualTx, "user rounded transfer", "127.0.0.1")
	require.NoError(t, err)
	assert.Equal(t, AcePayOrderStatusManual, doneOrder.Status)
	assert.Equal(t, "user rounded transfer", doneOrder.Note)

	_, err = ManualCompleteAcePayOrder(orderC.TradeNo, manualTx, "retry", "127.0.0.1")
	require.Error(t, err)
	require.NoError(t, DB.First(&reloadedA, userA.Id).Error)
	assert.Equal(t, 100+orderA.CreditQuota+orderC.CreditQuota, reloadedA.Quota)
}

func TestAcePayComplianceGateFailsClosedForSettlementAndManualCompletion(t *testing.T) {
	setupAcePayTestFixture(t)
	user := createAcePayTestUser(t, 5001, "compliance-gated", 0)
	order, err := CreateAcePayCryptoOrder(CreateAcePayOrderParams{
		UserId: user.Id, Chain: "ETH", ChainName: "Ethereum", Token: "USDC",
		TokenContract: "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48", TokenDecimals: 6,
		ToAddress: "0x3333333333333333333333333333333333333333", BaseUnits: 5,
		ExchangeRate: "1", CreditTail: false, OrderExpireSeconds: 600, Now: 1_700_000_000,
	})
	require.NoError(t, err)
	operation_setting.GetPaymentSetting().ComplianceConfirmed = false

	_, _, err = SettleAcePayChainTransfer(AcePayChainTransfer{
		Chain: "ETH", Token: "USDC", Contract: order.TokenContract, ToAddress: order.ToAddress,
		AmountRaw: order.PayAmountRaw, TxHash: "0x" + strings.Repeat("b", 64),
		EventKey: "0x" + strings.Repeat("b", 64) + "#0", BlockNumber: 1, BlockTime: order.CreatedAt + 1,
	})
	require.ErrorIs(t, err, ErrAcePayComplianceRequired)
	_, err = ManualCompleteAcePayOrder(order.TradeNo, "", "", "127.0.0.1")
	require.ErrorIs(t, err, ErrAcePayComplianceRequired)
	_, err = CreateAcePayCryptoOrder(CreateAcePayOrderParams{
		UserId: user.Id, Chain: "ETH", ChainName: "Ethereum", Token: "USDC",
		TokenContract: order.TokenContract, TokenDecimals: 6, ToAddress: order.ToAddress,
		BaseUnits: 5, ExchangeRate: "1", CreditTail: false, OrderExpireSeconds: 600, Now: order.CreatedAt,
	})
	require.ErrorIs(t, err, ErrAcePayComplianceRequired)
}

func TestAcePayWalletQuotaCeilingProtection(t *testing.T) {
	setupAcePayTestFixture(t)
	acePayTailOffsetFunc = func() int { return 0 }

	const now = int64(1700000000)
	const solAddr = "11111111111111111111111111111111"
	const solUsdc = "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v"

	// 1) Pre-checkout check rejects order creation when user's balance is already near MaxWalletQuota.
	nearMaxUser := createAcePayTestUser(t, 4001, "near_max_user", common.MaxWalletQuota-100_000)
	_, err := CreateAcePayCryptoOrder(CreateAcePayOrderParams{
		UserId:             nearMaxUser.Id,
		Chain:              "SOL",
		ChainName:          "Solana",
		Token:              "USDC",
		TokenContract:      solUsdc,
		TokenDecimals:      6,
		ToAddress:          solAddr,
		BaseUnits:          1, // 1 USDC = 500,000 quota > remaining 100,000 capacity
		ExchangeRate:       "1",
		CreditTail:         false,
		OrderExpireSeconds: 600,
		Now:                now,
	})
	require.ErrorIs(t, err, ErrTopUpQuotaLimitExceeded)

	// 2) Post-checkout balance increase before settlement is blocked atomically by creditTopUpQuota.
	raceUser := createAcePayTestUser(t, 4002, "race_ceiling_user", 0)
	order, err := CreateAcePayCryptoOrder(CreateAcePayOrderParams{
		UserId:             raceUser.Id,
		Chain:              "SOL",
		ChainName:          "Solana",
		Token:              "USDC",
		TokenContract:      solUsdc,
		TokenDecimals:      6,
		ToAddress:          solAddr,
		BaseUnits:          2,
		ExchangeRate:       "1",
		CreditTail:         false,
		OrderExpireSeconds: 600,
		Now:                now,
	})
	require.NoError(t, err)

	// Simulate another credit filling the wallet before on-chain settlement arrives.
	require.NoError(t, DB.Model(&User{}).Where("id = ?", raceUser.Id).Update("quota", common.MaxWalletQuota-100).Error)

	_, _, err = SettleAcePayChainTransfer(AcePayChainTransfer{
		Chain:       "SOL",
		Token:       "USDC",
		Contract:    solUsdc,
		ToAddress:   solAddr,
		FromAddress: "So11111111111111111111111111111111111111112",
		AmountRaw:   order.PayAmountRaw,
		TxHash:      "5HueCGU8rMjxEXxiPuD5BDku4MkFqeZyd4dZ1jvhTVqvbTLvyTJ",
		EventKey:    "5HueCGU8rMjxEXxiPuD5BDku4MkFqeZyd4dZ1jvhTVqvbTLvyTJ#0",
		BlockNumber: 999,
		BlockTime:   now + 10,
	})
	require.ErrorIs(t, err, ErrTopUpQuotaLimitExceeded)

	var checkOrder AcePayOrder
	require.NoError(t, DB.Where("trade_no = ?", order.TradeNo).First(&checkOrder).Error)
	assert.Equal(t, AcePayOrderStatusPending, checkOrder.Status)
	assert.Nil(t, checkOrder.TxEventKey)

	var checkUser User
	require.NoError(t, DB.First(&checkUser, raceUser.Id).Error)
	assert.Equal(t, common.MaxWalletQuota-100, checkUser.Quota)
}
