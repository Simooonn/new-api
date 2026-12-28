package acepay

import (
	"context"
	"errors"
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/ace_pay_setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

// PollOnce expires old orders and scans only chains with orders that can still
// be matched. The system task lease serializes scheduled runs across nodes.
func PollOnce(ctx context.Context) (map[string]any, error) {
	now := common.GetTimestamp()
	summary := map[string]any{
		"expired_count": int64(0),
		"chains":        map[string]any{},
	}
	if err := ctx.Err(); err != nil {
		return summary, err
	}
	cfg := ace_pay_setting.GetSnapshot()
	if !operation_setting.IsPaymentComplianceConfirmed() || !cfg.Enabled || !cfg.CryptoEnabled {
		summary["skipped"] = "disabled"
		return summary, nil
	}
	expired, err := model.ExpireStaleAcePayOrders(now)
	summary["expired_count"] = expired
	if err != nil {
		return summary, fmt.Errorf("expire AcePay orders: %w", err)
	}
	active, err := model.HasActiveAcePayCryptoWork(now)
	if err != nil {
		return summary, fmt.Errorf("find active AcePay orders: %w", err)
	}
	if !active {
		summary["skipped"] = "no_active_orders"
		return summary, nil
	}

	chains := summary["chains"].(map[string]any)
	var scanErrors []error
	for _, chain := range []string{ChainETH, ChainBSC, ChainSOL} {
		if err := ctx.Err(); err != nil {
			scanErrors = append(scanErrors, err)
			break
		}
		if chain == ChainETH && !cfg.ETHEnabled || chain == ChainBSC && !cfg.BSCEnabled || chain == ChainSOL && !cfg.SOLEnabled {
			continue
		}
		orders, err := model.ListMatchableAcePayOrders(chain, now)
		if err != nil {
			scanErrors = append(scanErrors, fmt.Errorf("find %s AcePay orders: %w", chain, err))
			continue
		}
		if len(orders) == 0 {
			continue
		}
		var result map[string]any
		if chain == ChainSOL {
			result, err = scanSolanaChain(ctx, cfg, now)
		} else {
			result, err = scanEVMChain(ctx, cfg, chain, now)
		}
		chains[chain] = result
		if err != nil {
			scanErrors = append(scanErrors, fmt.Errorf("scan %s AcePay transfers: %w", chain, err))
		}
	}
	summary["chains_scanned"] = len(chains)
	return summary, errors.Join(scanErrors...)
}
