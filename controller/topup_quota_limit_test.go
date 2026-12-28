package controller

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service/acepay"
	"github.com/QuantumNous/new-api/service/authz"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ace_pay_setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stripe/stripe-go/v81"
	"gorm.io/gorm"
)

func TestTopUpQuotaValidation(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	common.QuotaPerUnit = 500000
	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplayType
	})

	testCases := []struct {
		name        string
		displayType string
		amount      int64
		wantQuota   int
		wantErr     bool
	}{
		{
			name:        "currency amount below limit",
			displayType: operation_setting.QuotaDisplayTypeUSD,
			amount:      4294,
			wantQuota:   2_147_000_000,
		},
		{
			name:        "currency amount above limit",
			displayType: operation_setting.QuotaDisplayTypeUSD,
			amount:      4295,
			wantQuota:   2_147_500_000,
		},
		{
			name:        "token amount preserves fractional price units",
			displayType: operation_setting.QuotaDisplayTypeTokens,
			amount:      2_147_500_001,
			wantQuota:   2_147_500_001,
		},
		{
			name:        "token amount above legacy int32 range",
			displayType: operation_setting.QuotaDisplayTypeTokens,
			amount:      4_294_500_000,
			wantQuota:   4_294_500_000,
		},
		{name: "wallet limit in tokens", displayType: operation_setting.QuotaDisplayTypeTokens, amount: common.MaxWalletQuota, wantQuota: common.MaxWalletQuota},
		{name: "one token over the wallet limit", displayType: operation_setting.QuotaDisplayTypeTokens, amount: common.MaxWalletQuota + 1, wantErr: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			operation_setting.GetGeneralSetting().QuotaDisplayType = tc.displayType
			quantity, err := parseTopUpQuantity(tc.amount)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantQuota, quantity.quota)
		})
	}
}

func TestValidateTopUpQuotaReturnsMaximumAmount(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	common.QuotaPerUnit = 500000
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD
	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplayType
	})

	maxAmount := decimal.NewFromInt(common.MaxWalletQuota).
		Div(decimal.NewFromFloat(common.QuotaPerUnit)).
		Floor().IntPart()

	_, err := parseTopUpQuantity(maxAmount)
	require.NoError(t, err)
	_, err = parseTopUpQuantity(maxAmount + 1)
	require.EqualError(t, err, fmt.Sprintf("Top-up amount cannot exceed %d", maxAmount))
}

func TestRequestAmountRejectsTopUpThatCannotBeSettled(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	common.QuotaPerUnit = 500000
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD
	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplayType
	})

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	maxAmount := decimal.NewFromInt(common.MaxWalletQuota).
		Div(decimal.NewFromFloat(common.QuotaPerUnit)).
		Floor().IntPart()
	ctx.Request = httptest.NewRequest(
		http.MethodPost,
		"/api/user/amount",
		strings.NewReader(fmt.Sprintf(`{"amount":%d}`, maxAmount+1)),
	)
	ctx.Request.Header.Set("Content-Type", "application/json")

	RequestAmount(ctx)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.JSONEq(t, fmt.Sprintf(`{"message":"error","data":"Top-up amount cannot exceed %d","message_key":"Top-up amount cannot exceed {{max}}","message_params":{"max":%d}}`, maxAmount, maxAmount), recorder.Body.String())
}

func TestStripeMinimumInTokenMode(t *testing.T) {
	confirmPaymentComplianceForTest(t)
	oldQuota, oldDisplay := common.QuotaPerUnit, operation_setting.GetGeneralSetting().QuotaDisplayType
	oldMethods, oldMin := operation_setting.PayMethods, setting.StripeMinTopUp
	oldKey, oldSecret, oldPrice := setting.StripeApiSecret, setting.StripeWebhookSecret, setting.StripePriceId
	t.Cleanup(func() {
		common.QuotaPerUnit, operation_setting.GetGeneralSetting().QuotaDisplayType = oldQuota, oldDisplay
		operation_setting.PayMethods, setting.StripeMinTopUp = oldMethods, oldMin
		setting.StripeApiSecret, setting.StripeWebhookSecret, setting.StripePriceId = oldKey, oldSecret, oldPrice
	})
	common.QuotaPerUnit, operation_setting.GetGeneralSetting().QuotaDisplayType = 500000, operation_setting.QuotaDisplayTypeTokens
	setting.StripeApiSecret, setting.StripeWebhookSecret, setting.StripePriceId = "sk_test_fixture", "whsec_fixture", "price_local"
	setting.StripeMinTopUp = 2
	for _, tc := range []struct{ configured, want string }{
		{"", "1000000"}, {"1", "1000000"}, {"2000000", "2000000"},
	} {
		operation_setting.PayMethods = nil
		if tc.configured != "" {
			operation_setting.PayMethods = []map[string]string{{"type": "stripe", "min_topup": tc.configured}}
		}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		GetTopUpInfo(c)
		var response struct {
			Data struct {
				StripeMin int64               `json:"stripe_min_topup"`
				Methods   []map[string]string `json:"pay_methods"`
			} `json:"data"`
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &response))
		assert.Equal(t, int64(1000000), response.Data.StripeMin)
		require.NotEmpty(t, response.Data.Methods)
		assert.Equal(t, tc.want, response.Data.Methods[0]["min_topup"])
		if tc.configured != "" {
			assert.Equal(t, tc.configured, operation_setting.PayMethods[0]["min_topup"])
		}
	}
}

func TestWaffoTopUpQuotes(t *testing.T) {
	oldDB, oldLog, oldRedis := model.DB, model.LOG_DB, common.RedisEnabled
	oldType, oldLogType := common.MainDatabaseType(), common.LogDatabaseType()
	oldQuota, oldDisplay := common.QuotaPerUnit, operation_setting.GetGeneralSetting().QuotaDisplayType
	oldPancakePrice, oldPancakeMin := setting.WaffoPancakeUnitPrice, setting.WaffoPancakeMinTopUp
	oldUnit, oldMin, oldCurrency := setting.WaffoUnitPrice, setting.WaffoMinTopUp, setting.WaffoCurrency
	oldDiscounts, oldRatio := operation_setting.GetPaymentSetting().AmountDiscount, common.TopupGroupRatio2JSONString()
	t.Cleanup(func() {
		model.DB, model.LOG_DB, common.RedisEnabled = oldDB, oldLog, oldRedis
		common.SetDatabaseTypes(oldType, oldLogType)
		common.QuotaPerUnit, operation_setting.GetGeneralSetting().QuotaDisplayType = oldQuota, oldDisplay
		setting.WaffoUnitPrice, setting.WaffoMinTopUp, setting.WaffoCurrency = oldUnit, oldMin, oldCurrency
		setting.WaffoPancakeUnitPrice, setting.WaffoPancakeMinTopUp = oldPancakePrice, oldPancakeMin
		operation_setting.GetPaymentSetting().AmountDiscount = oldDiscounts
		require.NoError(t, common.UpdateTopupGroupRatioByJSONString(oldRatio))
	})
	common.QuotaPerUnit, operation_setting.GetGeneralSetting().QuotaDisplayType = 500000, operation_setting.QuotaDisplayTypeTokens
	setting.WaffoUnitPrice, setting.WaffoMinTopUp = 1, 200000
	setting.WaffoPancakeUnitPrice, setting.WaffoPancakeMinTopUp = 1, 500000
	operation_setting.GetPaymentSetting().AmountDiscount = nil
	require.NoError(t, common.UpdateTopupGroupRatioByJSONString(`{"default":1}`))
	db := setupModelListControllerTestDB(t)
	user := model.User{Username: "waffo-currency", Group: "default"}
	require.NoError(t, db.Create(&user).Error)
	request := func(handler gin.HandlerFunc, amount int) string {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Set("id", user.Id)
		c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(fmt.Sprintf(`{"amount":%d}`, amount)))
		handler(c)
		return rec.Body.String()
	}
	info := request(GetTopUpInfo, 0)
	assert.Contains(t, info, `"waffo_min_topup":200000`)
	assert.Contains(t, info, `"waffo_pancake_min_topup":500000`)
	assert.Contains(t, request(RequestWaffoPancakeAmount, 499999), "cannot be less than 500000")
	assert.Contains(t, request(RequestWaffoPancakeAmount, 500000), `"data":"1.00"`)
	// 1.005 must use the same cent rounding as the checkout request.
	assert.Contains(t, request(RequestWaffoPancakeAmount, 502500), `"data":"1.01"`)
	// Stop before the SDK call and inspect the order retained for reconciliation.
	confirmPaymentComplianceForTest(t)
	merchant, key := setting.WaffoPancakeMerchantID, setting.WaffoPancakePrivateKey
	product, store := setting.WaffoPancakeProductID, setting.WaffoPancakeStoreID
	t.Cleanup(func() {
		setting.WaffoPancakeMerchantID, setting.WaffoPancakePrivateKey = merchant, key
		setting.WaffoPancakeProductID, setting.WaffoPancakeStoreID = product, store
	})
	setting.WaffoPancakeMerchantID, setting.WaffoPancakePrivateKey = "local", "unused"
	setting.WaffoPancakeProductID, setting.WaffoPancakeStoreID = "test", ""
	require.NoError(t, db.AutoMigrate(&model.TopUp{}))
	request(RequestWaffoPancakePay, 502500)
	var order model.TopUp
	require.NoError(t, db.Where("user_id = ?", user.Id).First(&order).Error)
	assert.Equal(t, 1.01, order.Money)
	require.NotNil(t, order.CreditQuota)
	assert.Equal(t, 502500, *order.CreditQuota)

	setting.WaffoCurrency = "USD"
	assert.Contains(t, request(RequestWaffoAmount, 199999), "cannot be less than 200000")
	assert.Contains(t, request(RequestWaffoAmount, 750000), `"data":"1.50"`)
	setting.WaffoCurrency = "JPY"
	assert.Contains(t, request(RequestWaffoAmount, 750000), `"data":"2"`)
	assert.Contains(t, request(RequestWaffoAmount, 200000), "Payment amount is too low")
}

func TestRequestAmountRejectsTopUpThatWouldOverflowWallet(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	oldDB := model.DB
	common.QuotaPerUnit = 500000
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.User{}))
	model.DB = db
	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplayType
		model.DB = oldDB
		sqlDB, dbErr := db.DB()
		if dbErr == nil {
			require.NoError(t, sqlDB.Close())
		}
	})

	require.NoError(t, model.DB.Create(&model.User{
		Id:       42,
		Username: "topup_capacity_user",
		Quota:    common.MaxWalletQuota - 100_000,
		Status:   common.UserStatusEnabled,
	}).Error)

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set("id", 42)
	ctx.Request = httptest.NewRequest(
		http.MethodPost,
		"/api/user/amount",
		strings.NewReader(`{"amount":1}`),
	)
	ctx.Request.Header.Set("Content-Type", "application/json")

	RequestAmount(ctx)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.JSONEq(t, `{"message":"error","data":"Top-up quota limit exceeded","message_key":"Top-up quota limit exceeded"}`, recorder.Body.String())
}

func TestValidateCreditedQuotaRejectsOverflow(t *testing.T) {
	_, err := validateCreditedQuota(decimal.NewFromInt(int64(common.MaxWalletQuota / 2)))
	require.NoError(t, err)
	_, err = validateCreditedQuota(decimal.Zero)
	require.EqualError(t, err, "Top-up quota must be greater than 0")
	_, err = validateCreditedQuota(decimal.NewFromInt(common.MaxWalletQuota + 1))
	require.EqualError(
		t,
		err,
		"Top-up quota exceeds the range the system can represent",
	)
}

func TestStripeCreditedQuotaIncludesGroupRatio(t *testing.T) {
	oldQuota, oldDisplay := common.QuotaPerUnit, operation_setting.GetGeneralSetting().QuotaDisplayType
	oldRatio := common.TopupGroupRatio2JSONString()
	oldPrice, oldMin := setting.StripeUnitPrice, setting.StripeMinTopUp
	oldDiscounts := operation_setting.GetPaymentSetting().AmountDiscount
	t.Cleanup(func() {
		common.QuotaPerUnit, operation_setting.GetGeneralSetting().QuotaDisplayType = oldQuota, oldDisplay
		setting.StripeUnitPrice, setting.StripeMinTopUp = oldPrice, oldMin
		operation_setting.GetPaymentSetting().AmountDiscount = oldDiscounts
		require.NoError(t, common.UpdateTopupGroupRatioByJSONString(oldRatio))
	})
	common.QuotaPerUnit, operation_setting.GetGeneralSetting().QuotaDisplayType = 500000, operation_setting.QuotaDisplayTypeUSD
	setting.StripeUnitPrice, setting.StripeMinTopUp = 1, 1
	operation_setting.GetPaymentSetting().AmountDiscount = nil
	require.NoError(t, common.UpdateTopupGroupRatioByJSONString(`{"vip":2,"free":0,"bonus":4}`))
	for _, amount := range []int64{2147, 2148} {
		q, err := quoteStripeTopUp(amount, "vip")
		require.NoError(t, err)
		assert.Equal(t, int(amount)*1000000, q.creditQuota)
	}
	q, err := quoteStripeTopUp(1, "free")
	require.NoError(t, err)
	assert.Equal(t, 500000, q.creditQuota)
	common.QuotaPerUnit = 1.5
	q, err = quoteStripeTopUp(1, "vip")
	require.NoError(t, err)
	assert.Equal(t, 3, q.creditQuota)
	common.QuotaPerUnit = 0.25
	q, err = quoteStripeTopUp(1, "bonus")
	require.NoError(t, err)
	assert.Equal(t, 1, q.creditQuota)
	_, err = quoteStripeTopUp(1, "free")
	require.Error(t, err)
	common.QuotaPerUnit = common.MaxWalletQuota
	_, err = quoteStripeTopUp(1, "vip")
	require.Error(t, err)
}

func TestTokenTopUpSettlement(t *testing.T) {
	oldDB, oldLog, oldRedis := model.DB, model.LOG_DB, common.RedisEnabled
	oldType, oldLogType := common.MainDatabaseType(), common.LogDatabaseType()
	oldQuota, oldDisplay := common.QuotaPerUnit, operation_setting.GetGeneralSetting().QuotaDisplayType
	oldPrice, oldMin := operation_setting.Price, operation_setting.MinTopUp
	oldDiscounts := operation_setting.GetPaymentSetting().AmountDiscount
	oldRatio := common.TopupGroupRatio2JSONString()
	t.Cleanup(func() {
		model.DB, model.LOG_DB, common.RedisEnabled = oldDB, oldLog, oldRedis
		common.SetDatabaseTypes(oldType, oldLogType)
		common.QuotaPerUnit, operation_setting.GetGeneralSetting().QuotaDisplayType = oldQuota, oldDisplay
		operation_setting.Price, operation_setting.MinTopUp = oldPrice, oldMin
		operation_setting.GetPaymentSetting().AmountDiscount = oldDiscounts
		require.NoError(t, common.UpdateTopupGroupRatioByJSONString(oldRatio))
	})
	setupEpayCallbackTest(t)
	operation_setting.GetPaymentSetting().AmountDiscount = nil
	require.NoError(t, common.UpdateTopupGroupRatioByJSONString(`{"default":1}`))
	operation_setting.EpayKey = "test-key"
	operation_setting.GetPaymentSetting().EpaySignType = operation_setting.EpaySignTypeMD5
	operation_setting.Price, operation_setting.MinTopUp = 1, 1
	common.QuotaPerUnit = 500000
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeTokens
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.TopUp{}, &model.Log{}))
	user := model.User{Username: "token-topup", Group: "default", Quota: 7}
	require.NoError(t, db.Create(&user).Error)
	submit := func(amount int64) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Set("id", user.Id)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/user/pay", strings.NewReader(fmt.Sprintf(`{"amount":%d,"payment_method":"alipay"}`, amount)))
		c.Request.Header.Set("Content-Type", "application/json")
		RequestEpay(c)
		return rec
	}
	for _, manual := range []bool{false, true} {
		before := user.Quota
		rec := submit(750000)
		require.Contains(t, rec.Body.String(), `"money":"1.50"`)
		var order model.TopUp
		require.NoError(t, db.Last(&order).Error)
		assert.Equal(t, 1.5, order.Money)
		if manual {
			// The credit must not depend on a later change of the display type or rate.
			common.QuotaPerUnit = 1000000
			operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD
			require.NoError(t, model.ManualCompleteTopUp(order.TradeNo, "127.0.0.1"))
		} else {
			done, err := model.RechargeEpay(order.TradeNo, "alipay", "127.0.0.1")
			require.NoError(t, err)
			assert.False(t, done)
		}
		done, err := model.RechargeEpay(order.TradeNo, "alipay", "127.0.0.1")
		require.NoError(t, err)
		assert.True(t, done)
		require.NoError(t, db.First(&user, user.Id).Error)
		assert.Equal(t, before+750000, user.Quota)
		require.NoError(t, db.First(&order, order.Id).Error)
		history, err := common.Marshal(topUpHistory([]*model.TopUp{&order}))
		require.NoError(t, err)
		var items []struct {
			Amount      float64 `json:"amount"`
			CreditQuota int     `json:"credit_quota"`
			TradeNo     string  `json:"trade_no"`
		}
		require.NoError(t, common.Unmarshal(history, &items))
		require.Len(t, items, 1)
		assert.Equal(t, 1.5, items[0].Amount)
		assert.Equal(t, 750000, items[0].CreditQuota)
		assert.Equal(t, order.TradeNo, items[0].TradeNo)
	}
	common.QuotaPerUnit = 500000
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeTokens
	require.NoError(t, db.Model(&user).Update("quota", common.MaxWalletQuota-600000).Error)
	assert.Contains(t, submit(750000).Body.String(), "Top-up quota limit exceeded")
	var count int64
	require.NoError(t, db.Model(&model.TopUp{}).Count(&count).Error)
	assert.Equal(t, int64(2), count)
}

func TestStripeCheckoutQuote(t *testing.T) {
	oldAdaptor := stripeAdaptor
	stripeAdaptor = &StripeAdaptor{}
	t.Cleanup(func() { stripeAdaptor = oldAdaptor })
	oldDB, oldLog, oldRedis := model.DB, model.LOG_DB, common.RedisEnabled
	oldType, oldLogType := common.MainDatabaseType(), common.LogDatabaseType()
	oldQuota, oldDisplay := common.QuotaPerUnit, operation_setting.GetGeneralSetting().QuotaDisplayType
	oldKey, oldSecret, oldPrice := setting.StripeApiSecret, setting.StripeWebhookSecret, setting.StripePriceId
	oldUnit, oldMin := setting.StripeUnitPrice, setting.StripeMinTopUp
	oldDiscounts := operation_setting.GetPaymentSetting().AmountDiscount
	oldRatio, oldBackend := common.TopupGroupRatio2JSONString(), stripe.GetBackend(stripe.APIBackend)
	t.Cleanup(func() {
		model.DB, model.LOG_DB, common.RedisEnabled = oldDB, oldLog, oldRedis
		common.SetDatabaseTypes(oldType, oldLogType)
		common.QuotaPerUnit, operation_setting.GetGeneralSetting().QuotaDisplayType = oldQuota, oldDisplay
		setting.StripeApiSecret, setting.StripeWebhookSecret, setting.StripePriceId = oldKey, oldSecret, oldPrice
		setting.StripeUnitPrice, setting.StripeMinTopUp = oldUnit, oldMin
		operation_setting.GetPaymentSetting().AmountDiscount = oldDiscounts
		stripe.SetBackend(stripe.APIBackend, oldBackend)
		require.NoError(t, common.UpdateTopupGroupRatioByJSONString(oldRatio))
	})
	confirmPaymentComplianceForTest(t)
	setting.StripeApiSecret, setting.StripeWebhookSecret, setting.StripePriceId = "sk_test_fixture", "whsec_fixture", "price_local"
	common.QuotaPerUnit, setting.StripeUnitPrice, setting.StripeMinTopUp = 500000, 1, 1
	operation_setting.GetPaymentSetting().AmountDiscount = map[int]float64{100: 0.9, 200: 0.9, 1500000: 0.8}
	require.NoError(t, common.UpdateTopupGroupRatioByJSONString(`{"default":1,"vip":1.5}`))
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.TopUp{}, &model.Log{}))
	user := model.User{Username: "stripe-checkout", Group: "default", Quota: 7, AffCode: "new"}
	require.NoError(t, db.Create(&user).Error)

	// Capture the SDK's actual form and calculate the subtotal as Stripe would.
	forms := make(chan url.Values, 8)
	var sessions, yenReads atomic.Int64
	expired := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/prices/price_local":
			_, _ = io.WriteString(w, `{"id":"price_local","active":true,"type":"one_time","billing_scheme":"per_unit","currency":"usd","unit_amount":100,"product":"prod_test","tax_behavior":"exclusive"}`)
		case "GET /v1/prices/price_dinar":
			_, _ = io.WriteString(w, `{"id":"price_dinar","active":true,"type":"one_time","billing_scheme":"per_unit","currency":"kwd","unit_amount":1000,"product":"prod_test"}`)
		case "GET /v1/prices/price_restricted":
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"error":{"type":"invalid_request_error","message":"No read permission"}}`)
		case "GET /v1/prices/price_yen":
			yenReads.Add(1)
			_, _ = io.WriteString(w, `{"id":"price_yen","active":true,"type":"one_time","billing_scheme":"per_unit","currency":"jpy","unit_amount":85,"product":"prod_test"}`)
		case "GET /v1/prices/price_fraction":
			_, _ = io.WriteString(w, `{"id":"price_fraction","active":true,"type":"one_time","billing_scheme":"per_unit","currency":"usd","unit_amount":null,"unit_amount_decimal":"0.5","product":"prod_test","tax_behavior":"exclusive"}`)
		case "POST /v1/checkout/sessions":
			if r.ParseForm() != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			forms <- r.PostForm
			quantity, _ := strconv.ParseInt(r.PostForm.Get("line_items[0][quantity]"), 10, 64)
			unit, _ := strconv.ParseInt(r.PostForm.Get("line_items[0][price_data][unit_amount]"), 10, 64)
			if r.PostForm.Get("line_items[0][price]") == "price_local" {
				unit = 100
			}
			_, _ = fmt.Fprintf(w, `{"id":"cs_test_%d","status":"open","currency":"usd","amount_subtotal":%d,"url":"https://example.invalid/pay"}`, sessions.Add(1), unit*quantity)
		default:
			if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/expire") {
				expired <- r.URL.Path
				_, _ = io.WriteString(w, `{"status":"expired"}`)
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	stripe.SetBackend(stripe.APIBackend, stripe.GetBackendWithConfig(stripe.APIBackend, &stripe.BackendConfig{
		URL: stripe.String(server.URL), HTTPClient: server.Client(), MaxNetworkRetries: stripe.Int64(0),
	}))

	request := func(handler gin.HandlerFunc, amount int64) string {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Set("id", user.Id)
		c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(fmt.Sprintf(`{"amount":%d,"payment_method":"stripe"}`, amount)))
		c.Request.Header.Set("Content-Type", "application/json")
		handler(c)
		return rec.Body.String()
	}
	for _, tc := range []struct {
		name, display, group string
		price                float64
		amount               int64
		quote, inlineCents   string
		credit               int
	}{
		{"discount", operation_setting.QuotaDisplayTypeUSD, "default", 1, 100, "90.00", "9000", 50000000},
		{"group and discount", operation_setting.QuotaDisplayTypeUSD, "vip", 1, 100, "135.00", "13500", 75000000},
		{"token minimum", operation_setting.QuotaDisplayTypeTokens, "default", 1, 500000, "1.00", "", 500000},
		{"fractional unit", operation_setting.QuotaDisplayTypeTokens, "default", 1, 750000, "1.50", "150", 750000},
		{"token discount", operation_setting.QuotaDisplayTypeTokens, "default", 1, 1500000, "2.40", "240", 1500000},
		{"fractional price", operation_setting.QuotaDisplayTypeUSD, "default", 0.005, 200, "0.90", "90", 100000000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			operation_setting.GetGeneralSetting().QuotaDisplayType = tc.display
			if tc.price != 1 {
				setting.StripeUnitPrice, setting.StripePriceId = tc.price, "price_fraction"
				t.Cleanup(func() { setting.StripeUnitPrice, setting.StripePriceId = 1, "price_local" })
			}
			require.NoError(t, db.Model(&user).Update("group", tc.group).Error)
			require.JSONEq(t, fmt.Sprintf(`{"message":"success","data":%q}`, tc.quote), request(RequestStripeAmount, tc.amount))
			require.Contains(t, request(RequestStripePay, tc.amount), "https://example.invalid/pay")
			require.Len(t, forms, 1)
			form := <-forms
			assert.Equal(t, "1", form.Get("line_items[0][quantity]"))
			if tc.inlineCents == "" {
				assert.Equal(t, "price_local", form.Get("line_items[0][price]"))
			} else {
				assert.Empty(t, form.Get("line_items[0][price]"))
				assert.Equal(t, "prod_test", form.Get("line_items[0][price_data][product]"))
				assert.Equal(t, "usd", form.Get("line_items[0][price_data][currency]"))
				assert.Equal(t, "exclusive", form.Get("line_items[0][price_data][tax_behavior]"))
				assert.Equal(t, tc.inlineCents, form.Get("line_items[0][price_data][unit_amount]"))
			}
			var order model.TopUp
			require.NoError(t, db.Where("user_id = ?", user.Id).Last(&order).Error)
			assert.Equal(t, stripeTradeNo(fmt.Sprintf("cs_test_%d", sessions.Load())), order.TradeNo)
			// History and fulfillment must both honor the original quote.
			common.QuotaPerUnit = 1000000
			t.Cleanup(func() { common.QuotaPerUnit = 500000 })
			history := topUpHistory([]*model.TopUp{&order})
			require.NotNil(t, history[0].CreditQuota)
			assert.Equal(t, tc.credit, *history[0].CreditQuota)
			assert.Equal(t, tc.quote, fmt.Sprintf("%.2f", history[0].Money))
			assert.Equal(t, float64(tc.credit)/500000, history[0].Amount)
			before := user.Quota
			require.NoError(t, model.Recharge(order.TradeNo, "cus_fixture", "127.0.0.1"))
			require.NoError(t, db.First(&user, user.Id).Error)
			assert.Equal(t, before+tc.credit, user.Quota)
		})
	}

	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeTokens
	assert.Contains(t, request(RequestStripeAmount, 5000000000), `"10000.00"`)
	for _, handler := range []gin.HandlerFunc{RequestStripeAmount, RequestStripePay} {
		assert.Contains(t, request(handler, 499999), "cannot be less than 500000")
		assert.Contains(t, request(handler, 5000000001), "cannot exceed 5000000000")
	}
	// A missing webhook secret or unconfirmed terms would prevent fulfillment.
	for _, disabled := range []string{"webhook", "terms"} {
		t.Run(disabled, func(t *testing.T) {
			if disabled == "webhook" {
				setting.StripeWebhookSecret = ""
				t.Cleanup(func() { setting.StripeWebhookSecret = "whsec_fixture" })
			} else {
				operation_setting.GetPaymentSetting().ComplianceConfirmed = false
				t.Cleanup(func() { operation_setting.GetPaymentSetting().ComplianceConfirmed = true })
			}
			before := sessions.Load()
			for _, handler := range []gin.HandlerFunc{RequestStripeAmount, RequestStripePay} {
				assert.Contains(t, request(handler, 750000), "Unsupported payment channel")
			}
			assert.Equal(t, before, sessions.Load())
		})
	}
	// The configured Price and the adjusted subtotal use thousandths of a dinar.
	setting.StripePriceId = "price_dinar"
	q, err := quoteStripeTopUp(750000, "default")
	require.NoError(t, err)
	item, err := q.lineItem(t.Context())
	require.NoError(t, err)
	require.NotNil(t, item.PriceData)
	assert.Equal(t, stripe.Int64(1500), item.PriceData.UnitAmount)
	// Without Prices read permission the direct Price still works, while
	// adjusted charges cannot be quoted or paid.
	setting.StripeUnitPrice, setting.StripePriceId = 1.50, "price_restricted"
	require.JSONEq(t, `{"message":"success","data":"1.50"}`, request(RequestStripeAmount, 500000))
	assert.Contains(t, request(RequestStripeAmount, 750000), "Failed to start payment")
	setting.StripeUnitPrice = 2
	assert.Contains(t, request(RequestStripeAmount, 750000), "Failed to start payment")
	// With whole-yen prices, 1.5 units at 85 JPY cannot be charged as 127.50.
	setting.StripeUnitPrice, setting.StripePriceId = 85, "price_yen"
	for _, tokens := range []int64{750000, 1250000} {
		assert.Contains(t, request(RequestStripeAmount, tokens), "Invalid top-up amount")
	}
	assert.Equal(t, int64(1), yenReads.Load())
	assert.Contains(t, request(RequestStripePay, 750000), "Failed to start payment")
	require.JSONEq(t, `{"message":"success","data":"85.00"}`, request(RequestStripeAmount, 500000))
	setting.StripeUnitPrice, setting.StripePriceId = 1, "price_local"
	require.JSONEq(t, `{"message":"success","data":"1.50"}`, request(RequestStripeAmount, 750000))

	setting.StripeUnitPrice = 2
	assert.Contains(t, request(RequestStripePay, 750000), "Failed to start payment")
	assert.Contains(t, request(RequestStripePay, 500000), "Failed to start payment")
	require.Len(t, expired, 1)
	assert.Equal(t, fmt.Sprintf("/v1/checkout/sessions/cs_test_%d/expire", sessions.Load()), <-expired)
	// The wallet can fit the raw token amount but not the group-adjusted credit.
	setting.StripeUnitPrice = 1
	require.NoError(t, db.Model(&user).Updates(map[string]any{"group": "vip", "quota": common.MaxWalletQuota - 600000}).Error)
	for _, handler := range []gin.HandlerFunc{RequestStripeAmount, RequestStripePay} {
		assert.Contains(t, request(handler, 500000), "Top-up quota limit exceeded")
	}
	var count int64
	require.NoError(t, db.Model(&model.TopUp{}).Where("user_id = ?", user.Id).Count(&count).Error)
	assert.Equal(t, int64(6), count)
}

func TestStripeMinorAmount(t *testing.T) {
	for _, tc := range []struct {
		currency stripe.Currency
		amount   string
		want     int64
	}{
		{"usd", "1.50", 150},
		{"kwd", "1.00", 1000},
		{"bhd", "1.23", 1230},
		{"jod", "1.23", 1230},
		{"omr", "1.23", 1230},
		{"tnd", "1.23", 1230},
		{"jpy", "150", 150},
		{"jpy", "1.50", 0},
		{"ugx", "150", 15000},
		{"isk", "1.50", 0},
		{"usd", "92233720368547758.08", 0},
	} {
		amount, err := decimal.NewFromString(tc.amount)
		require.NoError(t, err)
		minor, err := stripeMinorAmount(amount, tc.currency)
		if tc.want == 0 {
			require.Error(t, err)
			continue
		}
		require.NoError(t, err)
		assert.Equal(t, tc.want, minor)
	}
}

func TestAcePayEndToEndClosedLoop(t *testing.T) {
	initModelListColumnNames(t)
	gin.SetMode(gin.TestMode)
	require.NoError(t, i18n.Init())

	prevDB, prevLogDB := model.DB, model.LOG_DB
	prevMainType, prevLogType := common.MainDatabaseType(), common.LogDatabaseType()
	prevRedis := common.RedisEnabled
	prevMaster := common.IsMasterNode
	prevRateLimit := common.CriticalRateLimitEnable
	prevQPU := common.QuotaPerUnit

	ps := operation_setting.GetPaymentSetting()
	prevPaymentSetting := *ps

	common.OptionMapRWMutex.RLock()
	prevOptionMap := maps.Clone(common.OptionMap)
	common.OptionMapRWMutex.RUnlock()

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)

	model.DB, model.LOG_DB = db, db
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	common.RedisEnabled = false
	common.IsMasterNode = true
	common.CriticalRateLimitEnable = false
	common.QuotaPerUnit = 500000

	common.OptionMapRWMutex.Lock()
	common.OptionMap = map[string]string{}
	common.OptionMapRWMutex.Unlock()

	ps.ComplianceConfirmed = false
	ps.ComplianceTermsVersion = ""

	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		common.OptionMap = prevOptionMap
		common.OptionMapRWMutex.Unlock()
		*ps = prevPaymentSetting
		common.QuotaPerUnit = prevQPU
		common.CriticalRateLimitEnable = prevRateLimit
		common.IsMasterNode = prevMaster
		common.RedisEnabled = prevRedis
		common.SetDatabaseTypes(prevMainType, prevLogType)
		model.DB, model.LOG_DB = prevDB, prevLogDB
		_ = sqlDB.Close()
	})

	require.NoError(t, db.AutoMigrate(
		&model.User{},
		&model.UserSession{},
		&model.Option{},
		&model.Log{},
		&model.AuditLog{},
		&model.SystemTask{},
		&model.Redemption{},
		&model.CasbinRule{},
		&model.AuthzRole{},
		&model.UserAccessToken{},
		&model.AcePayOrder{},
		&model.AcePayTailSlot{},
		&model.AcePayScanCursor{},
	))
	require.NoError(t, authz.Init(db))

	rootUser := &model.User{
		Username:    "acepay-root",
		Password:    "unused",
		Role:        common.RoleRootUser,
		Status:      common.UserStatusEnabled,
		Group:       "default",
		AuthVersion: 1,
		AffCode:     "aceroot1",
	}
	require.NoError(t, db.Create(rootUser).Error)
	_, rootJWT := createAccessTokenTestSession(t, rootUser.Id, "sid-acepay-root")

	const initialQuota = 100_000
	memberUser := &model.User{
		Username:    "acepay-member",
		Password:    "unused",
		Role:        common.RoleCommonUser,
		Status:      common.UserStatusEnabled,
		Group:       "default",
		Quota:       initialQuota,
		AuthVersion: 1,
		AffCode:     "acemem01",
	}
	require.NoError(t, db.Create(memberUser).Error)
	_, memberJWT := createAccessTokenTestSession(t, memberUser.Id, "sid-acepay-member")

	const (
		ethAddr       = "0x1111111111111111111111111111111111111111"
		bscAddr       = "0x2222222222222222222222222222222222222222"
		solAddr       = "11111111111111111111111111111111"
		txHash        = "0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		blockHash     = "0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		transferTopic = "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"
	)

	ethUSDCSpec, ok := acepay.LookupTokenSpec(acepay.ChainETH, acepay.TokenUSDC)
	require.True(t, ok)

	var (
		rpcMu        sync.Mutex
		emitLogs     []map[string]any
		blockTimeHex = fmt.Sprintf("0x%x", time.Now().Unix())
	)
	rpcServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		require.NoError(t, common.DecodeJson(r.Body, &req))
		var result any
		switch req.Method {
		case "eth_chainId":
			result = "0x1"
		case "eth_blockNumber":
			result = "0x64"
		case "eth_getLogs":
			rpcMu.Lock()
			logsCopy := append([]map[string]any(nil), emitLogs...)
			rpcMu.Unlock()
			result = logsCopy
		case "eth_getTransactionReceipt":
			result = map[string]string{"status": "0x1"}
		case "eth_getBlockByNumber":
			rpcMu.Lock()
			ts := blockTimeHex
			rpcMu.Unlock()
			result = map[string]string{"timestamp": ts, "hash": blockHash}
		default:
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		body, marshalErr := common.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "result": result})
		require.NoError(t, marshalErr)
		w.Header().Set("Content-Type", "application/json")
		_, writeErr := w.Write(body)
		require.NoError(t, writeErr)
	}))
	defer rpcServer.Close()

	engine := gin.New()
	engine.Use(middleware.RequestId(), middleware.AccessTokenAudit())
	api := engine.Group("/api")
	api.POST("/option/payment_compliance", middleware.RootAuth(), ConfirmPaymentCompliance)
	api.POST("/user/topup", middleware.DisableCache(), middleware.UserAuth(), TopUp)
	aceUser := api.Group("/ace-pay", middleware.DisableCache(), middleware.UserAuth())
	{
		aceUser.GET("/info", GetAcePayInfo)
		aceUser.POST("/crypto/orders", CreateAcePayCryptoOrder)
		aceUser.GET("/crypto/orders", ListUserAcePayCryptoOrders)
		aceUser.GET("/crypto/orders/:trade_no", GetUserAcePayCryptoOrder)
		aceUser.POST("/crypto/orders/:trade_no/cancel", CancelUserAcePayCryptoOrder)
	}
	aceAdmin := api.Group("/ace-pay/admin", middleware.DisableCache())
	{
		aceAdmin.GET("/config", middleware.RootAuth(), GetAcePayAdminConfig)
		aceAdmin.PUT("/config", middleware.RootAuth(), UpdateAcePayAdminConfig)
		aceAdmin.GET("/orders", middleware.AdminAuth(), ListAdminAcePayOrders)
		aceAdmin.POST("/orders/:trade_no/complete", middleware.RootAuth(), AdminCompleteAcePayOrder)
		aceAdmin.POST("/cny/redemptions", middleware.RootAuth(), CreateAcePayCNYRedemptions)
	}

	doJSON := func(method, path, token string, payload any) *httptest.ResponseRecorder {
		var reader io.Reader
		if payload != nil {
			raw, marshalErr := common.Marshal(payload)
			require.NoError(t, marshalErr)
			reader = bytes.NewReader(raw)
		}
		req := httptest.NewRequest(method, path, reader)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec
	}

	// 0. Before compliance confirmation, order creation and CNY batch redemption creation fail closed.
	preComplianceRec := doJSON(http.MethodPost, "/api/ace-pay/crypto/orders", memberJWT, map[string]any{
		"chain":  "ETH",
		"token":  "USDC",
		"amount": 10,
	})
	require.Equal(t, http.StatusOK, preComplianceRec.Code)
	assert.Contains(t, preComplianceRec.Body.String(), `"success":false`)

	preComplianceRedemptionRec := doJSON(http.MethodPost, "/api/ace-pay/admin/cny/redemptions", rootJWT, map[string]any{
		"cny_amount": 100,
		"count":      10,
	})
	require.Equal(t, http.StatusOK, preComplianceRedemptionRec.Code)
	assert.Contains(t, preComplianceRedemptionRec.Body.String(), `"success":false`)
	assert.Contains(t, preComplianceRedemptionRec.Body.String(), "confirm compliance terms")

	// 1. Administrator confirms payment compliance and saves AcePay config (CNY=6.7, 1U=$1, ETH/BSC/SOL addresses).
	complianceRec := doJSON(http.MethodPost, "/api/option/payment_compliance", rootJWT, map[string]any{
		"confirmed": true,
	})
	require.Equal(t, http.StatusOK, complianceRec.Code)
	require.Contains(t, complianceRec.Body.String(), `"success":true`)
	require.True(t, operation_setting.IsPaymentComplianceConfirmed())

	adminCfgReq := acePayAdminConfigPayload{
		Enabled:            true,
		KeepLegacyTopup:    false,
		CNYEnabled:         true,
		CNYExchangeRate:    "6.7",
		CNYShopURL:         "https://shop.example.com/global",
		CNYTiers:           []ace_pay_setting.CNYTier{{CNYAmount: 10}, {CNYAmount: 67, ShopURL: "https://shop.example.com/67"}, {CNYAmount: 100}},
		CryptoEnabled:      true,
		CryptoUSDRate:      "1",
		CryptoCreditTail:   true,
		CryptoMinAmount:    1,
		CryptoMaxAmount:    1000,
		CryptoPresets:      []int{5, 10, 20, 50},
		OrderExpireSeconds: 1800,
		ETHEnabled:         true,
		ETHAddress:         ethAddr,
		ETHRPCURL:          rpcServer.URL,
		ETHConfirmations:   6,
		BSCEnabled:         true,
		BSCAddress:         bscAddr,
		BSCConfirmations:   15,
		SOLEnabled:         true,
		SOLAddress:         solAddr,
	}
	saveCfgRec := doJSON(http.MethodPut, "/api/ace-pay/admin/config", rootJWT, adminCfgReq)
	require.Equal(t, http.StatusOK, saveCfgRec.Code)
	var savedCfgResp struct {
		Success bool                     `json:"success"`
		Data    acePayAdminConfigPayload `json:"data"`
	}
	require.NoError(t, common.Unmarshal(saveCfgRec.Body.Bytes(), &savedCfgResp))
	require.True(t, savedCfgResp.Success)
	assert.Empty(t, savedCfgResp.Data.ETHRPCURL, "secret custom RPC URL must never be echoed back")
	assert.True(t, savedCfgResp.Data.ETHRPCConfigured)
	assert.True(t, savedCfgResp.Data.ComplianceConfirmed)

	// 2. User fetches GET /api/ace-pay/info and receives accurate tiers, rates, and 3 enabled chains.
	infoRec := doJSON(http.MethodGet, "/api/ace-pay/info", memberJWT, nil)
	require.Equal(t, http.StatusOK, infoRec.Code)
	var infoResp struct {
		Success bool               `json:"success"`
		Data    acePayInfoResponse `json:"data"`
	}
	require.NoError(t, common.Unmarshal(infoRec.Body.Bytes(), &infoResp))
	require.True(t, infoResp.Success)
	assert.True(t, infoResp.Data.Enabled)
	assert.True(t, infoResp.Data.ComplianceConfirmed)
	assert.Equal(t, float64(500000), infoResp.Data.QuotaPerUnit)
	assert.Equal(t, "6.7", infoResp.Data.CNY.ExchangeRate)
	assert.True(t, infoResp.Data.CNY.Enabled)
	assert.True(t, infoResp.Data.CNY.EnableRedemption)
	require.Len(t, infoResp.Data.CNY.Tiers, 3)
	assert.Equal(t, "1.49", infoResp.Data.CNY.Tiers[0].EstimatedUSD)
	assert.Equal(t, "https://shop.example.com/global", infoResp.Data.CNY.Tiers[0].TargetURL)
	assert.Equal(t, "10.00", infoResp.Data.CNY.Tiers[1].EstimatedUSD)
	assert.Equal(t, 5_000_000, infoResp.Data.CNY.Tiers[1].EstimatedQuota)
	assert.Equal(t, "https://shop.example.com/67", infoResp.Data.CNY.Tiers[1].TargetURL)
	assert.Equal(t, "1", infoResp.Data.Crypto.USDRate)
	require.Len(t, infoResp.Data.Crypto.Chains, 3)
	for _, chainInfo := range infoResp.Data.Crypto.Chains {
		assert.True(t, chainInfo.Enabled, "chain %s should be enabled", chainInfo.Chain)
	}

	// 3. User creates orders via POST /api/ace-pay/crypto/orders with unique 4-decimal identification tails.
	createOrder := func(amount any) model.AcePayOrder {
		rec := doJSON(http.MethodPost, "/api/ace-pay/crypto/orders", memberJWT, map[string]any{
			"chain":  "ETH",
			"token":  "USDC",
			"amount": amount,
		})
		require.Equal(t, http.StatusOK, rec.Code)
		var resp struct {
			Success bool              `json:"success"`
			Message string            `json:"message"`
			Data    model.AcePayOrder `json:"data"`
		}
		require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &resp), rec.Body.String())
		require.True(t, resp.Success, resp.Message)
		return resp.Data
	}
	order1 := createOrder(10)
	order2 := createOrder("10")
	assert.Regexp(t, regexp.MustCompile(`^\d{4}$`), order1.TailSuffix)
	assert.Regexp(t, regexp.MustCompile(`^10\.\d{4}$`), order1.PayAmount)
	assert.Regexp(t, regexp.MustCompile(`^10\.\d{4}$`), order2.PayAmount)
	assert.NotEqual(t, order1.TailSuffix, order2.TailSuffix)
	assert.NotEqual(t, order1.PayAmount, order2.PayAmount)
	assert.Equal(t, model.AcePayOrderStatusPending, order1.Status)
	assert.Equal(t, ethAddr, order1.ToAddress)

	// 4. Simulate confirmed on-chain ERC-20 transfer and run PollOnce settlement.
	payDec, err := decimal.NewFromString(order1.PayAmount)
	require.NoError(t, err)
	rawMicro := payDec.Shift(6).IntPart()
	rawBig := big.NewInt(rawMicro)
	hexAmount := fmt.Sprintf("%064x", rawBig)
	recipientTopic := "0x" + strings.Repeat("0", 24) + ethAddr[2:]
	senderTopic := "0x" + strings.Repeat("0", 24) + strings.Repeat("3", 40)

	rpcMu.Lock()
	blockTimeHex = fmt.Sprintf("0x%x", order1.CreatedAt+5)
	emitLogs = []map[string]any{{
		"address":         ethUSDCSpec.Contract,
		"topics":          []string{transferTopic, senderTopic, recipientTopic},
		"data":            "0x" + hexAmount,
		"blockNumber":     "0x5e", // block 94 <= safeHead 95 (100 - 6 + 1)
		"blockHash":       blockHash,
		"transactionHash": txHash,
		"logIndex":        "0x0",
		"removed":         false,
	}}
	rpcMu.Unlock()

	pollSummary, err := acepay.PollOnce(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, pollSummary["chains_scanned"])

	// 5. User queries GET /api/ace-pay/crypto/orders/:trade_no -> status is success & Quota increased once.
	getOrderRec := doJSON(http.MethodGet, "/api/ace-pay/crypto/orders/"+order1.TradeNo, memberJWT, nil)
	require.Equal(t, http.StatusOK, getOrderRec.Code)
	var detailResp struct {
		Success bool              `json:"success"`
		Data    model.AcePayOrder `json:"data"`
	}
	require.NoError(t, common.Unmarshal(getOrderRec.Body.Bytes(), &detailResp))
	require.True(t, detailResp.Success)
	assert.Equal(t, model.AcePayOrderStatusSuccess, detailResp.Data.Status)
	assert.Equal(t, txHash, detailResp.Data.TxHash)

	expectedQuotaAfterCrypto := initialQuota + order1.CreditQuota
	var reloadedUser model.User
	require.NoError(t, db.First(&reloadedUser, memberUser.Id).Error)
	assert.Equal(t, expectedQuotaAfterCrypto, reloadedUser.Quota)

	// Replay protection: re-scanning the same block / re-delivering the same chain event does not credit twice.
	_, err = acepay.PollOnce(context.Background())
	require.NoError(t, err)
	matched, alreadyDone, err := model.SettleAcePayChainTransfer(model.AcePayChainTransfer{
		Chain:       acepay.ChainETH,
		Token:       acepay.TokenUSDC,
		Contract:    ethUSDCSpec.Contract,
		ToAddress:   ethAddr,
		FromAddress: "0x" + strings.Repeat("3", 40),
		AmountRaw:   rawBig.String(),
		TxHash:      txHash,
		EventKey:    txHash + "#0",
		BlockNumber: 94,
		BlockTime:   order1.CreatedAt + 5,
	})
	require.NoError(t, err)
	assert.True(t, matched)
	assert.True(t, alreadyDone)
	require.NoError(t, db.First(&reloadedUser, memberUser.Id).Error)
	assert.Equal(t, expectedQuotaAfterCrypto, reloadedUser.Quota)

	// Cancel order2 and verify root manual completion records the localized audit template cleanly.
	cancelRec := doJSON(http.MethodPost, "/api/ace-pay/crypto/orders/"+order2.TradeNo+"/cancel", memberJWT, nil)
	require.Equal(t, http.StatusOK, cancelRec.Code)
	require.Contains(t, cancelRec.Body.String(), `"status":"cancelled"`)

	manualRec := doJSON(http.MethodPost, "/api/ace-pay/admin/orders/"+order2.TradeNo+"/complete", rootJWT, map[string]any{
		"tx_hash": "0xcccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
		"note":    "verified late transfer",
	})
	require.Equal(t, http.StatusOK, manualRec.Code)
	require.Contains(t, manualRec.Body.String(), `"status":"manual"`)

	var manualAudit model.AuditLog
	require.NoError(t, db.Where("action = ?", "ace_pay.order.complete").Last(&manualAudit).Error)
	assert.Contains(t, manualAudit.Content, "Manually completed AcePay order "+order2.TradeNo)

	expectedQuotaAfterManual := expectedQuotaAfterCrypto + order2.CreditQuota
	require.NoError(t, db.First(&reloadedUser, memberUser.Id).Error)
	assert.Equal(t, expectedQuotaAfterManual, reloadedUser.Quota)

	// 6. User redeems a CNY card-shop redemption code via POST /api/user/topup on the same page.
	const redemptionQuota = 500_000
	const redemptionKey = "acepaye2eredemptioncode123456789"
	require.NoError(t, db.Create(&model.Redemption{
		UserId: rootUser.Id,
		Key:    redemptionKey,
		Name:   "AcePay CNY Tier",
		Quota:  redemptionQuota,
		Status: common.RedemptionCodeStatusEnabled,
	}).Error)

	topupRec := doJSON(http.MethodPost, "/api/user/topup", memberJWT, map[string]any{
		"key": redemptionKey,
	})
	require.Equal(t, http.StatusOK, topupRec.Code)
	var topupResp struct {
		Success bool `json:"success"`
		Data    int  `json:"data"`
	}
	require.NoError(t, common.Unmarshal(topupRec.Body.Bytes(), &topupResp))
	require.True(t, topupResp.Success)
	assert.Equal(t, redemptionQuota, topupResp.Data)

	require.NoError(t, db.First(&reloadedUser, memberUser.Id).Error)
	assert.Equal(t, expectedQuotaAfterManual+redemptionQuota, reloadedUser.Quota)

	// Re-using the same redemption code is rejected and never double-credits.
	dupTopupRec := doJSON(http.MethodPost, "/api/user/topup", memberJWT, map[string]any{
		"key": redemptionKey,
	})
	require.Equal(t, http.StatusOK, dupTopupRec.Code)
	assert.Contains(t, dupTopupRec.Body.String(), `"success":false`)
	require.NoError(t, db.First(&reloadedUser, memberUser.Id).Error)
	quotaBeforeBatchTest := expectedQuotaAfterManual + redemptionQuota
	assert.Equal(t, quotaBeforeBatchTest, reloadedUser.Quota)

	// 7. Root administrator batch-generates 1,200 CNY tier redemption codes in one transaction
	// and verifies boundaries (>5000, invalid CNY/rate/name, non-root rejection), audit hygiene, and /api/user/topup settlement.
	nonRootBatchRec := doJSON(http.MethodPost, "/api/ace-pay/admin/cny/redemptions", memberJWT, map[string]any{
		"cny_amount": 100,
		"count":      1,
	})
	assert.NotContains(t, nonRootBatchRec.Body.String(), `"success":true`)

	invalidBatchCases := []struct {
		name        string
		payload     map[string]any
		wantContain string
	}{
		{
			name:        "count exceeds 5000",
			payload:     map[string]any{"cny_amount": 100, "count": 5001},
			wantContain: "Redemption batch count must be between 1 and 5000",
		},
		{
			name:        "count zero",
			payload:     map[string]any{"cny_amount": 100, "count": 0},
			wantContain: "Redemption batch count must be between 1 and 5000",
		},
		{
			name:        "cny_amount exceeds 1000000",
			payload:     map[string]any{"cny_amount": 1_000_001, "count": 1},
			wantContain: "CNY amount must be between 1 and 1000000",
		},
		{
			name:        "invalid exchange rate",
			payload:     map[string]any{"cny_amount": 100, "count": 1, "exchange_rate": "0"},
			wantContain: "Exchange rate must be a positive number",
		},
		{
			name:        "tiny exchange rate overflows wallet quota limit",
			payload:     map[string]any{"cny_amount": 1_000_000, "count": 1, "exchange_rate": "0.0000000001"},
			wantContain: "Top-up quota limit exceeded",
		},
		{
			name:        "name longer than 20 runes",
			payload:     map[string]any{"cny_amount": 100, "count": 1, "name": "123456789012345678901"},
			wantContain: "Redemption code name length must be between 1-20",
		},
	}
	for _, tc := range invalidBatchCases {
		rec := doJSON(http.MethodPost, "/api/ace-pay/admin/cny/redemptions", rootJWT, tc.payload)
		require.Equal(t, http.StatusOK, rec.Code, tc.name)
		assert.Contains(t, rec.Body.String(), `"success":false`, tc.name)
		assert.Contains(t, rec.Body.String(), tc.wantContain, tc.name)
	}

	const batchCount = 1200
	batchRec := doJSON(http.MethodPost, "/api/ace-pay/admin/cny/redemptions", rootJWT, map[string]any{
		"cny_amount":    100,
		"count":         batchCount,
		"exchange_rate": "",
		"name":          "",
	})
	require.Equal(t, http.StatusOK, batchRec.Code)
	var batchResp struct {
		Success bool                                 `json:"success"`
		Message string                               `json:"message"`
		Data    model.AcePayCNYRedemptionBatchResult `json:"data"`
	}
	require.NoError(t, common.Unmarshal(batchRec.Body.Bytes(), &batchResp), batchRec.Body.String())
	require.True(t, batchResp.Success, batchResp.Message)
	assert.Equal(t, "AcePay-CNY100", batchResp.Data.Name)
	assert.Equal(t, 100, batchResp.Data.CNYAmount)
	assert.Equal(t, "6.7", batchResp.Data.ExchangeRate)
	assert.Equal(t, "14.93", batchResp.Data.EstimatedUSD)
	assert.Equal(t, 7_462_687, batchResp.Data.Quota)
	assert.Equal(t, infoResp.Data.CNY.Tiers[2].EstimatedQuota, batchResp.Data.Quota)
	assert.Equal(t, batchCount, batchResp.Data.Count)
	require.Len(t, batchResp.Data.Keys, batchCount)

	var storedBatch []model.Redemption
	require.NoError(t, db.Where("name = ?", "AcePay-CNY100").Order("id asc").Find(&storedBatch).Error)
	require.Len(t, storedBatch, batchCount)
	seenKeys := make(map[string]struct{}, batchCount)
	hexKeyPattern := regexp.MustCompile(`^[0-9a-f]{32}$`)
	for i, key := range batchResp.Data.Keys {
		require.Regexp(t, hexKeyPattern, key)
		_, dup := seenKeys[key]
		require.False(t, dup, "duplicate generated redemption key at index %d", i)
		seenKeys[key] = struct{}{}
		assert.Equal(t, key, storedBatch[i].Key)
		assert.Equal(t, rootUser.Id, storedBatch[i].UserId)
		assert.Equal(t, common.RedemptionCodeStatusEnabled, storedBatch[i].Status)
		assert.Equal(t, batchResp.Data.Quota, storedBatch[i].Quota)
		assert.Equal(t, int64(0), storedBatch[i].ExpiredTime)
	}

	var batchAudit model.AuditLog
	require.NoError(t, db.Where("action = ?", "redemption.create").Last(&batchAudit).Error)
	assert.Contains(t, batchAudit.Content, "Created 1200 redemption codes named AcePay-CNY100")
	auditRaw, err := common.Marshal(batchAudit)
	require.NoError(t, err)
	assert.NotContains(t, string(auditRaw), batchResp.Data.Keys[0], "audit log must never expose plaintext redemption keys")

	// Redeem codes across CreateInBatches(..., 200) chunk boundaries via POST /api/user/topup.
	sampleIndices := []int{0, 200, batchCount - 1}
	for _, idx := range sampleIndices {
		rec := doJSON(http.MethodPost, "/api/user/topup", memberJWT, map[string]any{
			"key": batchResp.Data.Keys[idx],
		})
		require.Equal(t, http.StatusOK, rec.Code)
		var redeemResp struct {
			Success bool `json:"success"`
			Data    int  `json:"data"`
		}
		require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &redeemResp), rec.Body.String())
		require.True(t, redeemResp.Success)
		assert.Equal(t, batchResp.Data.Quota, redeemResp.Data)
	}
	require.NoError(t, db.First(&reloadedUser, memberUser.Id).Error)
	assert.Equal(t, quotaBeforeBatchTest+len(sampleIndices)*batchResp.Data.Quota, reloadedUser.Quota)
}
