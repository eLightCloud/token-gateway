package controller

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

const billingCSVTimeBudget = 30 * time.Second

func writePlatformBillFile(c *gin.Context, filters model.TokenBillFilters, formatter service.BillingExportAmountFormatter, zone *time.Location) {
	format := c.Query("format")
	current := common.UsesCurrentBillingReportFormat(format)
	display := current || format == service.BillingDisplayCSVFormat
	file := c.Query("file")
	dimension := ""
	if display && file == "groups" {
		var ok bool
		dimension, ok = tokenBillDimensionFromQuery(c, filters.Perspective)
		if !ok {
			return
		}
	}
	filename := fmt.Sprintf("token-bill-%s-%s-%s.csv", filters.Perspective,
		time.Unix(filters.StartTimestamp, 0).In(zone).Format("20060102"),
		time.Unix(filters.EndTimestamp-1, 0).In(zone).Format("20060102"))
	if display && (file == "summary" || file == "groups") {
		filename = file + "-" + filename
	}
	sendCompleteBillingCSV(c, filename, func(ctx context.Context, writer *csv.Writer) error {
		filters.DiscountExport = display || format == service.BillingDiscountCSVFormat
		if current {
			if err := common.WriteBillingReportMetadata(writer, "报表", "平台消费日志", "视角", string(filters.Perspective), "分组", dimension,
				"账期开始（北京时间）", common.BillingReportTime(filters.StartTimestamp), "账期结束（含）", common.BillingReportTime(filters.EndTimestamp-1),
				"数据范围", "下载时可用日志", "数据截至（北京时间）", common.BillingReportTime(common.GetTimestamp()),
				"交易类型筛选", filters.BillType, "组织编号", resellerBillingIdentifier(filters.OrganizationId), "账号编号", resellerBillingIdentifier(filters.UserId),
				"模型", common.BillingCSVText(filters.ModelName), "渠道 ID", resellerBillingIdentifier(filters.ChannelId), "请求编号", common.BillingCSVText(filters.RequestId)); err != nil {
				return err
			}
		}
		if display && !filters.USDOnly {
			var err error
			formatter, err = service.NewBillingDisplayAmountFormatter()
			if err != nil {
				return err
			}
		}
		if display && file == "groups" {
			return writePlatformBillDisplayGroups(ctx, writer, filters, dimension, formatter)
		}
		if display && file == "summary" {
			summary, err := service.GetTokenBillSummary(filters)
			if err != nil {
				return err
			}
			return writePlatformBillDisplaySummary(writer, filters, summary, formatter, zone)
		}
		return service.WriteTokenBillCSVWithContext(ctx, writer, filters, formatter, zone, display)
	})
}

func sendCompleteBillingCSV(c *gin.Context, filename string, write func(context.Context, *csv.Writer) error) {
	sendCompleteBillingFile(c, filename, func(ctx context.Context, file io.Writer) error {
		return writeBillingCSV(file, func(writer *csv.Writer) error { return write(ctx, writer) })
	})
}

func writeBillingCSV(file io.Writer, write func(*csv.Writer) error) error {
	if _, err := io.WriteString(file, "\xEF\xBB\xBF"); err != nil {
		return err
	}
	writer := csv.NewWriter(file)
	err := write(writer)
	writer.Flush()
	if err != nil {
		return err
	}
	return writer.Error()
}

func sendCompleteBillingFile(c *gin.Context, filename string, write func(context.Context, io.Writer) error) {
	file, err := os.CreateTemp("", "billing-export-*.csv")
	if err != nil {
		common.ApiError(c, err)
		return
	}
	defer os.Remove(file.Name())
	defer file.Close()
	ctx, cancel := context.WithTimeout(c.Request.Context(), billingCSVTimeBudget)
	defer cancel()
	err = write(ctx, file)
	if c.Request.Context().Err() != nil {
		return
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		common.ApiErrorMsg(c, "Export timed out. Shorten the date range or narrow the filters.")
		return
	}
	if model.IsBillingStatementForbidden(err) {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "message": "No permission for this billing statement"})
		return
	}
	if errors.Is(err, errBillingExportVersionChanged) || errors.Is(err, errCustomerBillUnderReview) {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	if errors.Is(err, model.ErrBillingReadLimit) {
		common.ApiErrorMsg(c, "Export contains too many records. Shorten the date range or narrow the filters.")
		return
	}
	if model.IsResellerDatabaseError(err) {
		resellerResponse(c, nil, err)
		return
	}
	if err != nil {
		common.SysError("billing CSV generation failed: " + err.Error())
		common.ApiErrorMsg(c, "Unable to generate the export. Please try again.")
		return
	}
	length, err := file.Seek(0, 2)
	if err == nil {
		_, err = file.Seek(0, 0)
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	cancel()
	c.Header("Cache-Control", "no-store")
	c.DataFromReader(http.StatusOK, length, "text/csv; charset=utf-8", file,
		map[string]string{"Content-Disposition": fmt.Sprintf("attachment; filename=%q", filename)})
}
