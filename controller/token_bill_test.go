package controller

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tokenBillTestContext(target string) *gin.Context {
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest("GET", target, nil)
	return context
}

func TestTokenBillFiltersKeepPerspectiveAndExplicitUnknownDimensions(t *testing.T) {
	c := tokenBillTestContext("/?start_timestamp=100&end_timestamp=200&perspective=upstream&channel_id=0&model_name=")

	filters, ok := tokenBillFiltersFromQuery(c)
	require.True(t, ok)
	assert.Equal(t, model.TokenBillPerspectiveUpstream, filters.Perspective)
	assert.True(t, filters.ChannelIdSet)
	assert.True(t, filters.ModelNameSet)
	assert.Zero(t, filters.ChannelId)
	assert.Empty(t, filters.ModelName)
}

func TestTokenBillDimensionRejectsCustomerOnlyGroupingForUpstream(t *testing.T) {
	c := tokenBillTestContext("/?dimension=user")

	_, ok := tokenBillDimensionFromQuery(c, model.TokenBillPerspectiveUpstream)
	assert.False(t, ok)
	assert.True(t, c.IsAborted())
}

func TestTokenBillAPIAddressPerspectiveDefaultsToUpstreamChannelDimension(t *testing.T) {
	c := tokenBillTestContext("/?start_timestamp=100&end_timestamp=200&perspective=api_address&api_address=https%3A%2F%2Fapi.example.com%2Fv1")

	filters, ok := tokenBillFiltersFromQuery(c)
	require.True(t, ok)
	assert.Equal(t, model.TokenBillPerspectiveAPI, filters.Perspective)
	assert.True(t, filters.APIAddressSet)
	assert.Equal(t, "https://api.example.com/v1", filters.APIAddress)

	dimension, ok := tokenBillDimensionFromQuery(c, filters.Perspective)
	require.True(t, ok)
	assert.Equal(t, model.TokenBillDimensionUpstreamChannel, dimension)
}

func TestTokenBillAPIAddressPerspectiveAcceptsUpstreamModelDimension(t *testing.T) {
	c := tokenBillTestContext("/?dimension=upstream_channel_model")

	dimension, ok := tokenBillDimensionFromQuery(c, model.TokenBillPerspectiveAPI)
	require.True(t, ok)
	assert.Equal(t, model.TokenBillDimensionUpstreamModel, dimension)
}

func TestTokenBillFiltersAcceptStoredUpstreamRequestIDLength(t *testing.T) {
	requestId := strings.Repeat("u", 128)
	c := tokenBillTestContext("/?start_timestamp=100&end_timestamp=200&request_id=" + requestId)

	filters, ok := tokenBillFiltersFromQuery(c)
	require.True(t, ok)
	assert.Equal(t, requestId, filters.RequestId)
}

func TestExportTokenBillCSVRejectsInvalidBillingConfigurationBeforeCSVHeaders(t *testing.T) {
	originalQuotaPerUnit := common.QuotaPerUnit
	t.Cleanup(func() { common.QuotaPerUnit = originalQuotaPerUnit })
	common.QuotaPerUnit = 0

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest("GET", "/?start_timestamp=100&end_timestamp=200", nil)

	ExportTokenBillCSV(c)

	assert.Contains(t, recorder.Header().Get("Content-Type"), "application/json")
	assert.Empty(t, recorder.Header().Get("Content-Disposition"))
	assert.JSONEq(t, `{"success":false,"message":"QuotaPerUnit must be a finite number greater than 0"}`, recorder.Body.String())
}

func TestExportTokenBillCSVDiscardsRowsWhenGenerationFails(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest("GET", "/", nil)
	sendCompleteBillingCSV(c, "example.csv", func(_ context.Context, writer *csv.Writer) error {
		require.NoError(t, writer.Write([]string{"partial data"}))
		return errors.New("query failed on second batch")
	})
	assert.Contains(t, recorder.Header().Get("Content-Type"), "application/json")
	assert.Empty(t, recorder.Header().Get("Content-Disposition"))
	assert.NotContains(t, recorder.Body.String(), "partial data")
}

func TestPlatformBillingStatementExportRequiresPreviewVersion(t *testing.T) {
	for _, kind := range []string{"summary", "details"} {
		t.Run(kind, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest("GET", "/?from=100&until=101&as_of=101&file="+kind, nil)
			c.Set("id", 1)

			BillingStatementHandler(model.BillingStatementPlatform, true)(c)

			assert.Contains(t, recorder.Header().Get("Content-Type"), "application/json")
			assert.Empty(t, recorder.Header().Get("Content-Disposition"))
			assert.Contains(t, recorder.Body.String(), "report has changed")
		})
	}
}

func TestBillingStatementExportDistinguishesMissingConversionAndInapplicable(t *testing.T) {
	quota := int64(90)
	rows := &model.BillingStatement{Items: []model.BillingStatementRow{
		{Request: "verified", Kind: "settle", Quota: &quota, HistoricalCNY: "0.00131400"},
		{Request: "missing", Kind: "settle", Quota: &quota, Pricing: &model.BillingStatementPricing{Ratio: "0.9", Base: 100, Discount: 10}},
		{Request: "refund", Kind: "refund", Quota: &quota},
	}}
	for _, unified := range []bool{false, true} {
		var buffer bytes.Buffer
		writer := csv.NewWriter(&buffer)
		require.NoError(t, writeBillingStatementFile(writer, model.BillingStatementFilter{View: model.BillingStatementSelf}, rows, "details", time.UTC, unified))
		writer.Flush()
		require.NoError(t, writer.Error())
		reader := csv.NewReader(&buffer)
		reader.FieldsPerRecord = -1
		records, err := reader.ReadAll()
		require.NoError(t, err)
		records = records[len(records)-4:]
		assert.Equal(t, unified, slices.Contains(records[0], "历史换算状态"))
		history := slices.Index(records[0], "原始历史金额（CNY）")
		require.NotEqual(t, -1, history)
		assert.Equal(t, "0.00131400", records[1][history])
		assert.Empty(t, records[2][history])
		assert.Empty(t, records[3][history])
		if unified {
			assert.Equal(t, "已核实", records[1][history+1])
			assert.Equal(t, "缺历史换算依据", records[2][history+1])
			assert.Equal(t, "不适用", records[3][history+1])
		}
	}
}

func TestBillingDisplayCSVUsesDisplayUnitAndDoesNotExposeProofColumns(t *testing.T) {
	settings := operation_setting.GetGeneralSetting()
	displayType, quotaPerUnit, rate := settings.QuotaDisplayType, common.QuotaPerUnit, operation_setting.USDExchangeRate
	t.Cleanup(func() {
		settings.QuotaDisplayType, common.QuotaPerUnit, operation_setting.USDExchangeRate = displayType, quotaPerUnit, rate
	})
	common.QuotaPerUnit = 500000
	operation_setting.USDExchangeRate = 7.3
	quota, refund := int64(4500000), int64(-500000)
	bill := &model.BillingStatement{
		Items: []model.BillingStatementRow{
			{Kind: "settle", Request: "known", Quota: &quota, Pricing: &model.BillingStatementPricing{Base: quota}},
			{Kind: "settle", Request: "unknown", Quota: &quota},
			{Kind: "refund", Request: "known", Quota: &refund},
		},
	}
	filter := model.BillingStatementFilter{View: model.BillingStatementSelf}
	for _, tc := range []struct{ display, unit, charge, reversed, zero string }{
		{operation_setting.QuotaDisplayTypeUSD, "USD", "9.00000000", "-1.00000000", "0.00000000"},
		{operation_setting.QuotaDisplayTypeCNY, "CNY", "65.70000000", "-7.30000000", "0.00000000"},
		{operation_setting.QuotaDisplayTypeTokens, "计费额度", "4500000", "-500000", "0"},
	} {
		settings.QuotaDisplayType = tc.display
		var buffer bytes.Buffer
		writer := csv.NewWriter(&buffer)
		require.NoError(t, writeBillingDisplayStatementCSV(writer, filter, bill, "details", time.UTC))
		writer.Flush()
		require.NoError(t, writer.Error())
		assert.NotContains(t, buffer.String(), "加价")
		assert.NotContains(t, buffer.String(), "优惠状态")
		rows, err := csv.NewReader(&buffer).ReadAll()
		require.NoError(t, err)
		require.Len(t, rows, 4)
		column := func(label string) int {
			index := slices.Index(rows[0], label)
			require.GreaterOrEqual(t, index, 0)
			return index
		}
		assert.Equal(t, tc.unit, rows[1][column("金额单位")])
		assert.Equal(t, tc.charge, rows[1][column("金额")])
		assert.Equal(t, tc.zero, rows[1][column("优惠金额")])
		assert.Empty(t, rows[2][column("优惠金额")])
		assert.Equal(t, "历史优惠无法核对", rows[2][column("计价说明")])
		assert.Equal(t, tc.reversed, rows[3][column("金额")])
		assert.Equal(t, "退款", rows[3][column("交易类型")])
	}
}

func TestBillingDisplayPersonalSummaryKeepsOneTotalRow(t *testing.T) {
	filter := model.BillingStatementFilter{View: model.BillingStatementSelf}
	total := model.BillingStatementTotal{Customer: 13, Confirmed: 100, Net: 100}
	bill := &model.BillingStatement{Totals: total, Customers: []model.BillingStatementTotal{total}}
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	require.NoError(t, writeBillingDisplayStatementCSV(writer, filter, bill, "summary", time.UTC))
	writer.Flush()
	require.NoError(t, writer.Error())
	rows, err := csv.NewReader(&buffer).ReadAll()
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Equal(t, "合计", rows[1][0])
}
