package controller

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// Both boundaries are chosen here, never from a caller-supplied timestamp.
func monthlyBillWindow(now time.Time, period string) (time.Time, int64) {
	now = now.In(common.BeijingBillingLocation)
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	if period == "previous" {
		return first.AddDate(0, -1, 0), first.Unix()
	}
	return first, now.Unix() + 1
}

func ExportMonthlyBill(c *gin.Context) {
	query, err := url.ParseQuery(c.Request.URL.RawQuery)
	kind, period := query.Get("kind"), query.Get("period")
	if err != nil || len(query) != 2 || len(query["kind"]) != 1 || len(query["period"]) != 1 ||
		(kind != "customer" && kind != "channel") || (period != "current" && period != "previous") {
		common.ApiErrorT(c, "Invalid monthly bill export options")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Minute)
	defer cancel()
	release, ok, err := service.AcquireLogExportLockWithContext(ctx, c.GetInt("id"))
	if err != nil {
		common.ApiErrorT(c, "Unable to generate the export. Please try again.")
		return
	}
	if !ok {
		common.ApiErrorT(c, "Another monthly bill export is in progress. Please try again later.")
		return
	}
	defer release()

	start, until := monthlyBillWindow(time.Now(), period)
	month := start.Format("2006-01")
	name := service.MonthlyBillName(kind, month) + "-汇总与明细.zip"
	c.Header("Content-Type", "application/zip")
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("X-Accel-Buffering", "no")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s",
		month+"-"+kind+"-monthly-bill.zip", url.PathEscape(name)))
	err = service.WriteMonthlyBill(ctx, c.Writer, kind, start, until)
	if err == nil {
		return
	}
	if c.Writer.Written() {
		// The ZIP central directory is only written on success. Never append
		// JSON to an interrupted stream or make a partial archive look valid.
		c.Abort()
		return
	}
	c.Header("Content-Type", "")
	c.Header("Content-Disposition", "")
	if errors.Is(err, model.ErrChannelBillVersionChanged) {
		common.ApiErrorT(c, "Monthly bill data is incomplete. Please try again after the billing snapshot is ready.")
		return
	}
	common.ApiErrorT(c, "Unable to generate the export. Please try again.")
}
