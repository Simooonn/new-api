package acepay

import (
	"context"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ace_pay_setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

// PollTaskHandler runs the chain scanner under the shared system-task lease.
type PollTaskHandler struct{}

var _ service.ScheduledSystemTaskHandler = PollTaskHandler{}

func (PollTaskHandler) Type() string { return "ace_pay_poll" }

func (PollTaskHandler) Interval() time.Duration { return 15 * time.Second }

func (PollTaskHandler) NewPayload() any { return nil }

func (PollTaskHandler) Enabled() bool {
	cfg := ace_pay_setting.GetSnapshot()
	if !operation_setting.IsPaymentComplianceConfirmed() || !cfg.Enabled || !cfg.CryptoEnabled {
		return false
	}
	active, err := model.HasActiveAcePayCryptoWork(common.GetTimestamp())
	if err != nil {
		common.SysLog(common.LogText("AcePay task enablement query failed: %v", err))
		return false
	}
	return active
}

func (PollTaskHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	result, err := PollOnce(ctx)
	status := model.SystemTaskStatusSucceeded
	errorMessage := ""
	if err != nil {
		status = model.SystemTaskStatusFailed
		errorMessage = err.Error()
	}
	if err := model.FinishSystemTask(task.TaskID, runnerID, status, result, errorMessage); err != nil {
		common.SysLog(common.LogText("system task %s failed to persist result: %v", task.TaskID, err))
	}
}
