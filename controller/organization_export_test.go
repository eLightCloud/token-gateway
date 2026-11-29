package controller

import (
	"bytes"
	"encoding/csv"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteOrganizationBillingCsvIncludesConsumptionAmountContract(t *testing.T) {
	originalGeneralSetting := *operation_setting.GetGeneralSetting()
	t.Cleanup(func() {
		*operation_setting.GetGeneralSetting() = originalGeneralSetting
	})
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD

	data := organizationBillingExportData{
		Summary: &model.OrganizationBillingSummary{TotalQuota: int64(common.QuotaPerUnit)},
		Members: []model.OrganizationBillingDimension{{
			UserId:      11,
			Username:    "alice",
			DisplayName: "Alice Zhang",
			TotalQuota:  int64(common.QuotaPerUnit) / 2,
		}},
		Models: []model.OrganizationBillingDimension{{
			ModelName:  "gpt-test",
			TotalQuota: int64(common.QuotaPerUnit),
			Pricing:    &model.PricingSnapshot{QuotaType: 1, ModelPrice: 0.01},
		}},
		Channels: []model.OrganizationBillingDimension{{ChannelName: "primary", TotalQuota: int64(common.QuotaPerUnit)}},
		Trend:    []model.OrganizationBillingTrendPoint{{Period: "2026-07-15", TotalQuota: int64(common.QuotaPerUnit)}},
		Logs:     []*model.Log{{Username: "alice", ModelName: "gpt-test", ChannelName: "primary", Quota: int(common.QuotaPerUnit)}},
	}

	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	amountFormatter, err := service.NewBillingExportAmountFormatter(6)
	require.NoError(t, err)
	writeOrganizationBillingSections(writer, data)
	writeOrganizationBillingDetailRows(writer, data.Logs, amountFormatter).write(writer)
	writer.Flush()
	require.NoError(t, writer.Error())

	exported := buffer.String()
	assert.NotContains(t, exported, "消费金额,1.000000")
	assert.Contains(t, exported, "历史金额取逐笔快照")
	assert.Contains(t, exported, "用户名,显示名,消费金额,币种,消费额度(quota)")
	assert.Contains(t, exported, "模型,消费金额,币种,当前计价规则,消费额度(quota)")
	assert.Contains(t, exported, "gpt-test,,,固定价格 USD 0.01")
	assert.Contains(t, exported, "渠道,消费金额,币种,消费额度(quota)")
	assert.Contains(t, exported, "日期,消费金额,币种,消费额度(quota)")
	assert.Contains(t, exported, "模型,渠道,消费金额,币种,消费额度(quota)")
	assert.Contains(t, exported, "alice,A*********g")
	assert.NotContains(t, exported, "Alice Zhang")
	assert.False(t, strings.Contains(exported, "金额,$"), "amount must remain numeric for spreadsheet aggregation")
}

func TestOrganizationBillingCsvPreservesAggregateQuotaAboveInt32(t *testing.T) {
	originalGeneralSetting := *operation_setting.GetGeneralSetting()
	originalQuotaPerUnit := common.QuotaPerUnit
	t.Cleanup(func() {
		*operation_setting.GetGeneralSetting() = originalGeneralSetting
		common.QuotaPerUnit = originalQuotaPerUnit
	})
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD
	common.QuotaPerUnit = 500_000

	quotaAboveInt32 := int64(math.MaxInt32) + 1
	data := organizationBillingExportData{
		Summary: &model.OrganizationBillingSummary{TotalQuota: quotaAboveInt32},
	}
	testCases := []struct {
		name  string
		write func(*csv.Writer, organizationBillingExportData)
	}{
		{name: "full export", write: writeOrganizationBillingSections},
		{name: "export without channels", write: writeOrganizationBillingCsvWithoutChannels},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var buffer bytes.Buffer
			writer := csv.NewWriter(&buffer)
			testCase.write(writer, data)
			writer.Flush()
			require.NoError(t, writer.Error())

			exported := buffer.String()
			assert.NotContains(t, exported, "消费金额,4294.967296")
			assert.Contains(t, exported, "消费额度(quota),2147483648")
		})
	}
}

func TestWriteOrganizationBillingLogsCsvKeepsLegacyContract(t *testing.T) {
	logs := []*model.Log{{
		Id:                7,
		CreatedAt:         1_752_537_600,
		Type:              model.LogTypeConsume,
		UserId:            11,
		Username:          "alice",
		TokenName:         "primary-key",
		ModelName:         "gpt-test",
		Quota:             500_000,
		PromptTokens:      120,
		CompletionTokens:  30,
		ChannelId:         9,
		ChannelName:       "primary",
		RequestId:         "req-local",
		UpstreamRequestId: "req-upstream",
		Content:           "consume test",
	}}

	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	writeOrganizationBillingLogsCsv(writer, logs)
	writer.Flush()
	require.NoError(t, writer.Error())

	records, err := csv.NewReader(strings.NewReader(buffer.String())).ReadAll()
	require.NoError(t, err)
	require.Len(t, records, 2)
	assert.Equal(t, []string{
		"id",
		"created_at",
		"type",
		"user_id",
		"username",
		"token_name",
		"model_name",
		"quota",
		"prompt_tokens",
		"completion_tokens",
		"channel_id",
		"channel_name",
		"request_id",
		"upstream_request_id",
		"content",
	}, records[0])
	assert.Equal(t, []string{
		"7",
		"1752537600",
		"2",
		"11",
		"alice",
		"primary-key",
		"gpt-test",
		"500000",
		"120",
		"30",
		"9",
		"primary",
		"req-local",
		"req-upstream",
		"consume test",
	}, records[1])
}

func TestWriteOrganizationBillingDisplayLogsCsvMatchesTableView(t *testing.T) {
	originalGeneralSetting := *operation_setting.GetGeneralSetting()
	t.Cleanup(func() {
		*operation_setting.GetGeneralSetting() = originalGeneralSetting
	})
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeUSD

	logs := []*model.Log{{
		CreatedAt:        time.Date(2025, time.July, 15, 0, 0, 0, 0, time.UTC).Unix(),
		UserId:           11,
		Username:         "alice",
		ModelName:        "gpt-test",
		Quota:            int(common.QuotaPerUnit),
		PromptTokens:     120,
		CompletionTokens: 30,
		ChannelId:        9,
		ChannelName:      "primary",
	}}

	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	amountFormatter, err := service.NewBillingExportAmountFormatter(6)
	require.NoError(t, err)
	writeOrganizationBillingDisplayLogsCsvHeader(writer)
	writeOrganizationBillingDisplayLogsCsvRows(
		writer,
		logs,
		time.FixedZone("UTC+8", 8*60*60),
		amountFormatter,
		nil,
	)
	writer.Flush()
	require.NoError(t, writer.Error())

	records, err := csv.NewReader(strings.NewReader(buffer.String())).ReadAll()
	require.NoError(t, err)
	require.Len(t, records, 2)
	assert.Equal(t, []string{
		"时间",
		"用户",
		"模型",
		"消费金额",
		"币种",
		"提示词 Token",
		"补全 Token",
		historicalExchangeRateColumn,
		historicalAmountColumn,
		service.HistoricalBillAmountSourceColumn,
	}, records[0])
	assert.Equal(t, []string{
		"2025-07-15 08:00:00",
		"alice",
		"gpt-test",
		"1.000000",
		"USD",
		"120",
		"30",
		"",
		"",
		"按导出时的显示配置折算",
	}, records[1])
}

func TestDefaultOrganizationBillingLogExportRangeUsesCurrentLocalMonth(t *testing.T) {
	location := time.FixedZone("UTC+8", 8*60*60)
	now := time.Date(2026, time.July, 19, 12, 30, 0, 0, location)

	filters := defaultOrganizationBillingLogExportRange(
		model.OrganizationBillingFilters{},
		location,
		now,
	)

	assert.Equal(t, time.Date(2026, time.July, 1, 0, 0, 0, 0, location).Unix(), filters.StartTimestamp)
	assert.Equal(t, time.Date(2026, time.August, 1, 0, 0, 0, 0, location).Unix()-1, filters.EndTimestamp)
}

func TestDefaultOrganizationBillingLogExportRangePreservesSelectedRange(t *testing.T) {
	selected := model.OrganizationBillingFilters{
		StartTimestamp: 100,
		EndTimestamp:   200,
	}

	filters := defaultOrganizationBillingLogExportRange(
		selected,
		time.UTC,
		time.Date(2026, time.July, 19, 0, 0, 0, 0, time.UTC),
	)

	assert.Equal(t, selected, filters)
}

func TestInvoiceCSVAmountRejectsInvalidInternalAmount(t *testing.T) {
	_, err := invoiceCSVAmount("not-an-amount")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid organization invoice amount")
}

func TestOrganizationBillingExportTotalsUseEachRecordedRate(t *testing.T) {
	display := operation_setting.GetGeneralSetting()
	previousDisplay, previousRate := display.QuotaDisplayType, operation_setting.USDExchangeRate
	t.Cleanup(func() {
		display.QuotaDisplayType, operation_setting.USDExchangeRate = previousDisplay, previousRate
	})
	display.QuotaDisplayType = operation_setting.QuotaDisplayTypeCNY
	operation_setting.USDExchangeRate = 9
	formatter, err := service.NewBillingExportAmountFormatter(6)
	require.NoError(t, err)
	logs := []*model.Log{
		{Quota: 50_000, Other: `{"money_snapshot":{"exchange_rate":"7.3","quota_per_unit":"500000","amount":"0.73000000"}}`},
		{Quota: 50_000, Other: `{"money_snapshot":{"exchange_rate":"8","quota_per_unit":"500000","amount":"0.80000000"}}`},
		{Quota: 50_000},
	}
	var output bytes.Buffer
	writer := csv.NewWriter(&output)
	var totals organizationHistoricalTotals
	totals.combine(writeOrganizationBillingDetailRows(writer, logs[:1], formatter))
	totals.combine(writeOrganizationBillingDetailRows(writer, logs[1:], formatter))
	totals.write(writer)
	writer.Flush()
	require.NoError(t, writer.Error())
	assert.Contains(t, output.String(), "已记录金额小计（CNY）,1.5300000000")
	assert.Contains(t, output.String(), "缺少历史汇率的明细数,1")
	assert.Contains(t, output.String(), "0.730000,CNY,50000")
	assert.Contains(t, output.String(), "0.800000,CNY,50000")
	assert.Contains(t, output.String(), "0.900000,CNY,50000,0,0,,,,")

	for _, tc := range []struct {
		name string
		log  *model.Log
		want string
	}{
		{"unknown", logs[2], ""},
		{"recorded zero", &model.Log{Other: `{"money_snapshot":{"exchange_rate":"8","quota_per_unit":"500000","amount":"0.00000000"}}`}, "0.0000000000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var result bytes.Buffer
			writer := csv.NewWriter(&result)
			writeOrganizationBillingDetailRows(writer, []*model.Log{tc.log}, formatter).write(writer)
			writer.Flush()
			require.NoError(t, writer.Error())
			assert.Contains(t, result.String(), "已记录金额小计（CNY）,"+tc.want+"\n")
		})
	}
}
