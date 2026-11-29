package controller

import (
	"context"
	"fmt"
	"net/http"
	"os"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func PreparePlatformChannelBillExport(c *gin.Context) {
	scope, _, ok := platformChannelBillScope(c)
	if !ok {
		return
	}
	version := c.Query("version")
	source := c.Query("source")
	if source != "" && source != "tests" && source != "calls" {
		common.ApiErrorMsg(c, "Invalid billing statement filters")
		return
	}
	if version == "" || c.Query("as_of") == "" {
		common.ApiErrorMsg(c, errBillingExportVersionChanged.Error())
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), billingCSVTimeBudget)
	defer cancel()
	job, err := model.QueueChannelBillExport(ctx, scope, version, source)
	if err == model.ErrChannelBillVersionChanged || (err == nil && job.State == "expired") {
		common.ApiErrorMsg(c, errBillingExportVersionChanged.Error())
		return
	}
	if err != nil {
		billingStatementError(c, err)
		return
	}
	if job.State == "queued" && job.Chunks == 0 {
		_, _, _ = service.EnqueueSystemTask(service.ChannelBillExportTaskType, nil)
	}
	common.ApiSuccess(c, gin.H{"ready": job.State == "ready"})
}

func servePreparedChannelBillExport(c *gin.Context, filename string, scope model.ChannelBillScope, version, source string) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), billingCSVTimeBudget)
	defer cancel()
	job, err := model.ReadPreparedChannelBillExport(ctx, scope, version, source)
	if err == model.ErrChannelBillVersionChanged || (err == nil && job.State == "expired") {
		common.ApiErrorMsg(c, errBillingExportVersionChanged.Error())
		return
	}
	if err != nil {
		billingStatementError(c, err)
		return
	}
	if job.State != "ready" {
		common.ApiErrorT(c, "Channel bill export is being prepared")
		return
	}
	file, err := os.CreateTemp("", "channel-bill-export-*.csv")
	if err != nil {
		billingStatementError(c, err)
		return
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := model.WritePreparedChannelBillExport(ctx, job, file); err != nil {
		billingStatementError(c, err)
		return
	}
	info, err := file.Stat()
	if err == nil {
		_, err = file.Seek(0, 0)
	}
	if err != nil {
		billingStatementError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.DataFromReader(http.StatusOK, info.Size(), "text/csv; charset=utf-8", file,
		map[string]string{"Content-Disposition": fmt.Sprintf("attachment; filename=%q", filename)})
}
