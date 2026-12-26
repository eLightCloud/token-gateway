package model

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/types"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/clickhouse"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestSeedanceAdditiveBillingTargets(t *testing.T) {
	base := "doubao-seedance-2.0-byteplus"
	expr := `u("resolution") == "720p" && u("video_input") == "video" ? tier("source", u("tokens") * 4.2813 / 1000000) : tier("other", 0)`
	price := SeedanceGenerationPrice{
		Version: 1, BaseModel: base, ChannelID: 168, CustomerRatio: ResellerRatioScale, EvaluatedAt: 1,
		Tiered: &billingexpr.BillingSnapshot{ExprString: expr, ExprHash: billingexpr.ExprHashString(expr), ExprVersion: billingexpr.ExprVersion(expr), ModelName: base,
			TaskUsageBilling: true, GroupRatio: 1, QuotaPerUnit: 500000, UsageFacts: map[string]any{"resolution": "480p", "video_input": "video"}},
	}
	tokens, resolution, err := SeedanceSourceMeter(`{"completion_tokens":173700,"total_tokens":190000,"allocation_output_resolution":"720p"}`)
	require.NoError(t, err)
	g, err := price.Charge(tokens, resolution, 1)
	require.NoError(t, err)
	assert.Equal(t, SeedanceStageCharge{Base: 371831, Customer: 371831}, g)
	enhanceExpr := `tier("1080p", u("seconds") * 0.101747743471335)`
	eSnap := &billingexpr.BillingSnapshot{ExprString: enhanceExpr, ExprHash: billingexpr.ExprHashString(enhanceExpr), TaskUsageBilling: true, QuotaPerUnit: 500000, GroupRatio: 1}
	result, err := billingexpr.ComputeTieredQuotaWithRequest(eSnap, billingexpr.TokenParams{}, billingexpr.RequestInput{Usage: map[string]any{"seconds": 4.065}})
	require.NoError(t, err)
	require.Nil(t, result.Clamp)
	e, err := SeedanceChargeForBase(result.ActualQuotaAfterGroup, ResellerRatioScale, 0, 0)
	require.NoError(t, err)
	assert.Equal(t, SeedanceStageCharge{Base: 206802, Customer: 206802}, e)
	charge := SeedanceDualCharge{Tokens: tokens, Generation: g, Enhancement: e}
	totals, err := charge.Totals()
	require.NoError(t, err)
	assert.Equal(t, SeedanceStageCharge{Base: 578633, Customer: 578633}, totals)

	// Stage-specific retail and procurement prices round separately.
	price.CustomerRatio, price.AgentRatio = 500000, 400000
	charge.Generation, err = price.Charge(tokens, resolution, 1)
	require.NoError(t, err)
	charge.Enhancement, err = SeedanceChargeForBase(e.Base, 1200000, RealtimePricingVersion, 750000)
	require.NoError(t, err)
	totals, err = charge.Totals()
	require.NoError(t, err)
	assert.Equal(t, SeedanceStageCharge{Base: 578633, Customer: 185916 + 248162, Agent: 148732 + 155102}, totals)

	charge.Enhancement.Base = common.MaxQuota
	_, err = charge.Totals()
	var clamp *common.QuotaClamp
	require.ErrorAs(t, err, &clamp)
	charge.Enhancement.Base = -1
	_, err = charge.Totals()
	require.Error(t, err)
}

func TestSeedanceUsageLogProjection(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres", "clickhouse"} {
		t.Run(dialect, func(t *testing.T) {
			main, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "main.db")), &gorm.Config{})
			require.NoError(t, err)
			var driver gorm.Dialector
			switch dialect {
			case "sqlite":
				driver = sqliteDialector{sqlite.Dialector{DSN: filepath.Join(t.TempDir(), "logs.db")}}
			case "mysql":
				dsn := os.Getenv("TEST_INVOICE_MYSQL_LOG_DSN")
				if dsn == "" {
					t.Skip("configure a disposable MySQL log database")
				}
				driver = mysqlMigrationDialector{mysql.Dialector{Config: &mysql.Config{DSN: dsn}}}
			case "postgres":
				dsn := os.Getenv("TEST_INVOICE_POSTGRES_LOG_DSN")
				if dsn == "" {
					t.Skip("configure a disposable PostgreSQL log database")
				}
				driver = postgresMigrationDialector{postgres.Dialector{Config: &postgres.Config{DSN: dsn, PreferSimpleProtocol: true}}}
			case "clickhouse":
				dsn := os.Getenv("TEST_INVOICE_CLICKHOUSE_DSN")
				if dsn == "" {
					t.Skip("configure a disposable ClickHouse log database")
				}
				driver = clickHouseDialector{&clickhouse.Dialector{Config: &clickhouse.Config{DSN: dsn}}}
			}
			// Exercise the same protected errors as the running gateway, including Scan.
			db, err := openDatabase(driver, dialect == "sqlite" || dialect == "mysql")
			require.NoError(t, err)
			versionQuery := "SELECT version()"
			if dialect == "sqlite" {
				versionQuery = "SELECT sqlite_version()"
			}
			var version string
			require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
			t.Logf("Log database: %s", version)
			oldMain, oldLogs := DB, LOG_DB
			kind, logKind := common.MainDatabaseType(), common.LogDatabaseType()
			DB, LOG_DB = main, db
			common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseType(dialect))
			initCol()
			t.Cleanup(func() {
				DB, LOG_DB = oldMain, oldLogs
				common.SetDatabaseTypes(kind, logKind)
				initCol()
				m, err := main.DB()
				require.NoError(t, err)
				require.NoError(t, m.Close())
				l, err := db.DB()
				require.NoError(t, err)
				require.NoError(t, l.Close())
			})
			require.NoError(t, main.AutoMigrate(&User{}, &Channel{}))
			if dialect == "clickhouse" {
				require.NoError(t, migrateClickHouseLogDB())
			} else {
				require.NoError(t, db.AutoMigrate(&Log{}))
			}
			id := common.NewRequestId()
			at := time.Now().Unix() - 5
			submit, adjust := id+"-reserve", id+"-delta"
			raw := Log{UserId: 9, CreatedAt: at, Username: "usage-customer", RequestId: id, UpstreamRequestId: "provider-id", Type: LogTypeConsume, BillingOperationId: &submit, ModelName: "seedance-demo-enhance", Quota: 120, Other: `{"money_snapshot":{"exchange_rate":"1","quota_per_unit":"19","amount":"6.31578947"},"admin_info":{"routing":"hidden"},"secret_test":"not a customer field"}`}
			require.NoError(t, db.Create(&raw).Error)
			ctx := t.Context()
			filter := LogFilter{RequestId: id, Type: LogTypeConsume}
			query := SeedanceUsageQuery{ViewerID: 9, Role: common.RoleRootUser, Filter: filter}
			if !db.Migrator().HasTable(&SeedanceUsageRevision{}) {
				// An upgrader can serve live traffic before the new log side
				// tables exist. Keep the original visible receipt during that gap.
				rows, n, err := ListSeedanceUsageLogs(ctx, query, 0, 1)
				require.NoError(t, err)
				require.EqualValues(t, 1, n)
				require.Len(t, rows, 1)
				assert.Equal(t, 120, rows[0].Quota)
				if dialect != "clickhouse" {
					page, err := ReadAdminSeedanceUsagePage(ctx, query, 1, "")
					require.NoError(t, err)
					assert.Equal(t, rows, page.Logs)
				}
				revision, err := SeedancePublishedUsage(ctx, &Task{UserId: raw.UserId, TaskID: id}, 0)
				require.NoError(t, err)
				assert.False(t, revision.Active)
			}
			require.NoError(t, migrateSeedanceUsageReadModel(db))
			refund := raw
			refund.Id = 0
			refund.Type = LogTypeRefund
			refund.Quota = 20
			refund.CreatedAt = at + 1
			refund.BillingOperationId = &adjust
			require.NoError(t, db.Create(&refund).Error)
			orphan := refund
			orphan.Id = 0
			orphan.Quota = 7
			otherOp := id + "-unrelated"
			orphan.BillingOperationId = &otherOp
			require.NoError(t, db.Create(&orphan).Error)
			if dialect == "clickhouse" {
				require.NoError(t, db.Create(&raw).Error)
			}
			stamp := time.Now().UnixMicro() - 500000
			rev := SeedanceUsageRevision{TaskID: id, UserID: 9, Revision: stamp, Active: true, AnchorOperation: submit, TotalQuota: 100, GenerationQuota: 30, Tokens: 12345, BaseModel: "seedance-demo", OriginAt: at}
			for _, key := range []string{submit, adjust} {
				op := SeedanceUsageOperation{UserID: 9, TaskID: id, Revision: stamp, OperationID: key}
				require.NoError(t, db.Create(&op).Error)
			}
			require.NoError(t, db.Create(&rev).Error)
			query.AsOf = stamp
			rows, n, err := ListSeedanceUsageLogs(ctx, query, 0, 1)
			require.NoError(t, err)
			assert.EqualValues(t, 2, n)
			require.Len(t, rows, 1)
			assert.Equal(t, 30, rows[0].Quota)
			assert.Equal(t, 12345, rows[0].CompletionTokens)
			assert.Contains(t, rows[0].Other, `"seedance_usage_stage":"generation"`)
			require.NotNil(t, LogMoneySnapshot(rows[0].Other))
			assert.Equal(t, "1.57894737", LogMoneySnapshot(rows[0].Other).Amount)
			rows, n, err = ListSeedanceUsageLogs(ctx, query, 1, 1)
			require.NoError(t, err)
			require.Len(t, rows, 1)
			assert.Equal(t, 70, rows[0].Quota)
			assert.Zero(t, rows[0].CompletionTokens)
			require.NotNil(t, LogMoneySnapshot(rows[0].Other))
			assert.Equal(t, "3.68421052", LogMoneySnapshot(rows[0].Other).Amount)
			var exported []int
			require.NoError(t, StreamSeedanceUsageLogs(ctx, query, func(row *Log) error { exported = append(exported, row.Quota); return nil }))
			assert.Equal(t, []int{30, 70}, exported)
			stats, err := SumSeedanceUsageLogs(ctx, query)
			require.NoError(t, err)
			assert.Equal(t, Stat{Quota: 100, Rpm: 1, Tpm: 12345}, stats)
			if dialect == "clickhouse" {
				_, err := ReadAdminSeedanceUsagePage(ctx, query, 1, "")
				require.ErrorContains(t, err, "Personal log pagination is unavailable")
			} else {
				t.Run("admin_cursor", func(t *testing.T) {
					testUsagePageCursor(t, query, raw)
				})
			}
			earlier := query
			earlier.Filter.EndTimestamp = at - 1
			stats, err = SumSeedanceUsageLogs(ctx, earlier)
			require.NoError(t, err)
			assert.Equal(t, Stat{Rpm: 1, Tpm: 12345}, stats)
			earlier.Filter.StartTimestamp, earlier.Filter.EndTimestamp = at-3600, at-1800
			stats, err = SumSeedanceUsageLogs(ctx, earlier)
			require.NoError(t, err)
			assert.Equal(t, Stat{Rpm: 1, Tpm: 12345}, stats, "disjoint history and rate windows")
			principal := query
			principal.Self = true
			principal.Role = common.RoleCommonUser
			rows, n, err = ListSeedanceUsageLogs(ctx, principal, 0, 10)
			require.NoError(t, err)
			assert.EqualValues(t, 1, n)
			require.Len(t, rows, 1)
			assert.Equal(t, 100, rows[0].Quota)
			assert.NotContains(t, rows[0].Other, "seedance_generation_quota")
			assert.NotContains(t, rows[0].Other, "hidden")
			admin := query
			admin.Role = common.RoleAdminUser
			rows, n, err = ListSeedanceUsageLogs(ctx, admin, 0, 10)
			require.NoError(t, err)
			require.EqualValues(t, 1, n)
			require.Len(t, rows, 1)
			assert.Equal(t, 100, rows[0].Quota)
			assert.NotContains(t, rows[0].Other, "seedance_generation_quota")
			require.NoError(t, main.Create(&User{Id: 9, Username: "usage-customer", ResellerKind: "agent_customer"}).Error)
			principal.Filter.UpstreamRequestId = "guessed-provider-id"
			rows, n, err = ListSeedanceUsageLogs(ctx, principal, 0, 10)
			require.NoError(t, err)
			require.EqualValues(t, 1, n)
			require.Len(t, rows, 1)
			assert.Empty(t, rows[0].UpstreamRequestId)
			assert.Contains(t, rows[0].Other, `"seedance_usage_stage":"total"`)
			assert.NotContains(t, rows[0].Other, "task_id")
			assert.NotContains(t, rows[0].Other, "generation")
			assert.NotContains(t, rows[0].Other, "pending")
			principal.ViewerID++
			_, n, err = ListSeedanceUsageLogs(ctx, principal, 0, 10)
			require.NoError(t, err)
			assert.Zero(t, n)
			query.Filter.Type = LogTypeRefund
			rows, n, err = ListSeedanceUsageLogs(ctx, query, 0, 10)
			require.NoError(t, err)
			assert.EqualValues(t, 1, n)
			require.Len(t, rows, 1)
			assert.Equal(t, 7, rows[0].Quota)
			query.Filter = filter
			query.Self = true
			if dialect != "clickhouse" {
				page, err := ReadPersonalSeedanceUsagePage(ctx, query, 1, 86400, "")
				require.NoError(t, err)
				require.Len(t, page.Logs, 1)
				require.NotEmpty(t, page.NextCursor)
				late := raw
				late.Id, late.CreatedAt, late.BillingOperationId = 0, at-120, nil
				require.NoError(t, db.Create(&late).Error)
				next, err := ReadPersonalSeedanceUsagePage(ctx, query, 1, 86400, page.NextCursor)
				require.NoError(t, err)
				require.Len(t, next.Logs, 1)
				assert.Empty(t, next.NextCursor)
				assert.Equal(t, 70, next.Logs[0].Quota)
				assert.NotEqual(t, page.RecordKeys[0], next.RecordKeys[0])
				require.NoError(t, db.Delete(&late).Error)
				principal.ViewerID = query.ViewerID
				_, err = ReadPersonalSeedanceUsagePage(ctx, principal, 1, 86400, page.NextCursor)
				assert.Error(t, err)
			}
			// A revision prepared before the query can reach the log store
			// later. Its true publication time protects the old page snapshot.
			rev.Revision++
			rev.PublishedAt = rev.Revision + 20
			rev.PendingReason = "source_price_unavailable"
			for _, key := range []string{submit, adjust} {
				require.NoError(t, db.Create(&SeedanceUsageOperation{UserID: 9, TaskID: id, Revision: rev.Revision, OperationID: key}).Error)
			}
			require.NoError(t, db.Create(&rev).Error)
			query.AsOf = rev.Revision + 10
			rows, n, err = ListSeedanceUsageLogs(ctx, query, 0, 10)
			require.NoError(t, err)
			assert.EqualValues(t, 2, n)
			require.Len(t, rows, 2)
			assert.Equal(t, 30, rows[0].Quota)
			query.AsOf = rev.PublishedAt
			rows, n, err = ListSeedanceUsageLogs(ctx, query, 0, 10)
			require.NoError(t, err)
			require.EqualValues(t, 1, n)
			require.Len(t, rows, 1)
			assert.Equal(t, 100, rows[0].Quota)
			assert.Contains(t, rows[0].Other, "source_price_unavailable")
			assert.Equal(t, 12345, rows[0].CompletionTokens)
			if dialect != "clickhouse" {
				page, err := ReadPersonalSeedanceUsagePage(ctx, query, 2, 86400, "")
				require.NoError(t, err)
				assert.Equal(t, rows, page.Logs)
			}
			principal.ViewerID = query.ViewerID
			principal.AsOf = rev.PublishedAt
			rows, _, err = ListSeedanceUsageLogs(ctx, principal, 0, 10)
			require.NoError(t, err)
			require.Len(t, rows, 1)
			assert.NotContains(t, rows[0].Other, "source_price")
			// Following a true reversal the original receipt is visible again.
			rev.Active = false
			rev.Revision = rev.PublishedAt + 1
			rev.PublishedAt = rev.Revision
			require.NoError(t, db.Create(&rev).Error)
			query.AsOf = rev.Revision
			rows, _, err = ListSeedanceUsageLogs(ctx, query, 0, 10)
			require.NoError(t, err)
			require.NotEmpty(t, rows)
			for _, row := range rows {
				assert.Equal(t, 120, row.Quota)
				assert.NotContains(t, row.Other, "seedance_usage_stage")
			}
			if dialect != "clickhouse" {
				page, err := ReadPersonalSeedanceUsagePage(ctx, query, 2, 86400, "")
				require.NoError(t, err)
				assert.Equal(t, rows, page.Logs)
			}
			// A retained adjustment cannot resurrect its expired source
			// receipt, even when the revision and operation mapping survive.
			rev.Active = true
			rev.Revision++
			rev.PublishedAt = rev.Revision
			rev.AnchorOperation = id + "-expired"
			require.NoError(t, db.Create(&SeedanceUsageOperation{UserID: 9, TaskID: id, Revision: rev.Revision, OperationID: adjust}).Error)
			require.NoError(t, db.Create(&rev).Error)
			query.AsOf = rev.PublishedAt
			query.Filter.Type = LogTypeRefund
			rows, n, err = ListSeedanceUsageLogs(ctx, query, 0, 10)
			require.NoError(t, err)
			require.EqualValues(t, 2, n)
			require.Len(t, rows, 2)
			assert.ElementsMatch(t, []int{7, 20}, []int{rows[0].Quota, rows[1].Quota})
			detail, err := SeedancePublishedUsage(ctx, &Task{TaskID: id, UserId: 9}, rev.PublishedAt)
			require.NoError(t, err)
			assert.False(t, detail.Active)
			t.Run("publication_separate", func(t *testing.T) { testSeedanceUsagePublication(t, main, db) })
			if dialect != "clickhouse" {
				t.Run("publication_shared", func(t *testing.T) { testSeedanceUsagePublication(t, db, db) })
			}
		})
	}
}

func testUsagePageCursor(t *testing.T, q SeedanceUsageQuery, anchor Log) {
	t.Helper()
	ctx := t.Context()
	// Same time, larger ID. The raw row must come before both stages.
	row := Log{UserId: 18, Type: LogTypeConsume, CreatedAt: anchor.CreatedAt, RequestId: anchor.RequestId, Quota: 7}
	require.NoError(t, LOG_DB.Create(&row).Error)
	t.Cleanup(func() { require.NoError(t, LOG_DB.Delete(&row).Error) })
	q.Filter.Type = LogTypeUnknown
	rows, n, err := ListSeedanceUsageLogs(ctx, q, 0, 10)
	require.NoError(t, err)
	// The standalone refund is newer than the three consume rows.
	require.EqualValues(t, 4, n)
	first, err := ReadAdminSeedanceUsagePage(ctx, q, 3, "")
	require.NoError(t, err)
	assert.Equal(t, rows[:3], first.Logs)
	require.NotEmpty(t, first.NextCursor)
	next, err := ReadAdminSeedanceUsagePage(ctx, q, 3, first.NextCursor)
	require.NoError(t, err)
	assert.Equal(t, rows[3:], next.Logs)
	assert.Empty(t, next.NextCursor)
	assert.Equal(t, first.Snapshot, next.Snapshot)
	assert.NotEqual(t, first.RecordKeys[2], next.RecordKeys[0])
	expired := q
	expired.AsOf = time.Now().Add(-2 * time.Hour).UnixMicro()
	expired.cursorMaxID = &row.Id
	expired.Snapshot = expired.usageSnapshot()
	_, err = SumSeedanceUsageLogs(ctx, expired)
	require.ErrorContains(t, err, "Invalid or expired log cursor")
	_, err = ReadAdminSeedanceUsagePage(ctx, q, 2, first.NextCursor)
	require.Error(t, err)
	q.Self = true
	_, err = ReadPersonalSeedanceUsagePage(ctx, q, 3, 0, first.NextCursor)
	require.Error(t, err)
	q.Self = false
	q.Role = common.RoleAdminUser
	q.Filter.Username = anchor.Username
	q.Filter.ModelName = "seedance-%"
	q.Filter.StartTimestamp, q.Filter.EndTimestamp = anchor.CreatedAt, anchor.CreatedAt
	page, err := ReadAdminSeedanceUsagePage(ctx, q, 10, "")
	require.NoError(t, err)
	require.Len(t, page.Logs, 1)
	assert.Equal(t, 100, page.Logs[0].Quota)
	assert.NotContains(t, page.Logs[0].Other, "seedance_generation_quota")
	q.Filter.Type = LogTypeRefund
	q.Filter.EndTimestamp++
	page, err = ReadAdminSeedanceUsagePage(ctx, q, 10, "")
	require.NoError(t, err)
	require.Len(t, page.Logs, 1)
	assert.Equal(t, 7, page.Logs[0].Quota)
	q.Role = common.RoleCommonUser
	_, err = ReadAdminSeedanceUsagePage(ctx, q, 10, "")
	require.Error(t, err)
}

func testSeedanceUsagePublication(t *testing.T, primary, logs *gorm.DB) {
	prevMain, prevLog := DB, LOG_DB
	prevKind := common.MainDatabaseType()
	DB, LOG_DB = primary, logs
	common.SetDatabaseTypes(common.DatabaseType(primary.Dialector.Name()), common.DatabaseType(logs.Dialector.Name()))
	initCol()
	t.Cleanup(func() {
		DB, LOG_DB = prevMain, prevLog
		common.SetDatabaseTypes(prevKind, common.DatabaseType(logs.Dialector.Name()))
		initCol()
	})
	ctx := t.Context()
	require.NoError(t, primary.AutoMigrate(&User{}, &Channel{}, &Task{}, &ResellerRequest{}, &SeedanceEnhanceExecution{}, &SeedanceUsagePublication{}))
	id := common.NewRequestId()
	model := "seedance-publication-enhance"
	now := time.Now().Unix() - 3
	total := int64(100)
	viewer := User{Username: "sd-" + id[len(id)-12:], AffCode: id[len(id)-12:]}
	require.NoError(t, primary.Create(&viewer).Error)
	task := Task{
		TaskID: "task_" + id, UserId: viewer.Id, ChannelId: 168, Platform: "doubao", Properties: Properties{OriginModelName: model}, Status: TaskStatusSuccess,
		PrivateData:        TaskPrivateData{PluginState: []byte(`{"seedance_enhance":{"generation_price":{"version":1,"base_model":"seedance-publication","channel_id":168,"customer_ratio":1000000,"per_call_quota":30}}}`)},
		TaskInvoiceExpense: TaskInvoiceExpense{InvoiceOriginAt: now, InvoiceExpenseQuota: &total, InvoiceExpenseApplied: true, InvoiceExpenseConfirmedAt: now},
	}
	require.NoError(t, primary.Create(&task).Error)
	task.InvoiceExpenseSource = fmt.Sprintf("task-recalculate:%d", task.ID)
	require.NoError(t, primary.Model(&task).Update("invoice_expense_source", task.InvoiceExpenseSource).Error)
	execution := SeedanceEnhanceExecution{TaskID: task.TaskID, SourceUsage: `{"completion_tokens":345}`}
	require.NoError(t, primary.Create(&execution).Error)
	op := "settle:" + id
	source := Log{Type: LogTypeConsume, CreatedAt: now, UserId: task.UserId, RequestId: id, TokenName: id, ModelName: model, Quota: int(total), BillingOperationId: &op, Other: fmt.Sprintf(`{"task_id":%q,"video_enhance":true}`, task.TaskID)}
	require.NoError(t, logs.Create(&source).Error)

	// Fail after the operation rows reach the real log store but before the
	// commit marker. The reserved amount is still the only visible charge.
	failPublication := errors.New("test log database unavailable before publishing")
	fail := true
	callback := logs.Callback().Create()
	require.NoError(t, callback.Before("gorm:create").Register("test:seedance:publish", func(tx *gorm.DB) {
		if fail && tx.Statement.Table == "seedance_usage_revisions" {
			tx.AddError(failPublication)
		}
	}))
	t.Cleanup(func() { require.NoError(t, callback.Remove("test:seedance:publish")) })
	_, err := SyncSeedanceUsageBatch(ctx, execution.ID-1, 1)
	require.ErrorIs(t, err, failPublication)
	fail = false
	var pub SeedanceUsagePublication
	require.NoError(t, primary.First(&pub, execution.ID).Error)
	require.Positive(t, pub.Revision)
	require.Zero(t, pub.Delivered)
	var mappingCount int64
	require.NoError(t, logs.Model(&SeedanceUsageOperation{}).Where("task_id = ? AND revision = ?", task.TaskID, pub.Revision).Count(&mappingCount).Error)
	assert.Positive(t, mappingCount)
	query := SeedanceUsageQuery{Filter: LogFilter{RequestId: id}, ViewerID: task.UserId, Self: true, Role: common.RoleRootUser}
	rows, _, err := ListSeedanceUsageLogs(ctx, query, 0, 10)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.NotContains(t, rows[0].Other, "seedance_usage_stage")

	// A completely unavailable connection leaves the durable payload intact.
	unavailable, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "offline.db")), &gorm.Config{})
	require.NoError(t, err)
	rawConn, err := unavailable.DB()
	require.NoError(t, err)
	require.NoError(t, rawConn.Close())
	LOG_DB = unavailable
	err = syncSeedanceUsage(ctx, execution.ID)
	LOG_DB = logs
	require.Error(t, err)
	var pending SeedanceUsagePublication
	require.NoError(t, primary.First(&pending, execution.ID).Error)
	assert.Equal(t, pub.Payload, pending.Payload)
	assert.Zero(t, pending.Delivered)

	// No adjustment receipt is necessary for a successful zero-delta
	// confirmation. A duplicate remote acknowledgement is harmless.
	_, err = SyncSeedanceUsageBatch(ctx, execution.ID-1, 1)
	require.NoError(t, err)
	require.NoError(t, deliverSeedanceUsageRevision(ctx, pub))
	require.NoError(t, primary.First(&pub, execution.ID).Error)
	require.Equal(t, pub.Revision, pub.Delivered)
	rows, n, err := ListSeedanceUsageLogs(ctx, query, 0, 10)
	require.NoError(t, err)
	require.EqualValues(t, 2, n)
	require.Len(t, rows, 2)
	assert.Equal(t, []int{30, 70}, []int{rows[0].Quota, rows[1].Quota})
	assert.Equal(t, 345, rows[0].CompletionTokens)
	prev, err := SeedancePublishedUsage(ctx, &task, time.Now().UnixMicro())
	require.NoError(t, err)
	require.True(t, prev.Active)
	foreign := task
	foreign.UserId++
	foreignRev, err := SeedancePublishedUsage(ctx, &foreign, time.Now().UnixMicro())
	require.NoError(t, err)
	assert.False(t, foreignRev.Active)
	history, err := SeedanceUsageReceipts(ctx, &foreign, time.Now().UnixMicro())
	require.NoError(t, err)
	assert.Empty(t, history)

	// A retailer's procurement amount can match the invoice while the
	// customer's actual charge still differs. Only confirmed retail matches.
	incorrect := int64(91)
	retail := ResellerRequest{ID: id, EntityType: TaskSettlementEntityTask, EntityID: task.ID, CustomerUserID: task.UserId, State: "settled", Version: 1, CustomerQuota: &incorrect, AgentQuota: &total}
	require.NoError(t, primary.Create(&retail).Error)
	_, err = SyncSeedanceUsageBatch(ctx, execution.ID-1, 1)
	require.NoError(t, err)
	rejected, err := SeedancePublishedUsage(ctx, &task, time.Now().UnixMicro())
	require.NoError(t, err)
	assert.False(t, rejected.Active)
	require.NoError(t, primary.Model(&retail).Updates(map[string]any{"customer_quota": total, "agent_quota": incorrect, "version": 2}).Error)
	_, err = SyncSeedanceUsageBatch(ctx, execution.ID-1, 1)
	require.NoError(t, err)
	eligible, err := SeedancePublishedUsage(ctx, &task, time.Now().UnixMicro())
	require.NoError(t, err)
	require.True(t, eligible.Active)
	assert.Equal(t, 100, eligible.TotalQuota)
	otherRetail := retail
	otherRetail.ID = "ambiguous-" + id
	require.NoError(t, primary.Create(&otherRetail).Error)
	_, err = SyncSeedanceUsageBatch(ctx, execution.ID-1, 1)
	require.NoError(t, err)
	ambiguous, err := SeedancePublishedUsage(ctx, &task, time.Now().UnixMicro())
	require.NoError(t, err)
	assert.False(t, ambiguous.Active)
	task.PrivateData.BillingContext = &TaskBillingContext{PersonalPricing: &types.PersonalBillingFact{RequestID: retail.ID}}
	require.NoError(t, primary.Model(&task).Update("private_data", task.PrivateData).Error)
	require.NoError(t, primary.Model(&execution).Update("updated_at", execution.UpdatedAt+1).Error)
	_, err = SyncSeedanceUsageBatch(ctx, execution.ID-1, 1)
	require.NoError(t, err)
	exact, err := SeedancePublishedUsage(ctx, &task, time.Now().UnixMicro())
	require.NoError(t, err)
	assert.True(t, exact.Active)

	// The settled source and enhancement retain their own targets even though
	// the historical reporting snapshot for this sample would produce 30/70.
	task.PrivateData.BillingContext.SeedanceBillingVersion = SeedanceAdditiveBilling
	charge := &SeedanceDualCharge{Tokens: 432, Generation: SeedanceStageCharge{Customer: 61}, Enhancement: SeedanceStageCharge{Customer: 39}}
	task.PrivateData.UsageReconciliation = &TaskUsageReconciliation{SeedanceCharge: charge}
	task.Quota = 100
	require.NoError(t, primary.Model(&task).Updates(map[string]any{"private_data": task.PrivateData, "quota": task.Quota}).Error)
	reserveOp := fmt.Sprintf("task-reserve:%d:120", task.ID)
	reserve := source
	reserve.Id, reserve.Quota, reserve.CreatedAt, reserve.BillingOperationId = 0, 20, now+1, &reserveOp
	reserve.RequestId = ""
	require.NoError(t, logs.Create(&reserve).Error)
	adjustment := reserve
	adjustment.Id, adjustment.Type, adjustment.CreatedAt, adjustment.BillingOperationId = 0, LogTypeRefund, now+2, &task.InvoiceExpenseSource
	adjustment.RequestId = id
	require.NoError(t, logs.Create(&adjustment).Error)
	history, err = SeedanceUsageReceipts(ctx, &task, 0)
	require.NoError(t, err)
	assert.Equal(t, []SeedanceUsageReceipt{
		{Time: now, Type: LogTypeConsume, Quota: 100},
		{Time: now + 1, Type: LogTypeConsume, Quota: 20},
		{Time: now + 2, Type: LogTypeRefund, Quota: 20},
	}, history)
	require.NoError(t, syncSeedanceUsage(ctx, execution.ID))
	// The account's token filter includes the delivery reservation, which has
	// no client request ID.
	accountView := query
	accountView.Filter = LogFilter{TokenName: id}
	rows, n, err = ListSeedanceUsageLogs(ctx, accountView, 0, 10)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.EqualValues(t, 2, n)
	assert.Equal(t, []int{61, 39}, []int{rows[0].Quota, rows[1].Quota})
	assert.Equal(t, 432, rows[0].CompletionTokens)
	assert.Zero(t, rows[1].CompletionTokens)
	stats, err := SumSeedanceUsageLogs(ctx, accountView)
	require.NoError(t, err)
	assert.Equal(t, Stat{Quota: 100, Rpm: 1, Tpm: 432}, stats)
	for _, principal := range []struct {
		role int
		kind string
	}{{common.RoleCommonUser, ""}, {common.RoleCommonUser, "agent"}, {common.RoleCommonUser, "agent_customer"}, {common.RoleAdminUser, ""}} {
		require.NoError(t, primary.Model(&viewer).Update("reseller_kind", principal.kind).Error)
		view := accountView
		view.Role = principal.role
		visible, count, err := ListSeedanceUsageLogs(ctx, view, 0, 10)
		require.NoError(t, err)
		require.Len(t, visible, 1)
		assert.EqualValues(t, 1, count)
		assert.Equal(t, 100, visible[0].Quota)
		assert.Equal(t, LogTypeConsume, visible[0].Type)
		assert.Contains(t, visible[0].Other, `"seedance_usage_stage":"total"`)
		assert.NotContains(t, visible[0].Other, "seedance_generation_quota")
		stats, err = SumSeedanceUsageLogs(ctx, view)
		require.NoError(t, err)
		assert.Equal(t, Stat{Quota: 100, Rpm: 1, Tpm: 432}, stats)
		view.Filter.Type = LogTypeRefund
		visible, count, err = ListSeedanceUsageLogs(ctx, view, 0, 10)
		require.NoError(t, err)
		assert.Empty(t, visible)
		assert.Zero(t, count)
	}
	charge.Enhancement.Customer = 40
	require.NoError(t, primary.Model(&task).Update("private_data", task.PrivateData).Error)
	require.NoError(t, syncSeedanceUsage(ctx, execution.ID))
	badTotal, err := SeedancePublishedUsage(ctx, &task, time.Now().UnixMicro())
	require.NoError(t, err)
	assert.False(t, badTotal.Active)

	// A full refund withdraws the projection, exposing both the adjustment
	// refund and the full refund. The earlier read version stays usable.
	refundOp := fmt.Sprintf("task-refund:%d", task.ID)
	require.NoError(t, primary.Model(&task).Updates(map[string]any{"invoice_expense_source": refundOp, "invoice_expense_quota": int64(0)}).Error)
	refund := source
	refund.Id, refund.Type, refund.CreatedAt, refund.BillingOperationId = 0, LogTypeRefund, now+1, &refundOp
	require.NoError(t, logs.Create(&refund).Error)
	_, err = SyncSeedanceUsageBatch(ctx, execution.ID-1, 1)
	require.NoError(t, err)
	current, err := SeedancePublishedUsage(ctx, &task, time.Now().UnixMicro())
	require.NoError(t, err)
	assert.False(t, current.Active)
	assert.Greater(t, current.Revision, prev.Revision)
	query.Filter.Type = LogTypeRefund
	rows, n, err = ListSeedanceUsageLogs(ctx, query, 0, 10)
	require.NoError(t, err)
	require.EqualValues(t, 2, n)
	require.Len(t, rows, 2)
	assert.ElementsMatch(t, []int{20, 100}, []int{rows[0].Quota, rows[1].Quota})
	query.AsOf, query.Filter.Type = prev.PublishedAt, LogTypeConsume
	rows, _, err = ListSeedanceUsageLogs(ctx, query, 0, 10)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Equal(t, 70, rows[1].Quota)
}
