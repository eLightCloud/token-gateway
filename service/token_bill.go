package service

import (
	"context"
	"encoding/csv"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/model"
)

func GetTokenBillSummary(filters model.TokenBillFilters) (*model.TokenBillSummary, error) {
	return model.GetTokenBillSummary(filters)
}

func GetTokenBillEntries(filters model.TokenBillFilters, page int, pageSize int) (*model.TokenBillEntriesPage, error) {
	return model.GetTokenBillEntries(filters, page, pageSize)
}

func GetTokenBillGroups(filters model.TokenBillFilters, dimension string, page int, pageSize int) (*model.TokenBillGroupsPage, error) {
	return model.GetTokenBillGroups(filters, dimension, page, pageSize)
}

func WriteTokenBillCSV(writer *csv.Writer, filters model.TokenBillFilters, amountFormatter BillingExportAmountFormatter) error {
	return WriteTokenBillCSVWithContext(context.Background(), writer, filters, amountFormatter, time.Local)
}

func WriteTokenBillCSVWithContext(ctx context.Context, writer *csv.Writer, filters model.TokenBillFilters, amountFormatter BillingExportAmountFormatter, zone *time.Location, formats ...bool) error {
	display := len(formats) > 0 && formats[0]
	headers := []string{
		"时间",
		"账单类型",
		"Request ID",
		"上游 Request ID",
		"组织",
		"用户 ID",
		"用户",
		"Token ID",
		"Token 名称",
		"模型",
		"渠道 ID",
		"渠道",
		"当前渠道 API 地址",
		"输入 Token",
		"输出 Token",
		"计费额度（退款为负）",
		"币种",
		"原始计费额度（quota，退款为负）",
		"历史汇率（1 USD 对应 CNY）",
		"历史计费金额（CNY，退款为负）",
		HistoricalBillAmountSourceColumn,
	}
	customer := filters.Perspective == model.TokenBillPerspectiveCustomer
	if display {
		headers[1], headers[15], headers[16] = "交易类型", "日志记录金额", "金额单位"
		if customer {
			headers = append(headers, "优惠金额", "计价说明")
		} else {
			headers[15] = "平台记录消费金额"
		}
		headers = append(headers, "历史换算说明")
	} else if filters.DiscountExport {
		if customer {
			headers = append(headers, BillingHistoricalConversionColumn)
			headers = append(headers, BillingDiscountCSVHeaders(false)...)
		} else {
			headers[15] = "平台记录消费"
			headers[17] = "平台记录消费（原始额度）"
			headers[19] = "平台记录消费（历史 CNY）"
		}
	}
	if err := writer.Write(headers); err != nil {
		return err
	}

	if err := model.ScanTokenBillExport(ctx, filters, func(entries []model.TokenBillEntry) error {
		for _, entry := range entries {
			amount, rate, cny := amountFormatter.HistoricalRow(entry.MoneySnapshot, int64(entry.Quota))
			source := amountFormatter.HistoricalBillAmountSource(rate)
			if display {
				amount = amountFormatter.Amount(int64(entry.Quota))
				source = "按当前显示设置换算"
			}
			record := []string{
				time.Unix(entry.CreatedAt, 0).In(zone).Format("2006-01-02 15:04:05"),
				model.TokenBillTypeLabel(entry.Type),
				BillingCSVText(entry.RequestId),
				BillingCSVText(entry.UpstreamRequestId),
				BillingCSVText(entry.OrganizationName),
				strconv.Itoa(entry.UserId),
				BillingCSVText(entry.Username),
				strconv.Itoa(entry.TokenId),
				BillingCSVText(entry.TokenName),
				BillingCSVText(entry.ModelName),
				strconv.Itoa(entry.ChannelId),
				BillingCSVText(entry.ChannelName),
				BillingCSVText(entry.ChannelAPIAddress),
				strconv.Itoa(entry.PromptTokens),
				strconv.Itoa(entry.CompletionTokens),
				amount,
				amountFormatter.Currency,
				strconv.Itoa(entry.Quota),
				rate,
				cny,
				source,
			}
			if display {
				if customer {
					discount, note := BillingDisplayDiscountCSV(entry.Pricing, entry.Type, entry.PricingStatus, amountFormatter.Amount)
					record = append(record, discount, note)
				}
				historicalNote := ""
				if rate == "" {
					historicalNote = "缺历史换算依据"
				}
				record = append(record, historicalNote)
			} else if filters.DiscountExport && customer {
				record = append(record, BillingHistoricalConversionStatus(cny != "", true))
				record = append(record, BillingDiscountCSVValues(entry.Type, entry.PricingStatus, entry.Pricing, false)...)
			}
			if err := writer.Write(record); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	writer.Flush()
	return writer.Error()
}
