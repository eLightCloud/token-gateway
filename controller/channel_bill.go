package controller

import (
	"context"
	"encoding/csv"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func PlatformChannelBill(c *gin.Context) {
	scope, _, ok := platformChannelBillScope(c)
	if !ok {
		return
	}
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	view := c.DefaultQuery("view", "groups")
	request := strings.TrimSpace(c.Query("request_id"))
	value, hasModel := c.GetQuery("model_name")
	var modelName *string
	if hasModel {
		modelName = &value
	}
	if err != nil || page < 1 || page >= math.MaxInt/model.ChannelBillPageSize ||
		(view != "groups" && view != "entries") || len(request) > 256 || len(value) > 512 {
		common.ApiErrorMsg(c, "Invalid billing statement filters")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	bill, err := model.ReadPublishedChannelBill(ctx, scope, c.Query("version"), model.ChannelBillRead{View: view, Page: page, Model: modelName, Request: request, Tests: c.Query("source") == "tests", Calls: c.Query("source") == "calls"})
	if err != nil {
		if err == model.ErrChannelBillVersionChanged {
			common.ApiErrorMsg(c, errBillingExportVersionChanged.Error())
			return
		}
		billingStatementError(c, err)
		return
	}
	if bill.Pending && model.ChannelBillSnapshotEnabled() {
		if err := model.QueueChannelBillSnapshotRange(ctx, scope.From, scope.Until); err != nil {
			billingStatementError(c, err)
			return
		}
	}
	common.ApiSuccess(c, bill)
}

func PlatformChannelBillHistory(c *gin.Context) {
	channel, ok := platformChannelBillChannel(c)
	if !ok {
		return
	}
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 || page > 2000 {
		common.ApiErrorMsg(c, "Invalid billing statement filters")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	result, err := model.ReadPublishedChannelBillHistory(ctx, channel, page, c.Query("source"))
	if err != nil {
		billingStatementError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}

func PlatformChannelBillCatalog(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	result, err := model.ReadPublishedChannelBillCatalog(ctx)
	if err != nil {
		billingStatementError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}

func ExportPlatformChannelBill(c *gin.Context) {
	scope, _, ok := platformChannelBillScope(c)
	if !ok {
		return
	}
	file := c.DefaultQuery("file", "details")
	if file != "details" && file != "summary" && file != "groups" {
		common.ApiErrorMsg(c, "Invalid billing statement filters")
		return
	}
	channelLabel := "all"
	if scope.ChannelID != nil {
		channelLabel = strconv.Itoa(*scope.ChannelID)
	}
	zone := common.BeijingBillingLocation
	filename := fmt.Sprintf("channel-bill-%s-%s-%s-%s.csv", channelLabel, time.Unix(scope.From, 0).In(zone).Format("20060102"), time.Unix(scope.Until-1, 0).In(zone).Format("20060102"), file)
	version, source := c.Query("version"), c.Query("source")
	if source != "" && source != "tests" && source != "calls" {
		common.ApiErrorMsg(c, "Invalid billing statement filters")
		return
	}
	if file == "details" && c.Query("prepared") == "true" {
		if version == "" || c.Query("as_of") == "" {
			common.ApiErrorMsg(c, errBillingExportVersionChanged.Error())
			return
		}
		servePreparedChannelBillExport(c, filename, scope, version, source)
		return
	}
	sendCompleteBillingCSV(c, filename, func(ctx context.Context, writer *csv.Writer) error {
		if version == "" || c.Query("as_of") == "" {
			return errBillingExportVersionChanged
		}
		read := model.ChannelBillRead{Tests: c.Query("source") == "tests", Calls: c.Query("source") == "calls"}
		amountHeader, countHeader := "消费金额", "记录数"
		if read.Tests {
			amountHeader, countHeader = "成本金额", "测试次数"
		}
		if read.Calls {
			amountHeader, countHeader = "成本金额", "上游调用次数"
		}
		if file == "details" {
			read.View = "entries"
			read.Begin = func(bill *model.ChannelBill) error {
				if err := model.WriteChannelBillCSVMetadata(writer, scope, bill, source); err != nil {
					return err
				}
				return writer.Write(model.ChannelBillDetailCSVHeader(source))
			}
			read.Emit = func(row model.ChannelBillEntry) error {
				return writer.Write(model.ChannelBillDetailCSVRow(row, source, common.BillingCSVText))
			}
		} else if file == "groups" {
			read.View = "groups"
		}
		bill, err := model.ReadPublishedChannelBill(ctx, scope, version, read)
		if err == model.ErrChannelBillVersionChanged {
			return errBillingExportVersionChanged
		}
		if err != nil {
			return err
		}
		if version != bill.Version {
			return errBillingExportVersionChanged
		}
		if file == "details" {
			return nil
		}
		if err := model.WriteChannelBillCSVMetadata(writer, scope, bill, source); err != nil {
			return err
		}
		header := []string{amountHeader, countHeader, "输入 Token", "输出 Token", "币种", "账期开始（北京时间）", "账期结束（北京时间）", "记录覆盖", "原始额度"}
		if source != "" {
			header = append(header, "有凭证笔数", "已折算USD笔数", "待确认笔数", "已对账成本（USD）", "上游报告成本（USD）", "估算成本（USD）")
		}
		if file == "groups" {
			header = append([]string{"渠道编号", "渠道", "模型"}, header...)
		}
		if err := writer.Write(header); err != nil {
			return err
		}
		write := func(prefix []string, totals model.ChannelBillTotals) error {
			coverage := "可用日志"
			amount, records := totals.Amount, strconv.FormatInt(totals.Records, 10)
			prompt, completion := strconv.FormatInt(totals.Prompt, 10), strconv.FormatInt(totals.Completion, 10)
			if read.Calls {
				prompt, completion = "", ""
			}
			if source != "" {
				coverage = "仅已采集的派发；成本金额为已折算的小计"
			}
			if bill.Limited {
				coverage = "记录可能不全"
				if totals.Records == 0 {
					amount, records, prompt, completion = "", "", "", ""
				}
			}
			rawQuota := ""
			if source == "" && (!bill.Limited || totals.Records > 0) {
				rawQuota = strconv.FormatInt(totals.Quota, 10)
			}
			row := append(prefix, amount, records, prompt, completion, "USD",
				time.Unix(bill.From, 0).In(zone).Format(time.DateTime), time.Unix(bill.Until-1, 0).In(zone).Format(time.DateTime), coverage, rawQuota)
			if source != "" {
				row = append(row, strconv.FormatInt(totals.CostEvidence, 10), strconv.FormatInt(totals.CostKnown, 10), strconv.FormatInt(totals.Records-totals.CostKnown, 10), totals.CostReconciled, totals.CostReported, totals.CostEstimated)
			}
			return writer.Write(row)
		}
		if file == "summary" {
			return write(nil, bill.Totals)
		}
		for _, row := range bill.Groups {
			if err := write([]string{strconv.Itoa(row.ChannelID), common.BillingCSVText(row.Channel), common.BillingCSVText(row.Model)}, row.ChannelBillTotals); err != nil {
				return err
			}
		}
		return nil
	})
}

func platformChannelBillScope(c *gin.Context) (model.ChannelBillScope, int64, bool) {
	var scope model.ChannelBillScope
	channel, ok := platformChannelBillChannel(c)
	if !ok {
		return scope, 0, false
	}
	now := common.GetTimestamp()
	from, errFrom := strconv.ParseInt(c.Query("from"), 10, 64)
	until, errUntil := strconv.ParseInt(c.Query("until"), 10, 64)
	asOf, errAsOf := strconv.ParseInt(c.DefaultQuery("as_of", strconv.FormatInt(now, 10)), 10, 64)
	if errFrom != nil || errUntil != nil || errAsOf != nil || from <= 0 || asOf <= 0 || asOf > now ||
		until <= from || until-from > 92*86400 || from >= min(until, asOf+1) {
		common.ApiErrorMsg(c, "Invalid billing statement filters")
		return scope, 0, false
	}
	return model.ChannelBillScope{From: from, Until: min(until, asOf+1), ChannelID: channel}, asOf, true
}

func platformChannelBillChannel(c *gin.Context) (*int, bool) {
	if raw, ok := c.GetQuery("channel_id"); ok {
		channel, err := strconv.Atoi(raw)
		if err != nil || channel < 0 {
			common.ApiErrorMsg(c, "Invalid billing statement filters")
			return nil, false
		}
		return &channel, true
	}
	return nil, true
}
