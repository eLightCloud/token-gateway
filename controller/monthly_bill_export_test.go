package controller

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func monthlyBillResponse(query string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/reconciliation/transactions/monthly-export?"+query, nil)
	c.Set("id", 1)
	ExportMonthlyBill(c)
	return w
}

func TestMonthlyBillWindowAndValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Date(2026, 12, 31, 16, 0, 0, 0, time.UTC)
	start, end := monthlyBillWindow(now, "previous")
	assert.Equal(t, "2026-12-01 00:00:00", start.Format(time.DateTime))
	assert.Equal(t, now.Unix(), end)
	start, end = monthlyBillWindow(now, "current")
	assert.Equal(t, "2027-01-01 00:00:00", start.Format(time.DateTime))
	assert.Equal(t, now.Unix()+1, end)
	for _, query := range []string{"kind=customer", "kind=invalid&period=current", "kind=channel&period=all",
		"kind=customer&period=current&from=1", "kind=customer&kind=channel&period=current"} {
		w := monthlyBillResponse(query)
		assert.Contains(t, w.Body.String(), "Invalid monthly bill export options", query)
		assert.Empty(t, w.Header().Get("Content-Disposition"))
	}
}

// Reopen all files, including the ZIP central directory and each CSV part.
func readMonthlyBill(t *testing.T, query string) (*excelize.File, [][]string, [][]string) {
	t.Helper()
	w := monthlyBillResponse(query)
	require.Equal(t, "application/zip", w.Header().Get("Content-Type"), w.Body.String())
	require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	require.NoError(t, err)
	var book *excelize.File
	var details, exceptions [][]string
	for _, f := range z.File {
		input, err := f.Open()
		require.NoError(t, err)
		data, err := io.ReadAll(input)
		require.NoError(t, err)
		require.NoError(t, input.Close())
		if strings.HasSuffix(f.Name, "汇总.xlsx") {
			book, err = excelize.OpenReader(bytes.NewReader(data))
			require.NoError(t, err)
			t.Cleanup(func() { assert.NoError(t, book.Close()) })
			continue
		}
		require.True(t, bytes.HasPrefix(data, []byte("\xEF\xBB\xBF")))
		rows, err := csv.NewReader(bytes.NewReader(data[3:])).ReadAll()
		require.NoError(t, err)
		require.NotEmpty(t, rows)
		if f.Name == "待核对及退款（明细摘录）.csv" {
			exceptions = rows[1:]
		} else {
			require.True(t, strings.HasPrefix(f.Name, "逐请求明细/"))
			details = append(details, rows[1:]...)
		}
	}
	require.NotNil(t, book)
	return book, details, exceptions
}

func checkMonthlyValues(t *testing.T, book *excelize.File, sheet string, cells map[string]float64) {
	t.Helper()
	for cell, expected := range cells {
		raw, err := book.GetCellValue(sheet, cell, excelize.Options{RawCellValue: true})
		require.NoError(t, err)
		value, err := strconv.ParseFloat(raw, 64)
		require.NoError(t, err, "%s!%s", sheet, cell)
		assert.Equal(t, expected, value, "%s!%s", sheet, cell)
	}
}

func monthlyBillDatabase(t *testing.T, kind common.DatabaseType, dsn string) *gorm.DB {
	t.Helper()
	if kind != common.DatabaseTypeMySQL {
		db, _ := newAuditTestDatabase(t, string(kind), dsn)
		return db
	}
	// MySQL fixtures grant access to disposable databases, not CREATE DATABASE.
	db, err := gorm.Open(mysql.Open(dsn))
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, pool.Close()) })
	tables, err := db.Migrator().GetTables()
	require.NoError(t, err)
	require.Empty(t, tables, "use an empty MySQL test database")
	return db
}

func createMonthlyBillTables(t *testing.T, db *gorm.DB, tables ...any) {
	t.Helper()
	for _, table := range tables {
		require.NoError(t, db.Migrator().CreateTable(table))
		t.Cleanup(func() { assert.NoError(t, db.Migrator().DropTable(table)) })
	}
}

func TestMonthlyBillExportDatabaseMatrix(t *testing.T) {
	gin.SetMode(gin.TestMode)
	enabled, unit := common.LogConsumeEnabled, common.QuotaPerUnit
	common.LogConsumeEnabled, common.QuotaPerUnit = true, 500_000
	t.Cleanup(func() { common.LogConsumeEnabled, common.QuotaPerUnit = enabled, unit })
	for _, tc := range []struct {
		name            string
		main, logs      common.DatabaseType
		mainEnv, logEnv string
	}{
		{"sqlite", "sqlite", "sqlite", "", ""},
		{"sqlite_split", "sqlite", "sqlite", "", "sqlite"},
		{"mysql", "mysql", "mysql", "TEST_MYSQL_DSN", ""},
		{"mysql_split", "mysql", "mysql", "TEST_MYSQL_DSN", "TEST_MYSQL_LOG_DSN"},
		{"postgres", "postgres", "postgres", "TEST_POSTGRES_DSN", ""},
		{"postgres_split", "postgres", "postgres", "TEST_POSTGRES_DSN", "TEST_POSTGRES_LOG_DSN"},
		{"clickhouse", "sqlite", "clickhouse", "", "TEST_INVOICE_CLICKHOUSE_DSN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, name := range []string{tc.mainEnv, tc.logEnv} {
				if name != "" && name != "sqlite" && os.Getenv(name) == "" {
					t.Skip(name + " is not configured")
				}
			}
			main := monthlyBillDatabase(t, tc.main, os.Getenv(tc.mainEnv))
			logs := main
			if tc.logEnv != "" {
				logs = monthlyBillDatabase(t, tc.logs, os.Getenv(tc.logEnv))
			}
			useLogExportDatabases(t, main, logs, tc.main, tc.logs)
			createMonthlyBillTables(t, main, &model.User{}, &model.ResellerIdentity{}, &model.ResellerRequest{},
				&model.ResellerBillingReceipt{}, &model.ResellerEvent{}, &model.OrganizationInvoiceLogRetention{}, &model.Channel{},
				&model.ChannelBillCatalogEntry{}, &model.ChannelBillDay{}, &model.ChannelBillSnapshotEntry{}, &model.ChannelBillSnapshotGroup{})
			if tc.logs == common.DatabaseTypeClickHouse {
				require.NoError(t, logs.Exec(releasedClickHouseLogSchema).Error)
				require.NoError(t, logs.Exec("ALTER TABLE logs ADD COLUMN billing_operation_id Nullable(String), ADD COLUMN billing_source String DEFAULT ''").Error)
			} else {
				createMonthlyBillTables(t, logs, &model.Log{})
			}
			versionSQL := "SELECT version()"
			if tc.logs == common.DatabaseTypeSQLite {
				versionSQL = "SELECT sqlite_version()"
			}
			var version string
			require.NoError(t, logs.Raw(versionSQL).Scan(&version).Error)
			t.Logf("database version %s", version)
			start, end := monthlyBillWindow(time.Now(), "previous")
			from := start.Unix()
			require.NoError(t, main.Create(&[]model.User{{Id: 7, Username: "alice", DisplayName: "=1+1", AffCode: "alice", Role: common.RoleCommonUser},
				{Id: 8, Username: "sam", AffCode: "sam", Role: common.RoleCommonUser}}).Error)
			require.NoError(t, main.Create(&model.ResellerIdentity{UserID: 8, Kind: "agent_customer", AgentUserID: 9}).Error)
			fact := types.PersonalBillingFact{UserID: 7, RequestID: "direct", OperationID: "original", Kind: "settle", CustomerTarget: 125000}
			data, err := common.Marshal(fact)
			require.NoError(t, err)
			require.NoError(t, main.Create(&model.ResellerRequest{ID: fact.RequestID, CustomerUserID: 7, OriginalOperationID: fact.OperationID}).Error)
			require.NoError(t, main.Create(&model.ResellerBillingReceipt{OperationID: fact.OperationID, Fact: string(data), OccurredAt: from + 1}).Error)
			require.NoError(t, main.Create(&model.ResellerEvent{RequestID: "agent", CustomerUserID: 8, AgentUserID: 9, Kind: "settle", CustomerTarget: 250000, OccurredAt: from + 2}).Error)
			op, unknownOp := "settle:wallet", "settle:unknown"
			records := []model.Log{
				{CreatedAt: from - 1, Type: 2, RequestId: "before"},
				{CreatedAt: from, Type: 2, UserId: 7, RequestId: "wallet", BillingOperationId: &op, Other: `{"billing_source":"wallet","admin_info":{"hidden":"secret-detail"}}`, UpstreamRequestId: "secret-upstream", TokenName: "secret-detail", ModelName: "demo", Quota: 500000, PromptTokens: 11, CompletionTokens: 2},
				{CreatedAt: from + 1, Type: 2, UserId: 7, RequestId: "direct", ModelName: "demo", Quota: 125000, PromptTokens: 20, CompletionTokens: 5},
				{CreatedAt: from + 2, Type: 2, UserId: 8, RequestId: "agent", ModelName: "demo", Quota: 250000, PromptTokens: 3, CompletionTokens: 3},
				{CreatedAt: from + 3, Type: 2, UserId: 7, RequestId: "unknown", BillingOperationId: &unknownOp, BillingSource: "wallet", Other: "null", ModelName: "demo", Quota: 125000, PromptTokens: 4, CompletionTokens: 4},
				{CreatedAt: from + 4, Type: 2, RequestId: "diagnostic", TokenName: "Model test", Content: "Model test", Quota: 500000},
				{CreatedAt: end - 1, Type: 6, UserId: 7, RequestId: "wallet", ModelName: "demo", Quota: -62500},
				{CreatedAt: end, Type: 2, UserId: 7, RequestId: "current", Quota: 250000},
			}
			for i := range records {
				require.NoError(t, logs.Create(&records[i]).Error)
			}
			book, details, exceptions := readMonthlyBill(t, "kind=customer&period=previous")
			assert.Equal(t, []string{"月度汇总", "按客户", "按日期", "按模型"}, book.GetSheetList())
			checkMonthlyValues(t, book, "月度汇总", map[string]float64{"C8": 4, "D8": 38, "E8": 14, "F8": 52, "G8": 2, "H8": 1.875, "C11": 3, "D11": 1.75, "E11": 1, "F11": 0.25, "G11": 1, "H11": 0.125})
			checkMonthlyValues(t, book, "按日期", map[string]float64{"C8": 4, "C9": 0, "H" + strconv.Itoa(7+int((end-from)/86400)): 0.125})
			checkMonthlyValues(t, book, "按客户", map[string]float64{"F8": 3, "J8": 1.5, "J9": 0.5})
			checkMonthlyValues(t, book, "按模型", map[string]float64{"C8": 4, "G8": 2, "I8": 1.875})
			require.Len(t, details, 5)
			require.Len(t, exceptions, 2)
			for i, status := range []string{"结算日志", "结算凭据", "代理结算", "待核对", "退款日志"} {
				require.Len(t, details[i], 16)
				assert.Equal(t, status, details[i][14])
				assert.NotContains(t, strings.Join(details[i], ","), "secret-")
			}
			assert.Equal(t, "'=1+1", details[0][4])
			assert.Equal(t, "代理客户", details[2][5])
			assert.Equal(t, []string{"0.000000", "0.125000", "-0.125000", "退款日志", "0.000000"}, details[4][11:])
			assert.Equal(t, details[3], exceptions[0][:16])
			assert.Equal(t, details[4], exceptions[1][:16])
			// Cross the 800-row receipt batch at a single timestamp. A
			// time-only cursor would silently drop the final request.
			sameSecond := make([]model.Log, 800)
			for i := range sameSecond {
				sameSecond[i] = model.Log{CreatedAt: end, Type: model.LogTypeConsume, UserId: 7, RequestId: "tie-" + strconv.Itoa(i), Quota: 1250}
			}
			if tc.logs == common.DatabaseTypeClickHouse {
				// The ClickHouse driver accepts one insert batch per transaction.
				require.NoError(t, logs.Create(&sameSecond).Error)
			} else {
				require.NoError(t, logs.CreateInBatches(&sameSecond, 20).Error)
			}
			current, rows, _ := readMonthlyBill(t, "kind=customer&period=current")
			require.Len(t, rows, 801)
			seen := make(map[string]bool)
			for _, row := range rows {
				seen[row[7]] = true
			}
			assert.Len(t, seen, 801)
			assert.True(t, seen["current"])
			checkMonthlyValues(t, current, "月度汇总", map[string]float64{"C8": 801, "G8": 2.5})

			require.NoError(t, main.Create(&model.Channel{Id: 42, Name: "published"}).Error)
			var days []model.ChannelBillDay
			today := model.BillingCalendarDay(time.Now()).Unix()
			for at := from; at <= today; at += 86400 {
				gen := strconv.FormatInt(at, 10)
				days = append(days, model.ChannelBillDay{Day: at, Until: at + 86400, Generation: "calls-" + gen, ConsumptionGeneration: gen, QuotaPerUSD: "500000"})
			}
			days[2].QuotaPerUSD = "250000"
			days[len(days)-1].Until = today + 1
			require.NoError(t, main.Create(&days).Error)
			entries := []model.ChannelBillSnapshotEntry{
				{At: from, Generation: days[0].ConsumptionGeneration, ChannelID: 42, Model: "demo", Request: "first", Upstream: "upstream", Quota: 375000, Prompt: 20, Completion: 5},
				{At: from + 1, Generation: days[0].ConsumptionGeneration, Test: true, Quota: 990000},
				{At: from + 2, Generation: days[0].ConsumptionGeneration, Dispatch: true, Quota: 990000},
				{At: days[2].Day, Generation: days[2].ConsumptionGeneration, ChannelID: 42, Model: "demo", Request: "last", Quota: 125000, Prompt: 3, Completion: 2},
			}
			require.NoError(t, main.Create(&entries).Error)
			for _, e := range entries {
				require.NoError(t, main.Create(&model.ChannelBillSnapshotGroup{Generation: e.Generation, ChannelID: e.ChannelID, Model: e.Model, Test: e.Test, Dispatch: e.Dispatch, Records: 1, Prompt: e.Prompt, Completion: e.Completion, Quota: e.Quota}).Error)
			}
			const channel = "kind=channel&period=previous"
			book, details, exceptions = readMonthlyBill(t, channel)
			assert.Equal(t, []string{"月度汇总", "按渠道", "按日期", "按模型"}, book.GetSheetList())
			checkMonthlyValues(t, book, "月度汇总", map[string]float64{"C8": 2, "D8": 23, "E8": 7, "F8": 30, "G8": 1.25, "H8": 1})
			checkMonthlyValues(t, book, "按渠道", map[string]float64{"D8": 2, "H8": 1.25})
			checkMonthlyValues(t, book, "按日期", map[string]float64{"G8": 0.75, "G9": 0, "G10": 0.5})
			require.Len(t, details, 2)
			assert.Empty(t, exceptions)
			assert.Equal(t, []string{"42", "published", "demo", "first", "upstream", "20", "5", "25", "0.750000"}, details[0][2:])
			assert.Equal(t, "0.500000", details[1][10])
			// A published empty month is distinct from a missing/dirty snapshot.
			preview, rows, _ := readMonthlyBill(t, "kind=channel&period=current")
			assert.Empty(t, rows)
			checkMonthlyValues(t, preview, "月度汇总", map[string]float64{"C8": 0, "G8": 0})
			note, err := preview.GetCellValue("月度汇总", "B5")
			require.NoError(t, err)
			assert.Contains(t, note, common.BillingReportTime(today))
			// A detail/rollup mismatch must never produce a valid archive.
			require.NoError(t, main.Model(&entries[3]).Update("quota", 1).Error)
			incomplete := monthlyBillResponse(channel)
			_, err = zip.NewReader(bytes.NewReader(incomplete.Body.Bytes()), int64(incomplete.Body.Len()))
			require.Error(t, err)
			require.NoError(t, main.Model(&days[0]).Update("consumption_dirty_at", 1).Error)
			w := monthlyBillResponse(channel)
			assert.Empty(t, w.Header().Get("Content-Disposition"))
			assert.Contains(t, w.Body.String(), "Monthly bill data is incomplete")
		})
	}
}
