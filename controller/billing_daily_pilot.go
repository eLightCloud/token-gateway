package controller

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func BillingDailyPilotRead(c *gin.Context) {
	if !model.BillingDailyPilotEnabled() {
		common.ApiSuccess(c, gin.H{"enabled": false})
		return
	}
	if c.Query("from") == "" && c.Query("until") == "" {
		common.ApiSuccess(c, gin.H{"enabled": true})
		return
	}
	from, until, err := model.ParseBillingDailyPilotRange(c.Query("from"), c.Query("until"))
	if err != nil {
		billingDailyPilotError(c, err)
		return
	}
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 || page > 2000 {
		common.ApiErrorMsg(c, "Invalid billing statement filters")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	report, err := model.ReadBillingDailyPilot(ctx, from, until, page)
	if err != nil {
		billingDailyPilotError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"enabled": true, "report": report})
}

func BillingDailyPilotBuild(c *gin.Context) {
	if !model.BillingDailyPilotEnabled() {
		c.Status(http.StatusNotFound)
		return
	}
	var input struct {
		Day string `json:"day"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
	if common.DecodeJson(c.Request.Body, &input) != nil {
		billingDailyPilotError(c, model.ErrBillingDailyPilotInvalid)
		return
	}
	from, _, err := model.ParseBillingDailyPilotRange(input.Day, input.Day)
	if err != nil {
		billingDailyPilotError(c, err)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	if err := model.QueueBillingDailyPilotDays(ctx, from, from+24*60*60, time.Now()); err != nil {
		billingDailyPilotError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

func BillingDailyPilotExport(c *gin.Context) {
	if !model.BillingDailyPilotEnabled() {
		c.Status(http.StatusNotFound)
		return
	}
	from, until, err := model.ParseBillingDailyPilotRange(c.Query("from"), c.Query("until"))
	if err != nil {
		billingDailyPilotError(c, err)
		return
	}
	filename := fmt.Sprintf("agent-customer-daily-%s-%s.csv", c.Query("from"), c.Query("until"))
	sendCompleteBillingCSV(c, filename, func(ctx context.Context, w *csv.Writer) error {
		report, err := model.ReadBillingDailyPilot(ctx, from, until, 0)
		if err != nil {
			return err
		}
		if report.Version == "" || report.Version != c.Query("version") {
			return errBillingExportVersionChanged
		}
		format := c.Query("format")
		if common.UsesCurrentBillingReportFormat(format) {
			status := "已发布"
			for _, day := range report.Days {
				if day.Preview {
					status = "含今日预览"
					break
				}
			}
			if err := common.WriteBillingReportMetadata(w, "报表", "代理客户消费日报", "覆盖状态", status, "数据版次", report.Version); err != nil {
				return err
			}
		}
		if common.UsesCurrentBillingReportFormat(format) || format == service.BillingDisplayCSVFormat {
			return writeBillingDisplayDailyCSV(w, report, from, until)
		}
		num := func(n int64) string { return strconv.FormatInt(n, 10) }
		stamp := func(n int64) string { return time.Unix(n, 0).In(model.BillingDailyPilotZone).Format(time.DateOnly) }
		_ = w.Write([]string{"账期（北京时间）", stamp(from), stamp(until - 1), "数据版本", report.Version})
		_ = w.Write([]string{"范围", "已核实代理客户账务事件", "金额单位", "计费额度", "用量与分币种历史金额", "本试点未覆盖"})
		for _, day := range report.Days {
			if day.Preview {
				_ = w.Write([]string{"今日预览", day.Date, "数据截至（北京时间）", time.Unix(report.AsOf, 0).In(model.BillingDailyPilotZone).Format(time.DateTime)})
				break
			}
		}
		unified := c.Query("format") == service.BillingDiscountCSVFormat
		header := []string{"自然日（北京时间）", "客户 ID", "代理 ID", "模型", "渠道 ID", "账务笔数", "已确认消费", "结算后退款", "净额", "可核实折前额度", "可核实优惠额度", "可核实加价额度", "价格证据笔数", "应有证据笔数"}
		if unified {
			header[8], header[9] = "消费净额", "折前费用（可核实额度）"
			header = append(header[:10], service.BillingDiscountCoverageHeaders(false)...)
		}
		_ = w.Write(header)
		write := func(day string, row model.BillingDailyPilotCell) {
			customer, agent, channel := "", "", ""
			if row.DayStart != 0 {
				customer, agent, channel = strconv.Itoa(row.CustomerID), strconv.Itoa(row.AgentID), strconv.Itoa(row.ChannelID)
			}
			base, discount, markup := "", "", ""
			if row.VerifiedPricing > 0 {
				base, discount, markup = num(row.Base), num(row.Discount), num(row.Markup)
			}
			record := []string{day, customer, agent, common.BillingCSVText(row.Model), channel, num(row.Records), num(row.Confirmed), num(row.Refund), num(row.Confirmed - row.Refund), base}
			if unified {
				coverage := model.BillingDiscountCoverage{Discount: row.Discount, Markup: row.Markup, Verified: row.VerifiedPricing, Eligible: row.EligiblePricing}
				_ = w.Write(append(record, service.BillingDiscountCoverageCSV(coverage)...))
				return
			}
			_ = w.Write(append(record, discount, markup, num(row.VerifiedPricing), num(row.EligiblePricing)))
		}
		write("合计", report.Total)
		for _, row := range report.Items {
			write(stamp(row.DayStart), row)
		}
		return w.Error()
	})
}

func billingDailyPilotError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, model.ErrBillingDailyPilotInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "Select up to 31 Beijing calendar days through today."})
	case errors.Is(err, model.ErrBillingDailyPilotMismatch):
		c.JSON(http.StatusConflict, gin.H{"success": false, "message": "The daily snapshot differs from the direct bill. It was not published."})
	default:
		billingStatementError(c, err)
	}
}
