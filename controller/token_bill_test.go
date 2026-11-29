package controller

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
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

func TestPlatformCustomerBillCSVMatchesTheUSDLedger(t *testing.T) {
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	bill := &model.CustomerBill{
		Customer: 42, Name: "=example", From: 100, Until: 201, Currency: "USD", Opening: "100",
		Inflow: "50", Outflow: "35", Closing: "115", Consumption: "35", Refund: "10", Net: "25", Discount: "5",
		DiscountCoverage: model.BillingDiscountCoverage{Eligible: 3, Verified: 2},
		Wallet: []model.CustomerBillRow{
			{At: 110, Kind: "topup", Amount: "40", Balance: "140", Reference: "top-up-1"},
			{At: 115, Kind: "adjustment", Amount: "10", Balance: "150", Adjustment: &model.CustomerBillAdjustment{Operator: "Finance", Mode: "add", Before: "140", After: "150"}},
		},
		Expenses: []model.CustomerBillRow{
			{At: 120, Kind: "settle", Amount: "35", Discount: "5", Request: "request-1"},
			{At: 121, Kind: "settle", Amount: "0", Discount: "0", Request: "request-zero"},
			{At: 122, Kind: "settle", Amount: "0", Request: "request-missing"},
			{At: 130, Kind: "refund", Amount: "-10", Request: "request-1", Refund: "refund-1"},
		},
	}
	require.NoError(t, writePlatformCustomerBillCSV(writer, bill, time.FixedZone("Beijing", 8*3600)))
	assert.NotContains(t, buffer.String(), "CNY")
	assert.NotContains(t, buffer.String(), "基础费用")
	reader := csv.NewReader(&buffer)
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	require.NoError(t, err)
	require.Equal(t, []string{"文件格式版本", common.BillingReportFormat}, rows[0][:2])
	rows = rows[1:]
	assert.Equal(t, "'=example", rows[1][0])
	assert.Equal(t, "USD", rows[1][4])
	assert.Equal(t, []string{"100", "50", "35", "115", "35", "5", "10", "25", "优惠金额仅含可核对的消费"}, rows[3])
	assert.Equal(t, []string{"40", "140", "top-up-1"}, rows[6][2:5])
	assert.Empty(t, rows[7][4])
	assert.Equal(t, []string{"Finance", "调增", "140"}, rows[7][8:])
	assert.Equal(t, "-10", rows[len(rows)-1][2])
	assert.Equal(t, []string{"request-1", "refund-1", "", ""}, rows[len(rows)-1][5:9])
	assert.Equal(t, []string{"0", ""}, rows[len(rows)-3][7:9])
	assert.Equal(t, []string{"", ""}, rows[len(rows)-2][7:9])
	for _, sample := range []struct {
		coverage     model.BillingDiscountCoverage
		amount, note string
	}{
		{model.BillingDiscountCoverage{}, "", ""},
		{model.BillingDiscountCoverage{Eligible: 1}, "", ""},
	} {
		buffer.Reset()
		bill.Discount, bill.DiscountCoverage = sample.amount, sample.coverage
		require.NoError(t, writePlatformCustomerBillCSV(csv.NewWriter(&buffer), bill, time.UTC))
		reader := csv.NewReader(&buffer)
		reader.FieldsPerRecord = -1
		rows, err := reader.ReadAll()
		require.NoError(t, err)
		assert.Equal(t, sample.amount, rows[4][5])
		assert.Equal(t, sample.note, rows[4][8])
	}

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest("GET", "/?customer_id=42&from=100&until=201&as_of=200", nil)
	ExportPlatformCustomerBill(c)
	assert.Empty(t, recorder.Header().Get("Content-Disposition"))
	assert.Contains(t, recorder.Body.String(), "report has changed")
}

func TestPlatformCustomerBillTransactionsCSVUsesAllFilteredRows(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/transactions.db"), &gorm.Config{})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	mainDB, logDB := model.DB, model.LOG_DB
	mainKind, logKind := common.MainDatabaseType(), common.LogDatabaseType()
	logging, unit := common.LogConsumeEnabled, common.QuotaPerUnit
	model.DB, model.LOG_DB = db, db
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	common.LogConsumeEnabled, common.QuotaPerUnit = true, 500_000
	t.Cleanup(func() {
		model.DB, model.LOG_DB = mainDB, logDB
		common.SetDatabaseTypes(mainKind, logKind)
		common.LogConsumeEnabled, common.QuotaPerUnit = logging, unit
		require.NoError(t, pool.Close())
	})
	require.NoError(t, db.AutoMigrate(
		&model.User{}, &model.ResellerIdentity{}, &model.Organization{}, &model.OrganizationMember{},
		&model.ResellerBillingReceipt{}, &model.ResellerRequest{}, &model.ResellerEvent{}, &model.ResellerQuotaAdjustment{},
		&model.UserQuotaAdjustment{}, &model.TopUp{}, &model.Checkin{}, &model.Redemption{}, &model.SubscriptionOrder{},
		&model.PlatformWalletRefund{}, &model.Log{}, &model.Task{}, &model.Midjourney{}, &model.TaskSettlementJournal{}, &model.WalletMovement{},
		&model.OrganizationInvoiceLogRetention{}, &model.CustomerBillIssue{}, &model.CustomerBillIssuedCharge{}, &model.CustomerBillReconciliation{},
	))
	from := time.Date(2020, 10, 1, 0, 0, 0, 0, time.FixedZone("Beijing", 8*3600)).Unix()
	n := model.BillingStatementPageSize + 1
	const quota = 131
	subtotal := int64(n * quota)
	startBalance := int64(common.QuotaPerUnit)
	customer := model.User{
		Username: "csv-transactions", DisplayName: "=customer", AffCode: "csvtx",
		Role: common.RoleCommonUser, CreatedAt: from, Quota: startBalance - subtotal,
	}
	require.NoError(t, db.Create(&customer).Error)
	require.NoError(t, db.Create(&model.TopUp{
		UserId: customer.Id, TradeNo: "topup-1", CreditedQuota: startBalance, Status: "success", CompleteTime: from + 1,
	}).Error)
	var requests []model.ResellerRequest
	var receipts []model.ResellerBillingReceipt
	delta := int64(-quota)
	const reserve = int64(33)
	firstDelta := delta + reserve
	for i := range n {
		request, operation := fmt.Sprintf("request-%d", i), fmt.Sprintf("operation-%d", i)
		evidence := types.PersonalBillingFact{
			RequestID: request, OperationID: operation, Kind: "settle", UserID: customer.Id, Model: "example", CustomerTarget: quota,
			Usage: map[string]float64{"input_tokens": 12, "output_tokens": 7},
		}
		if i == 0 {
			evidence.BaseQuota, evidence.CustomerRatio = quota*2, 500_000
			evidence.PricingVersion, evidence.PricingSource = model.RealtimePricingVersion, "user"
		}
		fact, err := common.Marshal(evidence)
		require.NoError(t, err)
		requests = append(requests, model.ResellerRequest{ID: request, CustomerUserID: customer.Id, OriginalOperationID: operation})
		receipts = append(receipts, model.ResellerBillingReceipt{
			OperationID: operation, Fact: string(fact), WalletUserID: &customer.Id, WalletDelta: &delta, OccurredAt: from + 100 + int64(i),
		})
	}
	receipts[0].WalletDelta = &firstDelta
	require.NoError(t, db.Create(&requests).Error)
	require.NoError(t, db.Create(&receipts).Error)
	require.NoError(t, db.Create(&model.WalletMovement{
		ID: "csv-preconsume", UserID: customer.Id, OccurredAt: from + 99,
		RequestID: "request-0", OperationID: "preconsume:request-0", Kind: "wallet_reserve",
		Delta: -reserve, BalanceAfter: new(startBalance - reserve),
	}).Error)

	scope := fmt.Sprintf("?customer_id=%d&from=%d&until=%d&as_of=%d&transaction_kind=expenses", customer.Id, from, from+200, from+200)
	list := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(list)
	c.Request = httptest.NewRequest("GET", "/"+scope+"&transaction_page=1", nil)
	PlatformCustomerBill(c)
	var preview struct {
		Success bool
		Data    struct {
			Version             string
			Transactions        []model.CustomerBillTransaction
			More                bool   `json:"transactions_more"`
			TransactionsVersion string `json:"transactions_version"`
		}
	}
	require.NoError(t, common.Unmarshal(list.Body.Bytes(), &preview))
	require.True(t, preview.Success, list.Body.String())
	require.Len(t, preview.Data.Transactions, model.BillingStatementPageSize)
	assert.True(t, preview.Data.More)
	require.NotEmpty(t, preview.Data.Version)
	require.NotEmpty(t, preview.Data.TransactionsVersion)
	require.Len(t, preview.Data.Transactions[0].Movements, 2)

	export := httptest.NewRecorder()
	c, _ = gin.CreateTestContext(export)
	c.Request = httptest.NewRequest("GET", "/"+scope+"&transaction_page=1&version="+preview.Data.TransactionsVersion, nil)
	ExportPlatformCustomerBillTransactions(c)
	require.Contains(t, export.Header().Get("Content-Disposition"), "customer-bill-transactions-")
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(export.Body.String(), "\ufeff")))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	require.NoError(t, err)
	require.Len(t, records, n+2)
	assert.Equal(t, []string{"文件格式版本", common.BillingReportFormat, "报表", "客户交易明细"}, records[0][:4])
	records = records[1:]
	assert.Equal(t, []string{"钱包变动金额（入账为正）", "金额", "变更后余额"}, records[0][6:9])
	assert.Equal(t, []string{fmt.Sprint(customer.Id), "'=customer", "USD"}, records[1][:3])
	assert.Equal(t, []string{"-0.000262", "0.000262", "0.999738", "钱包已核对"}, records[1][6:10])
	assert.Equal(t, "0.000262", records[1][10])
	assert.Empty(t, records[1][18])
	assert.Empty(t, records[2][10])
	assert.Empty(t, records[2][18])
	assert.Contains(t, records[1][19], "钱包暂扣 | -0.000066")
	assert.Contains(t, records[1][19], "-0.000196")
	assert.Equal(t, []string{"输入 Token", "输出 Token"}, records[0][20:22])
	assert.Equal(t, []string{"12", "7"}, records[1][20:22])
	assert.Equal(t, []string{"-0.000262", "0.000262", "0.986638"}, records[len(records)-1][6:9])
	assert.Equal(t, "operation-50", records[len(records)-1][13])
	assert.NotContains(t, export.Body.String(), "topup-1")
	var issued int64
	require.NoError(t, db.Model(&model.CustomerBillIssue{}).Count(&issued).Error)
	assert.Zero(t, issued)

	empty := httptest.NewRecorder()
	c, _ = gin.CreateTestContext(empty)
	c.Request = httptest.NewRequest("GET", "/"+scope+"&transaction_reference=missing&version="+preview.Data.TransactionsVersion, nil)
	ExportPlatformCustomerBillTransactions(c)
	require.Contains(t, empty.Header().Get("Content-Disposition"), "customer-bill-transactions-")
	reader = csv.NewReader(strings.NewReader(strings.TrimPrefix(empty.Body.String(), "\ufeff")))
	reader.FieldsPerRecord = -1
	lines, err := reader.ReadAll()
	require.NoError(t, err)
	require.Len(t, lines, 2)
	assert.Contains(t, lines[0], "missing")
	assert.Equal(t, records[0], lines[1])

	outOfRange := httptest.NewRecorder()
	c, _ = gin.CreateTestContext(outOfRange)
	c.Request = httptest.NewRequest("GET", "/"+scope+"&transaction_page=2001", nil)
	PlatformCustomerBill(c)
	require.NoError(t, common.Unmarshal(outOfRange.Body.Bytes(), &preview))
	require.True(t, preview.Success, outOfRange.Body.String())
	assert.Empty(t, preview.Data.Transactions)
	assert.False(t, preview.Data.More)

	stale := httptest.NewRecorder()
	c, _ = gin.CreateTestContext(stale)
	c.Request = httptest.NewRequest("GET", "/"+scope+"&version=stale", nil)
	ExportPlatformCustomerBillTransactions(c)
	assert.Empty(t, stale.Header().Get("Content-Disposition"))
	assert.Contains(t, stale.Body.String(), errBillingExportVersionChanged.Error())

	t.Run("only the posting month issues the recovered ordinary expense", func(t *testing.T) {
		zone := time.FixedZone("Beijing", 8*3600)
		boundary := time.Unix(from, 0).In(zone).AddDate(0, 1, 0).Unix()
		end := time.Unix(boundary, 0).In(zone).AddDate(0, 1, 0).Unix()
		const requestID = "ordinary-posting-month"
		op := "settle:" + requestID
		ordinary := model.User{Username: requestID, AffCode: "posting-month", Role: common.RoleCommonUser, CreatedAt: from, Quota: 899}
		require.NoError(t, db.Create(&ordinary).Error)
		require.NoError(t, db.Create(&model.TopUp{UserId: ordinary.Id, TradeNo: "posting-month-topup", CreditedQuota: 1000, Status: "success", CompleteTime: from + 10}).Error)
		require.NoError(t, db.Create(&model.Log{UserId: ordinary.Id, Type: model.LogTypeConsume, CreatedAt: boundary - 1,
			RequestId: requestID, BillingOperationId: &op, BillingSource: "wallet", ModelName: "recovered-model", Quota: 101, Other: "{}"}).Error)
		require.NoError(t, db.Create(&model.WalletMovement{ID: model.PersonalOperationID("wallet", op), UserID: ordinary.Id, OccurredAt: boundary + 1,
			RequestID: requestID, OperationID: op, Kind: "usage", Delta: -101, BalanceAfter: new(int64(899))}).Error)
		for _, period := range [][2]int64{{from, boundary}, {boundary, end}} {
			filter := model.BillingStatementFilter{View: model.BillingStatementPlatform,
				Customer: ordinary.Id, From: period[0], Until: period[1], AsOf: period[1] - 1}
			bill, err := model.ReadCustomerBill(t.Context(), filter, 0, 0, "")
			require.NoError(t, err)
			requestURL := fmt.Sprintf("/?customer_id=%d&from=%d&until=%d&as_of=%d&version=%s",
				ordinary.Id, filter.From, filter.Until, filter.AsOf, bill.Version)
			export := func() string {
				out := httptest.NewRecorder()
				context, _ := gin.CreateTestContext(out)
				context.Request = httptest.NewRequest(http.MethodGet, requestURL, nil)
				ExportPlatformCustomerBill(context)
				require.Contains(t, out.Header().Get("Content-Disposition"), "customer-bill-")
				return out.Body.String()
			}
			missing := httptest.NewRecorder()
			read, _ := gin.CreateTestContext(missing)
			read.Request = httptest.NewRequest(http.MethodGet, requestURL, nil)
			ExportPlatformCustomerBill(read)
			assert.Empty(t, missing.Header().Get("Content-Disposition"))
			var archived int64
			require.NoError(t, db.Model(&model.CustomerBillIssue{}).Where("version = ?", bill.Version).Count(&archived).Error)
			assert.Zero(t, archived)

			target := strings.Split(requestURL, "&version=")[0]
			post := func(site string) *httptest.ResponseRecorder {
				out := httptest.NewRecorder()
				request, _ := gin.CreateTestContext(out)
				request.Request = httptest.NewRequest(http.MethodPost, target, strings.NewReader(fmt.Sprintf(`{"version":%q}`, bill.Version)))
				request.Request.Header.Set("Content-Type", "application/json")
				request.Request.Header.Set("Sec-Fetch-Site", site)
				request.Set("id", 77)
				IssuePlatformCustomerBill(request)
				return out
			}
			assert.Equal(t, http.StatusForbidden, post("cross-site").Code)
			require.Contains(t, post("same-origin").Body.String(), `"success":true`)
			require.Contains(t, post("same-origin").Body.String(), `"success":true`)
			var issue model.CustomerBillIssue
			require.NoError(t, db.Where("version = ?", bill.Version).Take(&issue).Error)
			assert.Equal(t, 77, issue.IssuedBy)
			first := export()
			if filter.From == from {
				assert.NotContains(t, first, "recovered-model")
			} else {
				assert.Contains(t, first, "0.000202,recovered-model,"+op+","+requestID)
				assert.Equal(t, first, export())
			}
		}
	})

	t.Run("complete wallet alone cannot issue a bill with a missing expense", func(t *testing.T) {
		ordinary := model.User{Username: "no-consume-log", AffCode: "missinglog", Role: common.RoleCommonUser, CreatedAt: from, Quota: 899}
		require.NoError(t, db.Create(&ordinary).Error)
		require.NoError(t, db.Create(&model.TopUp{UserId: ordinary.Id, TradeNo: "missing-log-topup", CreditedQuota: 1000, Status: "success", CompleteTime: from + 10}).Error)
		require.NoError(t, db.Create(&model.WalletMovement{ID: "missing-log-movement", UserID: ordinary.Id, OccurredAt: from + 11,
			RequestID: "no-consume-log", OperationID: "settle:no-consume-log", Kind: "usage", Delta: -101, BalanceAfter: new(int64(899)),
		}).Error)
		target := model.BillingStatementFilter{View: model.BillingStatementPlatform, Customer: ordinary.Id, From: from, Until: from + 200, AsOf: from + 200}
		current, err := model.ReadCustomerBill(t.Context(), target, 0, 0, "")
		require.NoError(t, err)
		require.NotEmpty(t, current.Closing)
		require.True(t, current.ExpenseCoverageLimited)
		recorder := httptest.NewRecorder()
		request, _ := gin.CreateTestContext(recorder)
		request.Request = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/?customer_id=%d&from=%d&until=%d&as_of=%d",
			ordinary.Id, target.From, target.Until, target.AsOf), strings.NewReader(fmt.Sprintf(`{"version":%q}`, current.Version)))
		request.Request.Header.Set("Content-Type", "application/json")
		IssuePlatformCustomerBill(request)
		assert.Empty(t, recorder.Header().Get("Content-Disposition"))
		assert.Contains(t, recorder.Body.String(), errCustomerBillUnderReview.Error())
		var issued int64
		require.NoError(t, db.Model(&model.CustomerBillIssue{}).Where("customer_id = ?", ordinary.Id).Count(&issued).Error)
		assert.Zero(t, issued)
	})
}

func TestPlatformCustomerBillExportServesIssuedOriginalDuringRetry(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/issued.db"), &gorm.Config{})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	previous, previousLogs := model.DB, model.LOG_DB
	mainKind, logKind := common.MainDatabaseType(), common.LogDatabaseType()
	model.DB, model.LOG_DB = db, db
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	t.Cleanup(func() {
		model.DB, model.LOG_DB = previous, previousLogs
		common.SetDatabaseTypes(mainKind, logKind)
		require.NoError(t, pool.Close())
	})
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.ResellerIdentity{}, &model.CustomerBillIssue{}, &model.CustomerBillReconciliation{}))
	zone := time.FixedZone("Beijing", 8*3600)
	from := time.Date(2020, 10, 1, 0, 0, 0, 0, zone)
	bill := &model.CustomerBill{
		Customer: 221, From: from.Unix(), Until: from.AddDate(0, 1, 0).Unix(),
		AsOf: from.AddDate(0, 1, 1).Unix(), Version: "original-221", Currency: "USD",
		Opening: "0", Inflow: "300", Outflow: "27", Closing: "273",
	}
	original := []byte("\ufeff客户,旧版出具金额\r\n历史客户,273\r\n")
	require.NoError(t, model.SaveCustomerBillIssue(t.Context(), bill, original))
	require.NoError(t, db.Create(&model.CustomerBillReconciliation{
		CustomerID: bill.Customer, MonthStart: bill.From, RetryAt: common.GetTimestamp(),
	}).Error)

	for _, customer := range []int{bill.Customer, bill.Customer + 1} {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		target := fmt.Sprintf("/?customer_id=%d&from=%d&until=%d&as_of=%d&version=%s",
			customer, bill.From, bill.Until, bill.AsOf, bill.Version)
		c.Request = httptest.NewRequest("GET", target, nil)
		ExportPlatformCustomerBill(c)
		if customer == bill.Customer {
			assert.Contains(t, recorder.Header().Get("Content-Disposition"), "customer-bill-221-20201001-20201031.csv")
			assert.Equal(t, original, recorder.Body.Bytes())
		} else {
			assert.Contains(t, recorder.Body.String(), errBillingExportVersionChanged.Error())
			assert.Empty(t, recorder.Header().Get("Content-Disposition"))
		}
	}

	t.Run("the live month still lists the published original after the cutoff advances", func(t *testing.T) {
		issued := &model.CustomerBill{Customer: 222, From: bill.From, AsOf: bill.From + 45,
			Until: bill.From + 46, Version: "first-live-original"}
		require.NoError(t, model.SaveCustomerBillIssue(t.Context(), issued, original, 77))
		latest, err := model.LatestCustomerBillIssue(t.Context(), model.BillingStatementFilter{
			Customer: issued.Customer, From: issued.From, Until: issued.Until + 10, AsOf: issued.AsOf + 10,
		})
		require.NoError(t, err)
		require.NotNil(t, latest)
		assert.Equal(t, issued.Version, latest.Version)
		assert.Equal(t, issued.Until, latest.Until)
		assert.Equal(t, issued.AsOf, latest.AsOf)
	})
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
		require.NoError(t, writeBillingDisplayStatementCSV(writer, filter, bill, "details", time.UTC, true))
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
	require.NoError(t, writeBillingDisplayStatementCSV(writer, filter, bill, "summary", time.UTC, true))
	writer.Flush()
	require.NoError(t, writer.Error())
	rows, err := csv.NewReader(&buffer).ReadAll()
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Equal(t, "合计", rows[1][0])
}
