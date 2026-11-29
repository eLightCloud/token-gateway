package service

import (
	"context"
	"time"

	"github.com/QuantumNous/new-api/model"
)

type customerBillReconciliationHandler struct{}

func init() { RegisterSystemTaskHandler(customerBillReconciliationHandler{}) }

func (customerBillReconciliationHandler) Type() string            { return "customer_bill_reconciliation" }
func (customerBillReconciliationHandler) Interval() time.Duration { return 30 * time.Second }
func (customerBillReconciliationHandler) NewPayload() any         { return nil }
func (customerBillReconciliationHandler) Enabled() bool {
	return model.CustomerBillReconciliationWorkDue() && newBillingReportAdmission().available()
}

func (customerBillReconciliationHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	if err := model.RunCustomerBillReconciliation(ctx); err != nil {
		failSystemTask(task, runnerID, err)
		return
	}
	if err := model.FinishSystemTask(task.TaskID, runnerID, model.SystemTaskStatusSucceeded, nil, ""); err != nil {
		logSystemTaskLockError(ctx, task, err)
	}
}
