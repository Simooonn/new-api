package ace_pay_setting

import (
	"slices"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const (
	DefaultCNYExchangeRate    = "6.7"
	DefaultCryptoUSDRate      = "1"
	DefaultCryptoMinAmount    = 1
	DefaultCryptoMaxAmount    = 10000
	DefaultOrderExpireSeconds = 1800
	DefaultETHConfirmations   = 6
	DefaultBSCConfirmations   = 15

	DefaultETHRPCURL = "https://ethereum-rpc.publicnode.com"
	DefaultBSCRPCURL = "https://bsc-dataseed.bnbchain.org"
	DefaultSOLRPCURL = "https://api.mainnet-beta.solana.com"
)

const (
	KeyEnabled            = "ace_pay.enabled"
	KeyKeepLegacyTopup    = "ace_pay.keep_legacy_topup"
	KeyCNYEnabled         = "ace_pay.cny_enabled"
	KeyCNYExchangeRate    = "ace_pay.cny_exchange_rate"
	KeyCNYShopURL         = "ace_pay.cny_shop_url"
	KeyCNYTiers           = "ace_pay.cny_tiers"
	KeyCryptoEnabled      = "ace_pay.crypto_enabled"
	KeyCryptoUSDRate      = "ace_pay.crypto_usd_rate"
	KeyCryptoCreditTail   = "ace_pay.crypto_credit_tail"
	KeyCryptoMinAmount    = "ace_pay.crypto_min_amount"
	KeyCryptoMaxAmount    = "ace_pay.crypto_max_amount"
	KeyCryptoPresets      = "ace_pay.crypto_presets"
	KeyOrderExpireSeconds = "ace_pay.order_expire_seconds"
	KeyETHEnabled         = "ace_pay.eth_enabled"
	KeyETHAddress         = "ace_pay.eth_address"
	KeyETHRPCURLSecret    = "ace_pay.eth_rpc_url_secret"
	KeyETHConfirmations   = "ace_pay.eth_confirmations"
	KeyBSCEnabled         = "ace_pay.bsc_enabled"
	KeyBSCAddress         = "ace_pay.bsc_address"
	KeyBSCRPCURLSecret    = "ace_pay.bsc_rpc_url_secret"
	KeyBSCConfirmations   = "ace_pay.bsc_confirmations"
	KeySOLEnabled         = "ace_pay.sol_enabled"
	KeySOLAddress         = "ace_pay.sol_address"
	KeySOLRPCURLSecret    = "ace_pay.sol_rpc_url_secret"
)

type CNYTier struct {
	CNYAmount int    `json:"cny_amount"`
	ShopURL   string `json:"shop_url"`
}

type Snapshot struct {
	Enabled            bool      `json:"enabled"`
	KeepLegacyTopup    bool      `json:"keep_legacy_topup"`
	CNYEnabled         bool      `json:"cny_enabled"`
	CNYExchangeRate    string    `json:"cny_exchange_rate"`
	CNYShopURL         string    `json:"cny_shop_url"`
	CNYTiers           []CNYTier `json:"cny_tiers"`
	CryptoEnabled      bool      `json:"crypto_enabled"`
	CryptoUSDRate      string    `json:"crypto_usd_rate"`
	CryptoCreditTail   bool      `json:"crypto_credit_tail"`
	CryptoMinAmount    int       `json:"crypto_min_amount"`
	CryptoMaxAmount    int       `json:"crypto_max_amount"`
	CryptoPresets      []int     `json:"crypto_presets"`
	OrderExpireSeconds int       `json:"order_expire_seconds"`
	ETHEnabled         bool      `json:"eth_enabled"`
	ETHAddress         string    `json:"eth_address"`
	ETHRPCURL          string    `json:"eth_rpc_url"`
	ETHConfirmations   int       `json:"eth_confirmations"`
	BSCEnabled         bool      `json:"bsc_enabled"`
	BSCAddress         string    `json:"bsc_address"`
	BSCRPCURL          string    `json:"bsc_rpc_url"`
	BSCConfirmations   int       `json:"bsc_confirmations"`
	SOLEnabled         bool      `json:"sol_enabled"`
	SOLAddress         string    `json:"sol_address"`
	SOLRPCURL          string    `json:"sol_rpc_url"`
}

type CustomRPCURLs struct {
	ETH string
	BSC string
	SOL string
}

func DefaultCNYTiers() []CNYTier {
	return []CNYTier{
		{CNYAmount: 10},
		{CNYAmount: 50},
		{CNYAmount: 100},
		{CNYAmount: 200},
		{CNYAmount: 1000},
		{CNYAmount: 2000},
	}
}

func DefaultCryptoPresets() []int {
	return []int{5, 10, 20, 50, 100, 500}
}

// GetSnapshot reads the complete AcePay configuration under OptionMapRWMutex.RLock
// and normalizes missing or invalid fields to safe defaults.
func GetSnapshot() Snapshot {
	snap, _ := GetSnapshotAndCustomRPCs()
	return snap
}

// GetSnapshotAndCustomRPCs atomically reads both the effective runtime snapshot
// (with public read-only RPC fallbacks applied) and the raw custom RPC URLs.
func GetSnapshotAndCustomRPCs() (Snapshot, CustomRPCURLs) {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()

	opt := common.OptionMap
	readBool := func(key string, def bool) bool {
		if opt == nil {
			return def
		}
		raw, ok := opt[key]
		if !ok || strings.TrimSpace(raw) == "" {
			return def
		}
		parsed, err := strconv.ParseBool(strings.TrimSpace(raw))
		if err != nil {
			return def
		}
		return parsed
	}
	readPositiveInt := func(key string, def int) int {
		if opt == nil {
			return def
		}
		raw := strings.TrimSpace(opt[key])
		if raw == "" {
			return def
		}
		v, err := strconv.Atoi(raw)
		if err != nil || v <= 0 {
			return def
		}
		return v
	}
	readString := func(key string) string {
		if opt == nil {
			return ""
		}
		return strings.TrimSpace(opt[key])
	}

	cnyRate := readString(KeyCNYExchangeRate)
	if !isPositiveDecimal(cnyRate) {
		cnyRate = DefaultCNYExchangeRate
	}
	cryptoRate := readString(KeyCryptoUSDRate)
	if !isPositiveDecimal(cryptoRate) {
		cryptoRate = DefaultCryptoUSDRate
	}

	tiers := DefaultCNYTiers()
	if opt != nil {
		if rawTiers, ok := opt[KeyCNYTiers]; ok && strings.TrimSpace(rawTiers) != "" {
			var parsed []CNYTier
			if err := common.Unmarshal([]byte(rawTiers), &parsed); err == nil {
				cleaned := make([]CNYTier, 0, len(parsed))
				for _, item := range parsed {
					if item.CNYAmount > 0 {
						cleaned = append(cleaned, CNYTier{
							CNYAmount: item.CNYAmount,
							ShopURL:   strings.TrimSpace(item.ShopURL),
						})
					}
				}
				tiers = cleaned
			}
		}
	}

	presets := DefaultCryptoPresets()
	if opt != nil {
		if rawPresets, ok := opt[KeyCryptoPresets]; ok && strings.TrimSpace(rawPresets) != "" {
			var parsed []int
			if err := common.Unmarshal([]byte(rawPresets), &parsed); err == nil {
				cleaned := make([]int, 0, len(parsed))
				for _, v := range parsed {
					if v > 0 && !slices.Contains(cleaned, v) {
						cleaned = append(cleaned, v)
					}
				}
				if len(cleaned) > 0 {
					slices.Sort(cleaned)
					presets = cleaned
				}
			}
		}
	}

	minAmount := readPositiveInt(KeyCryptoMinAmount, DefaultCryptoMinAmount)
	maxAmount := readPositiveInt(KeyCryptoMaxAmount, DefaultCryptoMaxAmount)
	if maxAmount < minAmount {
		maxAmount = max(minAmount, DefaultCryptoMaxAmount)
	}
	expireSeconds := readPositiveInt(KeyOrderExpireSeconds, DefaultOrderExpireSeconds)
	if expireSeconds < 60 || expireSeconds > 86400 {
		expireSeconds = DefaultOrderExpireSeconds
	}
	ethConfirmations := readPositiveInt(KeyETHConfirmations, DefaultETHConfirmations)
	if ethConfirmations > 200 {
		ethConfirmations = DefaultETHConfirmations
	}
	bscConfirmations := readPositiveInt(KeyBSCConfirmations, DefaultBSCConfirmations)
	if bscConfirmations > 200 {
		bscConfirmations = DefaultBSCConfirmations
	}

	customRPCs := CustomRPCURLs{
		ETH: readString(KeyETHRPCURLSecret),
		BSC: readString(KeyBSCRPCURLSecret),
		SOL: readString(KeySOLRPCURLSecret),
	}
	ethRPC := customRPCs.ETH
	if ethRPC == "" {
		ethRPC = DefaultETHRPCURL
	}
	bscRPC := customRPCs.BSC
	if bscRPC == "" {
		bscRPC = DefaultBSCRPCURL
	}
	solRPC := customRPCs.SOL
	if solRPC == "" {
		solRPC = DefaultSOLRPCURL
	}

	snap := Snapshot{
		Enabled:            readBool(KeyEnabled, false),
		KeepLegacyTopup:    readBool(KeyKeepLegacyTopup, false),
		CNYEnabled:         readBool(KeyCNYEnabled, true),
		CNYExchangeRate:    cnyRate,
		CNYShopURL:         readString(KeyCNYShopURL),
		CNYTiers:           tiers,
		CryptoEnabled:      readBool(KeyCryptoEnabled, true),
		CryptoUSDRate:      cryptoRate,
		CryptoCreditTail:   readBool(KeyCryptoCreditTail, true),
		CryptoMinAmount:    minAmount,
		CryptoMaxAmount:    maxAmount,
		CryptoPresets:      presets,
		OrderExpireSeconds: expireSeconds,
		ETHEnabled:         readBool(KeyETHEnabled, false),
		ETHAddress:         readString(KeyETHAddress),
		ETHRPCURL:          ethRPC,
		ETHConfirmations:   ethConfirmations,
		BSCEnabled:         readBool(KeyBSCEnabled, false),
		BSCAddress:         readString(KeyBSCAddress),
		BSCRPCURL:          bscRPC,
		BSCConfirmations:   bscConfirmations,
		SOLEnabled:         readBool(KeySOLEnabled, false),
		SOLAddress:         readString(KeySOLAddress),
		SOLRPCURL:          solRPC,
	}
	return snap, customRPCs
}

// BuildOptionValues serializes a Snapshot and explicit custom RPC URLs into
// options table key/value strings using common.Marshal.
func BuildOptionValues(s Snapshot, customRPCs CustomRPCURLs) (map[string]string, error) {
	tiers := s.CNYTiers
	if tiers == nil {
		tiers = []CNYTier{}
	}
	tiersJSON, err := common.Marshal(tiers)
	if err != nil {
		return nil, err
	}
	presets := s.CryptoPresets
	if len(presets) == 0 {
		presets = DefaultCryptoPresets()
	}
	presetsJSON, err := common.Marshal(presets)
	if err != nil {
		return nil, err
	}

	return map[string]string{
		KeyEnabled:            strconv.FormatBool(s.Enabled),
		KeyKeepLegacyTopup:    strconv.FormatBool(s.KeepLegacyTopup),
		KeyCNYEnabled:         strconv.FormatBool(s.CNYEnabled),
		KeyCNYExchangeRate:    strings.TrimSpace(s.CNYExchangeRate),
		KeyCNYShopURL:         strings.TrimSpace(s.CNYShopURL),
		KeyCNYTiers:           string(tiersJSON),
		KeyCryptoEnabled:      strconv.FormatBool(s.CryptoEnabled),
		KeyCryptoUSDRate:      strings.TrimSpace(s.CryptoUSDRate),
		KeyCryptoCreditTail:   strconv.FormatBool(s.CryptoCreditTail),
		KeyCryptoMinAmount:    strconv.Itoa(s.CryptoMinAmount),
		KeyCryptoMaxAmount:    strconv.Itoa(s.CryptoMaxAmount),
		KeyCryptoPresets:      string(presetsJSON),
		KeyOrderExpireSeconds: strconv.Itoa(s.OrderExpireSeconds),
		KeyETHEnabled:         strconv.FormatBool(s.ETHEnabled),
		KeyETHAddress:         strings.TrimSpace(s.ETHAddress),
		KeyETHRPCURLSecret:    strings.TrimSpace(customRPCs.ETH),
		KeyETHConfirmations:   strconv.Itoa(s.ETHConfirmations),
		KeyBSCEnabled:         strconv.FormatBool(s.BSCEnabled),
		KeyBSCAddress:         strings.TrimSpace(s.BSCAddress),
		KeyBSCRPCURLSecret:    strings.TrimSpace(customRPCs.BSC),
		KeyBSCConfirmations:   strconv.Itoa(s.BSCConfirmations),
		KeySOLEnabled:         strconv.FormatBool(s.SOLEnabled),
		KeySOLAddress:         strings.TrimSpace(s.SOLAddress),
		KeySOLRPCURLSecret:    strings.TrimSpace(customRPCs.SOL),
	}, nil
}

// SaveSnapshotWithCustomRPCs atomically persists the snapshot and custom RPC URLs
// in a single database transaction via model.UpdateOptionsBulk.
func SaveSnapshotWithCustomRPCs(s Snapshot, customRPCs CustomRPCURLs) error {
	values, err := BuildOptionValues(s, customRPCs)
	if err != nil {
		return err
	}
	return model.UpdateOptionsBulk(values)
}

// SaveSnapshot atomically persists a Snapshot via model.UpdateOptionsBulk.
// Built-in default public RPC URLs are stored as empty custom RPC overrides.
func SaveSnapshot(s Snapshot) error {
	custom := CustomRPCURLs{
		ETH: strings.TrimSpace(s.ETHRPCURL),
		BSC: strings.TrimSpace(s.BSCRPCURL),
		SOL: strings.TrimSpace(s.SOLRPCURL),
	}
	if custom.ETH == DefaultETHRPCURL {
		custom.ETH = ""
	}
	if custom.BSC == DefaultBSCRPCURL {
		custom.BSC = ""
	}
	if custom.SOL == DefaultSOLRPCURL {
		custom.SOL = ""
	}
	return SaveSnapshotWithCustomRPCs(s, custom)
}

func isPositiveDecimal(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	dots := 0
	digits := 0
	for i := range len(s) {
		ch := s[i]
		if ch == '.' {
			dots++
			if dots > 1 || i == 0 || i == len(s)-1 {
				return false
			}
			continue
		}
		if ch < '0' || ch > '9' {
			return false
		}
		digits++
	}
	if digits == 0 {
		return false
	}
	v, err := strconv.ParseFloat(s, 64)
	return err == nil && v > 0
}
