package controller

import (
	"context"
	"encoding/csv"
	"github.com/QuantumNous/new-api/common"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func exportResellerStatementActivity(c *gin.Context, filter model.ResellerBillingFilter) {
	procurement := c.GetBool("reseller_procurement")
	unified := c.Query("format") == service.BillingDiscountCSVFormat
	current := common.UsesCurrentBillingReportFormat(c.Query("format"))
	display := current || c.Query("format") == service.BillingDisplayCSVFormat
	summary := display && c.Query("file") == "summary"
	filter.After, filter.Limit, filter.DiscountSummary = 0, 500, summary
	filename := "reseller-customer-activity.csv"
	if procurement {
		filename = "reseller-procurement-activity.csv"
		if display {
			filename = "reseller-settlement-activity.csv"
		}
	}
	if summary {
		filename = "summary-" + filename
	}
	zone := common.BeijingBillingLocation
	stamp := func(at int64) string {
		if at == 0 {
			return ""
		}
		return time.Unix(at, 0).In(zone).Format(time.DateTime)
	}
	num := func(value int64) string { return strconv.FormatInt(value, 10) }
	sendCompleteBillingCSV(c, filename, func(ctx context.Context, w *csv.Writer) error {
		if current {
			if err := common.WriteBillingReportMetadata(w, "报表", "代理账务活动", "代理 ID", strconv.Itoa(c.GetInt("id")),
				"账期开始（北京时间）", stamp(filter.From), "数据截至（北京时间）", stamp(filter.Until-1),
				"客户 ID", resellerBillingIdentifier(filter.CustomerID), "模型", common.BillingCSVText(filter.Model), "请求编号", common.BillingCSVText(filter.RequestID),
				"交易类型筛选", filter.Kind, "入账状态筛选", filter.Posting); err != nil {
				return err
			}
		}
		var amounts service.BillingExportAmountFormatter
		if display {
			var err error
			amounts, err = service.NewBillingDisplayAmountFormatter()
			if err != nil {
				return err
			}
		}
		return model.WithBillingStatementMainRead(ctx, func(tx *gorm.DB) error {
			if summary {
				page, err := model.QueryResellerBilling(tx, c.GetInt("id"), filter)
				if err != nil {
					return err
				}
				return writeResellerActivityDisplaySummary(w, page, amounts, stamp, procurement)
			}
			seen := 0
			header := []string{"业务时间（北京时间）", "原单 Request ID", "客户 ID", "模型", "状态", "客户额度（退款为负）", "入账时间（北京时间）", "区间截至（不含）", "发布版次"}
			if procurement {
				header = append(header, "采购变动（支出为正）", "占用变动")
			}
			if unified {
				header[5] = "折后费用（额度，退款为负）"
				header = append(header, service.BillingUsageCSVHeaders...)
				header = append(header, service.BillingDiscountCSVHeaders(false)...)
				header = append(header, "采购支出（额度）", "采购冲回（额度）", "计费差额（额度）")
				header = append(header, service.BillingDiscountCSVHeaders(true)...)
			}
			if display {
				header = resellerBillingDisplayHeader(procurement)
				if current {
					header = append(header, "操作编号", "退款单号")
				}
			}
			if err := w.Write(header); err != nil {
				return err
			}
			for {
				page, err := model.QueryResellerBilling(tx, c.GetInt("id"), filter)
				if err != nil {
					return err
				}
				seen += len(page.Items)
				if seen > 100000 {
					return model.ErrBillingReadLimit
				}
				for _, row := range page.Items {
					if display {
						record := resellerBillingDisplayRow(row, page.Until, page.ProjectionRevision, amounts, stamp, procurement)
						if current {
							record = append(record, common.BillingCSVText(row.OperationID), common.BillingCSVText(row.RefundNumber))
						}
						if err := w.Write(record); err != nil {
							return err
						}
						continue
					}
					charge := ""
					kind := row.ActivityKind
					if kind != "reserve" && kind != "release" {
						charge = num(row.CustomerDelta)
					}
					record := []string{stamp(row.OccurredAt), common.BillingCSVText(row.RequestID), strconv.Itoa(row.CustomerID), common.BillingCSVText(row.Model), billingStatementKind(kind), charge, stamp(row.ProcessedAt), stamp(filter.Until), num(page.ProjectionRevision)}
					if procurement {
						record = append(record, num(row.SpendDelta), num(row.ReserveDelta))
					}
					if unified {
						record = append(record, service.BillingUsageCSVValues(row.Usage)...)
						record = append(record, service.BillingDiscountCSVValues(kind, row.PricingStatus, row.Pricing, false)...)
						record = append(record, procurementMovementCSV(&row.CustomerDelta, &row.SpendDelta, kind)...)
						record = append(record, service.BillingDiscountCSVValues(kind, row.PricingStatus, row.ProcurementPricing, true)...)
					}
					if err := w.Write(record); err != nil {
						return err
					}
				}
				if page.NextCursor == 0 {
					return nil
				}
				filter.After = page.NextCursor
			}
		})
	})
}
