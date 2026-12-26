package model

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/clickhouse"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestPlatformCustomerBillDatabaseMatrix(t *testing.T) {
	for _, engine := range []struct {
		name            string
		kind            common.DatabaseType
		mainEnv, logEnv string
		open            func(string) gorm.Dialector
	}{
		{"sqlite", "sqlite", "", "", func(path string) gorm.Dialector {
			return sqlite.Open(path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
		}},
		{"mysql", "mysql", "TEST_MYSQL_DSN", "TEST_MYSQL_LOG_DSN", func(dsn string) gorm.Dialector { return mysql.Open(dsn) }},
		{"postgres", "postgres", "TEST_POSTGRES_DSN", "TEST_POSTGRES_LOG_DSN", func(dsn string) gorm.Dialector {
			return postgres.New(postgres.Config{DSN: dsn, PreferSimpleProtocol: true})
		}},
		{"sqlite_clickhouse_logs", "sqlite", "", "TEST_INVOICE_CLICKHOUSE_DSN", func(path string) gorm.Dialector {
			return sqlite.Open(path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
		}},
	} {
		t.Run(engine.name, func(t *testing.T) {
			var mainDSN, logDSN string
			actualLogKind := engine.kind
			logDriver := engine.open
			if engine.kind == common.DatabaseTypeSQLite {
				folder := t.TempDir()
				mainDSN, logDSN = filepath.Join(folder, "main.sqlite"), filepath.Join(folder, "logs.sqlite")
				if engine.logEnv != "" {
					logDSN = os.Getenv(engine.logEnv)
					if logDSN == "" {
						t.Skip("configure a disposable ClickHouse log database")
					}
					actualLogKind, logDriver = common.DatabaseTypeClickHouse, clickhouse.Open
				}
			} else {
				mainDSN, logDSN = os.Getenv(engine.mainEnv), os.Getenv(engine.logEnv)
				if mainDSN == "" || logDSN == "" || mainDSN == logDSN {
					t.Skip("configure disposable distinct main and log databases")
				}
			}
			open := func(dialect gorm.Dialector) *gorm.DB {
				db, err := gorm.Open(dialect, &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
				require.NoError(t, err)
				pool, err := db.DB()
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, pool.Close()) })
				return db
			}
			main, logs := open(engine.open(mainDSN)), open(logDriver(logDSN))
			previousMain, previousLogs := DB, LOG_DB
			mainKind, logKind := common.MainDatabaseType(), common.LogDatabaseType()
			consumeLogging := common.LogConsumeEnabled
			quotaPerUnit := common.QuotaPerUnit
			t.Cleanup(func() {
				DB, LOG_DB = previousMain, previousLogs
				common.SetDatabaseTypes(mainKind, logKind)
				common.LogConsumeEnabled, common.QuotaPerUnit = consumeLogging, quotaPerUnit
				initCol()
			})
			DB, LOG_DB = main, logs
			common.SetDatabaseTypes(engine.kind, actualLogKind)
			common.LogConsumeEnabled, common.QuotaPerUnit = true, 500_000
			initCol()
			query := "SELECT version()"
			if engine.kind == common.DatabaseTypeSQLite {
				query = "SELECT sqlite_version()"
			}
			var version string
			require.NoError(t, main.Raw(query).Scan(&version).Error)
			t.Logf("database version: %s", version)
			require.NoError(t, main.AutoMigrate(&User{}, &UserQuotaAdjustment{}, &ResellerQuotaAdjustment{}, &OrganizationInvoiceLogRetention{}, &CustomerBillReconciliation{}, &CustomerBillIssue{}, &CustomerBillIssuedCharge{}, &ResellerBillingReceipt{}, &ResellerIdentity{}, &ResellerAccount{}, &PlatformWalletRefund{}, &TopUp{}, &Checkin{}, &Redemption{}, &SubscriptionOrder{}, &ResellerEvent{}, &ResellerRequest{}, &TaskSettlementJournal{}, &WalletMovement{}, &WalletReminder{}, &ResellerFundingSnapshot{}, &Task{}, &Midjourney{}, &Organization{}, &OrganizationMember{}, &Channel{}))
			if actualLogKind == common.DatabaseTypeClickHouse {
				require.NoError(t, logs.Raw("SELECT version()").Scan(&version).Error)
				t.Logf("log database version: %s", version)
				require.NoError(t, migrateClickHouseLogDB())
			} else {
				require.NoError(t, logs.AutoMigrate(&Log{}))
			}

			t.Run("ordinary_wallet_receipts", func(t *testing.T) { testOrdinaryWalletMovements(t, main, logs) })
			t.Run("legacy_wallet_receipt_pair", func(t *testing.T) { testLegacyWalletReceiptPair(t, main, logs) })
			t.Run("request_wallet_reconciliation", func(t *testing.T) { testCustomerBillRequestWalletReconciliation(t, main, logs) })
			t.Run("actual_discount_evidence", func(t *testing.T) { testCustomerBillActualDiscountEvidence(t, main, logs) })

			now := time.Unix(common.GetTimestamp(), 0).In(organizationInvoiceLocation)
			current := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
			previous := current.AddDate(0, -1, 0)
			from := previous.Unix()
			cutoff := from + 100
			const unit = int64(500_000)
			customer := User{Username: "cb-matrix", DisplayName: "Customer A", AffCode: "cb-a", Role: common.RoleCommonUser, Quota: 115 * unit, CreatedAt: previous.AddDate(0, -7, 0).Add(time.Hour).Unix()}
			unlinked := User{Username: "cb-unlinked", AffCode: "cb-b", Role: common.RoleCommonUser, Quota: 5 * unit, CreatedAt: current.Unix()}
			require.NoError(t, main.Create(&customer).Error)
			require.NoError(t, main.Create(&unlinked).Error)
			require.NoError(t, main.Create(&UserQuotaAdjustment{UserId: customer.Id, BalanceAfter: 100 * unit, DeltaQuota: 100 * unit, CreatedAt: from - 1}).Error)
			require.NoError(t, main.Create(&TopUp{UserId: customer.Id, TradeNo: "cb-topup", CreditedQuota: 40 * unit, Status: "success", CompleteTime: from + 1}).Error)
			const request = "customer-bill-matrix-request"
			const original = "customer-bill-matrix-settle"
			require.NoError(t, main.Create(&ResellerRequest{ID: request, CustomerUserID: customer.Id, OriginalOperationID: original}).Error)
			fact := types.PersonalBillingFact{RequestID: request, OperationID: original, Kind: "settle", UserID: customer.Id, Model: "matrix-model", BaseQuota: 50 * unit, CustomerTarget: 35 * unit, CustomerRatio: 700_000, PricingVersion: RealtimePricingVersion, PricingSource: "user"}
			encoded, err := common.Marshal(fact)
			require.NoError(t, err)
			debit := -35 * unit
			require.NoError(t, main.Create(&ResellerBillingReceipt{OperationID: original, Fact: string(encoded), OccurredAt: from + 2, WalletUserID: &customer.Id, WalletDelta: &debit}).Error)
			refundFact := fact
			refundFact.OperationID, refundFact.Kind, refundFact.CustomerTarget = "customer-bill-matrix-refund", "refund", 25*unit
			encoded, err = common.Marshal(refundFact)
			require.NoError(t, err)
			credit := 10 * unit
			require.NoError(t, main.Create(&ResellerBillingReceipt{OperationID: refundFact.OperationID, Fact: string(encoded), OccurredAt: from + 3, WalletUserID: &customer.Id, WalletDelta: &credit}).Error)
			// An uncertain subscription movement does not enter this customer's wallet.
			require.NoError(t, logs.Create(&Log{UserId: customer.Id, Type: LogTypeConsume, BillingSource: "subscription", CreatedAt: from + 4, Quota: 0, RequestId: request}).Error)
			filter := BillingStatementFilter{View: BillingStatementPlatform, Customer: customer.Id, From: from, Until: cutoff + 1, AsOf: cutoff}
			bill, err := ReadCustomerBill(t.Context(), filter, 1, 1, "")
			require.NoError(t, err)
			assert.False(t, bill.UnderReview)
			assert.Equal(t, "USD", bill.Currency)
			assert.Equal(t, "100", bill.Opening)
			assert.Equal(t, "115", bill.Closing)
			assert.Equal(t, "50", bill.Inflow)
			assert.Equal(t, "35", bill.Outflow)
			assert.Equal(t, "25", bill.Net)
			require.Len(t, bill.Wallet, 3)
			assert.Equal(t, "140", bill.Wallet[0].Balance)
			assert.Equal(t, "cb-topup", bill.Wallet[0].Reference)
			assert.Equal(t, "115", bill.Wallet[2].Balance)
			require.Len(t, bill.Expenses, 2)
			assert.Equal(t, "15", bill.Expenses[0].Discount)
			assert.Equal(t, "-10", bill.Expenses[1].Amount)
			assert.Equal(t, request, bill.Expenses[1].Request)

			transactions := bill.Transactions(CustomerBillTransactionFilter{})
			require.Len(t, transactions, 3)
			assert.Nil(t, transactions[0].Expense)
			require.NotNil(t, transactions[1].Wallet)
			require.NotNil(t, transactions[1].Expense)
			assert.Equal(t, "-35", transactions[1].Wallet.Amount)
			assert.Equal(t, "105", transactions[1].Wallet.Balance)
			assert.Equal(t, "35", transactions[1].Expense.Amount)
			assert.Equal(t, "15", transactions[1].Expense.Discount)
			assert.Equal(t, &CustomerBillPricingDisplay{Base: "50", Source: "user", Ratio: "0.7"}, transactions[1].Pricing)
			require.NotNil(t, transactions[2].Wallet)
			require.NotNil(t, transactions[2].Expense)
			assert.Equal(t, "10", transactions[2].Wallet.Amount)
			assert.Equal(t, "-10", transactions[2].Expense.Amount)
			assert.Nil(t, transactions[2].Pricing)
			assert.Equal(t, transactions[1:], bill.Transactions(CustomerBillTransactionFilter{Kind: "expenses", Reference: request}))
			directory, err := ReadCustomerBillDirectoryPage(t.Context(), customer.Username, 1, 20)
			require.NoError(t, err)
			require.Len(t, directory.Items, 1)
			require.NoError(t, directory.LoadAmounts(t.Context(), filter.From, filter.Until, filter.AsOf))
			assert.Equal(t, &CustomerBillDirectoryAmounts{
				Opening: "100", Consumption: "35", Closing: "115",
			}, directory.Items[0].Amounts)

			billOverview, err := ReadPlatformBillOverview(t.Context(), &filter)
			require.NoError(t, err)
			assert.Equal(t, bill.Consumption, billOverview.Consumption)
			require.NotNil(t, billOverview.Records)
			assert.EqualValues(t, 2, *billOverview.Records)
			assert.Zero(t, billOverview.Channels)

			complete, err := ReadCustomerBill(t.Context(), filter, 0, 0, "")
			require.NoError(t, err)
			assert.Equal(t, bill.Version, complete.Version)

			byRequest, err := ReadCustomerBill(t.Context(), filter, 1, 1, request)
			require.NoError(t, err)
			assert.Equal(t, complete.Expenses, byRequest.Expenses)
			byRefund, err := ReadCustomerBill(t.Context(), filter, 1, 1, refundFact.OperationID)
			require.NoError(t, err)
			assert.Equal(t, complete.Expenses[1:], byRefund.Expenses)
			assert.Equal(t, complete.Wallet, byRefund.Wallet)
			assert.Equal(t, complete.Net, byRefund.Net)
			assert.Equal(t, complete.Version, byRefund.Version)
			noMatch, err := ReadCustomerBill(t.Context(), filter, 1, 1, "unmatched")
			require.NoError(t, err)
			assert.Empty(t, noMatch.Expenses)
			assert.Equal(t, complete.Version, noMatch.Version)

			history, err := ReadCustomerBillHistory(t.Context(), customer.Id, 1)
			require.NoError(t, err)
			require.Len(t, history.Items, 6)
			assert.True(t, history.More)
			assert.Equal(t, customer.DisplayName, history.Name)
			assert.Equal(t, CustomerBillMonth{
				From: previous.Unix(), Until: current.Unix(),
				Opening: "100", Inflow: "50", Outflow: "35", Closing: "115", Net: "25",
			}, history.Items[0])
			assert.Equal(t, previous.Unix(), history.Items[1].Until)
			older, err := ReadCustomerBillHistory(t.Context(), customer.Id, 2)
			require.NoError(t, err)
			require.Len(t, older.Items, 2)
			assert.False(t, older.More)
			assert.Equal(t, history.Items[5].From, older.Items[0].Until)
			assert.False(t, older.Items[0].UnderReview)
			assert.Equal(t, "0", older.Items[0].Closing)
			newCustomer, err := ReadCustomerBillHistory(t.Context(), unlinked.Id, 1)
			require.NoError(t, err)
			assert.Empty(t, newCustomer.Items)
			assert.False(t, newCustomer.More)

			filter.Customer = unlinked.Id
			other, err := ReadCustomerBill(t.Context(), filter, 1, 1, "")
			require.NoError(t, err)
			assert.True(t, other.UnderReview)
			assert.Empty(t, other.Wallet)
			assert.Empty(t, other.Expenses)
			assert.Empty(t, other.Closing)
			unlinkedDirectory, err := ReadCustomerBillDirectoryPage(t.Context(), unlinked.Username, 1, 20)
			require.NoError(t, err)
			require.Len(t, unlinkedDirectory.Items, 1)
			require.NoError(t, unlinkedDirectory.LoadAmounts(t.Context(), filter.From, filter.Until, filter.AsOf))
			assert.Equal(t, &CustomerBillDirectoryAmounts{Opening: "0", Consumption: "0"}, unlinkedDirectory.Items[0].Amounts)

			filter.Customer = customer.Id
			for _, order := range []string{"cb-same-second-a", "cb-same-second-b"} {
				require.NoError(t, main.Create(&TopUp{UserId: customer.Id, TradeNo: order, CreditedQuota: unit, Status: "success", CompleteTime: from + 5}).Error)
			}
			require.NoError(t, main.Model(&User{}).Where("id = ?", customer.Id).Update("quota", 117*unit).Error)
			sameSecond, err := ReadCustomerBill(t.Context(), filter, 1, 1, "")
			require.NoError(t, err)
			require.Len(t, sameSecond.Wallet, 5)
			assert.Empty(t, sameSecond.Wallet[3].Balance)
			assert.Empty(t, sameSecond.Wallet[4].Balance)
			assert.Equal(t, "117", sameSecond.Closing)
			require.NoError(t, main.Model(&User{}).Where("id = ?", customer.Id).Update("quota", 118*unit).Error)
			changed, err := ReadCustomerBill(t.Context(), filter, 1, 1, "")
			require.NoError(t, err)
			assert.True(t, changed.UnderReview)
			assert.Empty(t, changed.Opening)
			assert.Empty(t, changed.Closing)
			assert.Empty(t, changed.Wallet[0].Balance)
			assert.NotEqual(t, bill.Version, changed.Version)
			testCustomerBillDirectory(t, main, filter)
			testCustomerBillHistoricalWallet(t, main, logs, filter)
			t.Run("ordinary_wallet_posts_in_its_committed_month", func(t *testing.T) {
				testOrdinaryWalletAcrossMonth(t, main, logs, previous)
			})
			testCustomerBillBalanceProof(t, main, filter)
			t.Run("expense_logs", func(t *testing.T) {
				testCustomerBillExpenseLogs(t, main, logs, customer.Id, unlinked.Id, from)
			})
			t.Run("channel_bills", func(t *testing.T) {
				testChannelBills(t, main, logs, previous, current)
				testPublishedChannelBill(t, main, logs, previous.AddDate(0, 0, 1))
			})
		})
	}
}

func testCustomerBillActualDiscountEvidence(t *testing.T, main, logs *gorm.DB) {
	start := common.GetTimestamp() - 100
	user := User{Username: "cb-discounts", AffCode: "cb-discounts", Role: common.RoleCommonUser, CreatedAt: start}
	require.NoError(t, main.Create(&user).Error)
	for i, entry := range []struct {
		request string
		quota   int
		other   string
	}{
		{"cb-discount-legacy", 100, `{"group_ratio":1}`},
		{"cb-discount-standard", 100, `{"base_quota":100,"personal_ratio":1,"pricing_source":"system","pricing_version":2}`},
		{"cb-discount-applied", 80, `{"base_quota":100,"personal_ratio":0.8,"pricing_source":"user","pricing_version":2}`},
		{"cb-discount-unproven", 70, `{"personal_ratio":0.7,"pricing_source":"organization","pricing_version":2}`},
	} {
		operation := "settle:" + entry.request
		require.NoError(t, logs.Create(&Log{UserId: user.Id, Type: LogTypeConsume, CreatedAt: start + 1 + int64(i),
			RequestId: entry.request, BillingOperationId: &operation, Quota: entry.quota, BillingSource: "subscription", Other: entry.other}).Error)
	}
	bill, err := ReadCustomerBill(t.Context(), BillingStatementFilter{
		View: BillingStatementPlatform, Customer: user.Id, From: start, Until: start + 10, AsOf: start + 10,
	}, 0, 0, "")
	require.NoError(t, err)
	require.Len(t, bill.Expenses, 4)
	assert.Equal(t, "0.0007", bill.Consumption)
	assert.Equal(t, "0.00004", bill.Discount)
	assert.EqualValues(t, 2, bill.DiscountCoverage.Eligible)
	assert.EqualValues(t, 1, bill.DiscountCoverage.Verified)
	for _, row := range bill.Expenses {
		if row.Request == "cb-discount-applied" {
			assert.Equal(t, "0.00004", row.Discount)
			assert.Equal(t, &CustomerBillPricingDisplay{Base: "0.0002", Ratio: "0.8", Source: "user"}, row.pricing)
		} else {
			assert.Empty(t, row.Discount)
			assert.Nil(t, row.pricing)
		}
	}
}

func TestPlatformCustomerBillTransactionsRequireUniqueOperation(t *testing.T) {
	const request = "request-1"
	charge := CustomerBillRow{At: 100, Kind: "settle", Request: request, Reference: "settle:" + request, Amount: "8"}
	debit := CustomerBillRow{At: charge.At, Kind: "usage", Request: request, Reference: PersonalOperationID(request, charge.Reference), Amount: "-8"}
	approve := CustomerBillRow{At: 120, Kind: "refund", Request: request, Refund: "refund-1", Amount: "2"}
	refund := CustomerBillRow{At: 120, Kind: "refund", Request: request, Refund: approve.Refund,
		Reference: PersonalOperationID(request, platformWalletRefundLogPrefix+approve.Refund), Amount: "-2"}

	for _, test := range []struct {
		name             string
		wallet, expenses []CustomerBillRow
		want, matched    int
	}{
		{"canonical original operation", []CustomerBillRow{debit}, []CustomerBillRow{charge}, 1, 1},
		{"approved refund operation", []CustomerBillRow{approve}, []CustomerBillRow{refund}, 1, 1},
		{"same request and amount with unrelated operation", []CustomerBillRow{{At: 100, Kind: "usage", Request: request, Reference: "different-op", Amount: "-8"}}, []CustomerBillRow{charge}, 2, 0},
		{"same operation in different seconds", []CustomerBillRow{{At: 99, Kind: "usage", Request: request, Reference: debit.Reference, Amount: "-8"}}, []CustomerBillRow{charge}, 2, 0},
		{"same operation but settlement delta only", []CustomerBillRow{{At: 100, Kind: "usage", Request: request, Reference: debit.Reference, Amount: "-1"}}, []CustomerBillRow{charge}, 2, 0},
		{"reservation is its own wallet movement", []CustomerBillRow{{At: 100, Kind: "wallet_reserve", Request: request, Reference: debit.Reference, Amount: "-8"}}, []CustomerBillRow{charge}, 2, 0},
		{"ambiguous wallet operation", []CustomerBillRow{debit, debit}, []CustomerBillRow{charge}, 3, 0},
		{"ambiguous expense operation", []CustomerBillRow{debit}, []CustomerBillRow{charge, charge}, 3, 0},
		{"expense without wallet movement", nil, []CustomerBillRow{charge}, 1, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			bill := &CustomerBill{Wallet: test.wallet, Expenses: test.expenses}
			rows := bill.Transactions(CustomerBillTransactionFilter{})
			require.Len(t, rows, test.want)
			wallet, expenses, matched := 0, 0, 0
			for _, row := range rows {
				if row.Wallet != nil {
					wallet++
				}
				if row.Expense != nil {
					expenses++
				}
				if row.Wallet != nil && row.Expense != nil {
					matched++
				}
			}
			assert.Equal(t, len(test.wallet), wallet)
			assert.Equal(t, len(test.expenses), expenses)
			assert.Equal(t, test.matched, matched)
		})
	}
}

func TestPlatformCustomerBillTransactionsSearchRetainsCanonicalReferences(t *testing.T) {
	const request, relay = "transaction-refund-test", "settle:transaction-refund-test"
	const number = "refund-012"
	refundOperation := PersonalOperationID(request, platformWalletRefundLogPrefix+number)
	originalReceipt := PersonalOperationID(request, relay)
	bill := &CustomerBill{Wallet: []CustomerBillRow{
		{At: 10, Kind: "usage", Request: request, Reference: originalReceipt, Amount: "-8"},
		{At: 11, Kind: "refund", Request: request, Refund: number, Amount: "2"},
	}}
	rows := bill.Transactions(CustomerBillTransactionFilter{Kind: "wallet", Reference: refundOperation})
	require.Len(t, rows, 1)
	assert.Equal(t, refundOperation, rows[0].Wallet.Reference)
	assert.Empty(t, bill.Wallet[1].Reference, "formal bill input must retain the original value")
	assert.Equal(t, rows, bill.Transactions(CustomerBillTransactionFilter{Kind: "wallet", Reference: number}))
	byRelayOperation := bill.Transactions(CustomerBillTransactionFilter{Kind: "wallet", Reference: relay})
	require.Len(t, byRelayOperation, 1)
	assert.Equal(t, originalReceipt, byRelayOperation[0].Wallet.Reference)
}

func TestPlatformCustomerBillTransactionsCanPagePastOldSeparateListLimit(t *testing.T) {
	const firstAdditionalPage = 2001
	rows := make([]CustomerBillTransaction, (firstAdditionalPage-1)*BillingStatementPageSize+1)
	last, more := CustomerBillTransactionPage(rows, firstAdditionalPage)
	assert.Len(t, last, 1)
	assert.False(t, more)
	empty, more := CustomerBillTransactionPage(rows, math.MaxInt)
	assert.Empty(t, empty)
	assert.False(t, more)
}

func testCustomerBillExpenseLogs(t *testing.T, main, logs *gorm.DB, customer, otherCustomer int, from int64) {
	t.Helper()
	const request = "cb-detail-original-request"
	originalLogOperation := "settle:" + request
	originalOperation := PersonalOperationID(request, originalLogOperation)
	refundOperation := PersonalOperationID(request, "refund-detail")
	const taskID = "cb_detail-task"
	const taskOperation = "task-fixed:123"
	const lowerTaskID = "cb-detail-lower-task"
	const lowerTaskOperation = "task-recalculate:124"
	const personalTaskRequest = "cb-detail-personal-task-request"
	personalTaskOperation := PersonalOperationID(personalTaskRequest, "task-recalculate:125")
	personalTaskLogOperation := "task-recalculate:" + personalTaskOperation
	require.NoError(t, main.Create(&ResellerRequest{ID: request, CustomerUserID: customer, OriginalOperationID: originalOperation}).Error)
	refundFact, err := common.Marshal(types.PersonalBillingFact{RequestID: request, OperationID: refundOperation, Kind: "refund", UserID: customer})
	require.NoError(t, err)
	require.NoError(t, main.Create(&ResellerBillingReceipt{OperationID: refundOperation, Fact: string(refundFact), OccurredAt: from + 5}).Error)
	const agentRequest, agentRefund = "cb-detail-agent-request", "cb-detail-agent-refund"
	agentOriginalLog := "settle:" + agentRequest
	agentOriginal := PersonalOperationID(agentRequest, agentOriginalLog)
	require.NoError(t, main.Create(&ResellerRequest{
		ID: agentRequest, CustomerUserID: customer, AgentUserID: otherCustomer, OriginalOperationID: agentOriginal,
	}).Error)
	require.NoError(t, main.Create(&ResellerEvent{
		OperationID: agentRefund, RequestID: agentRequest, Version: 2, Kind: "refund",
		AgentUserID: otherCustomer, CustomerUserID: customer, OriginalOperationID: agentOriginal, OccurredAt: from + 5,
	}).Error)
	require.NoError(t, main.Create(&ResellerRequest{ID: personalTaskRequest, CustomerUserID: customer,
		EntityType: TaskSettlementEntityTask, EntityID: 125, OriginalOperationID: personalTaskOperation}).Error)
	quota := int64(100)
	require.NoError(t, main.Create(&Task{
		TaskID: taskID, UserId: customer, CreatedAt: from - 15,
		TaskInvoiceExpense: TaskInvoiceExpense{
			InvoiceExpenseQuota: &quota, InvoiceExpenseConfirmedAt: from + 2,
			InvoiceExpenseSource: taskOperation, InvoiceExpenseApplied: true,
		},
	}).Error)
	require.NoError(t, logs.Create(&[]Log{
		{UserId: customer, RequestId: request, BillingOperationId: &originalLogOperation,
			Type: LogTypeConsume, CreatedAt: from - 10, Content: "original", Other: "{}"},
		{UserId: customer, RequestId: request, BillingOperationId: &refundOperation,
			Type: LogTypeRefund, CreatedAt: from + 5, Content: "refund", Other: "{}"},
		{UserId: customer, RequestId: agentRequest, BillingOperationId: &agentOriginalLog,
			Type: LogTypeConsume, CreatedAt: from - 10, Content: "agent original", Other: "{}"},
		{UserId: customer, RequestId: request, Type: LogTypeConsume, CreatedAt: from + 6, Content: "unrelated usage", Other: "{}"},
		{UserId: customer, RequestId: "cb-detail-task-submit", Type: LogTypeConsume, CreatedAt: from - 12, Quota: 100,
			Content: "task submission", Other: `{"task_id":"cb_detail-task","billing_stage":"reservation"}`},
		{UserId: otherCustomer, RequestId: "cb-detail-other-task", Type: LogTypeConsume, CreatedAt: from + 2, Quota: 100,
			Content: "other customer's usage", Other: `{"task_id":"cb_detail-task","billing_stage":"final"}`},
		{UserId: customer, RequestId: "cb-detail-lookup-similar-task", Type: LogTypeConsume, CreatedAt: from + 2, Quota: 100,
			Content: "similar task identifier", Other: `{"task_id":"cbXdetail-task","billing_stage":"final"}`},
		{UserId: customer, RequestId: "cb-detail-lower-recalc", BillingOperationId: new(lowerTaskOperation), Type: LogTypeRefund,
			CreatedAt: from + 7, Content: "lower confirmed quota", Other: `{"task_id":"cb-detail-lower-task","actual_quota":100}`},
		{UserId: customer, RequestId: personalTaskRequest, BillingOperationId: &personalTaskLogOperation, Type: LogTypeConsume,
			CreatedAt: from + 8, Content: "personal task actual usage", Other: "{}"},
	}).Error)

	for _, tc := range []struct {
		name      string
		customer  int
		request   string
		operation string
		refund    bool
		content   string
	}{
		{"settlement resolves the stored operation", customer, request, originalLogOperation, false, "original"},
		{"personal settlement resolves its relay log", customer, request, originalOperation, false, "original"},
		{"refund resolves original usage across periods", customer, request, refundOperation, true, "original"},
		{"agent refund resolves its ledger event across periods", customer, agentRequest, agentRefund, true, "agent original"},
		{"unrelated refund operation cannot resolve the original", customer, request, agentRefund, true, ""},
		{"fixed task resolves submission by exact task id", customer, taskID, taskOperation, false, "task submission"},
		{"task settlement with a negative delta resolves its usage log", customer, lowerTaskID, lowerTaskOperation, false, "lower confirmed quota"},
		{"personal task resolves its journal log", customer, personalTaskRequest, personalTaskOperation, false, "personal task actual usage"},
		{"other customer cannot resolve original", otherCustomer, request, originalLogOperation, false, ""},
		{"same request does not substitute an unrelated log", customer, request, "missing-operation", false, ""},
		{"wrong task id does not resolve a task settlement", customer, "wrong-task", lowerTaskOperation, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			log, err := ReadCustomerBillExpenseLog(t.Context(), tc.customer, tc.request, tc.operation, tc.refund)
			require.NoError(t, err)
			if tc.content == "" {
				assert.Nil(t, log)
				return
			}
			require.NotNil(t, log)
			assert.Equal(t, tc.content, log.Content)
			assert.Equal(t, tc.customer, log.UserId)
		})
	}
	t.Run("wallet movements resolve the related final usage only", func(t *testing.T) {
		reserve := PersonalOperationID(request, "preconsume")
		reserveFact, err := common.Marshal(types.PersonalBillingFact{
			RequestID: request, OperationID: reserve, Kind: "reserve", UserID: customer, CustomerTarget: 100,
		})
		require.NoError(t, err)
		require.NoError(t, main.Create(&ResellerBillingReceipt{OperationID: reserve, Fact: string(reserveFact), OccurredAt: from - 11}).Error)
		rawReserve := "wallet-reserve:" + request + ":100"
		rawPreconsume := "preconsume:" + request
		for _, operation := range []string{rawReserve, rawPreconsume} {
			require.NoError(t, main.Create(&WalletMovement{ID: PersonalOperationID("wallet", operation),
				OperationID: operation, UserID: customer, RequestID: request, Kind: "wallet_reserve", Delta: -100}).Error)
		}
		for _, tc := range []struct {
			customer                 int
			request, operation, kind string
			linked                   bool
		}{
			{customer, request, originalOperation, "movement_return", true},
			{customer, request, originalLogOperation, "usage", true},
			{customer, request, reserve, "wallet_reserve", true},
			{customer, request, rawReserve, "wallet_reserve", true},
			{customer, request, rawPreconsume, "wallet_reserve", true},
			{customer, request, reserve, "movement_return", false},
			{customer, request, "wallet-reserve:" + request + ":101", "wallet_reserve", false},
			{otherCustomer, request, rawReserve, "wallet_reserve", false},
			{customer, agentRequest, reserve, "wallet_reserve", false},
			{customer, request, refundOperation, "movement_return", false},
		} {
			log, err := ReadCustomerBillWalletExpenseLog(t.Context(), tc.customer, tc.request, tc.operation, tc.kind)
			require.NoError(t, err)
			if tc.linked {
				require.NotNil(t, log, "%s %s", tc.kind, tc.operation)
				assert.Equal(t, "original", log.Content)
			} else {
				assert.Nil(t, log, "%s %s", tc.kind, tc.operation)
			}
		}
	})
	t.Run("ambiguous task logs keep the expense unlinked", func(t *testing.T) {
		require.NoError(t, logs.Create(&Log{
			UserId: customer, RequestId: "cb-detail-task-duplicate", Type: LogTypeConsume, CreatedAt: from - 11, Quota: 100,
			Content: "second submission", Other: `{"task_id":"cb_detail-task","billing_stage":"reservation"}`,
		}).Error)
		log, err := ReadCustomerBillExpenseLog(t.Context(), customer, taskID, taskOperation, false)
		require.NoError(t, err)
		assert.Nil(t, log)
	})
}

func testChannelBills(t *testing.T, main, logs *gorm.DB, previous, current time.Time) {
	t.Helper()
	ctx := t.Context()
	const unit = 500_000
	channelID := 701
	require.NoError(t, main.Create(&Channel{Id: channelID, Name: "Channel matrix", Key: "matrix", Status: common.ChannelStatusManuallyDisabled, CreatedTime: previous.AddDate(0, -7, 0).Unix()}).Error)
	at := previous.Unix() + 500
	require.NoError(t, logs.Create(&[]Log{
		{Type: LogTypeConsume, ChannelId: channelID, CreatedAt: at, ModelName: "matrix-a", Quota: unit, RequestId: "matrix-local", UpstreamRequestId: "matrix-upstream", PromptTokens: 60},
		{Type: LogTypeConsume, ChannelId: channelID, CreatedAt: at + 1, ModelName: "matrix-b", Quota: 2 * unit, CompletionTokens: 12},
		{Type: LogTypeConsume, ChannelId: 702, CreatedAt: at + 2, Quota: 4 * unit},
		{Type: LogTypeRefund, ChannelId: channelID, CreatedAt: at + 3, Quota: unit},
	}).Error)
	options, err := ReadChannelBillCatalog(ctx)
	require.NoError(t, err)
	assert.Contains(t, options, ChannelBillOption{ID: channelID, Name: "Channel matrix", Disabled: true})
	assert.Contains(t, options, ChannelBillOption{ID: 702, Deleted: true})
	assert.Contains(t, options, ChannelBillOption{ID: 0})
	overview, err := ReadPlatformBillOverview(ctx, nil)
	require.NoError(t, err)
	assert.EqualValues(t, 1, overview.Channels)
	all, err := ReadChannelBill(ctx, ChannelBillScope{From: at, Until: current.Unix()}, current.Unix(), ChannelBillRead{View: "groups", Page: 1})
	require.NoError(t, err)
	assert.Equal(t, "7", all.Totals.Amount)
	assert.Equal(t, int64(3), all.Totals.Records)
	require.Len(t, all.Groups, 2)
	assert.Equal(t, 702, all.Groups[0].ChannelID)
	scope := ChannelBillScope{From: previous.Unix(), Until: current.Unix(), ChannelID: &channelID}
	groups, err := ReadChannelBill(ctx, scope, current.Unix(), ChannelBillRead{View: "groups", Page: 1})
	require.NoError(t, err)
	assert.Equal(t, ChannelBillTotals{Quota: 3 * unit, Amount: "3", Records: 2, Prompt: 60, Completion: 12}, groups.Totals)
	require.Len(t, groups.Groups, 2)
	assert.Equal(t, "matrix-b", groups.Groups[0].Model)
	for _, request := range []string{"matrix-local", "matrix-upstream"} {
		match, err := ReadChannelBill(ctx, scope, current.Unix(), ChannelBillRead{View: "entries", Page: 1, Request: request})
		require.NoError(t, err)
		require.Len(t, match.Entries, 1)
		assert.Equal(t, "matrix-a", match.Entries[0].Model)
		assert.Equal(t, groups.Version, match.Version)
		assert.Equal(t, groups.Totals, match.Totals)
	}

	history, err := ReadChannelBillHistory(ctx, &channelID, 1)
	require.NoError(t, err)
	require.Len(t, history.Items, 6)
	assert.Equal(t, groups.Totals, history.Items[0].Totals)
	assert.True(t, history.More)
	older, err := ReadChannelBillHistory(ctx, &channelID, 2)
	require.NoError(t, err)
	require.Len(t, older.Items, 2)
	assert.False(t, older.More)
	assert.Equal(t, history.Items[5].From, older.Items[0].Until)

	require.NoError(t, logs.Create(&Log{Type: LogTypeConsume, ChannelId: channelID, CreatedAt: at, Quota: unit}).Error)
	updated, err := ReadChannelBill(ctx, scope, current.Unix(), ChannelBillRead{View: "groups", Page: 1})
	require.NoError(t, err)
	assert.Equal(t, "4", updated.Totals.Amount)
	assert.NotEqual(t, groups.Version, updated.Version)
	require.NoError(t, main.Model(&OrganizationInvoiceLogRetention{}).Where("id = ?", 1).Update("cleared_before", at).Error)
	limited, err := ReadChannelBill(ctx, scope, current.Unix(), ChannelBillRead{View: "groups", Page: 1})
	require.NoError(t, err)
	assert.True(t, limited.Limited)
}

func testCustomerBillDirectory(t *testing.T, db *gorm.DB, scope BillingStatementFilter) {
	t.Helper()
	ctx := t.Context()
	member := User{Username: "cb-dir-member", AffCode: "cb-dir-member", DisplayName: "Directory shared", Role: common.RoleCommonUser, Status: common.UserStatusDisabled}
	require.NoError(t, db.Create(&member).Error)
	require.NoError(t, db.Model(&member).Update("reseller_kind", nil).Error)
	org := Organization{Id: 9001, Name: "Directory shared organization"}
	require.NoError(t, db.Create(&org).Error)
	require.NoError(t, db.Create(&OrganizationMember{OrganizationId: org.Id, UserId: member.Id}).Error)
	buyer := User{Username: "cb-dir-buyer", AffCode: "cb-dir-buyer", DisplayName: "Directory shared", Role: common.RoleCommonUser, ResellerKind: "agent_customer"}
	require.NoError(t, db.Create(&buyer).Error)
	require.NoError(t, db.Delete(&buyer).Error)
	for i := range customerBillDirectoryPageSize {
		username := fmt.Sprintf("cb-dir-customer-%02d", i)
		require.NoError(t, db.Create(&User{Username: username, AffCode: username, DisplayName: "Directory shared", Role: common.RoleCommonUser}).Error)
	}
	agent := User{Username: "cb-dir-only-agent", AffCode: "cb-dir-agent", DisplayName: "Directory shared", Role: common.RoleCommonUser, ResellerKind: "agent"}
	legacyAgent := User{Username: "cb-dir-legacy-agent", AffCode: "cb-dir-legacy", DisplayName: "Directory shared", Role: common.RoleCommonUser}
	admin := User{Username: "cb-dir-admin", AffCode: "cb-dir-admin", DisplayName: "Directory shared", Role: common.RoleAdminUser}
	require.NoError(t, db.Create(&agent).Error)
	require.NoError(t, db.Create(&legacyAgent).Error)
	require.NoError(t, db.Create(&admin).Error)
	require.NoError(t, db.Create(&ResellerIdentity{UserID: legacyAgent.Id, Kind: "agent", Activation: "active"}).Error)
	require.NoError(t, db.Create(&ResellerIdentity{UserID: agent.Id, Kind: "agent", Activation: "pending"}).Error)
	require.NoError(t, db.Create(&ResellerIdentity{UserID: buyer.Id, Kind: "agent_customer", AgentUserID: agent.Id, Activation: "active"}).Error)

	first, err := ReadCustomerBillDirectory(ctx, "DIRECTORY SHARED", 0, nil)
	require.NoError(t, err)
	assert.EqualValues(t, customerBillDirectoryPageSize+4, first.Total)
	require.Len(t, first.Items, customerBillDirectoryPageSize)
	assert.Equal(t, first.Items[len(first.Items)-1].ID, first.NextBeforeID)
	second, err := ReadCustomerBillDirectory(ctx, "DIRECTORY SHARED", first.NextBeforeID, first.NextRank)
	require.NoError(t, err)
	assert.Equal(t, first.Total, second.Total)
	assert.Zero(t, second.NextBeforeID)
	assert.Equal(t, []CustomerBillCustomer{
		{ID: member.Id, Username: member.Username, DisplayName: member.DisplayName, Kind: "direct", Disabled: true},
		{ID: legacyAgent.Id, Username: legacyAgent.Username, DisplayName: legacyAgent.DisplayName, Kind: "agent"},
		{ID: agent.Id, Username: agent.Username, DisplayName: agent.DisplayName, Kind: "agent"},
		{ID: buyer.Id, Username: buyer.Username, DisplayName: buyer.DisplayName, Kind: "agent_customer", Deleted: true},
	}, second.Items)
	byNumber, err := ReadCustomerBillDirectory(ctx, " #"+strconv.Itoa(member.Id)+" ", 0, nil)
	require.NoError(t, err)
	assert.Equal(t, second.Items[:1], byNumber.Items)
	byUsername, err := ReadCustomerBillDirectory(ctx, "cb-dir-buyer", 0, nil)
	require.NoError(t, err)
	assert.Equal(t, second.Items[3:], byUsername.Items)
	literal, err := ReadCustomerBillDirectory(ctx, "Directory shared%", 0, nil)
	require.NoError(t, err)
	assert.Empty(t, literal.Items)

	all, err := ReadCustomerBillDirectoryPage(ctx, "", 1, 100)
	require.NoError(t, err)
	assert.Len(t, all.Items, int(all.Total))
	billOverview, err := ReadPlatformBillOverview(ctx, nil)
	require.NoError(t, err)
	assert.EqualValues(t, 2, billOverview.Agents)
	assert.Equal(t, all.Total-billOverview.Agents, billOverview.Customers)
	assert.EqualValues(t, 1, billOverview.Organizations)
	assert.Nil(t, billOverview.Records)
	overview, err := ReadCustomerBillDirectoryPage(ctx, "", 1, 10)
	require.NoError(t, err)
	assert.Equal(t, all.Total, overview.Total)
	require.Greater(t, len(all.Items), 10)
	assert.Equal(t, all.Items[:10], overview.Items)
	last, err := ReadCustomerBillDirectoryPage(ctx, "", 2, 10)
	require.NoError(t, err)
	assert.Equal(t, all.Total, last.Total)
	assert.Equal(t, all.Items[10:], last.Items)
	numbered, err := ReadCustomerBillDirectoryPage(ctx, "DIRECTORY SHARED", 2, customerBillDirectoryPageSize)
	require.NoError(t, err)
	assert.Equal(t, second.Total, numbered.Total)
	assert.Equal(t, second.Items, numbered.Items)
	outOfRange, err := ReadCustomerBillDirectoryPage(ctx, "", 3, 10)
	require.NoError(t, err)
	assert.Equal(t, all.Total, outOfRange.Total)
	assert.Empty(t, outOfRange.Items)
	_, err = ReadCustomerBillDirectoryPage(ctx, "", 1, 101)
	assert.ErrorIs(t, err, ErrResellerInvalid)

	require.NoError(t, db.Create(&ResellerAccount{UserID: agent.Id, Balance: 500}).Error)
	for i, kind := range []string{"settle", "refund"} {
		spend := int64(70)
		if kind == "refund" {
			spend = -20
		}
		require.NoError(t, db.Create(&ResellerEvent{
			OperationID: "cb-agent-" + kind, RequestID: "cb-agent-order", Version: int64(i + 1),
			Kind: kind, AgentUserID: agent.Id, CustomerUserID: buyer.Id, SpendDelta: spend, CustomerDelta: spend * 500_000,
			OccurredAt: scope.From + int64(i+1), ProcessedAt: scope.From + int64(i+2),
		}).Error)
	}
	scope.Agent, scope.Customer = agent.Id, 0
	settlement, err := ReadPlatformAgentStatement(ctx, scope, 1)
	require.NoError(t, err)
	assert.EqualValues(t, 70, settlement.Totals.ProcurementSpend)
	assert.EqualValues(t, 20, settlement.Totals.ProcurementReturn)
	assert.EqualValues(t, 50, settlement.Totals.Procurement)
	require.Len(t, settlement.Items, 2)
	require.NoError(t, numbered.LoadAmounts(ctx, scope.From, scope.Until, scope.AsOf))
	assert.Nil(t, numbered.Items[1].Amounts)
	assert.Equal(t, &CustomerBillDirectoryAmounts{Consumption: "70"}, numbered.Items[2].Amounts)
	require.NotNil(t, numbered.Items[3].Amounts)
	assert.Equal(t, "70", numbered.Items[3].Amounts.Consumption)
	scope.Agent = 0

	for _, id := range []int{member.Id, buyer.Id} {
		scope.Customer = id
		bill, err := ReadCustomerBill(ctx, scope, 1, 1, "")
		require.NoError(t, err)
		assert.Equal(t, id, bill.Customer)
		_, err = ReadCustomerBillHistory(ctx, id, 1)
		require.NoError(t, err)
	}
	for _, id := range []int{agent.Id, legacyAgent.Id, admin.Id, org.Id} {
		scope.Customer = id
		_, err := ReadCustomerBill(ctx, scope, 0, 0, "")
		assert.True(t, IsBillingStatementForbidden(err), "rejected customer bill for %d: %v", id, err)
		_, err = ReadCustomerBillHistory(ctx, id, 1)
		assert.True(t, IsBillingStatementForbidden(err), "rejected customer history for %d: %v", id, err)
	}
}

func testCustomerBillHistoricalWallet(t *testing.T, db, logs *gorm.DB, scope BillingStatementFilter) {
	t.Helper()
	const unit = int64(500_000)
	scope.Until = time.Unix(scope.From, 0).In(organizationInvoiceLocation).AddDate(0, 1, 0).Unix()
	scope.AsOf = common.GetTimestamp()
	common.OptionMapRWMutex.Lock()
	if common.OptionMap == nil {
		common.OptionMap = make(map[string]string)
	}
	cutoffKey := operation_setting.CustomerWalletReceiptCutoffOptionKey
	previous, existed := common.OptionMap[cutoffKey]
	common.OptionMap[cutoffKey] = strconv.FormatInt(scope.From+10, 10)
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		defer common.OptionMapRWMutex.Unlock()
		if existed {
			common.OptionMap[cutoffKey] = previous
		} else {
			delete(common.OptionMap, cutoffKey)
		}
	})
	for caseIndex, tc := range []struct {
		name               string
		current            int64
		withReceipt        bool
		laterAnchor        bool
		knownRequest       bool
		duplicate          bool
		conflict           bool
		task               bool
		background         bool
		afterCutoff        bool
		crossMonth         bool
		unsettled          bool
		concurrent         bool
		retention          bool
		late               bool
		issued             bool
		conflictingReceipt bool
		unlinkedReceipt    bool
		partial            bool
		readLimit          bool
		duringRead         bool
		underReview        bool
	}{
		{name: "exact", current: 273 * unit},
		{name: "background_retry", current: 273 * unit, background: true},
		{name: "retry_waiting_evidence", current: 274 * unit, background: true, underReview: true},
		{name: "concurrent", current: 273 * unit, concurrent: true},
		{name: "retention", current: 273 * unit, retention: true},
		{name: "late_receipt_unissued", current: 273 * unit, late: true},
		{name: "late_receipt_issued", current: 273 * unit, late: true, issued: true},
		{name: "late_receipt_no_link", current: 273 * unit, late: true, issued: true, unlinkedReceipt: true},
		{name: "late_receipt_conflict", current: 273 * unit, late: true, issued: true, conflictingReceipt: true},
		{name: "partial_proof", current: 263 * unit, partial: true, underReview: true},
		{name: "worker_read_limit", current: 273 * unit, readLimit: true, underReview: true},
		{name: "receipt_between_reads", current: 273 * unit, duringRead: true},
		{name: "later_anchor", current: 274 * unit, laterAnchor: true},
		{name: "mismatch", current: 274 * unit, underReview: true},
		{name: "receipt", current: 273 * unit, withReceipt: true},
		{name: "known_request", current: 273 * unit, knownRequest: true, underReview: true},
		{name: "duplicate_delivery", current: 246 * unit, duplicate: true, underReview: true},
		{name: "identical_delivery", current: 273 * unit, duplicate: true},
		{name: "conflicting_delivery", current: 273 * unit, duplicate: true, conflict: true, underReview: true},
		{name: "after_cutoff", current: 273 * unit, afterCutoff: true, underReview: true},
		{name: "cross_month", current: 273 * unit, crossMonth: true, underReview: true},
		{name: "unsettled", current: 273 * unit, unsettled: true, underReview: true},
		{name: "task", current: 273 * unit, task: true, underReview: true},
	} {
		t.Run("historical_wallet_"+tc.name, func(t *testing.T) {
			if tc.duplicate && !common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
				t.Skip("relational log stores enforce unique operation IDs")
			}
			ctx := t.Context()
			key := "cb-legacy-" + tc.name
			user := User{Username: key, AffCode: fmt.Sprintf("cb-historical-%d", caseIndex), Role: common.RoleCommonUser, CreatedAt: scope.From + 1, Quota: tc.current}
			require.NoError(t, db.Create(&user).Error)
			require.NoError(t, db.Create(&UserQuotaAdjustment{
				UserId: user.Id, CreatedAt: scope.From + 2, Mode: "add",
				DeltaQuota: 300 * unit, BalanceAfter: 300 * unit,
			}).Error)
			operation := "settle:" + key
			metadata := "{}"
			if tc.task {
				metadata = `{"is_task":true}`
			}
			consume := Log{
				UserId: user.Id, CreatedAt: scope.From + 3, Type: LogTypeConsume, RequestId: key,
				BillingSource: "wallet", BillingOperationId: &operation, Quota: int(27 * unit), Other: metadata,
			}
			if tc.afterCutoff {
				consume.CreatedAt = scope.From + 10
			}
			if tc.crossMonth {
				consume.UseTime = 5
			}
			require.NoError(t, logs.Create(&consume).Error)
			if tc.partial {
				require.NoError(t, db.Create(&UserQuotaAdjustment{UserId: user.Id, CreatedAt: scope.From + 4,
					Mode: "add", DeltaQuota: unit, BalanceBefore: 273 * unit, BalanceAfter: 274 * unit}).Error)
				more := "settle:" + key + "-pending"
				require.NoError(t, logs.Create(&Log{UserId: user.Id, RequestId: key + "-pending", CreatedAt: scope.From + 5,
					Type: LogTypeConsume, BillingSource: "wallet", BillingOperationId: &more, Quota: int(10 * unit), Other: "{}"}).Error)
			}
			if tc.duplicate {
				consume.Id = 0
				if tc.conflict {
					consume.Quota++
				}
				require.NoError(t, logs.Create(&consume).Error)
			}
			if tc.knownRequest {
				require.NoError(t, db.Create(&ResellerRequest{ID: key, CustomerUserID: user.Id, OccurredAt: scope.Until + 1}).Error)
			}
			if tc.unsettled {
				require.NoError(t, db.Create(&TaskSettlementJournal{UserId: user.Id, RequestId: operation}).Error)
			}
			if tc.laterAnchor {
				require.NoError(t, db.Create(&UserQuotaAdjustment{
					UserId: user.Id, CreatedAt: scope.Until + 1, Mode: "add",
					DeltaQuota: unit, BalanceBefore: 273 * unit, BalanceAfter: 274 * unit,
				}).Error)
			}
			writeReceipt := func(at, amount int64) {
				t.Helper()
				fact := types.PersonalBillingFact{UserID: user.Id, OperationID: PersonalOperationID(key, operation), RequestID: key, Kind: "settle", CustomerTarget: amount}
				encoded, err := common.Marshal(fact)
				require.NoError(t, err)
				delta := -amount
				logOperation := operation
				if tc.unlinkedReceipt {
					logOperation = ""
				}
				require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
					if err := tx.Create(&ResellerRequest{ID: key, CustomerUserID: user.Id, OriginalOperationID: fact.OperationID}).Error; err != nil {
						return err
					}
					if err := tx.Create(&ResellerBillingReceipt{
						OperationID: fact.OperationID, OccurredAt: at, Fact: string(encoded),
						WalletUserID: &user.Id, WalletDelta: &delta, WalletLogOperation: logOperation,
					}).Error; err != nil {
						return err
					}
					if tc.duringRead {
						return tx.Model(&User{}).Where("id = ?", user.Id).Update("quota", 300*unit-amount).Error
					}
					return nil
				}))
			}
			if tc.withReceipt {
				writeReceipt(scope.From+3, 27*unit)
			}

			filter := scope
			filter.Customer = user.Id
			if tc.name == "exact" {
				common.OptionMapRWMutex.Lock()
				common.OptionMap[cutoffKey] = "0"
				common.OptionMapRWMutex.Unlock()
				disabled, err := ReadCustomerBill(ctx, filter, 0, 0, "")
				common.OptionMapRWMutex.Lock()
				common.OptionMap[cutoffKey] = strconv.FormatInt(scope.From+10, 10)
				common.OptionMapRWMutex.Unlock()
				require.NoError(t, err)
				assert.Equal(t, "0", disabled.Opening)
				assert.Empty(t, disabled.Closing)
				assert.True(t, disabled.WalletReceiptCutoffMissing)
				assert.ErrorIs(t, SaveCustomerBillIssue(ctx, disabled, []byte("incomplete")), ErrCustomerBillIssueChanged)
			}
			if tc.readLimit {
				require.NoError(t, saveCustomerBillReconciliation(ctx, CustomerBillReconciliation{}, filter, nil, common.GetTimestamp()))
				const probe = "test:customer-bill-read-limit"
				require.NoError(t, logs.Callback().Query().After("gorm:query").Register(probe, func(query *gorm.DB) {
					if query.Statement.Table == "logs" {
						_ = query.AddError(ErrBillingReadLimit)
					}
				}))
				runErr := RunCustomerBillReconciliation(ctx)
				require.NoError(t, logs.Callback().Query().Remove(probe))
				require.NoError(t, runErr)
				assert.False(t, CustomerBillReconciliationWorkDue())
				bill, err := ReadCustomerBill(ctx, filter, 0, 0, "")
				require.NoError(t, err)
				assert.True(t, bill.UnderReview)
				assert.False(t, bill.ReconciliationPending)
				assert.ErrorIs(t, SaveCustomerBillIssue(ctx, bill, []byte("invalid")), ErrCustomerBillIssueChanged)
				return
			}
			if tc.duringRead {
				const probe = "test:receipt-between-wallet-and-expense"
				posted := false
				require.NoError(t, db.Callback().Query().After("gorm:query").Register(probe, func(query *gorm.DB) {
					if !posted && query.Statement.Table == "subscription_orders" && strings.Contains(query.Statement.SQL.String(), "payment_provider") {
						posted = true
						writeReceipt(scope.From+3, 28*unit)
					}
				}))
				bill, err := ReadCustomerBill(ctx, filter, 0, 0, "")
				require.NoError(t, db.Callback().Query().Remove(probe))
				require.NoError(t, err)
				require.True(t, posted)
				assert.False(t, bill.UnderReview)
				assert.Equal(t, "27", bill.Outflow)
				assert.Equal(t, "27", bill.Consumption)
				assert.Equal(t, "273", bill.Closing)
				refreshed, err := ReadCustomerBill(ctx, filter, 0, 0, "")
				require.NoError(t, err)
				assert.False(t, refreshed.UnderReview)
				assert.Equal(t, "28", refreshed.Outflow)
				assert.Equal(t, "28", refreshed.Consumption)
				assert.Equal(t, "272", refreshed.Closing)
				return
			}
			if tc.background {
				require.NoError(t, saveCustomerBillReconciliation(ctx, CustomerBillReconciliation{}, filter, nil, common.GetTimestamp()))
				queued, err := ReadCustomerBill(ctx, filter, 0, 0, "")
				require.NoError(t, err)
				assert.True(t, queued.ReconciliationPending)
				assert.Empty(t, queued.Closing)
				require.NoError(t, RunCustomerBillReconciliation(ctx))
			}
			if tc.concurrent {
				var reads sync.WaitGroup
				var bills [2]*CustomerBill
				var errs [2]error
				for i := range bills {
					reads.Go(func() { bills[i], errs[i] = ReadCustomerBill(ctx, filter, 0, 0, "") })
				}
				reads.Wait()
				for _, err := range errs {
					require.NoError(t, err)
				}
				assert.Equal(t, bills[0].Version, bills[1].Version)
				assert.Equal(t, "27", bills[0].Outflow)

				// A concurrent first reader can finish the same proof in the next
				// second. Only a genuinely different result requires a new read.
				other := *bills[0]
				other.historicalProofAt = common.GetTimestamp() + 1
				other.HistoricalEvidenceVersion = ""
				require.NoError(t, saveCustomerBillReconciliation(ctx, CustomerBillReconciliation{}, filter, &other, 0))
				assert.Equal(t, bills[0].HistoricalEvidenceVersion, other.HistoricalEvidenceVersion)
				other.Closing = "272"
				assert.ErrorIs(t, saveCustomerBillReconciliation(ctx, CustomerBillReconciliation{}, filter, &other, 0), errCustomerBillReconciliationChanged)
			}
			bill, err := ReadCustomerBill(ctx, filter, 0, 0, "")
			require.NoError(t, err)
			assert.False(t, bill.WalletReceiptCutoffMissing)
			if tc.underReview {
				assert.True(t, bill.UnderReview)
				if tc.background {
					assert.False(t, bill.ReconciliationPending)
					assert.False(t, CustomerBillReconciliationWorkDue())
				}
				assert.Empty(t, bill.Closing)
				if tc.partial {
					assert.Equal(t, "27", bill.Outflow)
					require.Len(t, bill.Wallet, 3)
				} else {
					assert.Equal(t, "0", bill.Outflow)
					require.Len(t, bill.Wallet, 1)
				}
				return
			}

			assert.False(t, bill.UnderReview)
			assert.Equal(t, "0", bill.Opening)
			assert.Equal(t, "27", bill.Outflow)
			assert.Equal(t, "273", bill.Closing)
			require.Len(t, bill.Wallet, 2)
			assert.Equal(t, "-27", bill.Wallet[1].Amount)
			assert.Equal(t, "273", bill.Wallet[1].Balance)
			require.Len(t, bill.Expenses, 1)
			assert.Equal(t, "27", bill.Consumption)
			var proof CustomerBillReconciliation
			require.NoError(t, db.Where("customer_id = ? AND month_start = ?", user.Id, filter.From).Limit(1).Find(&proof).Error)
			if tc.withReceipt {
				assert.Zero(t, proof.CustomerID)
			} else {
				require.NotEmpty(t, proof.Version)
				require.Equal(t, proof.Version, bill.HistoricalEvidenceVersion)
				var spans []customerBillDebitProof
				require.NoError(t, common.Unmarshal(proof.Evidence, &spans))
				require.Len(t, spans, 1)
				require.Len(t, spans[0].Debits, 1)
				assert.Equal(t, operation, spans[0].Debits[0].Operation)
				assert.Equal(t, -27*unit, spans[0].Debits[0].Delta)
				assert.Equal(t, 300*unit, spans[0].Start.Quota)
				assert.Equal(t, 273*unit, spans[0].End.Quota)
				again, err := ReadCustomerBill(ctx, filter, 0, 0, "")
				require.NoError(t, err)
				assert.Equal(t, bill.Version, again.Version)
			}
			require.NoError(t, db.First(&user, user.Id).Error)
			assert.Equal(t, tc.current, user.Quota)

			if tc.retention {
				retention := OrganizationInvoiceLogRetention{Id: 1, ClearedBefore: scope.From + 4}
				require.NoError(t, db.Create(&UserQuotaAdjustment{UserId: user.Id, CreatedAt: scope.From + 5,
					DeltaQuota: 10 * unit, BalanceBefore: 273 * unit, BalanceAfter: 283 * unit, Mode: "add"}).Error)
				require.NoError(t, db.Model(&user).Update("quota", 283*unit).Error)
				require.NoError(t, db.Create(&retention).Error)
				t.Cleanup(func() { require.NoError(t, db.Delete(&retention).Error) })
				updated, err := ReadCustomerBill(ctx, filter, 0, 0, "")
				require.NoError(t, err)
				assert.True(t, updated.UnderReview)
				assert.Equal(t, "310", updated.Inflow)
				assert.Equal(t, "0", updated.Outflow)
				assert.Equal(t, "283", updated.Closing)
				assert.ErrorIs(t, SaveCustomerBillIssue(ctx, updated, []byte("invalid")), ErrCustomerBillIssueChanged)
			}

			if tc.late {
				const original = "original CSV"
				if tc.issued {
					require.NoError(t, SaveCustomerBillIssue(ctx, bill, []byte(original)))
					require.NoError(t, saveCustomerBillReconciliation(ctx, proof, filter, nil, common.GetTimestamp()))
					latest, err := LatestCustomerBillIssue(ctx, filter)
					require.NoError(t, err)
					require.NotNil(t, latest)
					assert.Equal(t, bill.Version, latest.Version)
					archived, err := ReadCustomerBillIssue(ctx, filter, bill.Version)
					require.NoError(t, err)
					assert.Equal(t, original, string(archived))
					const unavailable = "test:customer-bill-retry-source-unavailable"
					require.NoError(t, logs.Callback().Query().Before("gorm:query").Register(unavailable, func(query *gorm.DB) {
						if query.Statement.Table == "logs" {
							_ = query.AddError(errors.New("log source unavailable"))
						}
					}))
					pending, err := ReadCustomerBill(ctx, filter, 0, 0, "")
					require.NoError(t, logs.Callback().Query().Remove(unavailable))
					require.NoError(t, err)
					assert.True(t, pending.ReconciliationPending)
					assert.True(t, pending.UnderReview)
					require.NoError(t, RunCustomerBillReconciliation(ctx))
				}
				amount := 27 * unit
				if tc.conflictingReceipt {
					amount++
				}
				writeReceipt(scope.Until, amount)
				oldMonth, err := ReadCustomerBill(ctx, filter, 0, 0, "")
				require.NoError(t, err)
				next := filter
				next.From, next.Until = scope.Until, scope.Until+1
				newMonth, err := ReadCustomerBill(ctx, next, 0, 0, "")
				require.NoError(t, err)
				if tc.conflictingReceipt {
					assert.True(t, oldMonth.UnderReview)
					assert.True(t, newMonth.UnderReview)
				} else {
					assert.False(t, oldMonth.UnderReview)
					assert.False(t, newMonth.UnderReview)
					if tc.issued {
						assert.Equal(t, "27", oldMonth.Consumption)
						assert.Equal(t, "27", oldMonth.Outflow)
						assert.Equal(t, "273", oldMonth.Closing)
						assert.Equal(t, "0", newMonth.Consumption)
						assert.Equal(t, "0", newMonth.Outflow)
					} else {
						assert.Equal(t, "0", oldMonth.Consumption)
						assert.Equal(t, "0", oldMonth.Outflow)
						assert.Equal(t, "27", newMonth.Consumption)
						assert.Equal(t, "27", newMonth.Outflow)
					}
				}
				if tc.issued {
					archived, err := ReadCustomerBillIssue(ctx, filter, bill.Version)
					require.NoError(t, err)
					assert.Equal(t, original, string(archived))
					// A preview taken before either issuance cannot claim a second period.
					racingIssue := *bill
					racingIssue.Version = "racing-preview"
					racingIssue.historicalProofs = nil
					racingIssue.issueCharges = []CustomerBillIssuedCharge{customerBillCharge(user.Id, key, scope.Until, 27*unit, false)}
					assert.ErrorIs(t, SaveCustomerBillIssue(ctx, &racingIssue, []byte("duplicate")), ErrCustomerBillIssueChanged)
				}
			}

			if tc.name == "exact" {
				directory, err := ReadCustomerBillDirectoryPage(ctx, "#"+strconv.Itoa(user.Id), 1, 20)
				require.NoError(t, err)
				require.NoError(t, directory.LoadAmounts(ctx, filter.From, filter.Until, filter.AsOf))
				require.Len(t, directory.Items, 1)
				require.NotNil(t, directory.Items[0].Amounts)
				assert.Equal(t, bill.Closing, directory.Items[0].Amounts.Closing)
				history, err := ReadCustomerBillHistory(ctx, user.Id, 1)
				require.NoError(t, err)
				require.Len(t, history.Items, 1)
				assert.Equal(t, bill.Closing, history.Items[0].Closing)
				assert.Equal(t, bill.Outflow, history.Items[0].Outflow)

				writeReceipt(scope.From+3, 27*unit)
				updated, err := ReadCustomerBill(ctx, filter, 0, 0, "")
				require.NoError(t, err)
				assert.Equal(t, bill.Outflow, updated.Outflow)
				assert.Equal(t, bill.Closing, updated.Closing)
				assert.Empty(t, updated.HistoricalEvidenceVersion)
				assert.NotEqual(t, bill.Version, updated.Version)
				require.NoError(t, db.Where("customer_id = ? AND month_start = ?", user.Id, filter.From).First(&proof).Error)
				assert.Empty(t, proof.Evidence)
			}
		})
	}
}

func testCustomerBillBalanceProof(t *testing.T, db *gorm.DB, scope BillingStatementFilter) {
	t.Helper()
	k := int64(500_000)
	customer := User{Username: "cb-proof", AffCode: "cb-proof", CreatedAt: scope.From - 500, Quota: 300 * k}
	operator := User{Username: "cb-operator", DisplayName: "Finance", AffCode: "cb-operator", Role: common.RoleAdminUser}
	require.NoError(t, db.Create(&customer).Error)
	require.NoError(t, db.Create(&operator).Error)
	scope.Customer = customer.Id
	at := scope.From + 10
	require.NoError(t, db.Create(&UserQuotaAdjustment{UserId: customer.Id, OperatorUserId: operator.Id, CreatedAt: at, Mode: "add", DeltaQuota: 300 * k, BalanceAfter: 300 * k}).Error)

	bill, err := ReadCustomerBill(t.Context(), scope, 1, 1, "")
	require.NoError(t, err)
	assert.Equal(t, "0", bill.Opening)
	assert.Equal(t, "300", bill.Closing)
	assert.False(t, bill.UnderReview)
	require.Len(t, bill.Wallet, 1)
	assert.Equal(t, CustomerBillAdjustment{Operator: "Finance", Mode: "add", Before: "0", After: "300"}, *bill.Wallet[0].Adjustment)
	assert.Equal(t, "300", bill.Wallet[0].Balance)
	assert.Empty(t, bill.Wallet[0].Reference)

	afterCutoff := scope.Until + 1
	require.NoError(t, db.Create(&UserQuotaAdjustment{UserId: customer.Id, CreatedAt: afterCutoff, Mode: "add", DeltaQuota: 5 * k, BalanceBefore: 300 * k, BalanceAfter: 305 * k}).Error)
	require.NoError(t, db.Model(&customer).Update("quota", 310*k).Error)
	bill, err = ReadCustomerBill(t.Context(), scope, 1, 1, "")
	require.NoError(t, err)
	assert.Equal(t, "300", bill.Closing)
	assert.False(t, bill.UnderReview)

	newUser := User{Username: "cb-empty-wallet", AffCode: "cb-empty-wallet", CreatedAt: scope.From + 2}
	require.NoError(t, db.Create(&newUser).Error)
	newScope := scope
	newScope.Customer = newUser.Id
	empty, err := ReadCustomerBill(t.Context(), newScope, 1, 1, "")
	require.NoError(t, err)
	assert.Equal(t, "0", empty.Opening)
	assert.Equal(t, "0", empty.Closing)
	assert.False(t, empty.UnderReview)
	require.NoError(t, db.Model(&newUser).Update("quota", k).Error)
	bonus, err := ReadCustomerBill(t.Context(), newScope, 1, 1, "")
	require.NoError(t, err)
	assert.Equal(t, "0", bonus.Opening)
	assert.Empty(t, bonus.Closing)
	assert.True(t, bonus.UnderReview)

	require.NoError(t, db.Create(&OrganizationInvoiceLogRetention{Id: 1, ClearedBefore: at + 1}).Error)
	bill, err = ReadCustomerBill(t.Context(), scope, 1, 1, "")
	require.NoError(t, err)
	assert.Empty(t, bill.Opening)
	assert.Equal(t, "300", bill.Closing)
	assert.True(t, bill.UnderReview)
	assert.Equal(t, "300", bill.Wallet[0].Balance)
	assert.Equal(t, "0", bill.Wallet[0].Adjustment.Before)
}

func testPublishedChannelBill(t *testing.T, main, logs *gorm.DB, previous time.Time) {
	t.Helper()
	ctx := t.Context()
	channelID := 701
	from := previous.Unix()
	scope := ChannelBillScope{From: from, Until: from + billingDaySeconds, ChannelID: &channelID}
	migrations := []any{&ChannelBillDay{}, &ChannelBillRetiredSnapshot{}, &ChannelBillSnapshotEntry{}, &ChannelBillSnapshotGroup{}, &ChannelBillCatalogEntry{}, &ChannelBillAttempt{}, &ChannelBillCostEvidence{}, &ChannelBillExportJob{}, &ChannelBillExportChunk{}}
	require.NoError(t, main.AutoMigrate(migrations...))
	t.Run("diagnostic attempts and provider cost commit together", func(t *testing.T) {
		attempt := ChannelBillAttempt{ID: "atomic-diagnostic", OccurredAt: BillingCalendarDay(time.Now()).Unix(),
			ChannelID: channelID, Test: true, Outcome: "test_completed"}
		bad := &ChannelBillCost{Source: "provider", Currency: "USD", Original: "-1", Reference: "fixture"}
		require.ErrorIs(t, SaveChannelBillDiagnostic(t.Context(), main, []ChannelBillAttempt{attempt}, bad), ErrChannelBillCostInvalid)
		var count int64
		require.NoError(t, main.Model(&ChannelBillAttempt{}).Where("id = ?", attempt.ID).Count(&count).Error)
		assert.Zero(t, count)
		cost := &ChannelBillCost{Source: "provider", Currency: "USD", Original: "0.02", Reference: "fixture"}
		for range 2 {
			require.NoError(t, SaveChannelBillDiagnostic(t.Context(), main, []ChannelBillAttempt{attempt}, cost))
		}
		history, err := ReadChannelBillCostHistory(t.Context(), attempt.ID)
		require.NoError(t, err)
		assert.Len(t, history, 1)
	})
	pending, err := ReadPublishedChannelBill(ctx, scope, "", ChannelBillRead{})
	require.NoError(t, err)
	assert.True(t, pending.Pending)
	assert.Empty(t, pending.Version)
	require.NoError(t, QueueChannelBillSnapshotRange(ctx, scope.From, scope.Until))
	require.NoError(t, logs.Create(&[]Log{
		{Type: LogTypeConsume, ChannelId: channelID, CreatedAt: from + 500, ModelName: "matrix-a", Quota: 500000, RequestId: "matrix-local", UpstreamRequestId: "matrix-upstream", PromptTokens: 60},
		{Type: LogTypeConsume, ChannelId: channelID, CreatedAt: from + 501, ModelName: "matrix-b", Quota: 1000000, CompletionTokens: 12},
		{Type: LogTypeConsume, ChannelId: 702, CreatedAt: from + 502, Quota: 2000000},
	}).Error)

	require.NoError(t, logs.Create(&Log{Type: LogTypeConsume, ChannelId: channelID, CreatedAt: from + 505, ModelName: "diagnostic", Quota: 30, TokenName: "Model test", Content: "Model test", PromptTokens: 7}).Error)
	stats, err := SumUsedQuotaWithContext(ctx, LogTypeConsume, from, scope.Until-1, "", "", "", channelID, "")
	require.NoError(t, err)
	assert.Equal(t, 1_500_000, stats.Quota)
	attempts := []ChannelBillAttempt{
		{ID: "test-attempt-0", OccurredAt: from + 600, ChannelID: channelID, Test: true, Outcome: "response_unknown", ActorID: 10, Trigger: "manual_batch", TaskID: "diag-batch"},
		{ID: "customer-attempt-0", OccurredAt: from + 601, ChannelID: 702, Request: "matrix-local", Outcome: "upstream_error"},
		{ID: "customer-attempt-1", OccurredAt: from + 602, ChannelID: channelID, Request: "matrix-local", Outcome: "response"},
	}
	require.ErrorIs(t, SaveChannelBillAttempts(ctx, nil, attempts), gorm.ErrInvalidDB)
	require.NoError(t, SaveChannelBillAttempts(ctx, main, attempts))
	require.NoError(t, SaveChannelBillAttempts(ctx, main, attempts))
	estimate, err := RecordChannelBillCost(ctx, main, "test-attempt-0", 10, ChannelBillCost{
		Source: "estimate", Original: "4", Currency: "CNY", Rate: "0.14", RateReference: "fx-1", Reference: "procurement-1",
	})
	require.NoError(t, err)
	assert.Equal(t, "0.56", estimate.USD)
	provider := ChannelBillCost{Revision: estimate.Revision, Source: "provider", Original: "0.375", Currency: "USD", Reference: "vendor-call-1"}
	reported, err := RecordChannelBillCost(ctx, main, "test-attempt-0", 0, provider)
	require.NoError(t, err)
	assert.Equal(t, 2, reported.Revision)
	retryCost, err := RecordChannelBillCost(ctx, main, "test-attempt-0", 0, provider)
	require.NoError(t, err)
	assert.Equal(t, reported, retryCost)
	unconverted, err := RecordChannelBillCost(ctx, main, "customer-attempt-0", 10, ChannelBillCost{
		Source: "reconciled", Original: "4", Currency: "CNY", Reference: "invoice-1",
	})
	require.NoError(t, err)
	assert.Empty(t, unconverted.USD)
	_, err = RecordChannelBillCost(ctx, main, "customer-attempt-1", 10, ChannelBillCost{
		Source: "provider", Original: "-0.1", Currency: "USD", Reference: "invalid-1",
	})
	require.ErrorIs(t, err, ErrChannelBillCostInvalid)
	costHistory, err := ReadChannelBillCostHistory(ctx, "test-attempt-0")
	require.NoError(t, err)
	require.Len(t, costHistory, 2)
	assert.Equal(t, 10, costHistory[1].ActorID)

	catalogBeforePublish, err := ReadPublishedChannelBillCatalog(ctx)
	require.NoError(t, err)
	assert.NotContains(t, catalogBeforePublish, ChannelBillOption{ID: 702, Deleted: true})
	pending, err = ReadPublishedChannelBill(ctx, scope, "", ChannelBillRead{View: "groups"})
	require.NoError(t, err)
	assert.True(t, pending.Pending)
	assert.Zero(t, pending.Totals.Records)

	// A pass with too little time for the next batch leaves it for the next pass.
	run, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	worked, err := BuildNextChannelBillSnapshot(WithOrganizationStatsUnitBudget(run, 10*time.Second), time.Now())
	require.ErrorIs(t, err, ErrOrganizationStatsYield)
	assert.False(t, worked)

	build := func() {
		for range 25 {
			var day ChannelBillDay
			require.NoError(t, main.First(&day, "day_start = ?", from).Error)
			if day.Staging == "" && day.CheckedAt > 0 {
				return
			}
			require.NoError(t, buildChannelBillBatch(ctx, day, time.Now()))
		}
		t.Fatal("channel bill day was not published")
	}
	var building ChannelBillDay
	require.NoError(t, main.First(&building, "day_start = ?", from).Error)
	require.NoError(t, buildChannelBillBatch(ctx, building, time.Now()))
	require.NoError(t, logs.Create(&Log{Type: LogTypeConsume, ChannelId: 702, CreatedAt: from + 10, ModelName: "late during first build", Quota: 5}).Error)
	require.NoError(t, markChannelBillLateLog(ctx, main, from+10, true))
	build()
	beforePublish, err := ReadPublishedChannelBill(ctx, scope, "", ChannelBillRead{})
	require.NoError(t, err)
	assert.True(t, beforePublish.Pending)
	assert.Empty(t, beforePublish.Version)
	require.NoError(t, main.Model(&ChannelBillDay{}).Where("day_start = ?", from).Update("checked_at", 0).Error)
	build()
	require.NoError(t, main.AutoMigrate(migrations...))
	bill, err := ReadPublishedChannelBill(ctx, scope, "", ChannelBillRead{View: "groups", Page: 1})
	require.NoError(t, err)
	require.NotEmpty(t, bill.Version)
	assert.False(t, bill.Pending)
	assert.Equal(t, "3", bill.Totals.Amount)
	assert.Equal(t, int64(2), bill.Totals.Records)
	assert.Equal(t, int64(60), bill.Totals.Prompt)
	assert.Equal(t, int64(12), bill.Totals.Completion)
	unit := common.QuotaPerUnit
	common.QuotaPerUnit = unit * 2
	same, err := ReadPublishedChannelBill(ctx, scope, bill.Version, ChannelBillRead{})
	common.QuotaPerUnit = unit
	require.NoError(t, err)
	assert.Equal(t, bill.Totals, same.Totals)
	var rows []ChannelBillEntry
	detail, err := ReadPublishedChannelBill(ctx, scope, bill.Version, ChannelBillRead{View: "entries", Emit: func(entry ChannelBillEntry) error {
		rows = append(rows, entry)
		return nil
	}})
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Equal(t, bill.Totals, detail.Totals)
	assert.Equal(t, bill.Version, detail.Version)
	assert.Equal(t, "matrix-upstream", rows[1].Upstream)
	tests, err := ReadPublishedChannelBill(ctx, scope, "", ChannelBillRead{View: "entries", Page: 1, Tests: true})
	require.NoError(t, err)
	require.Len(t, tests.Entries, 2)
	assert.Equal(t, int64(7), tests.Totals.Prompt)
	assert.Equal(t, "0.375", tests.Entries[0].Amount)
	require.NotNil(t, tests.Entries[0].Cost)
	assert.Equal(t, "provider", tests.Entries[0].Cost.Source)
	assert.Equal(t, 10, tests.Entries[0].ActorID)
	assert.Equal(t, "manual_batch", tests.Entries[0].Trigger)
	assert.Equal(t, "diag-batch", tests.Entries[0].TaskID)
	assert.Equal(t, "0.375", tests.Totals.CostReported)
	assert.Empty(t, tests.Entries[1].Amount)
	allCalls, err := ReadPublishedChannelBill(ctx, ChannelBillScope{From: scope.From, Until: scope.Until}, "", ChannelBillRead{View: "groups", Calls: true})
	require.NoError(t, err)
	assert.Equal(t, int64(3), allCalls.Totals.Records)
	assert.Equal(t, "0.375", allCalls.Totals.Amount)
	assert.Equal(t, int64(2), allCalls.Totals.CostEvidence)
	assert.Equal(t, int64(1), allCalls.Totals.CostKnown)
	job, err := QueueChannelBillExport(ctx, scope, bill.Version, "")
	require.NoError(t, err)
	assert.Equal(t, "queued", job.State)
	worked, err = BuildNextChannelBillExport(ctx)
	require.NoError(t, err)
	assert.True(t, worked)
	job, err = QueueChannelBillExport(ctx, scope, bill.Version, "")
	require.NoError(t, err)
	require.Equal(t, "ready", job.State)
	var output bytes.Buffer
	require.NoError(t, WritePreparedChannelBillExport(ctx, job, &output))
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(output.String(), "\ufeff")))
	reader.FieldsPerRecord = -1
	data, err := reader.ReadAll()
	require.NoError(t, err)
	require.Len(t, data, 4)
	assert.Equal(t, []string{"文件格式版本", common.BillingReportFormat}, data[0][:2])
	data = data[1:]
	assert.Equal(t, "消费金额", data[0][6])
	assert.Equal(t, "原始额度", data[0][10])
	assert.Equal(t, "matrix-upstream", data[2][9])

	t.Run("paused publication still resumes a persisted export", func(t *testing.T) {
		const key = operation_setting.ChannelBillSnapshotOptionKey
		common.OptionMapRWMutex.Lock()
		previous := common.OptionMap
		common.OptionMap = map[string]string{key: "false"}
		common.OptionMapRWMutex.Unlock()
		t.Cleanup(func() {
			common.OptionMapRWMutex.Lock()
			common.OptionMap = previous
			common.OptionMapRWMutex.Unlock()
		})
		// Simulate a worker stopping after persisting a complete first chunk.
		require.NoError(t, main.Model(job).Update("state", "queued").Error)
		require.True(t, ChannelBillExportWorkDue())
		worked, err := BuildNextChannelBillExport(t.Context())
		require.NoError(t, err)
		require.True(t, worked)
		complete, err := ReadPreparedChannelBillExport(t.Context(), scope, bill.Version, "")
		require.NoError(t, err)
		require.Equal(t, "ready", complete.State)
		var resumed bytes.Buffer
		require.NoError(t, WritePreparedChannelBillExport(t.Context(), complete, &resumed))
		assert.Equal(t, output.String(), resumed.String())
	})

	_, err = QueueChannelBillExport(ctx, scope, bill.Version, "tests")
	require.ErrorIs(t, err, ErrChannelBillVersionChanged)
	_, err = ReadPublishedChannelBill(ctx, ChannelBillScope{From: scope.From, Until: scope.Until}, bill.Version, ChannelBillRead{})
	require.ErrorIs(t, err, ErrChannelBillVersionChanged)
	costJob, err := QueueChannelBillExport(ctx, scope, tests.Version, "tests")
	require.NoError(t, err)
	require.Equal(t, "queued", costJob.State)
	worked, err = BuildNextChannelBillExport(ctx)
	require.NoError(t, err)
	assert.True(t, worked)
	costJob, err = ReadPreparedChannelBillExport(ctx, scope, tests.Version, "tests")
	require.NoError(t, err)
	output.Reset()
	require.NoError(t, WritePreparedChannelBillExport(ctx, costJob, &output))
	reader = csv.NewReader(strings.NewReader(strings.TrimPrefix(output.String(), "\ufeff")))
	reader.FieldsPerRecord = -1
	details, err := reader.ReadAll()
	require.NoError(t, err)
	require.Len(t, details, 4)
	assert.Equal(t, []string{"文件格式版本", common.BillingReportFormat}, details[0][:2])
	details = details[1:]
	assert.Equal(t, "成本依据", details[0][13])
	assert.Equal(t, "0.375", details[1][6])
	assert.Equal(t, "上游报告", details[1][13])
	assert.Equal(t, "vendor-call-1", details[1][16])
	assert.Equal(t, "待确认", details[2][13])
	assert.Equal(t, []string{"10", "manual_batch", "diag-batch"}, details[1][19:])
	assert.Equal(t, "30", details[2][10])

	catalog, err := ReadPublishedChannelBillCatalog(ctx)
	require.NoError(t, err)
	assert.Contains(t, catalog, ChannelBillOption{ID: 702, Deleted: true})
	require.NoError(t, logs.Create(&Log{Type: LogTypeConsume, ChannelId: channelID, CreatedAt: from + 9, Quota: 500000}).Error)
	older, err := ReadPublishedChannelBill(ctx, scope, bill.Version, ChannelBillRead{})
	require.NoError(t, err)
	assert.Equal(t, bill.Totals, older.Totals)
	reconciled, err := RecordChannelBillCost(ctx, main, "test-attempt-0", 10, ChannelBillCost{
		Revision: reported.Revision, Source: "reconciled", Original: "0", Currency: "USD", Reference: "credit-invoice-1",
	})
	require.NoError(t, err)
	assert.Equal(t, "0", reconciled.USD)
	_, err = RecordChannelBillCost(ctx, main, "test-attempt-0", 10, ChannelBillCost{
		Revision: reconciled.Revision, Source: "estimate", Original: "1", Currency: "USD", Reference: "estimate-never-downgrades",
	})
	require.ErrorIs(t, err, ErrChannelBillCostConflict)

	require.NoError(t, markChannelBillLateLog(ctx, main, from+9, true))
	_, err = QueueChannelBillExport(ctx, scope, bill.Version, "")
	require.ErrorIs(t, err, ErrChannelBillVersionChanged)
	require.NoError(t, main.Model(&ChannelBillDay{}).Where("day_start = ?", from).Update("checked_at", 0).Error)
	build()
	latest, err := ReadPublishedChannelBill(ctx, scope, "", ChannelBillRead{})
	require.NoError(t, err)
	assert.Equal(t, "4", latest.Totals.Amount)
	assert.NotEqual(t, bill.Version, latest.Version)
	latestCosts, err := ReadPublishedChannelBill(ctx, scope, "", ChannelBillRead{Tests: true})
	require.NoError(t, err)
	assert.Equal(t, "0", latestCosts.Totals.Amount)
	assert.Equal(t, "0", latestCosts.Totals.CostReconciled)
	assert.Empty(t, latestCosts.Totals.CostReported)
	_, err = ReadPublishedChannelBill(ctx, scope, bill.Version, ChannelBillRead{})
	require.ErrorIs(t, err, ErrChannelBillVersionChanged)

	// Clearing consumption logs must not leave a published operations report
	// whose aggregates and same-version details disagree.
	require.NoError(t, main.Model(&OrganizationInvoiceLogRetention{}).
		Where("id = ?", 1).Update("cleared_before", scope.Until).Error)
	for range 12 {
		require.NoError(t, PruneChannelBillSnapshots(ctx))
	}
	allCallsScope := ChannelBillScope{From: scope.From, Until: scope.Until}
	pruned, err := ReadPublishedChannelBill(ctx, allCallsScope, "", ChannelBillRead{View: "entries", Calls: true, Page: 1})
	require.NoError(t, err)
	assert.True(t, pruned.Limited)
	require.Len(t, pruned.Entries, 3)
	assert.EqualValues(t, len(pruned.Entries), pruned.Totals.Records)
	costHistory, err = ReadChannelBillCostHistory(ctx, "test-attempt-0")
	require.NoError(t, err)
	assert.Len(t, costHistory, 3)
	costHistory, err = ReadChannelBillCostHistory(ctx, "customer-attempt-0")
	require.NoError(t, err)
	assert.Len(t, costHistory, 1)
	revised, err := RecordChannelBillCost(ctx, main, "test-attempt-0", 10, ChannelBillCost{
		Revision: reconciled.Revision, Source: "reconciled", Original: "0", Currency: "USD", Reference: "final-credit-invoice-1",
	})
	require.NoError(t, err)
	assert.Equal(t, reconciled.Revision+1, revised.Revision)
	var removed int64
	require.NoError(t, main.Model(&ChannelBillAttempt{}).Where("id = ?", "customer-attempt-1").Count(&removed).Error)
	assert.Zero(t, removed, "ordinary source attempt has actually been pruned")
	require.NoError(t, main.Model(&ChannelBillDay{}).Where("day_start = ?", from).Update("checked_at", 0).Error)
	build()
	rebuilt, err := ReadPublishedChannelBill(ctx, allCallsScope, "", ChannelBillRead{View: "entries", Calls: true, Page: 1})
	require.NoError(t, err)
	assert.NotEqual(t, pruned.Version, rebuilt.Version)
	assert.Equal(t, pruned.Totals.Records, rebuilt.Totals.Records)
	assert.Len(t, rebuilt.Entries, len(pruned.Entries))
	diagnostics, err := ReadPublishedChannelBill(ctx, scope, "", ChannelBillRead{View: "entries", Tests: true, Page: 1})
	require.NoError(t, err)
	require.Len(t, diagnostics.Entries, 2)
	assert.EqualValues(t, 30, diagnostics.Entries[1].Quota)
}

func testCustomerBillRequestWalletReconciliation(t *testing.T, main, logs *gorm.DB) {
	t.Helper()
	start := common.GetTimestamp() - 60
	at := start + 10
	user := User{Username: "cb-request-wallet", AffCode: "cb-rw", Role: common.RoleCommonUser, CreatedAt: start + 1, Quota: 1999233}
	require.NoError(t, main.Create(&user).Error)
	for i, event := range []struct {
		request, operation, kind string
		delta, balance           int64
	}{
		{"cb-failed", "preconsume:cb-failed", "wallet_reserve", -33, 1999967},
		{"cb-failed", "refund:cb-failed", "movement_return", 33, 2000000},
		{"cb-settled", "preconsume:cb-settled", "wallet_reserve", -33, 1999967},
		{"cb-settled", "settle:cb-settled", "usage", -734, 1999233},
	} {
		require.NoError(t, main.Create(&WalletMovement{
			ID: PersonalOperationID("wallet", event.operation), UserID: user.Id, RequestID: event.request,
			OperationID: event.operation, OccurredAt: at + int64(i), Kind: event.kind,
			Delta: event.delta, BalanceAfter: &event.balance, Model: "kimi-k3",
		}).Error)
	}
	op := "settle:cb-settled"
	require.NoError(t, logs.Create(&Log{
		UserId: user.Id, Type: LogTypeConsume, RequestId: "cb-settled", BillingOperationId: &op,
		BillingSource: "wallet", CreatedAt: at + 3, ModelName: "kimi-k3", Quota: 767, Other: "{}",
	}).Error)
	bill, err := ReadCustomerBill(t.Context(), BillingStatementFilter{
		View: BillingStatementPlatform, Customer: user.Id, From: start, Until: at + 4, AsOf: at + 4,
	}, 0, 0, "")
	require.NoError(t, err)
	assert.True(t, bill.UnderReview)
	assert.Equal(t, "4", bill.WalletBalanceGap)
	assert.Equal(t, "3.998466", bill.Closing)
	rows := bill.Transactions(CustomerBillTransactionFilter{})
	require.Len(t, rows, 2)
	assert.Equal(t, "failed", rows[0].Outcome)
	assert.Equal(t, "0", rows[0].WalletAmount)
	require.Len(t, rows[1].Movements, 2)
	require.NotNil(t, rows[1].Expense)
	assert.Equal(t, "-0.001534", rows[1].WalletAmount)
	assert.Equal(t, "0.001534", rows[1].Expense.Amount)
	assert.Equal(t, CustomerBillWalletVerified, rows[1].Status)
	assert.Equal(t, rows[1:], bill.Transactions(CustomerBillTransactionFilter{Reference: "preconsume:cb-settled"}))
}

func testOrdinaryWalletMovements(t *testing.T, main, logs *gorm.DB) {
	t.Helper()
	user := User{Username: "cb-wallet-movement", AffCode: "cb-wm", Role: common.RoleCommonUser, Quota: 1000}
	require.NoError(t, main.Create(&user).Error)
	t.Cleanup(func() {
		require.NoError(t, main.Where("user_id = ?", user.Id).Delete(&WalletMovement{}).Error)
		require.NoError(t, main.Unscoped().Delete(&User{}, user.Id).Error)
	})

	from := common.GetTimestamp()
	preconsume := BillingBalancePreConsumeParams{RequestId: "cb-wallet-operation", UserId: user.Id, Amount: 120, BillingSource: "wallet"}
	for range 2 {
		_, err := PreConsumeBillingBalances(preconsume)
		require.NoError(t, err)
	}
	journal := TaskSettlementJournal{RequestId: "settle:" + preconsume.RequestId,
		Operation: TaskSettlementOperationSettle, UserId: user.Id, BillingSource: "wallet",
		ExpectedQuota: 120, FinalQuota: 100, Delta: -20, LogDone: true}
	for range 2 {
		_, err := EnsureTaskSettlementJournal(&journal)
		require.NoError(t, err)
		_, _, err = ApplyTaskSettlementJournal(journal.RequestId)
		require.NoError(t, err)
		require.NoError(t, DeleteTaskSettlementJournal(journal.RequestId))
	}

	previous := common.LogConsumeEnabled
	common.LogConsumeEnabled = false
	defer func() { common.LogConsumeEnabled = previous }()
	var statement BillingStatement
	now := common.GetTimestamp()
	filter := BillingStatementFilter{View: BillingStatementPlatform, Viewer: user.Id, From: from, Until: now + 1, AsOf: now}
	require.NoError(t, readPersonalWalletStatement(main, logs, filter, &statement))
	require.NotNil(t, statement.Balance)
	assert.EqualValues(t, 900, *statement.Balance)
	assert.EqualValues(t, 120, statement.Totals.WalletOut)
	assert.EqualValues(t, 20, statement.Totals.WalletIn)
	assert.Zero(t, statement.Totals.Review)
	afterByDelta := map[int64]int64{}
	for _, item := range statement.Items {
		require.NotNil(t, item.Quota)
		require.NotNil(t, item.walletBalanceAfter)
		afterByDelta[*item.Quota] = *item.walletBalanceAfter
	}
	assert.Equal(t, map[int64]int64{-120: 880, 20: 900}, afterByDelta)

	key := operation_setting.CustomerWalletReceiptCutoffOptionKey
	common.OptionMapRWMutex.Lock()
	wasNil := common.OptionMap == nil
	if wasNil {
		common.OptionMap = make(map[string]string)
	}
	oldCutoff, configured := common.OptionMap[key]
	common.OptionMap[key] = strconv.FormatInt(from, 10)
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		defer common.OptionMapRWMutex.Unlock()
		if wasNil && len(common.OptionMap) == 1 {
			common.OptionMap = nil
		} else if configured {
			common.OptionMap[key] = oldCutoff
		} else {
			delete(common.OptionMap, key)
		}
	})
	filter.Customer = user.Id
	bill := &CustomerBill{}
	usd, err := customerBillUSDFormatter()
	require.NoError(t, err)
	require.NoError(t, readCustomerBillWallet(main, logs, filter, bill, usd, 0, nil))
	assert.Equal(t, "0.002", bill.Opening)
	assert.Equal(t, "0.0018", bill.Closing)
	assert.False(t, bill.UnderReview, "the wallet evidence is complete")
	bill, err = ReadCustomerBill(t.Context(), filter, 0, 0, "")
	require.NoError(t, err)
	assert.True(t, bill.ExpenseCoverageLimited)
	assert.True(t, bill.UnderReview)
	assert.ErrorIs(t, SaveCustomerBillIssue(t.Context(), bill, []byte("incomplete")), ErrCustomerBillIssueChanged)

	// Logging can be re-enabled after the missing settlement, so current
	// configuration alone cannot establish expense coverage.
	common.LogConsumeEnabled = true
	bill, err = ReadCustomerBill(t.Context(), filter, 0, 0, "")
	require.NoError(t, err)
	assert.True(t, bill.ExpenseCoverageLimited)
	assert.ErrorIs(t, SaveCustomerBillIssue(t.Context(), bill, []byte("incomplete")), ErrCustomerBillIssueChanged)
}

func testLegacyWalletReceiptPair(t *testing.T, main, logs *gorm.DB) {
	t.Helper()
	const request = "cb-old-wallet-pair"
	user := User{Username: "cb-legacy-wallet", AffCode: "cb-lwm", Role: common.RoleCommonUser, Quota: 900}
	require.NoError(t, main.Create(&user).Error)
	defer func() { require.NoError(t, main.Unscoped().Delete(&User{}, user.Id).Error) }()
	now := common.GetTimestamp() - 60
	operation := "settle:" + request
	reserveKey, settleKey := PersonalOperationID(request, "preconsume"), PersonalOperationID(request, operation)
	for _, source := range []struct {
		key, kind  string
		at, target int64
	}{{reserveKey, "reserve", now - 1, 120}, {settleKey, "settle", now, 100}} {
		fact := types.PersonalBillingFact{RequestID: request, OperationID: source.key, Kind: source.kind, UserID: user.Id, CustomerTarget: source.target}
		encoded, err := common.Marshal(fact)
		require.NoError(t, err)
		require.NoError(t, main.Create(&ResellerBillingReceipt{OperationID: source.key, Fact: string(encoded), OccurredAt: source.at}).Error)
	}
	target := int64(100)
	require.NoError(t, main.Create(&ResellerRequest{ID: request, CustomerUserID: user.Id,
		State: "settled", Version: 2, CustomerQuota: &target, OriginalOperationID: settleKey}).Error)
	require.NoError(t, main.Create(&ResellerFundingSnapshot{RequestID: request, BillingSource: "wallet"}).Error)
	defer func() {
		require.NoError(t, main.Where("operation_id IN ?", []string{reserveKey, settleKey}).Delete(&ResellerBillingReceipt{}).Error)
		require.NoError(t, main.Delete(&ResellerRequest{}, "id = ?", request).Error)
		require.NoError(t, main.Delete(&ResellerFundingSnapshot{}, "request_id = ?", request).Error)
	}()
	log := Log{UserId: user.Id, CreatedAt: now, Type: LogTypeConsume, Quota: 100, BillingSource: "wallet", RequestId: request, BillingOperationId: &operation}
	filter := BillingStatementFilter{View: BillingStatementPlatform, Viewer: user.Id, From: now - 10, Until: now + 10,
		historicalWalletBefore: now + 1}
	var receipts []BillingStatementRow
	verified := make(map[string]bool)
	require.NoError(t, readLegacyWalletReceiptMovements(main, logs, filter, []Log{log}, verified, func(row BillingStatementRow) error {
		receipts = append(receipts, row)
		return nil
	}))
	require.Len(t, receipts, 2)
	assert.EqualValues(t, -120, *receipts[0].Quota)
	assert.EqualValues(t, 20, *receipts[1].Quota)
	assert.True(t, verified[operation])
	require.NoError(t, main.First(&user, user.Id).Error)
	assert.EqualValues(t, 900, user.Quota)
}

func testOrdinaryWalletAcrossMonth(t *testing.T, main, logs *gorm.DB, month time.Time) {
	t.Helper()
	const unit = 500_000
	boundary := month.Unix()
	const request = "wallet-month-boundary"
	operation := "settle:" + request
	user := User{Username: request, AffCode: "cb-month", Role: common.RoleCommonUser,
		CreatedAt: boundary - 3600, Quota: 9 * unit}
	require.NoError(t, main.Create(&user).Error)
	require.NoError(t, main.Create(&TopUp{UserId: user.Id, TradeNo: request, CompleteTime: boundary - 20,
		CreditedQuota: 9 * unit, Status: "success"}).Error)
	require.NoError(t, main.Create(&UserQuotaAdjustment{UserId: user.Id, CreatedAt: boundary - 2,
		Mode: "add", DeltaQuota: unit, BalanceAfter: 10 * unit}).Error)
	require.NoError(t, logs.Create(&Log{UserId: user.Id, Type: LogTypeConsume, CreatedAt: boundary - 3,
		BillingOperationId: &operation, BillingSource: "wallet", Quota: unit, RequestId: request, ModelName: "model-a", Other: "{}"}).Error)
	require.NoError(t, main.Create(&WalletMovement{ID: PersonalOperationID("wallet", operation), UserID: user.Id,
		OperationID: operation, RequestID: request, Kind: "usage", OccurredAt: boundary + 3, Delta: -unit, BalanceAfter: new(int64(9 * unit))}).Error)

	prior := BillingStatementFilter{View: BillingStatementPlatform, Customer: user.Id, From: month.AddDate(0, -1, 0).Unix(), Until: boundary, AsOf: boundary - 1}
	next := BillingStatementFilter{View: BillingStatementPlatform, Customer: user.Id, From: boundary, Until: month.AddDate(0, 1, 0).Unix(), AsOf: month.AddDate(0, 1, 0).Unix() - 1}
	old, err := ReadCustomerBill(t.Context(), prior, 0, 0, "")
	require.NoError(t, err)
	assert.Equal(t, "10", old.Closing)
	assert.Equal(t, "0", old.Consumption)
	assert.Empty(t, old.Expenses)

	bill, err := ReadCustomerBill(t.Context(), next, 0, 0, "")
	require.NoError(t, err)
	require.False(t, bill.UnderReview)
	assert.Equal(t, "10", bill.Opening)
	assert.Equal(t, "9", bill.Closing)
	assert.Equal(t, "1", bill.Consumption)
	require.Len(t, bill.Expenses, 1)
	assert.Equal(t, boundary+3, bill.Expenses[0].At)
	assert.Equal(t, request, bill.Expenses[0].Request)
	assert.Equal(t, "model-a", bill.Expenses[0].Model)
	directory, err := ReadCustomerBillDirectoryPage(t.Context(), "#"+strconv.Itoa(user.Id), 1, 20)
	require.NoError(t, err)
	require.NoError(t, directory.LoadAmounts(t.Context(), next.From, next.Until, next.AsOf))
	require.Len(t, directory.Items, 1)
	require.NotNil(t, directory.Items[0].Amounts)
	assert.Equal(t, bill.Consumption, directory.Items[0].Amounts.Consumption)
	require.NoError(t, SaveCustomerBillIssue(t.Context(), bill, []byte("issued")))
	reloaded, err := ReadCustomerBill(t.Context(), next, 0, 0, "")
	require.NoError(t, err)
	assert.Equal(t, bill.Expenses, reloaded.Expenses)
	saved, err := ReadCustomerBillIssue(t.Context(), next, bill.Version)
	require.NoError(t, err)
	assert.Equal(t, "issued", string(saved))
}
