package controller

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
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
	display := c.Query("format") == service.BillingDisplayCSVFormat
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
		filters.DiscountExport = display || c.Query("format") == service.BillingDiscountCSVFormat
		if display {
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
	file, err := os.CreateTemp("", "billing-export-*.csv")
	if err != nil {
		common.ApiError(c, err)
		return
	}
	defer os.Remove(file.Name())
	defer file.Close()
	ctx, cancel := context.WithTimeout(c.Request.Context(), billingCSVTimeBudget)
	defer cancel()
	if _, err = file.WriteString("\xEF\xBB\xBF"); err == nil {
		writer := csv.NewWriter(file)
		err = write(ctx, writer)
		writer.Flush()
		if err == nil {
			err = writer.Error()
		}
	}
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
	if errors.Is(err, errBillingExportVersionChanged) {
		common.ApiErrorMsg(c, errBillingExportVersionChanged.Error())
		return
	}
	if errors.Is(err, model.ErrBillingReadLimit) {
		common.ApiErrorMsg(c, "Export contains too many records. Shorten the date range or narrow the filters.")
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
