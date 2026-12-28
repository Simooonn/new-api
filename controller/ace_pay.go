package controller

import (
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service/acepay"
	"github.com/QuantumNous/new-api/setting/ace_pay_setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

type acePayCNYTierView struct {
	CNYAmount      int    `json:"cny_amount"`
	EstimatedUSD   string `json:"estimated_usd"`
	EstimatedQuota int    `json:"estimated_quota"`
	TargetURL      string `json:"target_url"`
}

type acePayCNYInfoView struct {
	Enabled          bool                `json:"enabled"`
	ExchangeRate     string              `json:"exchange_rate"`
	ShopURL          string              `json:"shop_url"`
	EnableRedemption bool                `json:"enable_redemption"`
	Tiers            []acePayCNYTierView `json:"tiers"`
}

type acePayChainInfoView struct {
	Chain         string   `json:"chain"`
	Name          string   `json:"name"`
	Tokens        []string `json:"tokens"`
	Confirmations int      `json:"confirmations"`
	Enabled       bool     `json:"enabled"`
}

type acePayCryptoInfoView struct {
	Enabled            bool                  `json:"enabled"`
	USDRate            string                `json:"usd_rate"`
	CreditTail         bool                  `json:"credit_tail"`
	MinAmount          int                   `json:"min_amount"`
	MaxAmount          int                   `json:"max_amount"`
	Presets            []int                 `json:"presets"`
	OrderExpireSeconds int                   `json:"order_expire_seconds"`
	Tokens             []string              `json:"tokens"`
	Chains             []acePayChainInfoView `json:"chains"`
}

type acePayInfoResponse struct {
	Enabled             bool                 `json:"enabled"`
	KeepLegacyTopup     bool                 `json:"keep_legacy_topup"`
	ComplianceConfirmed bool                 `json:"compliance_confirmed"`
	QuotaPerUnit        float64              `json:"quota_per_unit"`
	CNY                 acePayCNYInfoView    `json:"cny"`
	Crypto              acePayCryptoInfoView `json:"crypto"`
}

type createAcePayCryptoOrderRequest struct {
	Token  string            `json:"token"`
	Chain  string            `json:"chain"`
	Amount common.RawMessage `json:"amount"`
}

type acePayAdminConfigPayload struct {
	Enabled             bool                      `json:"enabled"`
	KeepLegacyTopup     bool                      `json:"keep_legacy_topup"`
	ComplianceConfirmed bool                      `json:"compliance_confirmed"`
	CNYEnabled          bool                      `json:"cny_enabled"`
	CNYExchangeRate     string                    `json:"cny_exchange_rate"`
	CNYShopURL          string                    `json:"cny_shop_url"`
	CNYTiers            []ace_pay_setting.CNYTier `json:"cny_tiers"`
	CryptoEnabled       bool                      `json:"crypto_enabled"`
	CryptoUSDRate       string                    `json:"crypto_usd_rate"`
	CryptoCreditTail    bool                      `json:"crypto_credit_tail"`
	CryptoMinAmount     int                       `json:"crypto_min_amount"`
	CryptoMaxAmount     int                       `json:"crypto_max_amount"`
	CryptoPresets       []int                     `json:"crypto_presets"`
	OrderExpireSeconds  int                       `json:"order_expire_seconds"`
	ETHEnabled          bool                      `json:"eth_enabled"`
	ETHAddress          string                    `json:"eth_address"`
	ETHRPCURL           string                    `json:"eth_rpc_url"`
	ETHRPCConfigured    bool                      `json:"eth_rpc_configured"`
	ClearETHRPC         bool                      `json:"clear_eth_rpc,omitempty"`
	ETHConfirmations    int                       `json:"eth_confirmations"`
	BSCEnabled          bool                      `json:"bsc_enabled"`
	BSCAddress          string                    `json:"bsc_address"`
	BSCRPCURL           string                    `json:"bsc_rpc_url"`
	BSCRPCConfigured    bool                      `json:"bsc_rpc_configured"`
	ClearBSCRPC         bool                      `json:"clear_bsc_rpc,omitempty"`
	BSCConfirmations    int                       `json:"bsc_confirmations"`
	SOLEnabled          bool                      `json:"sol_enabled"`
	SOLAddress          string                    `json:"sol_address"`
	SOLRPCURL           string                    `json:"sol_rpc_url"`
	SOLRPCConfigured    bool                      `json:"sol_rpc_configured"`
	ClearSOLRPC         bool                      `json:"clear_sol_rpc,omitempty"`
}

type acePayManualCompleteRequest struct {
	TxHash string `json:"tx_hash"`
	Note   string `json:"note"`
}

type acePayCreateCNYRedemptionsRequest struct {
	CNYAmount    int    `json:"cny_amount"`
	Count        int    `json:"count"`
	ExchangeRate string `json:"exchange_rate"`
	Name         string `json:"name"`
}

func validateOptionalHTTPURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", common.NewMessage("Please enter a valid http:// or https:// URL")
	}
	return trimmed, nil
}

func sanitizeOptionalHTTPURL(raw string) string {
	cleaned, err := validateOptionalHTTPURL(raw)
	if err != nil {
		return ""
	}
	return cleaned
}

func GetAcePayInfo(c *gin.Context) {
	complianceConfirmed := operation_setting.IsPaymentComplianceConfirmed()
	cfg := ace_pay_setting.GetSnapshot()

	cnyRateDec, err := decimal.NewFromString(cfg.CNYExchangeRate)
	if err != nil || !cnyRateDec.IsPositive() {
		cnyRateDec = decimal.RequireFromString(ace_pay_setting.DefaultCNYExchangeRate)
	}
	qpu := common.QuotaPerUnit
	qpuValid := qpu > 0 && !math.IsNaN(qpu) && !math.IsInf(qpu, 0)

	globalShopURL := sanitizeOptionalHTTPURL(cfg.CNYShopURL)
	tiers := make([]acePayCNYTierView, 0, len(cfg.CNYTiers))
	for _, tier := range cfg.CNYTiers {
		if tier.CNYAmount <= 0 {
			continue
		}
		usdDec := decimal.NewFromInt(int64(tier.CNYAmount)).Div(cnyRateDec)
		estQuota := 0
		if qpuValid {
			if q, qErr := common.WalletQuotaFromDecimalStrict(usdDec.Mul(decimal.NewFromFloat(qpu))); qErr == nil && q > 0 {
				estQuota = q
			}
		}
		targetURL := sanitizeOptionalHTTPURL(tier.ShopURL)
		if targetURL == "" {
			targetURL = globalShopURL
		}
		tiers = append(tiers, acePayCNYTierView{
			CNYAmount:      tier.CNYAmount,
			EstimatedUSD:   usdDec.Round(2).StringFixed(2),
			EstimatedQuota: estQuota,
			TargetURL:      targetURL,
		})
	}

	enabled := complianceConfirmed && cfg.Enabled
	cryptoActive := enabled && cfg.CryptoEnabled
	_, ethErr := acepay.ValidateChainAddress(acepay.ChainETH, cfg.ETHAddress)
	_, bscErr := acepay.ValidateChainAddress(acepay.ChainBSC, cfg.BSCAddress)
	_, solErr := acepay.ValidateChainAddress(acepay.ChainSOL, cfg.SOLAddress)

	supportedTokens := []string{acepay.TokenUSDC, acepay.TokenUSDT}
	chains := []acePayChainInfoView{
		{
			Chain:         acepay.ChainETH,
			Name:          "Ethereum",
			Tokens:        supportedTokens,
			Confirmations: cfg.ETHConfirmations,
			Enabled:       cryptoActive && cfg.ETHEnabled && ethErr == nil,
		},
		{
			Chain:         acepay.ChainBSC,
			Name:          "BNB Smart Chain",
			Tokens:        supportedTokens,
			Confirmations: cfg.BSCConfirmations,
			Enabled:       cryptoActive && cfg.BSCEnabled && bscErr == nil,
		},
		{
			Chain:         acepay.ChainSOL,
			Name:          "Solana",
			Tokens:        supportedTokens,
			Confirmations: 1,
			Enabled:       cryptoActive && cfg.SOLEnabled && solErr == nil,
		},
	}

	resp := acePayInfoResponse{
		Enabled:             enabled,
		KeepLegacyTopup:     cfg.KeepLegacyTopup,
		ComplianceConfirmed: complianceConfirmed,
		QuotaPerUnit:        qpu,
		CNY: acePayCNYInfoView{
			Enabled:          enabled && cfg.CNYEnabled,
			ExchangeRate:     cfg.CNYExchangeRate,
			ShopURL:          globalShopURL,
			EnableRedemption: complianceConfirmed,
			Tiers:            tiers,
		},
		Crypto: acePayCryptoInfoView{
			Enabled:            cryptoActive,
			USDRate:            cfg.CryptoUSDRate,
			CreditTail:         cfg.CryptoCreditTail,
			MinAmount:          cfg.CryptoMinAmount,
			MaxAmount:          cfg.CryptoMaxAmount,
			Presets:            cfg.CryptoPresets,
			OrderExpireSeconds: cfg.OrderExpireSeconds,
			Tokens:             supportedTokens,
			Chains:             chains,
		},
	}
	common.ApiSuccess(c, resp)
}

func parsePositiveWholeAmount(raw common.RawMessage) (int64, error) {
	text := strings.TrimSpace(common.JsonRawMessageToString(raw))
	if text == "" {
		return 0, common.NewMessage("Invalid top-up amount")
	}
	for i := range len(text) {
		if text[i] < '0' || text[i] > '9' {
			return 0, common.NewMessage("Payment amount must be a positive integer")
		}
	}
	v, err := strconv.ParseInt(text, 10, 64)
	if err != nil || v <= 0 {
		return 0, common.NewMessage("Invalid top-up amount")
	}
	return v, nil
}

func CreateAcePayCryptoOrder(c *gin.Context) {
	if !operation_setting.IsPaymentComplianceConfirmed() {
		common.ApiError(c, model.ErrAcePayComplianceRequired)
		return
	}
	cfg := ace_pay_setting.GetSnapshot()
	if !cfg.Enabled || !cfg.CryptoEnabled {
		common.ApiErrorT(c, "AcePay is not enabled")
		return
	}

	var req createAcePayCryptoOrderRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	spec, ok := acepay.LookupTokenSpec(req.Chain, req.Token)
	if !ok {
		common.ApiErrorT(c, "Unsupported payment token or transfer network")
		return
	}

	var chainEnabled bool
	var rawAddr string
	switch spec.Chain {
	case acepay.ChainETH:
		chainEnabled, rawAddr = cfg.ETHEnabled, cfg.ETHAddress
	case acepay.ChainBSC:
		chainEnabled, rawAddr = cfg.BSCEnabled, cfg.BSCAddress
	case acepay.ChainSOL:
		chainEnabled, rawAddr = cfg.SOLEnabled, cfg.SOLAddress
	}
	if !chainEnabled {
		common.ApiErrorT(c, "Selected transfer network is currently disabled")
		return
	}
	toAddress, err := acepay.ValidateChainAddress(spec.Chain, rawAddr)
	if err != nil {
		common.ApiErrorT(c, "Selected network or receiving address is not configured")
		return
	}

	baseUnits, err := parsePositiveWholeAmount(req.Amount)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if baseUnits < int64(cfg.CryptoMinAmount) || baseUnits > int64(cfg.CryptoMaxAmount) {
		common.ApiErrorT(c, "Payment amount must be between {{min}} and {{max}}", map[string]any{
			"min": cfg.CryptoMinAmount,
			"max": cfg.CryptoMaxAmount,
		})
		return
	}

	order, err := model.CreateAcePayCryptoOrder(model.CreateAcePayOrderParams{
		UserId:             c.GetInt("id"),
		Chain:              spec.Chain,
		ChainName:          spec.ChainName,
		Token:              spec.Token,
		TokenContract:      spec.Contract,
		TokenDecimals:      spec.Decimals,
		ToAddress:          toAddress,
		BaseUnits:          baseUnits,
		ExchangeRate:       cfg.CryptoUSDRate,
		CreditTail:         cfg.CryptoCreditTail,
		OrderExpireSeconds: cfg.OrderExpireSeconds,
		RawAmountBuilder:   acepay.MicroToRawAmount,
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, order)
}

func ListUserAcePayCryptoOrders(c *gin.Context) {
	userId := c.GetInt("id")
	pageInfo := common.GetPageQuery(c)
	status := c.Query("status")

	orders, total, err := model.ListUserAcePayOrders(userId, status, pageInfo.GetStartIdx(), pageInfo.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(orders)
	common.ApiSuccess(c, pageInfo)
}

func GetUserAcePayCryptoOrder(c *gin.Context) {
	userId := c.GetInt("id")
	tradeNo := c.Param("trade_no")
	order, err := model.GetUserAcePayOrderByTradeNo(userId, tradeNo)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, order)
}

func CancelUserAcePayCryptoOrder(c *gin.Context) {
	userId := c.GetInt("id")
	tradeNo := strings.TrimSpace(c.Param("trade_no"))
	if tradeNo == "" {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	LockOrder("acepay:" + tradeNo)
	defer UnlockOrder("acepay:" + tradeNo)

	order, err := model.CancelAcePayOrder(userId, tradeNo)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, order)
}

func buildAcePayAdminConfigView() acePayAdminConfigPayload {
	snap, customRPCs := ace_pay_setting.GetSnapshotAndCustomRPCs()
	return acePayAdminConfigPayload{
		Enabled:             snap.Enabled,
		KeepLegacyTopup:     snap.KeepLegacyTopup,
		ComplianceConfirmed: operation_setting.IsPaymentComplianceConfirmed(),
		CNYEnabled:          snap.CNYEnabled,
		CNYExchangeRate:     snap.CNYExchangeRate,
		CNYShopURL:          snap.CNYShopURL,
		CNYTiers:            snap.CNYTiers,
		CryptoEnabled:       snap.CryptoEnabled,
		CryptoUSDRate:       snap.CryptoUSDRate,
		CryptoCreditTail:    snap.CryptoCreditTail,
		CryptoMinAmount:     snap.CryptoMinAmount,
		CryptoMaxAmount:     snap.CryptoMaxAmount,
		CryptoPresets:       snap.CryptoPresets,
		OrderExpireSeconds:  snap.OrderExpireSeconds,
		ETHEnabled:          snap.ETHEnabled,
		ETHAddress:          snap.ETHAddress,
		ETHRPCURL:           "",
		ETHRPCConfigured:    customRPCs.ETH != "",
		ETHConfirmations:    snap.ETHConfirmations,
		BSCEnabled:          snap.BSCEnabled,
		BSCAddress:          snap.BSCAddress,
		BSCRPCURL:           "",
		BSCRPCConfigured:    customRPCs.BSC != "",
		BSCConfirmations:    snap.BSCConfirmations,
		SOLEnabled:          snap.SOLEnabled,
		SOLAddress:          snap.SOLAddress,
		SOLRPCURL:           "",
		SOLRPCConfigured:    customRPCs.SOL != "",
	}
}

func GetAcePayAdminConfig(c *gin.Context) {
	common.ApiSuccess(c, buildAcePayAdminConfigView())
}

func validatePositiveRate(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", common.NewMessage("Exchange rate must be a positive number")
	}
	d, err := decimal.NewFromString(trimmed)
	if err != nil || !d.IsPositive() || d.GreaterThan(decimal.NewFromInt(1_000_000)) {
		return "", common.NewMessage("Exchange rate must be a positive number")
	}
	return trimmed, nil
}

func resolveCustomRPCUpdate(currentValue, inputURL string, clearFlag bool) (string, error) {
	trimmed := strings.TrimSpace(inputURL)
	if clearFlag && trimmed == "" {
		return "", nil
	}
	if trimmed == "" {
		return currentValue, nil
	}
	return validateOptionalHTTPURL(trimmed)
}

func UpdateAcePayAdminConfig(c *gin.Context) {
	var req acePayAdminConfigPayload
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}

	cnyRate, err := validatePositiveRate(req.CNYExchangeRate)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	cryptoRate, err := validatePositiveRate(req.CryptoUSDRate)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	cnyShopURL, err := validateOptionalHTTPURL(req.CNYShopURL)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	if len(req.CNYTiers) > 24 {
		common.ApiErrorT(c, "Cannot configure more than 24 CNY tiers")
		return
	}
	seenTiers := make(map[int]bool, len(req.CNYTiers))
	cleanedTiers := make([]ace_pay_setting.CNYTier, 0, len(req.CNYTiers))
	for _, tier := range req.CNYTiers {
		if tier.CNYAmount <= 0 || tier.CNYAmount > 1_000_000 {
			common.ApiErrorT(c, "Tier amount must be a positive integer")
			return
		}
		if seenTiers[tier.CNYAmount] {
			common.ApiErrorT(c, "Duplicate CNY tier amount")
			return
		}
		seenTiers[tier.CNYAmount] = true
		tierShopURL, urlErr := validateOptionalHTTPURL(tier.ShopURL)
		if urlErr != nil {
			common.ApiError(c, urlErr)
			return
		}
		cleanedTiers = append(cleanedTiers, ace_pay_setting.CNYTier{
			CNYAmount: tier.CNYAmount,
			ShopURL:   tierShopURL,
		})
	}

	if req.CryptoMinAmount < 1 {
		common.ApiErrorT(c, "Minimum amount must be at least 1")
		return
	}
	if req.CryptoMaxAmount < req.CryptoMinAmount || req.CryptoMaxAmount > 1_000_000 {
		common.ApiErrorT(c, "Maximum amount must be greater than or equal to minimum amount")
		return
	}

	cleanedPresets := make([]int, 0, len(req.CryptoPresets))
	for _, preset := range req.CryptoPresets {
		if preset <= 0 || preset > 1_000_000 {
			common.ApiErrorT(c, "Preset amount must be a positive integer")
			return
		}
		if !slices.Contains(cleanedPresets, preset) {
			cleanedPresets = append(cleanedPresets, preset)
		}
	}
	if len(cleanedPresets) == 0 {
		cleanedPresets = ace_pay_setting.DefaultCryptoPresets()
	} else {
		slices.Sort(cleanedPresets)
	}

	if req.OrderExpireSeconds < 60 || req.OrderExpireSeconds > 86400 {
		common.ApiErrorT(c, "Order expiration must be between 60 and 86400 seconds")
		return
	}
	if req.ETHConfirmations < 1 || req.ETHConfirmations > 200 || req.BSCConfirmations < 1 || req.BSCConfirmations > 200 {
		common.ApiErrorT(c, "Block confirmations must be between 1 and 200")
		return
	}

	ethAddress := strings.TrimSpace(req.ETHAddress)
	if req.ETHEnabled && ethAddress == "" {
		common.ApiErrorT(c, "Receiving address is required when Ethereum is enabled")
		return
	}
	if ethAddress != "" {
		normalized, addrErr := acepay.ValidateChainAddress(acepay.ChainETH, ethAddress)
		if addrErr != nil {
			common.ApiErrorT(c, "Invalid EVM address format (expected 0x followed by 40 hex characters)")
			return
		}
		ethAddress = normalized
	}

	bscAddress := strings.TrimSpace(req.BSCAddress)
	if req.BSCEnabled && bscAddress == "" {
		common.ApiErrorT(c, "Receiving address is required when BNB Smart Chain is enabled")
		return
	}
	if bscAddress != "" {
		normalized, addrErr := acepay.ValidateChainAddress(acepay.ChainBSC, bscAddress)
		if addrErr != nil {
			common.ApiErrorT(c, "Invalid EVM address format (expected 0x followed by 40 hex characters)")
			return
		}
		bscAddress = normalized
	}

	solAddress := strings.TrimSpace(req.SOLAddress)
	if req.SOLEnabled && solAddress == "" {
		common.ApiErrorT(c, "Receiving address is required when Solana is enabled")
		return
	}
	if solAddress != "" {
		normalized, addrErr := acepay.ValidateChainAddress(acepay.ChainSOL, solAddress)
		if addrErr != nil {
			common.ApiErrorT(c, "Invalid Solana Base58 wallet address")
			return
		}
		solAddress = normalized
	}

	_, currentCustomRPCs := ace_pay_setting.GetSnapshotAndCustomRPCs()
	nextETHRPC, err := resolveCustomRPCUpdate(currentCustomRPCs.ETH, req.ETHRPCURL, req.ClearETHRPC)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	nextBSCRPC, err := resolveCustomRPCUpdate(currentCustomRPCs.BSC, req.BSCRPCURL, req.ClearBSCRPC)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	nextSOLRPC, err := resolveCustomRPCUpdate(currentCustomRPCs.SOL, req.SOLRPCURL, req.ClearSOLRPC)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	nextSnap := ace_pay_setting.Snapshot{
		Enabled:            req.Enabled,
		KeepLegacyTopup:    req.KeepLegacyTopup,
		CNYEnabled:         req.CNYEnabled,
		CNYExchangeRate:    cnyRate,
		CNYShopURL:         cnyShopURL,
		CNYTiers:           cleanedTiers,
		CryptoEnabled:      req.CryptoEnabled,
		CryptoUSDRate:      cryptoRate,
		CryptoCreditTail:   req.CryptoCreditTail,
		CryptoMinAmount:    req.CryptoMinAmount,
		CryptoMaxAmount:    req.CryptoMaxAmount,
		CryptoPresets:      cleanedPresets,
		OrderExpireSeconds: req.OrderExpireSeconds,
		ETHEnabled:         req.ETHEnabled,
		ETHAddress:         ethAddress,
		ETHConfirmations:   req.ETHConfirmations,
		BSCEnabled:         req.BSCEnabled,
		BSCAddress:         bscAddress,
		BSCConfirmations:   req.BSCConfirmations,
		SOLEnabled:         req.SOLEnabled,
		SOLAddress:         solAddress,
	}
	nextCustomRPCs := ace_pay_setting.CustomRPCURLs{
		ETH: nextETHRPC,
		BSC: nextBSCRPC,
		SOL: nextSOLRPC,
	}
	if err := ace_pay_setting.SaveSnapshotWithCustomRPCs(nextSnap, nextCustomRPCs); err != nil {
		common.ApiError(c, err)
		return
	}

	recordManageAudit(c, "option.update", map[string]any{
		"key":                "ace_pay",
		"enabled":            nextSnap.Enabled,
		"cny_enabled":        nextSnap.CNYEnabled,
		"crypto_enabled":     nextSnap.CryptoEnabled,
		"eth_enabled":        nextSnap.ETHEnabled,
		"bsc_enabled":        nextSnap.BSCEnabled,
		"sol_enabled":        nextSnap.SOLEnabled,
		"eth_rpc_configured": nextCustomRPCs.ETH != "",
		"bsc_rpc_configured": nextCustomRPCs.BSC != "",
		"sol_rpc_configured": nextCustomRPCs.SOL != "",
	})
	common.ApiSuccess(c, buildAcePayAdminConfigView())
}

func ListAdminAcePayOrders(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	if c.Query("page_size") == "" && c.Query("ps") == "" && c.Query("size") == "" {
		pageInfo.PageSize = 20
	}
	keyword := c.Query("keyword")
	status := c.Query("status")
	chain := c.Query("chain")

	orders, total, err := model.ListAdminAcePayOrders(keyword, status, chain, pageInfo.GetStartIdx(), pageInfo.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(orders)
	common.ApiSuccess(c, pageInfo)
}

func AdminCompleteAcePayOrder(c *gin.Context) {
	if !operation_setting.IsPaymentComplianceConfirmed() {
		common.ApiError(c, model.ErrAcePayComplianceRequired)
		return
	}
	tradeNo := strings.TrimSpace(c.Param("trade_no"))
	if tradeNo == "" {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}

	var req acePayManualCompleteRequest
	if c.Request.Body != nil {
		if err := common.DecodeJson(c.Request.Body, &req); err != nil && !errors.Is(err, io.EOF) {
			common.ApiErrorT(c, "Invalid parameters")
			return
		}
	}

	LockOrder("acepay:" + tradeNo)
	defer UnlockOrder("acepay:" + tradeNo)

	order, err := model.ManualCompleteAcePayOrder(tradeNo, req.TxHash, req.Note, c.ClientIP())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAuditFor(c, order.UserId, "ace_pay.order.complete", map[string]any{
		"trade_no":     order.TradeNo,
		"chain":        order.Chain,
		"token":        order.Token,
		"pay_amount":   order.PayAmount,
		"credit_quota": order.CreditQuota,
		"tx_hash":      order.TxHash,
		"note":         order.Note,
	})
	common.ApiSuccess(c, order)
}

func CreateAcePayCNYRedemptions(c *gin.Context) {
	if !operation_setting.IsPaymentComplianceConfirmed() {
		common.ApiErrorT(c, "Payment, redemption, subscription, and invitation reward features are disabled. The administrator must confirm compliance terms before enabling them.")
		return
	}
	if c.Request.Body == nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}

	var req acePayCreateCNYRedemptionsRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if req.CNYAmount < 1 || req.CNYAmount > model.AcePayCNYRedemptionMaxAmount {
		common.ApiErrorT(c, "CNY amount must be between 1 and 1000000")
		return
	}
	if req.Count < 1 || req.Count > model.AcePayCNYRedemptionMaxCount {
		common.ApiErrorT(c, "Redemption batch count must be between 1 and 5000")
		return
	}

	rateStr := strings.TrimSpace(req.ExchangeRate)
	if rateStr == "" {
		rateStr = strings.TrimSpace(ace_pay_setting.GetSnapshot().CNYExchangeRate)
	}
	rateDec, err := decimal.NewFromString(rateStr)
	if err != nil || !rateDec.IsPositive() {
		common.ApiErrorT(c, "Exchange rate must be a positive number")
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = fmt.Sprintf("AcePay-CNY%d", req.CNYAmount)
	}
	if nameLen := utf8.RuneCountInString(name); nameLen < 1 || nameLen > 20 {
		common.ApiErrorT(c, "Redemption code name length must be between 1-20")
		return
	}

	result, err := model.BatchCreateAcePayCNYRedemptions(model.AcePayCNYRedemptionBatchParams{
		AdminUserId:  c.GetInt("id"),
		CNYAmount:    req.CNYAmount,
		Count:        req.Count,
		ExchangeRate: rateStr,
		Name:         name,
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}

	recordManageAudit(c, "redemption.create", map[string]any{
		"name":  result.Name,
		"count": result.Count,
		"quota": logger.FormatQuota(result.Quota),
	})
	common.ApiSuccess(c, result)
}
