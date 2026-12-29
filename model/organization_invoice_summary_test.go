package model

import (
	"math"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestOrganizationInvoiceArchiveLifecycle(t *testing.T) {
	common.OptionMapRWMutex.RLock()
	previousIssuance := common.OptionMap[operation_setting.OrganizationInvoiceIssuanceOptionKey]
	common.OptionMapRWMutex.RUnlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		defer common.OptionMapRWMutex.Unlock()
		common.OptionMap[operation_setting.OrganizationInvoiceIssuanceOptionKey] = previousIssuance
	})
	setIssuance := func(value string) {
		common.OptionMapRWMutex.Lock()
		defer common.OptionMapRWMutex.Unlock()
		if common.OptionMap == nil {
			common.OptionMap = make(map[string]string)
		}
		common.OptionMap[operation_setting.OrganizationInvoiceIssuanceOptionKey] = value
	}
	setIssuance("true")
	require.NoError(t, DB.AutoMigrate(&Organization{}, &OrganizationMember{}, &OrganizationInvoicePeriodSummary{}, &OrganizationInvoiceTaskChange{}, &OrganizationInvoiceSourceCursor{}, &OrganizationInvoiceBaseline{}))
	const org, otherOrg, owner = 9461, 9462, 49461
	require.NoError(t, DB.Create(&Organization{Id: org, Name: "Delivery", Status: OrganizationStatusEnabled}).Error)
	period, err := NewOrganizationInvoicePeriod("2026-08-01", "2026-08-01", time.Date(2026, 8, 3, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	require.NoError(t, DB.Create(&OrganizationMember{OrganizationId: org, UserId: owner, Role: OrganizationRoleAdmin, JoinedAt: period.StartTimestamp}).Error)
	t.Cleanup(func() {
		require.NoError(t, DB.Where("organization_id = ?", org).Delete(&OrganizationInvoiceArchive{}).Error)
		require.NoError(t, DB.Where("organization_id = ?", org).Delete(&OrganizationInvoicePeriodSummary{}).Error)
		require.NoError(t, DB.Where("organization_id = ?", org).Delete(&OrganizationMember{}).Error)
		require.NoError(t, DB.Delete(&Organization{}, org).Error)
	})
	summary := &OrganizationInvoicePeriodSummary{
		OrganizationId: org, PeriodStart: period.StartTimestamp, PeriodEnd: period.EndTimestamp,
		CalculationVersion: OrganizationInvoiceSummaryCalculationVersion, Revision: 1,
		Status: OrganizationInvoiceSummaryStatusReady, SourceAsOf: period.EndTimestamp, Finalized: true,
		FundingEvidence: []byte("[]"),
	}
	require.NoError(t, DB.Create(summary).Error)
	for range 2 {
		require.NoError(t, DB.AutoMigrate(&OrganizationInvoiceArchive{}))
	}
	var preserved OrganizationInvoicePeriodSummary
	require.NoError(t, DB.First(&preserved, summary.Id).Error)
	assert.Equal(t, summary.Revision, preserved.Revision)
	assert.Equal(t, summary.Status, preserved.Status)
	invoice := &OrganizationInvoice{
		Period: period, CoveragePeriod: period, SourceAsOf: period.EndTimestamp,
		GenerationStatus: OrganizationInvoiceGenerationStatusReady,
		ExpenseCoverage:  OrganizationInvoiceExpenseCoverage{Status: "complete"},
		Accounts: []OrganizationInvoiceAccount{{UserId: owner, Financials: OrganizationInvoiceAccountFinancials{
			SourceFactsComplete: true, ReconciliationStatus: "derived", OpeningBalanceAmountUSD: "7", ClosingBalanceAmountUSD: "6",
		}}},
	}
	setVersion := func() {
		token, err := OrganizationInvoiceRecalculationToken(org, []OrganizationInvoicePeriod{period})
		require.NoError(t, err)
		invoice.RecalculationToken = token
		invoice.publicationToken = token
		SetOrganizationInvoiceDelivery(invoice, &OrganizationInvoiceExportContext{OrganizationName: "Delivery"})
		require.NotNil(t, invoice.Export)
	}
	setVersion()
	assert.False(t, invoice.EligibleForOfficialIssue(period.EndTimestamp))
	issue := func(previous, format string, contents []byte) (*OrganizationInvoiceArchive, error) {
		return SaveOrganizationInvoiceArchive(t.Context(), &OrganizationInvoiceArchive{
			Number: common.GetUUID(), OrganizationId: org, PeriodStart: period.StartTimestamp, PeriodEnd: period.EndTimestamp,
			IssuedAt: period.EndTimestamp + 60, IssuedBy: owner, Version: invoice.Export.Version, Format: format,
			Supersedes: previous,
		}, invoice, contents, true)
	}
	invoice.Accounts[0].Financials.SourceFactsComplete = false
	_, err = issue("", OrganizationInvoiceHistoricalDisplayExportFormat, []byte("incomplete"))
	require.ErrorIs(t, err, ErrOrganizationInvoiceIssueBlocked)
	invoice.Accounts[0].Financials.SourceFactsComplete = true
	first := []byte("账单,原始名称,6.000000\n")
	original, err := issue("", OrganizationInvoiceHistoricalDisplayExportFormat, first)
	require.NoError(t, err)
	replay, err := issue("", OrganizationInvoiceExportFormat, []byte("This attempt must never replace the original"))
	require.NoError(t, err)
	assert.Equal(t, original.Number, replay.Number)
	assert.Equal(t, OrganizationInvoiceHistoricalDisplayExportFormat, replay.Format)
	_, err = ReadOrganizationInvoiceOriginal(t.Context(), otherOrg, original.Number)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	require.NoError(t, DB.Model(summary).Update("revision", 2).Error)
	setVersion()
	_, err = issue("", OrganizationInvoiceExportFormat, []byte("stale correction"))
	require.ErrorIs(t, err, ErrOrganizationInvoiceArchiveChanged)
	second := []byte("账单,更正名称,5.000000\n")
	correction, err := issue(original.Number, OrganizationInvoiceExportFormat, second)
	require.NoError(t, err)
	assert.NotEqual(t, original.Number, correction.Number)
	history, err := ListOrganizationInvoiceArchives(t.Context(), org, period)
	require.NoError(t, err)
	require.Len(t, history, 2)
	assert.Equal(t, correction.Number, history[0].Number)
	assert.Equal(t, original.Number, history[0].Supersedes)
	assert.Equal(t, OrganizationInvoiceExportFormat, history[0].Format)
	setIssuance("false")
	old, err := ReadOrganizationInvoiceOriginal(t.Context(), org, original.Number)
	require.NoError(t, err)
	assert.Equal(t, first, old)
	current, err := ReadOrganizationInvoiceOriginal(t.Context(), org, correction.Number)
	require.NoError(t, err)
	assert.Equal(t, second, current)
	require.NoError(t, DB.Model(correction).Update("digest", "corrupt-test-digest").Error)
	corrupt, err := ReadOrganizationInvoiceOriginal(t.Context(), org, correction.Number)
	require.ErrorContains(t, err, "integrity check failed")
	assert.Empty(t, corrupt)
}

func TestOrganizationInvoiceSummaryClaimPublishReuseAndRefresh(t *testing.T) {
	setupOrganizationTestState(t)
	require.NoError(t, DB.Create(&Organization{Id: 901, Name: "summary org", Status: OrganizationStatusEnabled}).Error)
	require.NoError(t, DB.AutoMigrate(&OrganizationInvoicePeriodSummary{}))
	require.NoError(t, DB.Where("organization_id = ?", 901).Delete(&OrganizationInvoicePeriodSummary{}).Error)
	t.Cleanup(func() {
		_ = DB.Where("organization_id = ?", 901).Delete(&OrganizationInvoicePeriodSummary{}).Error
	})

	period, err := NewOrganizationInvoicePeriod("2026-08-01", "2026-08-31", time.Now())
	require.NoError(t, err)
	now := period.EndTimestamp + 60

	first, needsBuild, err := RegisterOrganizationInvoiceSummary(901, period, false, now)
	require.NoError(t, err)
	assert.True(t, needsBuild)
	assert.EqualValues(t, OrganizationInvoiceSummaryStatusBuilding, first.Status)
	assert.Equal(t, OrganizationInvoiceStagePending, first.Stage)
	assert.EqualValues(t, 1, first.Revision)
	assert.True(t, first.Finalized)

	duplicate, needsBuild, err := RegisterOrganizationInvoiceSummary(901, period, false, now+1)
	require.NoError(t, err)
	assert.True(t, needsBuild)
	assert.EqualValues(t, first.Id, duplicate.Id)
	assert.EqualValues(t, first.Revision, duplicate.Revision)

	invoice := &OrganizationInvoice{
		GenerationStatus:   OrganizationInvoiceGenerationStatusReady,
		SourceAsOf:         first.SourceAsOf,
		CalculationVersion: first.CalculationVersion,
		Revision:           first.Revision,
		Period:             period,
		Currency:           "USD",
		Accounts:           []OrganizationInvoiceAccount{},
		CategoryRows:       []OrganizationInvoiceCategoryRow{},
		ModelRows:          []OrganizationInvoiceModelRow{},
	}
	require.NoError(t, CompleteOrganizationInvoiceSummaryWithMetrics(first, invoice, ""))

	ready, needsBuild, err := RegisterOrganizationInvoiceSummary(901, period, false, now+2)
	require.NoError(t, err)
	assert.False(t, needsBuild)
	assert.EqualValues(t, OrganizationInvoiceSummaryStatusReady, ready.Status)
	assert.Empty(t, ready.Payload, "registration returns metadata without loading the invoice matrix")
	loaded, err := LookupOrganizationInvoiceSummary(901, period, true)
	require.NoError(t, err)
	require.NotNil(t, loaded)
	decoded, err := DecodeOrganizationInvoiceSummary(*loaded)
	require.NoError(t, err)
	invoice.publicationReference = organizationInvoicePublicationReference{
		ID: loaded.Id, OrganizationID: loaded.OrganizationId, Revision: loaded.Revision,
	}
	invoice.publicationReference = organizationInvoicePublicationReference{ID: first.Id, OrganizationID: first.OrganizationId, Revision: first.Revision}
	assert.EqualValues(t, invoice, decoded)

	refreshed, needsBuild, err := RegisterOrganizationInvoiceSummary(901, period, true, now+3)
	require.NoError(t, err)
	assert.True(t, needsBuild)
	assert.EqualValues(t, OrganizationInvoiceSummaryStatusBuilding, refreshed.Status)
	assert.EqualValues(t, 2, refreshed.Revision)
	assert.Empty(t, refreshed.Payload)
	assert.Equal(t, OrganizationInvoiceStagePending, refreshed.Stage)
}

func TestOrganizationInvoiceDeliveryUsesOneQuotaBasis(t *testing.T) {
	const org, account = 9470, 49470
	require.NoError(t, DB.AutoMigrate(&Organization{}, &OrganizationInvoicePeriodSummary{}, &OrganizationInvoiceTaskChange{}, &OrganizationInvoiceSourceCursor{}))
	require.NoError(t, DB.Create(&Organization{Id: org, Name: "Basis test", Status: OrganizationStatusEnabled}).Error)
	t.Cleanup(func() {
		require.NoError(t, DB.Where("organization_id = ?", org).Delete(&OrganizationInvoicePeriodSummary{}).Error)
		require.NoError(t, DB.Delete(&Organization{}, org).Error)
	})
	oldScale := common.QuotaPerUnit
	setScale := func(scale float64) {
		common.OptionMapRWMutex.Lock()
		defer common.OptionMapRWMutex.Unlock()
		common.QuotaPerUnit = scale
	}
	t.Cleanup(func() { setScale(oldScale) })
	setScale(500_000)
	period, err := NewOrganizationInvoicePeriod("2026-08-01", "2026-08-01", time.Now())
	require.NoError(t, err)
	summary, _, err := RegisterOrganizationInvoiceSummary(org, period, false, period.EndTimestamp+1)
	require.NoError(t, err)
	cell := OrganizationInvoiceAccountAmount{UserId: account, GrossQuota: 500_000, GrossAmountUSD: "1.0000000000"}
	publication := &OrganizationInvoice{
		GenerationStatus: OrganizationInvoiceGenerationStatusReady, Period: period, CoveragePeriod: period, SourceAsOf: period.EndTimestamp,
		ExpenseCoverage: OrganizationInvoiceExpenseCoverage{Status: "complete"}, GrossTotalQuota: cell.GrossQuota, GrossTotalAmountUSD: cell.GrossAmountUSD,
		Accounts: []OrganizationInvoiceAccount{{
			UserId: account, GrossQuota: cell.GrossQuota, GrossAmountUSD: cell.GrossAmountUSD,
			Financials: OrganizationInvoiceAccountFinancials{
				CalculationVersion: OrganizationInvoiceSummaryCalculationVersion, ReconciliationStatus: "derived", SourceFactsComplete: true,
				OpeningBalanceAmountUSD: "1.0000000000", TotalInflowAmountUSD: "1.0000000000", ClosingBalanceAmountUSD: "1.0000000000",
				Flow:           &organizationInvoiceWalletFlow{Payment: 500_000, Consume: 500_000, Complete: true},
				walletBalances: &organizationInvoiceWalletBalances{Opening: 500_000, Closing: 500_000},
			},
		}},
		CategoryRows: []OrganizationInvoiceCategoryRow{{CategoryKey: "text", Models: []string{"gpt"}, GrossQuota: cell.GrossQuota, AccountAmounts: []OrganizationInvoiceAccountAmount{cell}}},
		ModelRows:    []OrganizationInvoiceModelRow{{CategoryKey: "text", ModelName: "gpt", GrossQuota: cell.GrossQuota, AccountAmounts: []OrganizationInvoiceAccountAmount{cell}}},
	}
	require.NoError(t, CompleteOrganizationInvoiceSummaryWithMetrics(summary, publication, ""))
	ready, err := LookupOrganizationInvoiceSummary(org, period, true)
	require.NoError(t, err)
	require.NotNil(t, ready)
	decoded, err := DecodeOrganizationInvoiceSummary(*ready)
	require.NoError(t, err)

	setScale(1_000_000)
	invoice, err := CombineOrganizationInvoiceSummaries(period, []*OrganizationInvoice{decoded})
	require.NoError(t, err)
	setScale(2_000_000) // Delivery uses the scale chosen for the page.
	invoice.RecalculationToken = "ready"
	SetOrganizationInvoiceDelivery(invoice, nil)
	require.NotNil(t, invoice.Export)
	assert.Equal(t, "1000000", invoice.Export.QuotaPerUSD)
	assert.Equal(t, "0.5000000000", invoice.GrossTotalAmountUSD)
	assert.Equal(t, "0.5000000000", invoice.ModelRows[0].AccountAmounts[0].GrossAmountUSD)
	require.Len(t, invoice.Accounts, 1)
	wallet := invoice.Accounts[0].Financials
	assert.Equal(t, "0.5000000000", wallet.OpeningBalanceAmountUSD)
	assert.Equal(t, "0.5000000000", wallet.TotalInflowAmountUSD)
	assert.Equal(t, "0.5000000000", wallet.AIWalletDeductionAmountUSD)
	assert.Empty(t, invoice.WalletWarning)

	// An older publication has display amounts but no raw wallet provenance.
	decoded.Accounts[0].Financials.walletBalances = nil
	legacy, err := CombineOrganizationInvoiceSummaries(period, []*OrganizationInvoice{decoded})
	require.NoError(t, err)
	assert.Equal(t, "0.2500000000", legacy.GrossTotalAmountUSD)
	assert.Empty(t, legacy.Accounts[0].Financials.TotalInflowAmountUSD)
	assert.Equal(t, "unavailable", legacy.Accounts[0].Financials.ReconciliationStatus)
	assert.NotEmpty(t, legacy.WalletWarning)
}

func TestOrganizationInvoiceOverviewCombinesDailyTotals(t *testing.T) {
	period, err := NewOrganizationInvoicePeriod("2026-08-01", "2026-08-02", time.Date(2026, 8, 3, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	days, err := OrganizationInvoiceDays(period)
	require.NoError(t, err)
	var full, overview []*OrganizationInvoice
	opening := int64(100)
	for i, row := range []OrganizationInvoiceDiscountRow{
		{UserID: 1, Model: "gpt-a", Records: 1, Base: 60, Charged: 30},
		{UserID: 1, Model: "gpt-b", Records: 1, Base: 55, Charged: 70},
	} {
		cell := []OrganizationInvoiceAccountAmount{{UserId: row.UserID, GrossQuota: row.Charged}}
		day := &OrganizationInvoice{
			Period: days[i], CoveragePeriod: days[i], GenerationStatus: OrganizationInvoiceGenerationStatusReady,
			publicationReference: organizationInvoicePublicationReference{ID: int64(i + 1), OrganizationID: 42, Revision: 1},
			ExpenseCoverage:      OrganizationInvoiceExpenseCoverage{Status: "complete", TotalRows: 1, TotalQuota: row.Charged},
			GrossTotalQuota:      row.Charged,
			Accounts: []OrganizationInvoiceAccount{{UserId: row.UserID, GrossQuota: row.Charged, Financials: OrganizationInvoiceAccountFinancials{
				ReconciliationStatus: "derived", SourceFactsComplete: true,
				OpeningBalanceAmountUSD: organizationInvoiceAmountString(opening), ClosingBalanceAmountUSD: organizationInvoiceAmountString(opening - row.Charged),
				Flow:           &organizationInvoiceWalletFlow{Consume: row.Charged, Complete: true},
				walletBalances: &organizationInvoiceWalletBalances{Opening: opening, Closing: opening - row.Charged},
			}}},
			CategoryRows: []OrganizationInvoiceCategoryRow{{CategoryKey: "text", Models: []string{row.Model}, GrossQuota: row.Charged, AccountAmounts: cell}},
			ModelRows:    []OrganizationInvoiceModelRow{{CategoryKey: "text", ModelName: row.Model, GrossQuota: row.Charged, AccountAmounts: cell}},
			Discounts:    &OrganizationInvoiceDiscounts{Status: "complete", RawRows: 1, Rows: []OrganizationInvoiceDiscountRow{row}},
		}
		opening -= row.Charged
		full = append(full, day)
		pub := OrganizationInvoicePeriodSummary{Id: int64(i + 1), OrganizationId: 42, Revision: 1, PeriodStart: days[i].StartTimestamp, PeriodEnd: days[i].EndTimestamp, Status: OrganizationInvoiceSummaryStatusReady}
		pub.WalletPayload, _, err = splitOrganizationInvoiceDay(pub, day)
		require.NoError(t, err)
		preview, err := decodeOrganizationInvoiceDay(pub, true)
		require.NoError(t, err)
		overview = append(overview, preview)
	}
	details, err := CombineOrganizationInvoiceSummaries(period, full)
	require.NoError(t, err)
	result, err := CombineOrganizationInvoiceSummaries(period, overview)
	require.NoError(t, err)
	assert.True(t, result.OverviewOnly)
	assert.Equal(t, details.Accounts, result.Accounts)
	assert.Equal(t, details.GrossTotalAmountUSD, result.GrossTotalAmountUSD)
	require.Len(t, result.CategoryRows, 1)
	assert.EqualValues(t, 100, result.CategoryRows[0].GrossQuota)
	assert.Nil(t, result.CategoryRows[0].AccountAmounts)
	require.Len(t, result.ModelRows, 2)
	for i, model := range result.ModelRows {
		assert.Equal(t, details.ModelRows[i].GrossAmountUSD, model.GrossAmountUSD)
		assert.Equal(t, details.ModelRows[i].SharePercent, model.SharePercent)
		assert.Nil(t, model.AccountAmounts)
		assert.Len(t, details.ModelRows[i].AccountAmounts, 1)
	}
	assert.Nil(t, result.Discounts)
	SetOrganizationInvoiceDelivery(details, nil)
	SetOrganizationInvoiceDelivery(result, nil)
	require.NotNil(t, details.Export)
	require.NotNil(t, result.Export)
	assert.Equal(t, details.Export, result.Export)
	assert.Equal(t, &BillingDiscountCoverage{Eligible: 2, Verified: 2, Base: 115, Charged: 100, Discount: 30, Markup: 15}, result.Export.CustomerDiscount)
	overview[0].discountDeltas = map[string]int64{"same": 30}
	overview[1].discountDeltas = map[string]int64{"same": -15}
	net, err := CombineOrganizationInvoiceSummaries(period, overview)
	require.NoError(t, err)
	assert.EqualValues(t, 15, net.OverviewDiscount.Discount)
	assert.Zero(t, net.OverviewDiscount.Markup)
	for _, mixed := range [][]*OrganizationInvoice{{overview[0], full[1]}, {full[0], overview[1]}} {
		_, err = CombineOrganizationInvoiceSummaries(period, mixed)
		require.Error(t, err)
	}
}

func TestOrganizationInvoiceOverviewDiscountCoverage(t *testing.T) {
	period := OrganizationInvoicePeriod{StartTimestamp: 1, EndTimestamp: 2}
	first := &OrganizationInvoice{GenerationStatus: OrganizationInvoiceGenerationStatusReady, Period: OrganizationInvoicePeriod{StartTimestamp: 1, EndTimestamp: 1}}
	second := &OrganizationInvoice{GenerationStatus: OrganizationInvoiceGenerationStatusReady, Period: OrganizationInvoicePeriod{StartTimestamp: 2, EndTimestamp: 2}}
	for _, tc := range []struct {
		missing, raw int64
		status       string
	}{{0, 1, "complete"}, {0, 2, "partial"}, {3, 1, "complete"}} {
		first.ExpenseCoverage.TotalRows = tc.missing
		second.Discounts = &OrganizationInvoiceDiscounts{Status: tc.status, RawRows: tc.raw, Rows: []OrganizationInvoiceDiscountRow{{Records: 1}}}
		full, err := CombineOrganizationInvoiceSummaries(period, []*OrganizationInvoice{first, second})
		require.NoError(t, err)
		a, b := *first, *second
		a.OverviewOnly, b.OverviewOnly = true, true
		b.OverviewDiscount = second.Discounts.CustomerCoverage()
		b.Discounts = &OrganizationInvoiceDiscounts{Status: tc.status, RawRows: tc.raw}
		result, err := CombineOrganizationInvoiceSummaries(period, []*OrganizationInvoice{&a, &b})
		require.NoError(t, err)
		assert.Equal(t, full.Discounts.CustomerCoverage(), result.OverviewDiscount)
	}
	first.OverviewOnly, second.OverviewOnly = true, true
	first.OverviewDiscount = &BillingDiscountCoverage{Base: math.MaxInt64}
	second.OverviewDiscount = &BillingDiscountCoverage{Base: 1}
	_, err := CombineOrganizationInvoiceSummaries(period, []*OrganizationInvoice{first, second})
	require.ErrorContains(t, err, "overflow")
}

func TestOrganizationInvoiceRefundSignsAndHistoricalAmountEvidence(t *testing.T) {
	const user, org = 49471, 9471
	period := OrganizationInvoicePeriod{StartTimestamp: 100, EndTimestamp: 199}
	money, err := (BillingMoneySnapshot{QuotaPerUnit: "768000", ExchangeRate: "7.2"}).WithQuota(1)
	require.NoError(t, err)
	assert.Equal(t, "0.00000937", money.Amount)
	other, err := common.Marshal(map[string]any{
		"base_quota": 1, "personal_ratio": 1, "pricing_version": RealtimePricingVersion,
		"pricing_source": "system", "money_snapshot": money,
	})
	require.NoError(t, err)
	discount, ok := organizationInvoiceDiscountEvidence(organizationInvoiceExpenseLog{UserId: user, ModelName: "gpt", Quota: 1, Other: string(other)})
	require.True(t, ok)
	assert.EqualValues(t, 1, discount.HistoricalRecords)
	logs := []Log{
		{UserId: user, CreatedAt: 101, RequestId: "original", Type: LogTypeConsume, Quota: 1, ModelName: "gpt", Other: string(other)},
		{UserId: user, CreatedAt: 102, RequestId: "original", Type: LogTypeRefund, Quota: -1, ModelName: "gpt", Other: string(other)},
		{UserId: user, CreatedAt: 103, RequestId: "another", Type: LogTypeRefund, Quota: 6, ModelName: "gpt"},
	}
	require.NoError(t, LOG_DB.Create(&logs).Error)
	t.Cleanup(func() { require.NoError(t, LOG_DB.Where("user_id = ?", user).Delete(&Log{}).Error) })
	scope := organizationInvoiceAccountScope{userId: user, organizationId: org, financialOwnership: []organizationInvoiceFinancialOwnership{{organizationId: org, start: 100}}}
	var result OrganizationInvoiceDiscounts
	require.NoError(t, buildOrganizationInvoiceRefundEvidence(t.Context(), period, []organizationInvoiceAccountScope{scope}, []int{user}, int64(logs[2].Id), &result))
	require.True(t, result.RefundsAvailable)
	require.Len(t, result.Refunds, 2)
	assert.Equal(t, "settled", result.Refunds[0].Kind)
	assert.EqualValues(t, -1, result.Refunds[0].Quota)
	assert.Equal(t, "-0.00000937", result.Refunds[0].HistoricalCNY)
	assert.EqualValues(t, -6, result.Refunds[1].Quota)
}

func TestOrganizationInvoiceSummaryDoesNotReusePreviousCalculationVersion(t *testing.T) {
	require.NoError(t, DB.AutoMigrate(&OrganizationInvoicePeriodSummary{}))
	const organizationId = 906
	require.NoError(t, DB.Where("organization_id = ?", organizationId).Delete(&OrganizationInvoicePeriodSummary{}).Error)
	t.Cleanup(func() {
		_ = DB.Where("organization_id = ?", organizationId).Delete(&OrganizationInvoicePeriodSummary{}).Error
	})

	period, err := NewOrganizationInvoicePeriod("2026-08-01", "2026-08-31", time.Now())
	require.NoError(t, err)
	require.NoError(t, DB.Create(&OrganizationInvoicePeriodSummary{
		OrganizationId:     organizationId,
		PeriodStart:        period.StartTimestamp,
		PeriodEnd:          period.EndTimestamp,
		CalculationVersion: OrganizationInvoiceSummaryCalculationVersion - 1,
		Revision:           1,
		Status:             OrganizationInvoiceSummaryStatusReady,
		SourceAsOf:         period.EndTimestamp,
		Finalized:          true,
		Payload:            []byte(`{"generation_status":"ready"}`),
	}).Error)

	summary, needsBuild, err := RegisterOrganizationInvoiceSummary(
		organizationId,
		period,
		false,
		period.EndTimestamp+1,
	)
	require.NoError(t, err)
	assert.True(t, needsBuild)
	assert.EqualValues(t, OrganizationInvoiceSummaryCalculationVersion, summary.CalculationVersion)
	assert.EqualValues(t, OrganizationInvoiceSummaryStatusBuilding, summary.Status)

	var count int64
	require.NoError(t, DB.Model(&OrganizationInvoicePeriodSummary{}).
		Where("organization_id = ? AND period_start = ? AND period_end = ?", organizationId, period.StartTimestamp, period.EndTimestamp).
		Count(&count).Error)
	assert.EqualValues(t, int64(2), count)
}

// A stale-looking building row belongs to the persistent worker: requests must
// not bump its revision, because that would orphan resumable shard progress.
func TestOrganizationInvoiceSummaryRegistrationLeavesBuildingRowsToWorker(t *testing.T) {
	require.NoError(t, DB.AutoMigrate(&OrganizationInvoicePeriodSummary{}))
	require.NoError(t, DB.Where("organization_id = ?", 902).Delete(&OrganizationInvoicePeriodSummary{}).Error)
	t.Cleanup(func() {
		_ = DB.Where("organization_id = ?", 902).Delete(&OrganizationInvoicePeriodSummary{}).Error
	})

	period, err := NewOrganizationInvoicePeriod("2026-08-01", "2026-08-31", time.Now())
	require.NoError(t, err)
	first, needsBuild, err := RegisterOrganizationInvoiceSummary(902, period, false, period.EndTimestamp+1)
	require.NoError(t, err)
	require.True(t, needsBuild)
	first.UpdatedAt -= int64(organizationInvoiceSummaryStaleAfter/time.Second) + 10
	require.NoError(t, DB.Model(&OrganizationInvoicePeriodSummary{}).
		Where("id = ?", first.Id).
		Update("updated_at", first.UpdatedAt).Error)

	stale, needsBuild, err := RegisterOrganizationInvoiceSummary(902, period, false, first.UpdatedAt+int64(organizationInvoiceSummaryStaleAfter/time.Second))
	require.NoError(t, err)
	assert.True(t, needsBuild)
	assert.EqualValues(t, OrganizationInvoiceSummaryStatusBuilding, stale.Status)
	assert.EqualValues(t, first.Revision, stale.Revision)
}

func TestOrganizationInvoiceSummaryRebuildsOpenResultAfterPeriodCloses(t *testing.T) {
	setupOrganizationTestState(t)
	require.NoError(t, DB.Create(&Organization{Id: 903, Name: "summary org", Status: OrganizationStatusEnabled}).Error)
	require.NoError(t, DB.AutoMigrate(&OrganizationInvoicePeriodSummary{}))
	require.NoError(t, DB.Where("organization_id = ?", 903).Delete(&OrganizationInvoicePeriodSummary{}).Error)
	t.Cleanup(func() {
		_ = DB.Where("organization_id = ?", 903).Delete(&OrganizationInvoicePeriodSummary{}).Error
	})

	period, err := NewOrganizationInvoicePeriod("2026-08-01", "2026-08-31", time.Now())
	require.NoError(t, err)
	openNow := period.EndTimestamp - 60
	openSummary, needsBuild, err := RegisterOrganizationInvoiceSummary(903, period, false, openNow)
	require.NoError(t, err)
	require.True(t, needsBuild)
	assert.False(t, openSummary.Finalized)
	require.NoError(t, CompleteOrganizationInvoiceSummaryWithMetrics(openSummary, &OrganizationInvoice{
		GenerationStatus: OrganizationInvoiceGenerationStatusReady,
		Period:           period,
		Currency:         "USD",
		Accounts:         []OrganizationInvoiceAccount{},
		CategoryRows:     []OrganizationInvoiceCategoryRow{},
		ModelRows:        []OrganizationInvoiceModelRow{},
	}, ""))

	finalSummary, needsBuild, err := RegisterOrganizationInvoiceSummary(903, period, false, period.EndTimestamp+1)
	require.NoError(t, err)
	assert.True(t, needsBuild)
	assert.True(t, finalSummary.Finalized)
	assert.EqualValues(t, openSummary.Revision+1, finalSummary.Revision)
}

func TestOrganizationInvoiceSummaryFailureUsesBackoffAndExplicitRefresh(t *testing.T) {
	require.NoError(t, DB.AutoMigrate(&OrganizationInvoicePeriodSummary{}))
	require.NoError(t, DB.Where("organization_id = ?", 904).Delete(&OrganizationInvoicePeriodSummary{}).Error)
	t.Cleanup(func() {
		_ = DB.Where("organization_id = ?", 904).Delete(&OrganizationInvoicePeriodSummary{}).Error
	})

	period, err := NewOrganizationInvoicePeriod("2026-08-01", "2026-08-31", time.Now())
	require.NoError(t, err)
	now := time.Now().Unix()
	summary, needsBuild, err := RegisterOrganizationInvoiceSummary(904, period, false, now)
	require.NoError(t, err)
	require.True(t, needsBuild)
	require.NoError(t, FailOrganizationInvoiceSummary(summary, assert.AnError))

	failed, needsBuild, err := RegisterOrganizationInvoiceSummary(904, period, false, now+1)
	require.NoError(t, err)
	assert.False(t, needsBuild)
	assert.EqualValues(t, OrganizationInvoiceSummaryStatusFailed, failed.Status)
	assert.Equal(t, OrganizationInvoiceFailureKindTransient, failed.FailureKind)

	// Transient failures become eligible again after the backoff window.
	retried, needsBuild, err := RegisterOrganizationInvoiceSummary(
		904,
		period,
		false,
		now+int64(organizationInvoiceSummaryFailureBackoff/time.Second)+1,
	)
	require.NoError(t, err)
	assert.True(t, needsBuild)
	assert.EqualValues(t, OrganizationInvoiceSummaryStatusBuilding, retried.Status)

	require.NoError(t, FailOrganizationInvoiceSummary(retried, NewOrganizationInvoiceDataError(assert.AnError)))
	dataFailed, needsBuild, err := RegisterOrganizationInvoiceSummary(
		904,
		period,
		false,
		now+int64(organizationInvoiceSummaryFailureBackoff/time.Second)*3,
	)
	require.NoError(t, err)
	assert.False(t, needsBuild)
	assert.EqualValues(t, OrganizationInvoiceSummaryStatusFailed, dataFailed.Status)
	assert.Equal(t, OrganizationInvoiceFailureKindData, dataFailed.FailureKind)

	refreshed, needsBuild, err := RegisterOrganizationInvoiceSummary(904, period, true, now+int64(organizationInvoiceSummaryFailureBackoff/time.Second)*4)
	require.NoError(t, err)
	assert.True(t, needsBuild)
	assert.EqualValues(t, OrganizationInvoiceSummaryStatusBuilding, refreshed.Status)
	assert.EqualValues(t, retried.Revision+1, refreshed.Revision)
}

func TestInvalidateOrganizationInvoicePeriodsInvalidatesEveryRequestedPeriod(t *testing.T) {
	setupOrganizationTestState(t)
	require.NoError(t, DB.Create(&Organization{Id: 905, Name: "summary org", Status: OrganizationStatusEnabled}).Error)
	require.NoError(t, DB.AutoMigrate(&OrganizationInvoicePeriodSummary{}))
	const organizationId = 905
	require.NoError(t, DB.Where("organization_id = ?", organizationId).Delete(&OrganizationInvoicePeriodSummary{}).Error)
	t.Cleanup(func() {
		_ = DB.Where("organization_id = ?", organizationId).Delete(&OrganizationInvoicePeriodSummary{}).Error
	})

	periods := make([]OrganizationInvoicePeriod, 0, 2)
	for _, dates := range [][2]string{{"2026-07-01", "2026-07-31"}, {"2026-08-01", "2026-08-31"}} {
		period, err := NewOrganizationInvoicePeriod(dates[0], dates[1], time.Now())
		require.NoError(t, err)
		periods = append(periods, period)
		summary, needsBuild, err := RegisterOrganizationInvoiceSummary(organizationId, period, false, period.EndTimestamp+1)
		require.NoError(t, err)
		require.True(t, needsBuild)
		require.NoError(t, CompleteOrganizationInvoiceSummaryWithMetrics(summary, &OrganizationInvoice{
			GenerationStatus: OrganizationInvoiceGenerationStatusReady,
			Period:           period,
			Currency:         "USD",
			Accounts:         []OrganizationInvoiceAccount{},
			CategoryRows:     []OrganizationInvoiceCategoryRow{},
			ModelRows:        []OrganizationInvoiceModelRow{},
		}, ""))
	}

	require.NoError(t, InvalidateOrganizationInvoicePeriods(organizationId, periods))
	var summaries []OrganizationInvoicePeriodSummary
	require.NoError(t, DB.Where("organization_id = ?", organizationId).Order("period_start asc").Find(&summaries).Error)
	require.Len(t, summaries, 2)
	for _, summary := range summaries {
		assert.EqualValues(t, OrganizationInvoiceSummaryStatusInvalidated, summary.Status)
		assert.Empty(t, summary.Payload)
	}

	// Invalidation always starts a new generation on the next registration.
	for _, period := range periods {
		reclaimed, needsBuild, err := RegisterOrganizationInvoiceSummary(organizationId, period, false, period.EndTimestamp+100)
		require.NoError(t, err)
		assert.True(t, needsBuild)
		assert.EqualValues(t, OrganizationInvoiceSummaryStatusBuilding, reclaimed.Status)
		assert.EqualValues(t, 2, reclaimed.Revision)
	}
}
