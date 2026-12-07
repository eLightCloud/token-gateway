package controller

import (
	"context"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

// The endpoint determines self/all. Only middleware supplies the caller's ID
// and role. A client can select a snapshot, never a different identity.
func seedanceUsageQuery(c *gin.Context, self bool, filter model.LogFilter) model.SeedanceUsageQuery {
	asOf, _ := strconv.ParseInt(c.Query("as_of"), 10, 64)
	if now := time.Now().UnixMicro(); asOf <= 0 || asOf > now {
		asOf = now
	}
	return model.SeedanceUsageQuery{Filter: filter, ViewerID: c.GetInt("id"), Role: c.GetInt("role"), Self: self, AsOf: asOf}
}

func respondSeedanceUsagePage(c *gin.Context, ctx context.Context, self bool, filter model.LogFilter, page *common.PageInfo) {
	logs, total, err := model.ListSeedanceUsageLogs(ctx, seedanceUsageQuery(c, self, filter), page.GetStartIdx(), page.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	page.SetTotal(int(total))
	page.SetItems(logs)
	if self {
		items, err := resellerVisibleLogsWithContext(ctx, c.GetInt("id"), logs)
		if err != nil {
			resellerResponse(c, nil, err)
			return
		}
		page.SetItems(items)
	}
	common.ApiSuccess(c, page)
}

func respondSeedanceUsageStats(c *gin.Context, ctx context.Context, self bool, start int64) {
	filter := logFilterFromQuery(c, !self)
	filter.StartTimestamp = start
	stat, err := model.SumSeedanceUsageLogs(ctx, seedanceUsageQuery(c, self, filter))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, stat)
}

func addSeedanceUsageDetails(c *gin.Context, bill map[string]any, task *model.Task, root bool) error {
	ctx := c.Request.Context()
	asOf := seedanceUsageQuery(c, true, model.LogFilter{}).AsOf
	receipts, err := model.SeedanceUsageReceipts(ctx, task, asOf)
	if err != nil {
		return err
	}
	bill["receipts"] = receipts
	if task.InvoiceExpenseApplied && task.InvoiceExpenseQuota != nil && task.InvoiceExpenseConfirmedAt <= asOf/1_000_000 {
		bill["confirmed_at"] = task.InvoiceExpenseConfirmedAt
		bill["final_quota"] = *task.InvoiceExpenseQuota
	} else if task.Status == model.TaskStatusSuccess {
		bill["billing_status"], bill["final_quota"] = "settling", nil
	}
	revision, err := model.SeedancePublishedUsage(ctx, task, asOf)
	if err != nil || !revision.Active {
		return err
	}
	bill["billing_status"], bill["final_quota"] = "settled", revision.TotalQuota
	if !root {
		return nil
	}
	private, ok := bill["root_info"].(map[string]any)
	if !ok {
		private = map[string]any{}
		bill["root_info"] = private
	}
	split := gin.H{"total_quota": revision.TotalQuota, "tokens": revision.Tokens}
	if revision.PendingReason == "" {
		split["generation_quota"] = revision.GenerationQuota
	} else {
		split["pending_reason"] = revision.PendingReason
	}
	private["usage_split"] = split
	return nil
}
