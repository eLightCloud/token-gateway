package model

import (
	"encoding/csv"
	"strconv"

	"github.com/QuantumNous/new-api/common"
)

func WriteChannelBillCSVMetadata(writer *csv.Writer, scope ChannelBillScope, bill *ChannelBill, source string) error {
	channel := "全部"
	if scope.ChannelID != nil {
		channel = strconv.Itoa(*scope.ChannelID)
	}
	coverage := "可用日志"
	if source != "" {
		coverage = "已采集派发凭据"
	}
	if bill.Limited {
		coverage = "记录可能不全"
	}
	return common.WriteBillingReportMetadata(writer, "报表", "渠道账单", "渠道编号", channel, "金额单位", "USD",
		"账期开始（北京时间）", common.BillingReportTime(bill.From), "账期结束（含）", common.BillingReportTime(bill.Until-1),
		"数据截至（北京时间）", common.BillingReportTime(bill.AsOf), "覆盖状态", coverage, "数据版次", bill.Version)
}
