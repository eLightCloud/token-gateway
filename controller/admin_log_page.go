package controller

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

// GetAdminLogPage is the count-free usage view. The original page-number API
// remains available for explicit totals and saved links.
func GetAdminLogPage(c *gin.Context) {
	filter := logFilterFromQuery(c, true)
	if c.Query("view") != "usage" || filter.StartTimestamp < 0 || filter.EndTimestamp < 0 ||
		(filter.EndTimestamp != 0 && filter.StartTimestamp > filter.EndTimestamp) {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	// Only the time-ordered list and exact request lookups are cheap without
	// additional indexes. Keep sparse filters within the history budget.
	other := filter
	other.StartTimestamp, other.EndTimestamp = 0, 0
	heavy := filter.RequestId == "" && filter.UpstreamRequestId == "" && other != (model.LogFilter{})
	timeout := logLatestReadTimeout
	if heavy {
		timeout = logHistoryReadTimeout
	}
	ctx, release, ok := beginLogRead(c, heavy, timeout)
	if !ok {
		return
	}
	defer release()
	page, err := model.ReadAdminSeedanceUsagePage(ctx, seedanceUsageQuery(c, false, filter), common.GetPageQuery(c).GetPageSize(), c.Query("cursor"))
	if err != nil {
		if _, ok := err.(*common.Message); !ok {
			common.SysError(common.LogText("failed to search user logs: %s", err.Error()))
			err = common.NewMessage("Failed to load logs")
		}
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{
		"items": page.Logs, "record_keys": page.RecordKeys, "next_cursor": page.NextCursor,
		"has_more": page.NextCursor != "", "snapshot": page.Snapshot,
	})
}
