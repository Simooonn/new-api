package acepay

import (
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

const (
	ChainETH = "ETH"
	ChainBSC = "BSC"
	ChainSOL = "SOL"

	TokenUSDC = "USDC"
	TokenUSDT = "USDT"
)

const base58Alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

var base58Indexes = func() [256]int {
	var table [256]int
	for i := range table {
		table[i] = -1
	}
	for i := range len(base58Alphabet) {
		table[base58Alphabet[i]] = i
	}
	return table
}()

type TokenSpec struct {
	Chain      string
	ChainName  string
	EVMChainID int64 // ETH=1, BSC=56, SOL=0
	Token      string
	Contract   string // EVM 0x 地址或 Solana Base58 Mint
	Decimals   int    // 6 或 18
}

var authoritativeTokenSpecs = []TokenSpec{
	{
		Chain:      ChainETH,
		ChainName:  "Ethereum",
		EVMChainID: 1,
		Token:      TokenUSDC,
		Contract:   "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48",
		Decimals:   6,
	},
	{
		Chain:      ChainETH,
		ChainName:  "Ethereum",
		EVMChainID: 1,
		Token:      TokenUSDT,
		Contract:   "0xdAC17F958D2ee523a2206206994597C13D831ec7",
		Decimals:   6,
	},
	{
		Chain:      ChainBSC,
		ChainName:  "BNB Smart Chain",
		EVMChainID: 56,
		Token:      TokenUSDC,
		Contract:   "0x8AC76a51cc950d9822D68b83fE1Ad97B32Cd580d",
		Decimals:   18,
	},
	{
		Chain:      ChainBSC,
		ChainName:  "BNB Smart Chain",
		EVMChainID: 56,
		Token:      TokenUSDT,
		Contract:   "0x55d398326f99059fF775485246999027B3197955",
		Decimals:   18,
	},
	{
		Chain:      ChainSOL,
		ChainName:  "Solana",
		EVMChainID: 0,
		Token:      TokenUSDC,
		Contract:   "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v",
		Decimals:   6,
	},
	{
		Chain:      ChainSOL,
		ChainName:  "Solana",
		EVMChainID: 0,
		Token:      TokenUSDT,
		Contract:   "Es9vMFrzaCERmJfrF4H2FYD4KCoNkY11McCe8BenwNYB",
		Decimals:   6,
	},
}

func LookupTokenSpec(chain, token string) (TokenSpec, bool) {
	c := strings.ToUpper(strings.TrimSpace(chain))
	t := strings.ToUpper(strings.TrimSpace(token))
	for _, spec := range authoritativeTokenSpecs {
		if spec.Chain == c && spec.Token == t {
			return spec, true
		}
	}
	return TokenSpec{}, false
}

func ChainSpecs(chain string) []TokenSpec {
	c := strings.ToUpper(strings.TrimSpace(chain))
	var out []TokenSpec
	for _, spec := range authoritativeTokenSpecs {
		if spec.Chain == c {
			out = append(out, spec)
		}
	}
	return out
}

// MicroToRawAmount computes amountMicro * 10^(decimals-6) using exact big.Int arithmetic.
func MicroToRawAmount(amountMicro int64, decimals int) (string, error) {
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

// FormatMicroAmount4 renders micro-units (1e-6) as a 4-decimal string (e.g. 10012800 -> "10.0128").
func FormatMicroAmount4(amountMicro int64) string {
	sign := ""
	abs := amountMicro
	if abs < 0 {
		sign = "-"
		abs = -abs
	}
	whole := abs / 1_000_000
	tail4 := (abs % 1_000_000) / 100
	return fmt.Sprintf("%s%d.%04d", sign, whole, tail4)
}

// ValidateChainAddress validates and normalizes a receiving wallet address.
// EVM chains require 0x + 40 hex characters (normalized to lowercase);
// Solana requires a canonical Base58-encoded 32-byte public key.
func ValidateChainAddress(chain, addr string) (string, error) {
	c := strings.ToUpper(strings.TrimSpace(chain))
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		return "", errors.New("wallet address is empty")
	}
	switch c {
	case ChainETH, ChainBSC:
		if len(trimmed) != 42 || !strings.HasPrefix(trimmed, "0x") {
			return "", errors.New("invalid EVM address format")
		}
		if _, err := hex.DecodeString(trimmed[2:]); err != nil {
			return "", errors.New("invalid EVM hex address")
		}
		return strings.ToLower(trimmed), nil
	case ChainSOL:
		if len(trimmed) < 32 || len(trimmed) > 44 {
			return "", errors.New("invalid Solana Base58 address length")
		}
		decoded, err := DecodeBase58(trimmed)
		if err != nil || len(decoded) != 32 {
			return "", errors.New("invalid Solana 32-byte public key")
		}
		if EncodeBase58(decoded) != trimmed {
			return "", errors.New("non-canonical Solana Base58 address")
		}
		return trimmed, nil
	default:
		return "", fmt.Errorf("unsupported chain %q", chain)
	}
}

func DecodeBase58(s string) ([]byte, error) {
	if s == "" {
		return nil, errors.New("empty base58 string")
	}
	leadingOnes := 0
	for leadingOnes < len(s) && s[leadingOnes] == '1' {
		leadingOnes++
	}
	n := big.NewInt(0)
	radix := big.NewInt(58)
	for i := range len(s) {
		ch := s[i]
		idx := base58Indexes[ch]
		if idx < 0 {
			return nil, fmt.Errorf("invalid base58 character %q", ch)
		}
		n.Mul(n, radix)
		n.Add(n, big.NewInt(int64(idx)))
	}
	nBytes := n.Bytes()
	out := make([]byte, leadingOnes+len(nBytes))
	copy(out[leadingOnes:], nBytes)
	return out, nil
}

func EncodeBase58(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	leadingZeros := 0
	for leadingZeros < len(b) && b[leadingZeros] == 0 {
		leadingZeros++
	}
	n := new(big.Int).SetBytes(b)
	radix := big.NewInt(58)
	mod := new(big.Int)
	encoded := make([]byte, 0, len(b)*138/100+1)
	for n.Sign() > 0 {
		n.DivMod(n, radix, mod)
		encoded = append(encoded, base58Alphabet[mod.Int64()])
	}
	for range leadingZeros {
		encoded = append(encoded, '1')
	}
	for i, j := 0, len(encoded)-1; i < j; i, j = i+1, j-1 {
		encoded[i], encoded[j] = encoded[j], encoded[i]
	}
	return string(encoded)
}
