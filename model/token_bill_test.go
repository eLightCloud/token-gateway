package model

import (
	"context"
	"testing"

	"github.com/QuantumNous/new-api/common"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createTokenBillTestFixture(t *testing.T) TokenBillFilters {
	t.Helper()
	setupOrganizationTestState(t)
	require.NoError(t, DB.Create(&Organization{Id: 201, Name: "Manual Audit Org", Status: OrganizationStatusEnabled}).Error)
	require.NoError(t, DB.Create(&OrganizationMember{
		OrganizationId: 201,
		UserId:         11,
		Role:           OrganizationRoleMember,
		JoinedAt:       100,
		BillingStartAt: 100,
	}).Error)
	baseURL := "https://api.example.com/v1/"
	require.NoError(t, DB.Create(&Channel{Id: 7, Name: "Primary Channel", Key: "test", BaseURL: &baseURL}).Error)
	require.NoError(t, LOG_DB.Create(&[]Log{
		{Id: 1, UserId: 11, Username: "alice", CreatedAt: 110, Type: LogTypeConsume, Quota: 100, PromptTokens: 10, CompletionTokens: 20, ModelName: "gpt-test", ChannelId: 7, RequestId: "req-consume", UpstreamRequestId: "upstream-consume"},
		{Id: 2, UserId: 11, Username: "alice", CreatedAt: 120, Type: LogTypeRefund, Quota: 30, RequestId: "req-refund", UpstreamRequestId: "upstream-refund"},
		{Id: 3, UserId: 11, Username: "alice", CreatedAt: 130, Type: LogTypeSystem, Quota: -5, RequestId: "req-adjust"},
		{Id: 4, UserId: 11, Username: "alice", CreatedAt: 140, Type: LogTypeSystem, Quota: 0, RequestId: "req-operational"},
		{Id: 5, UserId: 12, Username: "bob", CreatedAt: 150, Type: LogTypeConsume, Quota: 50, PromptTokens: 5, ModelName: "gpt-other", RequestId: "req-other"},
		{Id: 6, UserId: 11, Username: "alice", CreatedAt: 200, Type: LogTypeConsume, Quota: 999, RequestId: "req-outside"},
	}).Error)
	return TokenBillFilters{
		StartTimestamp: 100,
		EndTimestamp:   200,
		Perspective:    TokenBillPerspectiveCustomer,
		BillType:       TokenBillTypeAll,
	}
}

func TestTokenBillUpstreamPerspectiveUsesConsumptionFactsOnly(t *testing.T) {
	filters := createTokenBillTestFixture(t)
	filters.Perspective = TokenBillPerspectiveUpstream

	summary, err := GetTokenBillSummary(filters)
	require.NoError(t, err)
	assert.EqualValues(t, TokenBillPerspectiveUpstream, summary.Perspective)
	assert.EqualValues(t, int64(150), summary.NetQuota)
	assert.EqualValues(t, int64(150), summary.ConsumeQuota)
	assert.EqualValues(t, int64(0), summary.RefundQuota)
	assert.EqualValues(t, int64(2), summary.RecordCount)
	assert.EqualValues(t, int64(15), summary.PromptTokens)
	assert.EqualValues(t, int64(20), summary.CompletionTokens)
}

func TestTokenBillUpstreamPerspectiveKeepsChannelsSeparateWithinCurrentAddress(t *testing.T) {
	filters := createTokenBillTestFixture(t)
	sharedBaseURL := "https://api.example.com/v1"
	require.NoError(t, DB.Create(&Channel{Id: 8, Name: "Secondary Channel", Key: "test", BaseURL: &sharedBaseURL}).Error)
	require.NoError(t, LOG_DB.Create(&Log{
		Id: 7, UserId: 13, Username: "carol", CreatedAt: 160, Type: LogTypeConsume,
		Quota: 25, PromptTokens: 2, CompletionTokens: 3, ModelName: "gpt-test",
		ChannelId: 8, RequestId: "req-secondary",
	}).Error)
	filters.Perspective = TokenBillPerspectiveAPI
	summary, err := GetTokenBillSummary(filters)
	require.NoError(t, err)
	assert.EqualValues(t, int64(175), summary.NetQuota)
	assert.EqualValues(t, int64(3), summary.RecordCount)

	groups, err := GetTokenBillGroups(filters, TokenBillDimensionUpstreamChannel, 1, 20)
	require.NoError(t, err)
	require.Len(t, groups.Items, 3)
	assert.EqualValues(t, int64(3), groups.Total)
	assert.EqualValues(t, "https://api.example.com/v1", groups.Items[0].APIAddress)
	assert.EqualValues(t, 7, groups.Items[0].ChannelId)
	assert.EqualValues(t, int64(100), groups.Items[0].Quota)
	assert.EqualValues(t, 0, groups.Items[1].ChannelId)
	assert.Empty(t, groups.Items[1].APIAddress)
	assert.EqualValues(t, "https://api.example.com/v1", groups.Items[2].APIAddress)
	assert.EqualValues(t, 8, groups.Items[2].ChannelId)
	assert.EqualValues(t, int64(25), groups.Items[2].Quota)

	modelGroups, err := GetTokenBillGroups(filters, TokenBillDimensionUpstreamModel, 1, 20)
	require.NoError(t, err)
	require.Len(t, modelGroups.Items, 3)
	assert.EqualValues(t, int64(3), modelGroups.Total)
	assert.EqualValues(t, "https://api.example.com/v1", modelGroups.Items[0].APIAddress)
	assert.EqualValues(t, 7, modelGroups.Items[0].ChannelId)
	assert.EqualValues(t, "gpt-test", modelGroups.Items[0].ModelName)
	assert.EqualValues(t, "https://api.example.com/v1", modelGroups.Items[2].APIAddress)
	assert.EqualValues(t, 8, modelGroups.Items[2].ChannelId)
	assert.EqualValues(t, "gpt-test", modelGroups.Items[2].ModelName)

	filters.APIAddress = groups.Items[0].APIAddress
	filters.APIAddressSet = true
	filters.ChannelId = groups.Items[0].ChannelId
	filters.ChannelIdSet = true
	filters.ModelName = modelGroups.Items[0].ModelName
	filters.ModelNameSet = true
	page, err := GetTokenBillEntries(filters, 1, 20)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.EqualValues(t, "https://api.example.com/v1", page.Items[0].ChannelAPIAddress)
	assert.EqualValues(t, 7, page.Items[0].ChannelId)

	filters.APIAddress = TokenBillUnknownAPIAddress
	filters.ChannelId = 0
	filters.ModelName = ""
	filters.ModelNameSet = false
	page, err = GetTokenBillEntries(filters, 1, 20)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.EqualValues(t, "req-other", page.Items[0].RequestId)
	assert.Empty(t, page.Items[0].ChannelAPIAddress)
}

func TestTokenBillUpstreamModelPreservesAddressChannelAndModel(t *testing.T) {
	filters := createTokenBillTestFixture(t)
	require.NoError(t, LOG_DB.Create(&Log{
		Id: 7, UserId: 11, Username: "alice", CreatedAt: 160, Type: LogTypeConsume,
		Quota: 40, PromptTokens: 4, CompletionTokens: 6, ModelName: "image-test",
		ChannelId: 7, RequestId: "req-image",
	}).Error)
	filters.Perspective = TokenBillPerspectiveAPI

	groups, err := GetTokenBillGroups(filters, TokenBillDimensionUpstreamModel, 1, 20)
	require.NoError(t, err)
	assert.EqualValues(t, int64(3), groups.Total)
	assert.Contains(t, groups.Items, TokenBillGroupRow{
		Key: "7\x1fhttps://api.example.com/v1\x1fgpt-test", Label: "https://api.example.com/v1",
		ChannelId: 7, ChannelName: "Primary Channel", ModelName: "gpt-test", APIAddress: "https://api.example.com/v1",
		RecordCount: 1, PromptTokens: 10, CompletionTokens: 20, Quota: 100,
	})
	assert.Contains(t, groups.Items, TokenBillGroupRow{
		Key: "7\x1fhttps://api.example.com/v1\x1fimage-test", Label: "https://api.example.com/v1",
		ChannelId: 7, ChannelName: "Primary Channel", ModelName: "image-test", APIAddress: "https://api.example.com/v1",
		RecordCount: 1, PromptTokens: 4, CompletionTokens: 6, Quota: 40,
	})

	filters.APIAddress = "https://api.example.com/v1"
	filters.APIAddressSet = true
	filters.ChannelId = 7
	filters.ChannelIdSet = true
	filters.ModelName = "image-test"
	filters.ModelNameSet = true
	page, err := GetTokenBillEntries(filters, 1, 20)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.EqualValues(t, "req-image", page.Items[0].RequestId)
}

func TestTokenBillCompositeGroupsPreserveCustomerAndChannelSubjects(t *testing.T) {
	filters := createTokenBillTestFixture(t)
	secondBaseURL := "https://second.example.com/v1"
	require.NoError(t, DB.Create(&Channel{Id: 8, Name: "Secondary Channel", Key: "test", BaseURL: &secondBaseURL}).Error)
	require.NoError(t, LOG_DB.Create(&[]Log{
		{Id: 7, UserId: 12, Username: "bob", CreatedAt: 160, Type: LogTypeConsume, Quota: 40, ModelName: "gpt-test", ChannelId: 7, RequestId: "req-bob-primary"},
		{Id: 8, UserId: 12, Username: "bob", CreatedAt: 170, Type: LogTypeConsume, Quota: 25, ModelName: "gpt-test", ChannelId: 8, RequestId: "req-bob-secondary"},
	}).Error)

	customerModels, err := GetTokenBillGroups(filters, TokenBillDimensionUserModel, 1, 20)
	require.NoError(t, err)
	assert.EqualValues(t, int64(4), customerModels.Total)
	assert.Contains(t, customerModels.Items, TokenBillGroupRow{
		CustomerDiscount: &BillingDiscountCoverage{Eligible: 1, UnknownScope: !common.LogConsumeEnabled},
		Key:              "11\x1fgpt-test", Label: "alice", UserId: 11, Username: "alice", ModelName: "gpt-test",
		RecordCount: 1, PromptTokens: 10, CompletionTokens: 20, Quota: 100,
	})
	assert.Contains(t, customerModels.Items, TokenBillGroupRow{
		CustomerDiscount: &BillingDiscountCoverage{Eligible: 2, UnknownScope: !common.LogConsumeEnabled},
		Key:              "12\x1fgpt-test", Label: "bob", UserId: 12, Username: "bob", ModelName: "gpt-test",
		RecordCount: 2, Quota: 65,
	})

	customerChannels, err := GetTokenBillGroups(filters, TokenBillDimensionUserChannel, 1, 20)
	require.NoError(t, err)
	assert.EqualValues(t, int64(5), customerChannels.Total)

	filters.Perspective = TokenBillPerspectiveUpstream
	channelModels, err := GetTokenBillGroups(filters, TokenBillDimensionChannelModel, 1, 20)
	require.NoError(t, err)
	assert.EqualValues(t, int64(3), channelModels.Total)
	assert.Contains(t, channelModels.Items, TokenBillGroupRow{
		Key: "7\x1fgpt-test", Label: "Primary Channel", ChannelId: 7, ChannelName: "Primary Channel", ModelName: "gpt-test",
		RecordCount: 2, PromptTokens: 10, CompletionTokens: 20, Quota: 140,
	})
	assert.Contains(t, channelModels.Items, TokenBillGroupRow{
		Key: "8\x1fgpt-test", Label: "Secondary Channel", ChannelId: 8, ChannelName: "Secondary Channel", ModelName: "gpt-test",
		RecordCount: 1, Quota: 25,
	})
}

func TestTokenBillGroupsProvideOverviewBeforeDetails(t *testing.T) {
	filters := createTokenBillTestFixture(t)

	customers, err := GetTokenBillGroups(filters, TokenBillDimensionUser, 1, 20)
	require.NoError(t, err)
	require.Len(t, customers.Items, 2)
	assert.EqualValues(t, int64(2), customers.Total)
	assert.EqualValues(t, 11, customers.Items[0].UserId)
	assert.EqualValues(t, "alice", customers.Items[0].Label)
	assert.EqualValues(t, int64(70), customers.Items[0].Quota)

	filters.Perspective = TokenBillPerspectiveUpstream
	channels, err := GetTokenBillGroups(filters, TokenBillDimensionChannel, 1, 20)
	require.NoError(t, err)
	require.Len(t, channels.Items, 2)
	assert.EqualValues(t, int64(2), channels.Total)
	assert.EqualValues(t, 7, channels.Items[0].ChannelId)
	assert.EqualValues(t, "Primary Channel", channels.Items[0].Label)
	assert.EqualValues(t, int64(100), channels.Items[0].Quota)

	models, err := GetTokenBillGroups(filters, TokenBillDimensionChannelModel, 1, 20)
	require.NoError(t, err)
	require.Len(t, models.Items, 2)
	assert.EqualValues(t, "gpt-test", models.Items[0].ModelName)
	assert.EqualValues(t, 7, models.Items[0].ChannelId)
	assert.EqualValues(t, int64(100), models.Items[0].Quota)
}

func TestTokenBillDetailsCanFilterUnattributedGroups(t *testing.T) {
	filters := createTokenBillTestFixture(t)
	filters.Perspective = TokenBillPerspectiveUpstream
	filters.ChannelId = 0
	filters.ChannelIdSet = true

	page, err := GetTokenBillEntries(filters, 1, 20)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.EqualValues(t, "req-other", page.Items[0].RequestId)

	filters.ChannelIdSet = false
	filters.Perspective = TokenBillPerspectiveCustomer
	filters.ModelName = ""
	filters.ModelNameSet = true
	page, err = GetTokenBillEntries(filters, 1, 20)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.EqualValues(t, "req-refund", page.Items[0].RequestId)
}

func TestTokenBillSummaryUsesOnlyExistingBillingFacts(t *testing.T) {
	filters := createTokenBillTestFixture(t)

	summary, err := GetTokenBillSummary(filters)
	require.NoError(t, err)
	assert.EqualValues(t, int64(120), summary.NetQuota)
	assert.EqualValues(t, int64(150), summary.ConsumeQuota)
	assert.EqualValues(t, int64(-30), summary.RefundQuota)
	assert.EqualValues(t, int64(3), summary.RecordCount)
	assert.EqualValues(t, int64(15), summary.PromptTokens)
	assert.EqualValues(t, int64(20), summary.CompletionTokens)
	var consumeQuota int64
	require.NoError(t, LOG_DB.Model(&Log{}).
		Where("created_at >= ? AND created_at < ?", 100, 200).
		Where("type = ?", LogTypeConsume).
		Select("COALESCE(sum(quota), 0)").Scan(&consumeQuota).Error)
	var refundQuota int64
	require.NoError(t, LOG_DB.Model(&Log{}).
		Where("created_at >= ? AND created_at < ?", 100, 200).
		Where("type = ?", LogTypeRefund).
		Select("COALESCE(sum(quota), 0)").Scan(&refundQuota).Error)
	assert.EqualValues(t, consumeQuota-refundQuota, summary.NetQuota)
	assert.EqualValues(t, []TokenBillFilterOption{
		{Value: "gpt-other", Label: "gpt-other"},
		{Value: "gpt-test", Label: "gpt-test"},
	}, summary.FilterOptions.Models)
	assert.EqualValues(t, []TokenBillFilterOption{
		{Value: 7, Label: "Primary Channel"},
	}, summary.FilterOptions.Channels)
}

func TestTokenBillRefundSignsMatchSummaryGroupsAndEntries(t *testing.T) {
	setupOrganizationUsageTest(t)
	filter := TokenBillFilters{StartTimestamp: 100, EndTimestamp: 200, Perspective: TokenBillPerspectiveCustomer, BillType: TokenBillTypeAll}
	require.NoError(t, LOG_DB.Create(&[]Log{
		{UserId: 11, CreatedAt: 110, Type: LogTypeConsume, Quota: 100, RequestId: "consume"},
		{UserId: 11, CreatedAt: 120, Type: LogTypeRefund, Quota: 30, RequestId: "positive-refund"},
		{UserId: 11, CreatedAt: 125, Type: LogTypeRefund, Quota: -20, RequestId: "negative-refund"},
	}).Error)
	summary, err := GetTokenBillSummary(filter)
	require.NoError(t, err)
	assert.EqualValues(t, -50, summary.RefundQuota)
	assert.EqualValues(t, 50, summary.NetQuota)
	groups, err := GetTokenBillGroups(filter, TokenBillDimensionUser, 1, 20)
	require.NoError(t, err)
	require.Len(t, groups.Items, 1)
	assert.EqualValues(t, summary.NetQuota, groups.Items[0].Quota)
	entries, err := GetTokenBillEntries(filter, 1, 20)
	require.NoError(t, err)
	require.Len(t, entries.Items, 3)
	assert.EqualValues(t, -20, entries.Items[0].Quota)
	assert.EqualValues(t, -30, entries.Items[1].Quota)
	assert.EqualValues(t, summary.NetQuota, entries.Items[0].Quota+entries.Items[1].Quota+entries.Items[2].Quota)
}

func TestTokenBillOrganizationFilterUsesMembershipTime(t *testing.T) {
	filters := createTokenBillTestFixture(t)
	filters.OrganizationId = 201

	summary, err := GetTokenBillSummary(filters)
	require.NoError(t, err)
	assert.EqualValues(t, int64(70), summary.NetQuota)
	assert.EqualValues(t, int64(2), summary.RecordCount)

	page, err := GetTokenBillEntries(filters, 1, 20)
	require.NoError(t, err)
	require.Len(t, page.Items, 2)
	assert.EqualValues(t, int64(2), page.Total)
	assert.EqualValues(t, "req-refund", page.Items[0].RequestId)
	assert.EqualValues(t, -30, page.Items[0].Quota)
	assert.EqualValues(t, "Manual Audit Org", page.Items[0].OrganizationName)
	assert.EqualValues(t, "Primary Channel", page.Items[1].ChannelName)
	assert.EqualValues(t, "upstream-consume", page.Items[1].UpstreamRequestId)
}

func TestTokenBillRequestFilterMatchesLocalOrUpstreamIdentifier(t *testing.T) {
	filters := createTokenBillTestFixture(t)
	filters.RequestId = "upstream-refund"

	page, err := GetTokenBillEntries(filters, 1, 20)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.EqualValues(t, "req-refund", page.Items[0].RequestId)
	assert.EqualValues(t, "upstream-refund", page.Items[0].UpstreamRequestId)
}

func TestTokenBillEntryPaginationIsStable(t *testing.T) {
	filters := createTokenBillTestFixture(t)

	first, err := GetTokenBillEntries(filters, 1, 2)
	require.NoError(t, err)
	second, err := GetTokenBillEntries(filters, 2, 2)
	require.NoError(t, err)

	require.Len(t, first.Items, 2)
	require.Len(t, second.Items, 1)
	assert.EqualValues(t, int64(3), first.Total)
	assert.EqualValues(t, "req-other", first.Items[0].RequestId)
	assert.EqualValues(t, "req-refund", first.Items[1].RequestId)
	assert.EqualValues(t, "req-consume", second.Items[0].RequestId)
}

func TestTokenBillExportScansAllSameSecondRowsExactlyOnce(t *testing.T) {
	filters := createTokenBillTestFixture(t)
	filters.RequestId = "bulk"
	filters.OrganizationId = 201
	rows := make([]Log, 2201)
	for index := range rows {
		rows[index] = Log{Id: index + 11, UserId: 11, CreatedAt: 150, Type: LogTypeConsume, RequestId: "bulk", Quota: index + 1, ChannelId: 7}
	}
	rows[len(rows)-1].Type = LogTypeRefund
	require.NoError(t, LOG_DB.CreateInBatches(rows, 100).Error)
	var entries []TokenBillEntry
	err := ScanTokenBillExport(context.Background(), filters, func(batch []TokenBillEntry) error {
		entries = append(entries, batch...)
		return nil
	})
	require.NoError(t, err)
	require.Len(t, entries, len(rows))
	assert.Equal(t, -2201, entries[0].Quota)
	for index, entry := range entries {
		require.Equal(t, rows[len(rows)-1-index].Id, entry.Id)
		assert.Equal(t, "Manual Audit Org", entry.OrganizationName)
	}
}

func TestOrganizationDisplayExportAppliesAllMemberWindowsAndCancellation(t *testing.T) {
	createTokenBillTestFixture(t)
	require.NoError(t, DB.Create(&OrganizationMember{OrganizationId: 201, UserId: 12, Role: OrganizationRoleMember, JoinedAt: 149, LeftAt: 152}).Error)
	members := make([]OrganizationMember, 1001)
	for i := range members {
		members[i] = OrganizationMember{OrganizationId: 201, UserId: 10000 + i, Role: OrganizationRoleMember, JoinedAt: 100}
	}
	// The number of membership windows may be large even if few logs match.
	require.NoError(t, DB.CreateInBatches(members, 100).Error)
	filters := OrganizationBillingFilters{StartTimestamp: 100, EndTimestamp: 199}
	rows, err := ReadOrganizationBillingDisplayExport(t.Context(), 201, filters)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Equal(t, "req-other", rows[0].RequestId)
	assert.Equal(t, "req-consume", rows[1].RequestId)
	filters.ModelName = "gpt-test"
	rows, err = ReadOrganizationBillingDisplayExport(t.Context(), 201, filters)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, "req-consume", rows[0].RequestId)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = ReadOrganizationBillingDisplayExport(ctx, 201, filters)
	require.ErrorIs(t, err, context.Canceled)
}

func TestTokenBillDiscountEvidenceKeepsHistoricalCharges(t *testing.T) {
	filters := createTokenBillTestFixture(t)
	previous := common.LogConsumeEnabled
	t.Cleanup(func() { common.LogConsumeEnabled = previous })
	common.LogConsumeEnabled = true
	require.NoError(t, LOG_DB.Model(&Log{}).Where("id = ?", 1).Updates(map[string]any{
		"billing_operation_id": "settle:req-consume",
		"other":                `{"base_quota":125,"personal_ratio":0.8,"pricing_source":"user","pricing_version":2,"money_snapshot":{"exchange_rate":"2","quota_per_unit":"10","amount":"99.00000000"}}`,
	}).Error)
	summary, err := GetTokenBillSummary(filters)
	require.NoError(t, err)
	require.NotNil(t, summary.CustomerDiscount)
	assert.Equal(t, "partial", summary.CustomerDiscount.Status())
	assert.EqualValues(t, 25, summary.CustomerDiscount.Discount)
	assert.EqualValues(t, 150, summary.ConsumeQuota)
	assert.EqualValues(t, 120, summary.NetQuota)
	assert.Zero(t, summary.HistoricalAmounts.Recorded)
	entries, err := GetTokenBillEntries(filters, 1, 10)
	require.NoError(t, err)
	require.Len(t, entries.Items, 3)
	assert.Nil(t, entries.Items[0].Pricing)
	assert.Nil(t, entries.Items[1].Pricing)
	require.NotNil(t, entries.Items[2].Pricing)
	assert.EqualValues(t, 25, entries.Items[2].Pricing.Discount)
	assert.Nil(t, entries.Items[2].MoneySnapshot)
	filters.Perspective = TokenBillPerspectiveUpstream
	summary, err = GetTokenBillSummary(filters)
	require.NoError(t, err)
	assert.Nil(t, summary.CustomerDiscount)
	entries, err = GetTokenBillEntries(filters, 1, 10)
	require.NoError(t, err)
	for _, entry := range entries.Items {
		assert.Nil(t, entry.Pricing)
	}
}
