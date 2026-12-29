package model

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/types"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Schema used before procurement could distinguish a saved base price.
type procurementConfigBeforeExplicitRatio struct {
	ID         int64  `gorm:"primaryKey"`
	UserID     int    `gorm:"uniqueIndex:reseller_config_key"`
	ModelKey   string `gorm:"size:64;uniqueIndex:reseller_config_key"`
	Model      string `gorm:"type:text;not null"`
	ChannelID  int    `gorm:"uniqueIndex:reseller_config_key"`
	Authorized bool
	Ratio      int64 `gorm:"not null"`
	Revision   int64
}

func TestRealtimePricing(t *testing.T) {
	sqlitePath := filepath.Join(t.TempDir(), "realtime.db")
	if os.Getenv("RT_TEST_DIALECT") == "sqlite" && os.Getenv("RT_TEST_DSN") != "" {
		sqlitePath = os.Getenv("RT_TEST_DSN")
	}
	var driver gorm.Dialector = sqlite.Open(sqlitePath)
	switch os.Getenv("RT_TEST_DIALECT") {
	case "mysql":
		driver = mysql.Open(os.Getenv("RT_TEST_DSN"))
	case "postgres":
		driver = postgres.Open(os.Getenv("RT_TEST_DSN"))
	}
	db, err := gorm.Open(driver, &gorm.Config{})
	require.NoError(t, err)
	connection, err := db.DB()
	require.NoError(t, err)
	if db.Dialector.Name() == "sqlite" {
		connection.SetMaxOpenConns(1)
	}
	oldDB := DB
	oldType, oldLogType := common.MainDatabaseType(), common.LogDatabaseType()
	DB = db
	common.SetDatabaseTypes(common.DatabaseType(db.Dialector.Name()), common.DatabaseType(db.Dialector.Name()))
	initCol()
	t.Cleanup(func() {
		DB = oldDB
		common.SetDatabaseTypes(oldType, oldLogType)
		initCol()
		require.NoError(t, connection.Close())
	})
	versionQuery := "SELECT version()"
	if db.Dialector.Name() == "sqlite" {
		versionQuery = "SELECT sqlite_version()"
	}
	var version string
	require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
	t.Logf("realtime database=%s version=%s", db.Dialector.Name(), version)
	if os.Getenv("RT_TEST_UPGRADE_RELEASE") == "1" {
		// The fixture uses the baseline binary's schema. Run startup twice.
		for range 2 {
			require.NoError(t, migrateDB())
		}
		var user User
		require.NoError(t, db.Where("username = ?", "release-baseline").First(&user).Error)
		assert.EqualValues(t, 123456, user.Quota)
		var token Token
		require.NoError(t, db.Where(commonKeyCol+" = ?", "realtime-release-token").First(&token).Error)
		assert.EqualValues(t, 123456, token.RemainQuota)
		var channel Channel
		require.NoError(t, db.Where("name = ?", "release-baseline").First(&channel).Error)
		assert.Equal(t, "release-model", channel.Models)
		require.True(t, db.Migrator().HasIndex(&User{}, "idx_users_username"))
		require.True(t, db.Migrator().HasIndex(&Token{}, "idx_tokens_key"))
		if os.Getenv("RT_TEST_UPGRADE_PRIOR") == "1" {
			config, err := ReadRealtimePricing(db, "user", user.Id)
			require.NoError(t, err)
			assert.EqualValues(t, 1, config.Revision)
			assert.Equal(t, "channels", config.Mode)
			assert.Empty(t, config.InactiveItems)
			assert.Equal(t, []RealtimePricingItem{
				{Model: "release-model", Ratio: "0.42", ChannelIDs: []int{channel.Id}},
			}, config.Items, "old rules are still enabled after adding the column")
			require.True(t, db.Migrator().HasIndex(&RealtimePricingRule{}, "realtime_rule_key"))
			require.True(t, db.Migrator().HasIndex(&RealtimePricingHistory{}, "realtime_history_key"))
			var history RealtimePricingHistory
			require.NoError(t, db.First(&history, "subject = ? AND subject_id = ? AND revision = ?", "user", user.Id, 1).Error)
			assert.Empty(t, history.Mode)
			var prior []RealtimePricingItem
			require.NoError(t, common.UnmarshalJsonStr(history.Snapshot, &prior))
			assert.Equal(t, config.Items, prior)
			history.ID = 0
			require.Error(t, db.Create(&history).Error, "history revisions remain unique")
			var rule RealtimePricingRule
			require.NoError(t, db.First(&rule, "subject = ? AND subject_id = ?", "user", user.Id).Error)
			rule.ID = 0
			require.Error(t, db.Create(&rule).Error, "model rules remain unique")
			snapshot, err := LoadPersonalPricing(user.Id, channel.Models)
			require.NoError(t, err)
			require.NotNil(t, snapshot)
			assert.EqualValues(t, 420000, snapshot.Channels[channel.Id].CustomerRatio)
			assert.Equal(t, "user", snapshot.Channels[channel.Id].Source)
			changed, err := SaveRealtimePricing(history.OperatorID, "user", user.Id, RealtimePricingInput{
				ExpectedRevision: 1, Mode: "discounts", Items: []RealtimePricingItem{{Scope: "model", Model: channel.Models, Ratio: "0.77"}},
			})
			require.NoError(t, err)
			assert.Equal(t, config.Items, changed.InactiveItems)
			restored, err := SaveRealtimePricing(history.OperatorID, "user", user.Id, RealtimePricingInput{
				ExpectedRevision: 2, Mode: "channels", Items: changed.InactiveItems,
			})
			require.NoError(t, err)
			assert.Equal(t, config.Items, restored.Items)
			return
		}
	}
	if os.Getenv("RT_TEST_PROCUREMENT_UPGRADE") == "1" {
		const table = "reseller_model_configs"
		require.NoError(t, db.Table(table).AutoMigrate(&procurementConfigBeforeExplicitRatio{}))
		legacy := []procurementConfigBeforeExplicitRatio{
			{UserID: 987, ModelKey: "model-digest", Model: "legacy", ChannelID: 1, Authorized: true, Ratio: ResellerRatioScale, Revision: 4},
			{UserID: 987, ModelKey: "model-digest", Model: "legacy", ChannelID: 2, Authorized: true, Ratio: 800000, Revision: 4},
		}
		require.NoError(t, db.Table(table).Create(&legacy).Error)
		for range 2 {
			require.NoError(t, migrateDB())
		}
		var rows []ResellerModelConfig
		require.NoError(t, db.Where("user_id = ?", 987).Order("channel_id").Find(&rows).Error)
		require.Len(t, rows, 2)
		assert.Nil(t, rows[0].ProcurementBaseRatioConfigured)
		assert.EqualValues(t, ResellerRatioScale, rows[0].Ratio)
		assert.EqualValues(t, 800000, rows[1].Ratio)
		assert.EqualValues(t, 4, rows[0].Revision)
		assert.Equal(t, map[int]bool{2: true}, configuredResellerChannels(rows, true)["legacy"])
		duplicate := rows[0]
		duplicate.ID = 0
		require.Error(t, db.Create(&duplicate).Error)
	}
	if os.Getenv("RT_TEST_UPGRADE_RELEASE") != "1" && os.Getenv("RT_TEST_PROCUREMENT_UPGRADE") != "1" {
		for range 2 {
			require.NoError(t, migrateDB())
		}
	}
	// Representative pre-feature schema/data, followed by additive migration twice.
	require.NoError(t, db.AutoMigrate(&User{}, &Organization{}, &OrganizationMember{}, &OrganizationDiscountSnapshot{}, &Channel{}, &ResellerConfigHead{}, &ResellerModelConfig{}, &ResellerConfigRevision{}, &ResellerIdentity{}, &ResellerAccount{}))
	root := User{Username: "rt-root", Role: common.RoleRootUser, Status: common.UserStatusEnabled, AffCode: "rt-root"}
	user := User{Username: "rt-user", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: "rt-user"}
	admin := User{Username: "rt-admin", Role: common.RoleAdminUser, Status: common.UserStatusEnabled, AffCode: "rt-admin"}
	for _, u := range []*User{&root, &user, &admin} {
		require.NoError(t, db.Create(u).Error)
	}
	channels := []Channel{{Name: "B", Models: "A,D", Status: common.ChannelStatusEnabled}, {Name: "C", Models: "A", Status: common.ChannelStatusEnabled}, {Name: "D", Models: "A", Status: common.ChannelStatusEnabled}}
	// Users upgraded from a release before reseller support have SQL NULL here.
	require.NoError(t, db.Model(&User{}).Where("id = ?", user.Id).Update("reseller_kind", nil).Error)
	require.NoError(t, db.Create(&channels).Error)
	for _, channel := range channels {
		channel.Group = "default"
		require.NoError(t, channel.AddAbilities(db))
	}
	for range 2 {
		require.NoError(t, migrateReseller(db))
	}
	_, err = SaveResellerConfig(root.Id, user.Id, true, ResellerConfigInput{Items: []ResellerConfigItem{{Model: "A", ChannelID: channels[0].Id, Ratio: "0.9"}, {Model: "D", ChannelID: channels[0].Id}}})
	require.NoError(t, err)
	legacyScope, err := LoadPersonalPricing(user.Id, "A@effort:high")
	require.NoError(t, err)
	require.True(t, legacyScope.RestrictsChannels())
	require.Len(t, legacyScope.Channels, 1)
	assert.EqualValues(t, 900000, legacyScope.Channels[channels[0].Id].CustomerRatio)
	legacyHistory, err := ReadPersonalRatioHistory(user.Id, 0)
	require.NoError(t, err)
	require.Len(t, legacyHistory, 1)
	require.NotEmpty(t, legacyHistory[0].Cursor)
	olderHistory, err := ReadPersonalRatioHistory(user.Id, 0, legacyHistory[0].Cursor)
	require.NoError(t, err)
	assert.Empty(t, olderHistory)
	for _, hard := range []bool{false, true} {
		retired := User{Username: fmt.Sprintf("retired-%v", hard), AffCode: fmt.Sprintf("retired-%v", hard), Role: common.RoleCommonUser, Status: common.UserStatusEnabled}
		require.NoError(t, db.Create(&retired).Error)
		_, err := SaveResellerConfig(root.Id, retired.Id, true, ResellerConfigInput{Items: []ResellerConfigItem{{Model: "A", ChannelID: channels[0].Id, Ratio: "0.123456"}}})
		require.NoError(t, err)
		query := db
		if hard {
			query = query.Unscoped()
		}
		require.NoError(t, query.Delete(&retired).Error)
	}
	org := Organization{Name: "rt-org", Status: OrganizationStatusEnabled}
	require.NoError(t, db.Create(&org).Error)
	require.NoError(t, db.Create(&OrganizationMember{OrganizationId: org.Id, UserId: user.Id, Role: OrganizationRoleMember}).Error)
	retiredDiscount := OrganizationDiscountSnapshot{OrganizationId: org.Id, ChannelDiscounts: "{broken"}
	require.NoError(t, db.Create(&retiredDiscount).Error)
	require.NoError(t, db.Model(&org).Update("current_discount_snapshot_id", retiredDiscount.Id).Error)
	agent, child := createPricingTestCustomer(t, db, "promo")
	procurement := ResellerConfigInput{Items: []ResellerConfigItem{
		{Model: "A", ChannelID: channels[0].Id, Authorized: true, Ratio: "0.8"},
		{Model: "A", ChannelID: channels[1].Id, Authorized: true, Ratio: "0.75"},
		{Model: "D", ChannelID: channels[0].Id, Authorized: true, Ratio: "2.123456"},
	}}
	_, err = SaveResellerConfig(root.Id, agent.Id, true, procurement)
	require.NoError(t, err)
	authorization := ResellerConfigInput{Items: []ResellerConfigItem{
		{Model: "A", ChannelID: channels[0].Id, Authorized: true, Ratio: "0.69"},
		{Model: "A", ChannelID: channels[1].Id, Authorized: true},
		{Model: "D", ChannelID: channels[0].Id, Authorized: true},
	}}
	var floor *ResellerPromotionFloorError
	_, err = SaveResellerConfig(agent.Id, child.Id, false, authorization)
	require.ErrorAs(t, err, &floor)
	assert.Equal(t, "0.7", floor.Minimum)
	authorization.Items[0].Ratio = "0.70"
	authorization.Items[2].Ratio = "1"
	authorization.Items[2].RatioConfigured = common.GetPointer(true)
	_, err = SaveResellerConfig(agent.Id, child.Id, false, authorization)
	require.ErrorAs(t, err, &floor)
	assert.Equal(t, "2.023456", floor.Minimum)
	authorization.Items[2].Ratio = ""
	authorization.Items[2].RatioConfigured = nil
	_, err = SaveResellerConfig(agent.Id, child.Id, false, authorization)
	require.NoError(t, err)
	legacy, err := LoadPersonalPricing(child.Id, "D")
	require.NoError(t, err)
	assert.EqualValues(t, 2123456, legacy.Channels[channels[0].Id].CustomerRatio)
	conflicts, err := MigrateRealtimePricing(root.Id, "freeze")
	require.NoError(t, err)
	assert.Empty(t, conflicts)
	_, err = SaveResellerConfig(root.Id, user.Id, true, ResellerConfigInput{ExpectedRevision: 1, Items: []ResellerConfigItem{{Model: "A", ChannelID: channels[0].Id, Ratio: "0.8"}}})
	require.ErrorIs(t, err, ErrResellerConflict)
	conflicts, err = MigrateRealtimePricing(root.Id, "activate")
	require.NoError(t, err)
	require.Empty(t, conflicts)
	t.Run("customer workspace saves model access and prices together", func(t *testing.T) {
		owner, customer := createPricingTestCustomer(t, db, "inline")
		ch := channels[0].Id
		grants := []ResellerConfigItem{
			{Model: "A", ChannelID: ch, Authorized: true, Ratio: "0.80"},
			{Model: "A", ChannelID: channels[1].Id, Authorized: true},
			{Model: "D", ChannelID: ch, Authorized: true, Ratio: "2.00"},
		}
		_, err := SaveResellerConfig(root.Id, owner.Id, true, ResellerConfigInput{Items: grants})
		require.NoError(t, err)
		candidates, err := ResellerAuthorizationCandidates(db, owner.Id, &ResellerConfigView{}, true)
		require.NoError(t, err)
		require.Len(t, candidates, 3)
		for _, candidate := range candidates {
			assert.Equal(t, candidate.ChannelID == channels[1].Id, candidate.OutsideProcurementScope)
		}
		input := ResellerConfigInput{
			Items: []ResellerConfigItem{
				{Model: "A", ChannelID: ch, Authorized: true},
				{Model: "D", ChannelID: ch, Authorized: true},
			},
			RealtimePricing: &RealtimePricingInput{Items: []RealtimePricingItem{
				{Model: "A", ChannelIDs: []int{ch}, Ratio: "0.70"},
				{Model: "D", ChannelIDs: []int{ch}, Ratio: "1.89"},
			}},
		}
		_, err = SaveResellerConfig(owner.Id, customer.Id, false, input)
		var belowFloor *ResellerPromotionFloorError
		require.ErrorAs(t, err, &belowFloor)
		assert.Equal(t, "1.9", belowFloor.Minimum)
		access, err := ReadResellerConfig(db, customer.Id)
		require.NoError(t, err)
		assert.Zero(t, access.Revision)
		assert.Empty(t, access.Items)
		rates, err := ReadRealtimePricing(db, "user", customer.Id)
		require.NoError(t, err)
		assert.Zero(t, rates.Revision)
		assert.Empty(t, rates.Items)

		input.RealtimePricing.Items[1].Ratio = "1.90"
		input.Items[1].Authorized = false
		_, err = SaveResellerConfig(owner.Id, customer.Id, false, input)
		require.ErrorIs(t, err, ErrResellerForbidden, "a new price scope requires customer access to that channel")
		input.Items[1].Authorized = true
		_, err = SaveResellerConfig(agent.Id, customer.Id, false, input)
		require.Error(t, err, "another agent cannot set this customer's price")
		saved, err := SaveResellerConfig(owner.Id, customer.Id, false, input)
		require.NoError(t, err)
		require.NotNil(t, saved.RealtimePricing)
		require.Len(t, saved.RealtimePricing.Items, 2)
		for _, expected := range []struct {
			model           string
			customer, agent int64
		}{{"A", 700000, 800000}, {"D", 1900000, 2000000}} {
			billing, err := LoadPersonalPricing(customer.Id, expected.model)
			require.NoError(t, err)
			price := billing.Channels[ch]
			assert.EqualValues(t, expected.customer, price.CustomerRatio)
			assert.EqualValues(t, expected.agent, price.AgentRatio)
		}

		input.ExpectedRevision = saved.Revision
		input.Items = input.Items[:1]
		input.RealtimePricing.Items = nil
		_, err = SaveResellerConfig(owner.Id, customer.Id, false, input)
		require.ErrorIs(t, err, ErrResellerRevisionConflict, "a stale price revision rolls back the authorization edit")
		access, err = ReadResellerConfig(db, customer.Id)
		require.NoError(t, err)
		assert.Equal(t, saved.Revision, access.Revision)
		assert.Len(t, access.Items, 2)
		input.RealtimePricing.ExpectedRevision = saved.RealtimePricing.Revision
		saved, err = SaveResellerConfig(owner.Id, customer.Id, false, input)
		require.NoError(t, err)
		inherited, err := LoadPersonalPricing(customer.Id, "A")
		require.NoError(t, err)
		assert.EqualValues(t, 800000, inherited.Channels[ch].CustomerRatio)
		input.ExpectedRevision = saved.Revision
		input.RealtimePricing.ExpectedRevision = saved.RealtimePricing.Revision
		input.Items = append(input.Items, ResellerConfigItem{Model: "D", ChannelID: ch, Authorized: true})
		access, err = SaveResellerConfig(owner.Id, customer.Id, false, input)
		require.NoError(t, err)
		assert.Equal(t, saved.RealtimePricing.Revision, access.RealtimePricing.Revision, "an access-only edit preserves the pricing revision")
	})
	t.Run("customer promotions keep procurement independent", func(t *testing.T) {
		cfg, err := ReadRealtimePricing(db, "user", child.Id)
		require.NoError(t, err)
		require.Len(t, cfg.Items, 1)
		draft := RealtimePricingInput{ExpectedRevision: cfg.Revision, Items: cfg.Items}
		draft.Items[0].ChannelIDs = []int{channels[0].Id, channels[1].Id}
		draft.Items[0].Ratio = "0.69"
		for _, disabled := range []bool{true, false} {
			draft.Items[0].Disabled = disabled
			_, err = SaveRealtimePricing(agent.Id, "user", child.Id, draft)
			require.ErrorAs(t, err, &floor)
			assert.Equal(t, "A", floor.Model)
			assert.Equal(t, "0.7", floor.Minimum)
		}
		draft.Items[0].Ratio = "0.70"
		cfg, err = SaveRealtimePricing(agent.Id, "user", child.Id, draft)
		require.NoError(t, err)
		promotion, err := LoadPersonalPricing(child.Id, "A")
		require.NoError(t, err)
		price := promotion.Channels[channels[0].Id]
		assert.EqualValues(t, 700000, price.CustomerRatio)
		assert.EqualValues(t, 800000, price.AgentRatio)
		procurement.ExpectedRevision = 1
		procurement.Items[1].Ratio = "2.000001"
		_, err = SaveResellerConfig(root.Id, agent.Id, true, procurement)
		require.NoError(t, err)
		live, err := LoadPersonalPricing(child.Id, "A")
		require.NoError(t, err)
		for _, ch := range draft.Items[0].ChannelIDs {
			assert.EqualValues(t, 1910000, live.Channels[ch].CustomerRatio)
			assert.EqualValues(t, 700000, promotion.Channels[ch].CustomerRatio, "existing requests keep their price")
		}
		preview, err := PreviewRealtimePricing(agent.Id, "user", child.Id, cfg.Items, nil)
		require.NoError(t, err)
		require.Len(t, preview.Rows, 3)
		for _, row := range preview.Rows {
			if row.Model == "D" {
				assert.Equal(t, "2.123456", row.Ratio)
			} else {
				assert.Equal(t, "1.91", row.Ratio)
			}
		}
		draft.ExpectedRevision = cfg.Revision
		draft.Items[0].Disabled = true
		cfg, err = SaveRealtimePricing(agent.Id, "user", child.Id, draft)
		require.NoError(t, err, "disabling a stale promotion restores procurement pricing")
		draft.ExpectedRevision = cfg.Revision
		draft.Items[0].Disabled = false
		_, err = SaveRealtimePricing(agent.Id, "user", child.Id, draft)
		require.ErrorAs(t, err, &floor)
		assert.Equal(t, "1.91", floor.Minimum)
		_, err = SaveRealtimePricing(agent.Id, "user", child.Id, RealtimePricingInput{ExpectedRevision: cfg.Revision})
		require.NoError(t, err)
		inherited, err := LoadPersonalPricing(child.Id, "A")
		require.NoError(t, err)
		assert.EqualValues(t, 800000, inherited.Channels[channels[0].Id].CustomerRatio)
		exact := inherited.Channels[channels[1].Id]
		assert.EqualValues(t, 2000001, exact.CustomerRatio)
		amount, clamp, err := RealtimeCustomerQuota(1000000, exact.CustomerRatio, exact.PricingVersion)
		require.NoError(t, err)
		require.Nil(t, clamp)
		assert.Equal(t, 2000001, amount)
	})
	config, err := ReadRealtimePricing(db, "user", user.Id)
	require.NoError(t, err)
	require.Len(t, config.Items, 1)
	var duplicate RealtimePricingRule
	require.NoError(t, db.Where("subject = ? AND subject_id = ?", "user", user.Id).First(&duplicate).Error)
	duplicate.ID = 0
	require.Error(t, db.Create(&duplicate).Error, "the database itself enforces one rule per subject and model")
	assert.Equal(t, "0.9", config.Items[0].Ratio)
	_, err = SaveResellerConfig(root.Id, user.Id, true, ResellerConfigInput{ExpectedRevision: 1, Items: []ResellerConfigItem{}})
	require.ErrorIs(t, err, ErrResellerConflict, "legacy consumer deletion must not report success after cutover")

	_, err = SaveRealtimePricing(admin.Id, "organization", org.Id, RealtimePricingInput{})
	require.ErrorIs(t, err, ErrResellerForbidden)
	_, err = SaveRealtimePricing(root.Id, "organization", org.Id, RealtimePricingInput{Items: []RealtimePricingItem{{Model: "A", Ratio: "0.8", ChannelIDs: []int{channels[0].Id, channels[1].Id}}}})
	require.NoError(t, err)
	t.Run("pricing permissions preserve customer ownership", func(t *testing.T) {
		require.ErrorIs(t, AuthorizeRealtimePricing(db, user.Id, "organization", org.Id), ErrResellerForbidden)
		agent, child := createPricingTestCustomer(t, db, "rt")
		_, err := SaveResellerConfig(root.Id, agent.Id, true, ResellerConfigInput{Items: []ResellerConfigItem{
			{Model: "A", ChannelID: channels[0].Id, Authorized: true, Ratio: "0.8"},
			{Model: "A", ChannelID: channels[1].Id, Authorized: true},
			{Model: "D", ChannelID: channels[0].Id, Authorized: true},
		}})
		require.NoError(t, err)
		_, err = SaveResellerConfig(agent.Id, child.Id, false, ResellerConfigInput{Items: []ResellerConfigItem{
			{Model: "A", ChannelID: channels[0].Id, Authorized: true},
			{Model: "A", ChannelID: channels[1].Id, Authorized: true},
			{Model: "D", ChannelID: channels[0].Id, Authorized: true},
		}})
		require.NoError(t, err, "authorization remains independently editable after cutover")
		require.ErrorIs(t, AuthorizeRealtimePricing(db, root.Id, "user", child.Id), ErrResellerForbidden)
		require.ErrorIs(t, AuthorizeRealtimePricing(db, admin.Id, "user", child.Id), ErrResellerForbidden)
		require.NoError(t, AuthorizeRealtimePricing(db, agent.Id, "user", child.Id))
		require.Error(t, AuthorizeRealtimePricing(db, agent.Id, "user", user.Id))
		undiscounted, err := LoadPersonalPricing(child.Id, "D")
		require.NoError(t, err)
		require.Len(t, undiscounted.Channels, 1)
		assert.EqualValues(t, ResellerRatioScale, undiscounted.Channels[channels[0].Id].CustomerRatio)
		impact, err := PreviewResellerConfig(root.Id, agent.Id, ResellerConfigInput{
			ExpectedRevision: 1,
			Items: []ResellerConfigItem{
				{Model: "A", ChannelID: channels[0].Id, Authorized: true, Ratio: "1.0"},
				{Model: "A", ChannelID: channels[1].Id, Authorized: true},
				{Model: "D", ChannelID: channels[0].Id, Authorized: true},
			},
		})
		require.NoError(t, err)
		assert.EqualValues(t, 1, impact.AffectedCustomers, "removing the procurement scope restores a customer's channel")
		adjusted, err := LoadPersonalPricing(child.Id, "A")
		require.NoError(t, err)
		require.Len(t, adjusted.Channels, 1)
		assert.EqualValues(t, 800000, adjusted.Channels[channels[0].Id].AgentRatio)

		agentConfig, err := ReadResellerConfig(db, agent.Id)
		require.NoError(t, err)
		agentConfig.Items[0].Ratio = "1"
		agentConfig.Items[0].RatioConfigured = common.GetPointer(true)
		agentConfig, err = SaveResellerConfig(root.Id, agent.Id, true, ResellerConfigInput{ExpectedRevision: agentConfig.Revision, Items: agentConfig.Items})
		require.NoError(t, err)
		require.NotNil(t, agentConfig.Items[0].RatioConfigured)
		assert.True(t, *agentConfig.Items[0].RatioConfigured)
		explicit, err := LoadPersonalPricing(child.Id, "A")
		require.NoError(t, err)
		require.Len(t, explicit.Channels, 1)
		assert.EqualValues(t, ResellerRatioScale, explicit.Channels[channels[0].Id].AgentRatio)

		agentConfig.Items[0].Authorized = false
		revocation := ResellerConfigInput{ExpectedRevision: agentConfig.Revision, Items: agentConfig.Items}
		impact, err = PreviewResellerConfig(root.Id, agent.Id, revocation)
		require.NoError(t, err)
		assert.Equal(t, 1, impact.NewlyBlockedCustomers)
		agentConfig, err = SaveResellerConfig(root.Id, agent.Id, true, revocation)
		require.NoError(t, err)
		revoked, err := LoadPersonalPricing(child.Id, "A")
		require.NoError(t, err)
		assert.Empty(t, revoked.Channels, "revoking the scoped grant cannot reopen a default channel")
		agentConfig.Items[0].Authorized = true
		agentConfig, err = SaveResellerConfig(root.Id, agent.Id, true, ResellerConfigInput{ExpectedRevision: agentConfig.Revision, Items: agentConfig.Items})
		require.NoError(t, err)

		// Older clients may round-trip a displayed 1 without the new marker.
		agentConfig.Items[0].RatioConfigured = nil
		agentConfig, err = SaveResellerConfig(root.Id, agent.Id, true, ResellerConfigInput{ExpectedRevision: agentConfig.Revision, Items: agentConfig.Items})
		require.NoError(t, err)
		require.NotNil(t, agentConfig.Items[0].RatioConfigured)
		assert.True(t, *agentConfig.Items[0].RatioConfigured)

		agentConfig.Items[0].RatioConfigured = common.GetPointer(false)
		cleared := ResellerConfigInput{ExpectedRevision: agentConfig.Revision, Items: agentConfig.Items}
		impact, err = PreviewResellerConfig(root.Id, agent.Id, cleared)
		require.NoError(t, err)
		assert.EqualValues(t, 1, impact.AffectedCustomers)
		agentConfig, err = SaveResellerConfig(root.Id, agent.Id, true, cleared)
		require.NoError(t, err)
		assert.Nil(t, agentConfig.Items[0].RatioConfigured)
		defaultScope, err := LoadPersonalPricing(child.Id, "A")
		require.NoError(t, err)
		assert.Len(t, defaultScope.Channels, 2)
		changes, err := ReadResellerConfigChanges(root.Id, agent.Id, 0)
		require.NoError(t, err)
		require.Len(t, changes.Items[0].Changes, 1)
		assert.True(t, changes.Items[0].Changes[0].Before.RatioConfigured)
		assert.False(t, changes.Items[0].Changes[0].After.RatioConfigured)

		agentConfig.Items[0].Ratio = "0.8"
		_, err = SaveResellerConfig(root.Id, agent.Id, true, ResellerConfigInput{ExpectedRevision: agentConfig.Revision, Items: agentConfig.Items})
		require.NoError(t, err)

		nonoverlapping := RealtimePricingItem{Model: "A", Ratio: "1", ChannelIDs: []int{channels[1].Id}}
		config, err := SaveRealtimePricing(agent.Id, "user", child.Id, RealtimePricingInput{Items: []RealtimePricingItem{nonoverlapping}})
		require.NoError(t, err)
		blocked, err := LoadPersonalPricing(child.Id, "A")
		require.NoError(t, err)
		assert.True(t, blocked.RestrictsChannels())
		assert.Empty(t, blocked.Channels)
		preview, err := PreviewRealtimePricing(agent.Id, "user", child.Id, []RealtimePricingItem{nonoverlapping}, nil)
		require.NoError(t, err)
		assert.Contains(t, preview.UnavailableModels, "A")
		for _, row := range preview.Rows {
			assert.NotEqual(t, "A", row.Model)
		}

		_, err = SaveRealtimePricing(agent.Id, "user", child.Id, RealtimePricingInput{ExpectedRevision: config.Revision, Items: []RealtimePricingItem{{Model: "A", Ratio: "5", ChannelIDs: []int{channels[0].Id}}}})
		require.NoError(t, err)
		adjusted, err = LoadPersonalPricing(child.Id, "A")
		require.NoError(t, err)
		require.Len(t, adjusted.Channels, 1)
		assert.EqualValues(t, 800000, adjusted.Channels[channels[0].Id].AgentRatio)
		assert.EqualValues(t, 5000000, adjusted.Channels[channels[0].Id].CustomerRatio)

		retired := Channel{Name: "retired", Models: "D", Group: "default", Status: common.ChannelStatusEnabled}
		require.NoError(t, db.Create(&retired).Error)
		require.NoError(t, retired.AddAbilities(db))
		agentConfig, err = ReadResellerConfig(db, agent.Id)
		require.NoError(t, err)
		agentConfig.Items = append(agentConfig.Items, ResellerConfigItem{
			Model: "D", ChannelID: retired.Id, Authorized: true, Ratio: "1", RatioConfigured: common.GetPointer(true),
		})
		agentConfig, err = SaveResellerConfig(root.Id, agent.Id, true, ResellerConfigInput{ExpectedRevision: agentConfig.Revision, Items: agentConfig.Items})
		require.NoError(t, err)
		require.NoError(t, retired.Delete())
		agentConfig.Items[len(agentConfig.Items)-1].RatioConfigured = common.GetPointer(false)
		_, err = SaveResellerConfig(root.Id, agent.Id, true, ResellerConfigInput{ExpectedRevision: agentConfig.Revision, Items: agentConfig.Items})
		require.NoError(t, err, "clearing the deleted channel's rate is a supported recovery")
		recovered, err := LoadPersonalPricing(child.Id, "D")
		require.NoError(t, err)
		require.Contains(t, recovered.Channels, channels[0].Id)
	})
	snapshot, err := LoadPersonalPricing(user.Id, "A")
	require.NoError(t, err)
	require.NotNil(t, snapshot.Realtime)
	assert.EqualValues(t, 900000, snapshot.Channels[channels[0].Id].CustomerRatio)
	assert.Equal(t, "user", snapshot.Channels[channels[0].Id].Source)
	assert.True(t, snapshot.RestrictsChannels())
	assert.NotContains(t, snapshot.Channels, channels[1].Id, "the member rule overrides the entire organization rule")
	assert.NotContains(t, snapshot.Channels, channels[2].Id)
	withModifier, err := LoadPersonalPricing(user.Id, "A@effort:high")
	require.NoError(t, err)
	require.True(t, withModifier.RestrictsChannels())
	assert.Equal(t, snapshot.Channels, withModifier.Channels)
	unrestricted, err := LoadPersonalPricing(user.Id, "D")
	require.NoError(t, err)
	assert.False(t, unrestricted.RestrictsChannels())
	visible, err := FilterModelsByPricingScope(user.Id, []string{"A", "D"}, []string{"default"})
	require.NoError(t, err)
	assert.Equal(t, []string{"A", "D"}, visible)
	require.NoError(t, db.Model(&Channel{}).Where("id = ?", channels[0].Id).Update("status", common.ChannelStatusManuallyDisabled).Error)
	visible, err = FilterModelsByPricingScope(user.Id, []string{"A", "D"}, []string{"default"})
	require.NoError(t, err)
	assert.Equal(t, []string{"D"}, visible)
	require.NoError(t, db.Model(&Channel{}).Where("id = ?", channels[0].Id).Update("status", common.ChannelStatusEnabled).Error)

	config, err = SaveRealtimePricing(root.Id, "user", user.Id, RealtimePricingInput{ExpectedRevision: 1, Items: []RealtimePricingItem{{Model: "A", Ratio: "1", ChannelIDs: []int{channels[1].Id}}}})
	require.NoError(t, err)
	snapshot, err = LoadPersonalPricing(user.Id, "A")
	require.NoError(t, err)
	assert.EqualValues(t, 1000000, snapshot.Channels[channels[1].Id].CustomerRatio)
	assert.Equal(t, "user", snapshot.Channels[channels[1].Id].Source)
	assert.True(t, snapshot.RestrictsChannels())
	assert.Len(t, snapshot.Channels, 1)
	_, err = SaveRealtimePricing(root.Id, "user", user.Id, RealtimePricingInput{ExpectedRevision: 1, Items: []RealtimePricingItem{{Model: "D", Ratio: "0.5", ChannelIDs: []int{channels[0].Id}}}})
	require.ErrorIs(t, err, ErrResellerRevisionConflict)
	_, err = SaveRealtimePricing(root.Id, "user", user.Id, RealtimePricingInput{ExpectedRevision: config.Revision, Items: []RealtimePricingItem{{Model: "A", Ratio: "0.8", ChannelIDs: []int{channels[0].Id}}, {Model: "A", Ratio: "0.9", ChannelIDs: []int{channels[1].Id}}}})
	require.ErrorIs(t, err, ErrResellerInvalid)
	config, err = SaveRealtimePricing(root.Id, "user", user.Id, RealtimePricingInput{ExpectedRevision: config.Revision, Items: []RealtimePricingItem{}})
	require.NoError(t, err)
	assert.EqualValues(t, 3, config.Revision)
	snapshot, err = LoadPersonalPricing(user.Id, "A")
	require.NoError(t, err)
	assert.Equal(t, "organization", snapshot.Channels[channels[1].Id].Source)
	assert.True(t, snapshot.RestrictsChannels())
	assert.Len(t, snapshot.Channels, 2)
	_, err = SaveRealtimePricing(root.Id, "user", user.Id, RealtimePricingInput{ExpectedRevision: 2, Items: []RealtimePricingItem{{Model: "A", Ratio: "5", ChannelIDs: []int{channels[0].Id}}}})
	require.ErrorIs(t, err, ErrResellerRevisionConflict)
	config, err = SaveRealtimePricing(root.Id, "user", user.Id, RealtimePricingInput{ExpectedRevision: 3, Items: []RealtimePricingItem{{Model: "A", Ratio: "5", ChannelIDs: []int{channels[0].Id}}}})
	require.NoError(t, err)
	before := *snapshot
	snapshot, err = LoadPersonalPricing(user.Id, "A")
	require.NoError(t, err)
	assert.EqualValues(t, 5000000, snapshot.Channels[channels[0].Id].CustomerRatio)
	assert.EqualValues(t, 800000, before.Channels[channels[0].Id].CustomerRatio, "existing request keeps frozen facts")
	preview, err := PreviewRealtimePricing(root.Id, "organization", org.Id, []RealtimePricingItem{{Model: "A", Ratio: "0.7", ChannelIDs: []int{channels[0].Id, channels[1].Id}}}, nil)
	require.NoError(t, err)
	assert.ElementsMatch(t, []RealtimePricingPreviewRow{
		{Model: "A", ChannelID: channels[0].Id, Ratio: "0.7", Source: "organization"},
		{Model: "A", ChannelID: channels[1].Id, Ratio: "0.7", Source: "organization"},
	}, preview.Rows)

	require.NoError(t, db.Create(&Ability{
		Group: "partner", Model: "A", ChannelId: channels[1].Id, Enabled: true,
	}).Error)
	preview, err = PreviewRealtimePricing(root.Id, "organization", org.Id, []RealtimePricingItem{
		{Model: "A", Ratio: "0.7", ChannelIDs: []int{channels[0].Id}},
	}, nil)
	require.NoError(t, err)
	assert.Empty(t, preview.UnavailableModels)
	assert.Equal(t, []RealtimePricingGroupStatus{
		{Model: "A", Group: "default", Available: true},
		{Model: "A", Group: "partner"},
	}, preview.GroupStatus)

	disabled := config.Items[0]
	disabled.Disabled = true
	_, err = SaveRealtimePricing(root.Id, "organization", org.Id, RealtimePricingInput{
		ExpectedRevision: 1,
		Items:            []RealtimePricingItem{disabled},
	})
	require.ErrorIs(t, err, ErrResellerInvalid)
	preview, err = PreviewRealtimePricing(root.Id, "user", user.Id, []RealtimePricingItem{disabled}, nil)
	require.NoError(t, err)
	assert.Contains(t, preview.Rows, RealtimePricingPreviewRow{Model: "A", ChannelID: channels[0].Id, Ratio: "0.8", Source: "organization"})
	current, err := LoadPersonalPricing(user.Id, "A")
	require.NoError(t, err)
	assert.EqualValues(t, 5000000, current.Channels[channels[0].Id].CustomerRatio, "draft does not affect actual billing")

	config, err = SaveRealtimePricing(root.Id, "user", user.Id, RealtimePricingInput{
		ExpectedRevision: config.Revision,
		Items:            []RealtimePricingItem{disabled},
	})
	require.NoError(t, err)
	stored, err := ReadRealtimePricing(db, "user", user.Id)
	require.NoError(t, err)
	assert.Equal(t, []RealtimePricingItem{disabled}, stored.Items)
	current, err = LoadPersonalPricing(user.Id, "A")
	require.NoError(t, err)
	assert.EqualValues(t, 800000, current.Channels[channels[0].Id].CustomerRatio)
	assert.Equal(t, "organization", current.Channels[channels[0].Id].Source)
	assert.EqualValues(t, 5000000, snapshot.Channels[channels[0].Id].CustomerRatio, "in-flight requests keep the enabled ratio")

	reenabled := stored.Items[0]
	reenabled.Disabled = false
	config, err = SaveRealtimePricing(root.Id, "user", user.Id, RealtimePricingInput{
		ExpectedRevision: config.Revision,
		Items:            []RealtimePricingItem{reenabled},
	})
	require.NoError(t, err)
	current, err = LoadPersonalPricing(user.Id, "A")
	require.NoError(t, err)
	assert.EqualValues(t, 5000000, current.Channels[channels[0].Id].CustomerRatio)
	assert.Equal(t, "user", current.Channels[channels[0].Id].Source)
	for _, value := range []string{"0", "-1", "5.01", "0.001", "NaN", "1e0", " 1"} {
		t.Run("invalid "+value, func(t *testing.T) {
			_, err := ParseRealtimePricingRatio(value)
			require.ErrorIs(t, err, ErrResellerInvalid)
		})
	}
	for _, value := range []string{"0.01", "1", "5", "5.00"} {
		_, err := ParseRealtimePricingRatio(value)
		require.NoError(t, err)
	}
	quota, clamp, err := RealtimeCustomerQuota(100, 5000000, RealtimePricingVersion)
	require.NoError(t, err)
	require.Nil(t, clamp)
	assert.Equal(t, 500, quota)
	_, _, err = RealtimeCustomerQuota(100, 5000000, 0)
	require.Error(t, err, "legacy validation is unchanged")
	for range 2 {
		require.NoError(t, migrateReseller(db))
	}
	var heads int64
	require.NoError(t, db.Model(&RealtimePricingHead{}).Where("subject = ? AND subject_id = ?", "user", user.Id).Count(&heads).Error)
	assert.EqualValues(t, 1, heads)
	// Two clients saving different models with one subject revision cannot lose
	// each other's changes: exactly one commit and one explicit conflict.
	results := make(chan error, 2)
	for _, name := range []string{"A", "D"} {
		go func() {
			_, err := SaveRealtimePricing(root.Id, "user", user.Id, RealtimePricingInput{ExpectedRevision: config.Revision, Items: []RealtimePricingItem{{Model: name, Ratio: "0.7", ChannelIDs: []int{channels[0].Id}}}})
			results <- err
		}()
	}
	success, conflict := 0, 0
	for range 2 {
		err := <-results
		if err == nil {
			success++
		} else {
			require.True(t, errors.Is(err, ErrResellerRevisionConflict), err)
			conflict++
		}
	}
	assert.Equal(t, 1, success)
	assert.Equal(t, 1, conflict)
	history, err := ReadPersonalRatioHistory(user.Id, 0)
	require.NoError(t, err)
	require.NotEmpty(t, history)
	assert.Equal(t, RealtimePricingVersion, history[0].PricingVersion)
	t.Run("history crosses the migration boundary without losing revisions", func(t *testing.T) {
		require.NoError(t, db.Where("user_id = ?", user.Id).Delete(&ResellerConfigRevision{}).Error)
		require.NoError(t, db.Where("subject = ? AND subject_id = ?", "user", user.Id).Delete(&RealtimePricingHistory{}).Error)
		for i := range 60 {
			require.NoError(t, db.Create(&ResellerConfigRevision{UserID: user.Id, Revision: int64(i + 1), Snapshot: "[]", CreatedAt: 1000}).Error)
			require.NoError(t, db.Create(&RealtimePricingHistory{Subject: "user", SubjectID: user.Id, Revision: int64(i + 1), Snapshot: "[]", CreatedAt: 2000}).Error)
		}
		cursor := ""
		seen := map[string]bool{}
		for {
			page, err := ReadPersonalRatioHistory(user.Id, 0, cursor)
			require.NoError(t, err)
			for _, entry := range page {
				key := fmt.Sprintf("%d:%d", entry.PricingVersion, entry.Revision)
				require.False(t, seen[key], "history cannot repeat an entry")
				seen[key] = true
			}
			if len(page) < 50 {
				break
			}
			cursor = page[len(page)-1].Cursor
		}
		assert.Len(t, seen, 120)
		_, err := ReadPersonalRatioHistory(user.Id, 51)
		require.ErrorIs(t, err, ErrResellerInvalid)
		_, err = ReadPersonalRatioHistory(user.Id, 0, "bad-cursor")
		require.ErrorIs(t, err, ErrResellerInvalid)
	})
	t.Run("derived Seedance grants and rates follow the published channel model", func(t *testing.T) {
		const base = "regional-video"
		const enhanced = base + "-enhance"
		channel := Channel{
			Name: "Overseas video", Type: constant.ChannelTypeDoubaoVideo, Models: base + ",literal-enhance",
			Group: "default,vip", Status: common.ChannelStatusEnabled,
			Setting:      common.GetPointer(`{"video_enhance":{"enabled":true,"supplier":"byteplus"}}`),
			ModelMapping: common.GetPointer(`{"regional-video":"vendor-seedance-2.5"}`),
		}
		require.NoError(t, db.Create(&channel).Error)
		require.NoError(t, channel.AddAbilities(db))
		owner, customer := createPricingTestCustomer(t, db, "derived")
		candidates, err := ResellerAuthorizationCandidates(db, 0, &ResellerConfigView{}, true)
		require.NoError(t, err)
		var bindings []string
		for _, row := range candidates {
			if row.ChannelID != channel.Id {
				continue
			}
			bindings = append(bindings, row.Model)
			if row.Model == enhanced {
				assert.Equal(t, base, row.RequiredBaseModel)
			} else {
				assert.Empty(t, row.RequiredBaseModel)
			}
		}
		require.ElementsMatch(t, []string{base, enhanced, "literal-enhance"}, bindings)

		grant := ResellerConfigItem{Model: enhanced, ChannelID: channel.Id, Authorized: true, Ratio: "0.9", RequiredBaseModel: "client-value"}
		parent, err := SaveResellerConfig(root.Id, owner.Id, true, ResellerConfigInput{Items: []ResellerConfigItem{grant}})
		require.NoError(t, err)
		assert.Empty(t, parent.Items[0].RequiredBaseModel)
		var revision ResellerConfigRevision
		require.NoError(t, db.First(&revision, "user_id = ? AND revision = ?", owner.Id, parent.Revision).Error)
		assert.NotContains(t, revision.Snapshot, "required_base_model")
		account, err := ReadResellerOwnAccount(owner.Id)
		require.NoError(t, err)
		require.Len(t, account.ProcurementRatios, 1)
		assert.Equal(t, enhanced, account.ProcurementRatios[0].Model)
		candidates, err = ResellerAuthorizationCandidates(db, owner.Id, &ResellerConfigView{}, true)
		require.NoError(t, err)
		require.Len(t, candidates, 1)
		assert.Equal(t, base, candidates[0].RequiredBaseModel)
		assert.Equal(t, enhanced, candidates[0].Model)

		grant.Ratio = ""
		rate := RealtimePricingItem{Model: enhanced, Ratio: "0.85", ChannelIDs: []int{channel.Id}}
		child, err := SaveResellerConfig(owner.Id, customer.Id, false, ResellerConfigInput{
			Items: []ResellerConfigItem{grant}, RealtimePricing: &RealtimePricingInput{Items: []RealtimePricingItem{rate}},
		})
		require.NoError(t, err)
		_, err = ResellerAuthorizationCandidates(db, owner.Id, child, true)
		require.NoError(t, err)
		assert.Equal(t, base, child.Items[0].RequiredBaseModel)
		pricing, err := LoadPersonalDisplayPricings(customer.Id, []string{enhanced})
		require.NoError(t, err)
		assert.EqualValues(t, 900000, pricing[enhanced].Channels[channel.Id].AgentRatio)
		assert.EqualValues(t, 850000, pricing[enhanced].Channels[channel.Id].CustomerRatio)
		request, err := LoadPersonalPricing(customer.Id, enhanced)
		require.NoError(t, err)
		assert.True(t, request.RestrictsChannels())
		assert.Empty(t, request.Channels, "an enhanced grant alone does not supply the source generation")
		preview, err := PreviewRealtimePricing(owner.Id, "user", customer.Id, []RealtimePricingItem{rate}, nil)
		require.NoError(t, err)
		require.Len(t, preview.Rows, 1)
		assert.Equal(t, enhanced, preview.Rows[0].Model)
		assert.Equal(t, "0.85", preview.Rows[0].Ratio)
		assert.False(t, preview.Rows[0].Unavailable)

		backup := Channel{Name: "Other video", Type: channel.Type, Models: base, Group: "default", Status: common.ChannelStatusEnabled, Setting: channel.Setting, ModelMapping: channel.ModelMapping}
		require.NoError(t, db.Create(&backup).Error)
		require.NoError(t, backup.AddAbilities(db))
		source := ResellerConfigItem{Model: base, ChannelID: channel.Id, Authorized: true}
		backupGrant := ResellerConfigItem{Model: enhanced, ChannelID: backup.Id, Authorized: true}
		literal := ResellerConfigItem{Model: "literal-enhance", ChannelID: channel.Id, Authorized: true}
		_, err = SaveResellerConfig(root.Id, owner.Id, true, ResellerConfigInput{ExpectedRevision: parent.Revision, Items: []ResellerConfigItem{source, grant, backupGrant, literal}})
		require.NoError(t, err)
		rate.Ratio = "1"
		rate.ChannelIDs = []int{channel.Id, backup.Id}
		child, err = SaveResellerConfig(owner.Id, customer.Id, false, ResellerConfigInput{
			ExpectedRevision: child.Revision, Items: []ResellerConfigItem{grant, source, backupGrant, literal},
			RealtimePricing: &RealtimePricingInput{ExpectedRevision: child.RealtimePricing.Revision, Items: []RealtimePricingItem{rate}},
		})
		require.NoError(t, err)
		pricing, err = LoadPersonalDisplayPricings(customer.Id, []string{enhanced})
		require.NoError(t, err)
		assert.Len(t, pricing[enhanced].Channels, 2)
		request, err = LoadPersonalPricing(customer.Id, enhanced)
		require.NoError(t, err)
		require.Len(t, request.Channels, 1)
		assert.Contains(t, request.Channels, channel.Id)
		ordinary, err := LoadPersonalPricing(customer.Id, literal.Model)
		require.NoError(t, err)
		assert.Contains(t, ordinary.Channels, channel.Id, "a literal upstream model with the suffix needs only its own grant")

		channel.Setting = nil
		require.NoError(t, db.Model(&channel).Update("setting", nil).Error)
		require.NoError(t, channel.UpdateAbilities(db))
		candidates, err = ResellerAuthorizationCandidates(db, owner.Id, child, true)
		require.NoError(t, err)
		for _, row := range candidates {
			assert.False(t, row.Model == enhanced && row.ChannelID == channel.Id)
		}
		assert.Empty(t, child.Items[0].RequiredBaseModel)
		request, err = LoadPersonalPricing(customer.Id, enhanced)
		require.NoError(t, err)
		assert.Empty(t, request.Channels, "a retired enhancement cannot be selected using its saved grant")
		grant.Authorized = false
		_, err = SaveResellerConfig(owner.Id, customer.Id, false, ResellerConfigInput{ExpectedRevision: child.Revision, Items: []ResellerConfigItem{grant}})
		require.NoError(t, err)
		grant.Authorized = true
		_, err = SaveResellerConfig(owner.Id, customer.Id, false, ResellerConfigInput{ExpectedRevision: child.Revision + 1, Items: []ResellerConfigItem{grant}})
		assert.ErrorIs(t, err, ErrResellerInvalid)
	})
	t.Run("model discounts follow new releases without changing eligible channels", func(t *testing.T) {
		member := User{Username: "rt-family", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: "rt-family"}
		group := Organization{Name: "rt-family", Status: OrganizationStatusEnabled}
		require.NoError(t, db.Create(&member).Error)
		require.NoError(t, db.Create(&group).Error)
		require.NoError(t, db.Create(&OrganizationMember{OrganizationId: group.Id, UserId: member.Id, Role: OrganizationRoleMember}).Error)
		first := Channel{Name: "first", Models: "gpt-5,chatgpt-4o-latest,custom-gpt,other", Group: "default", Status: common.ChannelStatusEnabled}
		require.NoError(t, db.Create(&first).Error)
		require.NoError(t, first.AddAbilities(db))
		legacy := []RealtimePricingItem{{Model: "gpt-5", Ratio: "0.95", ChannelIDs: []int{first.Id}}}
		_, err := SaveRealtimePricing(root.Id, "organization", group.Id, RealtimePricingInput{Items: legacy})
		require.NoError(t, err)
		discounts := RealtimePricingInput{Mode: "discounts", ExpectedRevision: 1, Items: []RealtimePricingItem{
			{Scope: "family", Model: "gpt", Ratio: "0.8"},
			{Scope: "model", Model: "other", Ratio: "0.7"},
		}}
		saved, err := SaveRealtimePricing(root.Id, "organization", group.Id, discounts)
		require.NoError(t, err)
		assert.Equal(t, legacy, saved.InactiveItems)
		next := Channel{Name: "added later", Models: "gpt-5,openai/GPT-6,gpt-image-3,other", Group: "default", Status: common.ChannelStatusEnabled}
		require.NoError(t, db.Create(&next).Error)
		require.NoError(t, next.AddAbilities(db))
		for _, name := range []string{"gpt-5", "openai/GPT-6@effort:high", "gpt-image-3", "chatgpt-4o-latest"} {
			price, err := LoadPersonalPricing(member.Id, name)
			require.NoError(t, err)
			assert.False(t, price.RestrictsChannels())
			for _, channelID := range []int{first.Id, next.Id} {
				row, ok := price.PriceForChannel(channelID)
				require.True(t, ok, name)
				assert.EqualValues(t, 800000, row.CustomerRatio, name)
				assert.Equal(t, "organization", row.Source)
				assert.EqualValues(t, 2, row.Revision)
			}
		}
		preview, err := PreviewRealtimePricingDraft(root.Id, "organization", group.Id, discounts, nil)
		require.NoError(t, err)
		assert.Empty(t, preview.UnavailableModels)
		assert.Len(t, preview.Rows, 7)
		assert.Contains(t, preview.Rows, RealtimePricingPreviewRow{Model: "other", ChannelID: next.Id, Ratio: "0.7", Source: "organization"})
		assert.Contains(t, preview.GroupStatus, RealtimePricingGroupStatus{Model: "openai/GPT-6", Group: "default", Available: true})
		display, err := LoadPersonalDisplayPricings(member.Id, []string{"gpt-5", "other", "custom-gpt", "gpt-absent"})
		require.NoError(t, err)
		visible, err := DiscountedCatalogModels(display, map[string]string{"default": ""})
		require.NoError(t, err)
		assert.Equal(t, map[string]bool{"gpt-5": true, "other": true}, visible)
		ranges, err := PersonalRatioRanges(member.Id, map[string]string{"default": ""})
		require.NoError(t, err)
		assert.Contains(t, ranges, PersonalRatioRange{Model: "gpt-5", Min: "0.8", Max: "0.8"})
		assert.Contains(t, ranges, PersonalRatioRange{Model: "custom-gpt", Min: "1", Max: "1"})

		_, err = SaveRealtimePricing(admin.Id, "user", member.Id, RealtimePricingInput{Items: legacy})
		require.NoError(t, err)
		old, err := LoadPersonalPricing(member.Id, "gpt-5")
		require.NoError(t, err)
		assert.True(t, old.RestrictsChannels())
		assert.NotContains(t, old.Channels, next.Id)
		assert.EqualValues(t, 950000, old.Channels[first.Id].CustomerRatio)
		personal := RealtimePricingInput{ExpectedRevision: 1, Mode: "discounts", Items: []RealtimePricingItem{{Scope: "model", Model: "gpt-5", Ratio: "0.6"}}}
		_, err = SaveRealtimePricing(admin.Id, "user", member.Id, personal)
		require.NoError(t, err)
		active, err := ReadRealtimePricing(db, "user", member.Id)
		require.NoError(t, err)
		assert.Equal(t, "discounts", active.Mode)
		assert.Equal(t, legacy, active.InactiveItems)
		require.Len(t, active.Items, 1)
		assert.Equal(t, []int{}, active.Items[0].ChannelIDs)
		frozen, err := LoadPersonalPricing(member.Id, "gpt-5@effort:high")
		require.NoError(t, err)
		rate, ok := frozen.PriceForChannel(next.Id)
		require.True(t, ok)
		assert.Equal(t, "user", rate.Source)
		assert.EqualValues(t, 600000, rate.CustomerRatio)
		_, err = SaveRealtimePricing(admin.Id, "user", member.Id, RealtimePricingInput{ExpectedRevision: 2, Items: legacy})
		require.ErrorIs(t, err, ErrResellerConflict, "an old editor cannot change modes")
		for _, bad := range []RealtimePricingInput{
			{Mode: "both"},
			{Mode: "channels", Items: personal.Items},
			{Mode: "discounts", Items: legacy},
			{Mode: "discounts", Items: []RealtimePricingItem{{Scope: "family", Model: "gpt.*", Ratio: "0.1"}}},
			{Mode: "discounts", Items: []RealtimePricingItem{discounts.Items[0], personal.Items[0]}},
			{Mode: "discounts", Items: []RealtimePricingItem{{Scope: "model", Model: "other", Ratio: "0.7", ChannelIDs: []int{first.Id}}}},
		} {
			bad.ExpectedRevision = 2
			_, err = SaveRealtimePricing(admin.Id, "user", member.Id, bad)
			require.ErrorIs(t, err, ErrResellerInvalid)
			_, err = PreviewRealtimePricingDraft(admin.Id, "user", member.Id, bad, nil)
			require.ErrorIs(t, err, ErrResellerInvalid)
		}
		personal.ExpectedRevision = 2
		personal.Items[0].Disabled = true
		_, err = SaveRealtimePricing(admin.Id, "user", member.Id, personal)
		require.NoError(t, err)
		inherited, err := LoadPersonalPricing(member.Id, "gpt-5")
		require.NoError(t, err)
		rate, ok = inherited.PriceForChannel(next.Id)
		require.True(t, ok)
		assert.EqualValues(t, 800000, rate.CustomerRatio)
		assert.Equal(t, "organization", rate.Source)
		_, err = SaveRealtimePricing(admin.Id, "user", member.Id, RealtimePricingInput{ExpectedRevision: 3, Mode: "channels", Items: active.InactiveItems})
		require.NoError(t, err)
		restored, err := LoadPersonalPricing(member.Id, "gpt-5")
		require.NoError(t, err)
		assert.True(t, restored.RestrictsChannels())
		require.Len(t, restored.Channels, 1)
		assert.EqualValues(t, 950000, restored.Channels[first.Id].CustomerRatio)
		assert.EqualValues(t, 4, restored.Channels[first.Id].Revision)
		rate, _ = frozen.PriceForChannel(next.Id)
		assert.EqualValues(t, 600000, rate.CustomerRatio, "switching does not reprice an in-flight request")

		_, err = SaveRealtimePricing(root.Id, "organization", group.Id, RealtimePricingInput{ExpectedRevision: 2, Mode: "channels", Items: saved.InactiveItems})
		require.NoError(t, err)
		_, err = SaveRealtimePricing(admin.Id, "user", member.Id, RealtimePricingInput{ExpectedRevision: 4, Mode: "discounts", Items: discounts.Items[:1]})
		require.NoError(t, err)
		override, err := LoadPersonalPricing(member.Id, "gpt-5")
		require.NoError(t, err)
		assert.False(t, override.RestrictsChannels(), "a personal family supersedes organization channel restrictions")
		rate, ok = override.PriceForChannel(next.Id)
		require.True(t, ok)
		assert.Equal(t, "user", rate.Source)
		assert.EqualValues(t, 800000, rate.CustomerRatio)
		history, err := ReadPersonalRatioHistory(member.Id, 0)
		require.NoError(t, err)
		require.Len(t, history, 5)
		assert.Equal(t, []PersonalRatioRange{{Scope: "family", Model: "gpt", Min: "0.8", Max: "0.8"}}, history[0].Models)
		assert.True(t, history[2].Models[0].Disabled)
		_, err = SaveRealtimePricing(admin.Id, "user", member.Id, RealtimePricingInput{ExpectedRevision: 5, Mode: "discounts"})
		require.NoError(t, err)
		empty, err := ReadRealtimePricing(db, "user", member.Id)
		require.NoError(t, err)
		assert.Equal(t, "discounts", empty.Mode)
		assert.Empty(t, empty.Items)
		assert.Equal(t, legacy, empty.InactiveItems)
		fallback, err := LoadPersonalPricing(member.Id, "gpt-5")
		require.NoError(t, err)
		assert.Equal(t, "organization", fallback.Channels[first.Id].Source)

		customerRules, err := ReadRealtimePricing(db, "user", child.Id)
		require.NoError(t, err)
		_, err = SaveRealtimePricing(agent.Id, "user", child.Id, RealtimePricingInput{ExpectedRevision: customerRules.Revision, Mode: "discounts"})
		require.ErrorIs(t, err, ErrResellerForbidden)
	})
	t.Run("personal save warnings exclude unrelated inherited families", func(t *testing.T) {
		member := User{Username: "rt-preview", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: "rt-preview"}
		group := Organization{Name: "rt-preview", Status: OrganizationStatusEnabled}
		require.NoError(t, db.Create(&member).Error)
		require.NoError(t, db.Create(&group).Error)
		require.NoError(t, db.Create(&OrganizationMember{OrganizationId: group.Id, UserId: member.Id, Role: OrganizationRoleMember}).Error)
		gemini := Channel{Name: "Gemini", Models: "gemini-2.5-pro", Group: "default", Status: common.ChannelStatusEnabled}
		kimi := Channel{Name: "Kimi", Models: "kimi-k2.6,kimi/kimi-k3.1-pro", Group: "partner", Status: common.ChannelStatusEnabled}
		for _, ch := range []*Channel{&gemini, &kimi} {
			require.NoError(t, db.Create(ch).Error)
			require.NoError(t, ch.AddAbilities(db))
		}
		_, err := SaveRealtimePricing(root.Id, "organization", group.Id, RealtimePricingInput{Mode: PricingModeDiscounts, Items: []RealtimePricingItem{
			{Scope: "family", Model: "kimi", Ratio: "0.8"},
		}})
		require.NoError(t, err)

		draft := RealtimePricingInput{Mode: PricingModeDiscounts, Items: []RealtimePricingItem{
			{Scope: "family", Model: "gemini", Ratio: "1"},
		}}
		preview, err := PreviewRealtimePricingDraft(admin.Id, "user", member.Id, draft, func(string) []string { return []string{} })
		require.NoError(t, err)
		assert.Equal(t, []string{"gemini-2.5-pro"}, preview.UnavailableModels)
		assert.Contains(t, preview.Rows, RealtimePricingPreviewRow{Model: "kimi-k2.6", ChannelID: kimi.Id, Source: "organization", Ratio: "0.8", Unavailable: true})

		preview, err = PreviewRealtimePricingDraft(admin.Id, "user", member.Id, draft, func(string) []string { return []string{"default"} })
		require.NoError(t, err)
		assert.Empty(t, preview.UnavailableModels)
	})
	t.Run("original price channels stay available alongside blocked and discounted routes", func(t *testing.T) {
		member := User{Username: "rt-original", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: "rt-original"}
		group := Organization{Name: "rt-original", Status: OrganizationStatusEnabled}
		require.NoError(t, db.Create(&member).Error)
		require.NoError(t, db.Create(&group).Error)
		require.NoError(t, db.Create(&OrganizationMember{OrganizationId: group.Id, UserId: member.Id, Role: OrganizationRoleMember}).Error)
		const name = "openai/gpt-original"
		routes := []Channel{
			{Name: "regular", Models: name, Group: "regular", Status: common.ChannelStatusEnabled},
			{Name: "blocked", Models: name, Group: "regular", Status: common.ChannelStatusEnabled},
			{Name: "discounted", Models: name, Group: "discounted", Status: common.ChannelStatusEnabled},
		}
		require.NoError(t, db.Create(&routes).Error)
		for _, ch := range routes {
			require.NoError(t, ch.AddAbilities(db))
		}
		regular, blocked, discounted := routes[0].Id, routes[1].Id, routes[2].Id
		orgDraft := RealtimePricingInput{Mode: PricingModeDiscounts, Items: []RealtimePricingItem{{
			Scope: "family", Model: "gpt", Ratio: "0.8", ExcludedChannelIDs: []int{blocked}, OriginalPriceChannelIDs: []int{regular},
		}}}
		preview, err := PreviewRealtimePricingDraft(root.Id, "organization", group.Id, orgDraft, nil)
		require.NoError(t, err)
		assert.Contains(t, preview.Rows, RealtimePricingPreviewRow{Model: name, ChannelID: regular, Ratio: "1", Source: "system"})
		assert.Contains(t, preview.Rows, RealtimePricingPreviewRow{Model: name, ChannelID: blocked, Unavailable: true, Excluded: true})
		assert.Contains(t, preview.Rows, RealtimePricingPreviewRow{Model: name, ChannelID: discounted, Ratio: "0.8", Source: "organization"})
		assert.Contains(t, preview.GroupStatus, RealtimePricingGroupStatus{Model: name, Group: "regular", Available: true})
		_, err = SaveRealtimePricing(root.Id, "organization", group.Id, orgDraft)
		require.NoError(t, err)
		display, err := LoadPersonalDisplayPricings(member.Id, []string{name})
		require.NoError(t, err)
		require.NotNil(t, display[name])
		assert.True(t, display[name].AllowsChannel(regular))
		assert.False(t, display[name].AllowsChannel(blocked))
		visible, err := DiscountedCatalogModels(display, map[string]string{"regular": ""})
		require.NoError(t, err)
		assert.Empty(t, visible, "an available original price is not a discount")
		ranges, err := PersonalRatioRanges(member.Id, map[string]string{"regular": "", "discounted": ""})
		require.NoError(t, err)
		assert.Contains(t, ranges, PersonalRatioRange{Model: name, Min: "0.8", Max: "1"})

		draft := RealtimePricingInput{Mode: PricingModeDiscounts, Items: []RealtimePricingItem{{
			Scope: "model", Model: name, Ratio: "0.5", OriginalPriceChannelIDs: []int{discounted, blocked},
		}}}
		_, err = SaveRealtimePricing(admin.Id, "user", member.Id, draft)
		require.NoError(t, err)
		frozen, err := LoadPersonalPricing(member.Id, name+"@effort:high")
		require.NoError(t, err)
		require.NotNil(t, frozen)
		assert.False(t, frozen.AllowsChannel(blocked), "a price exception cannot bypass an organization block")
		price, ok := frozen.PriceForChannel(discounted)
		require.True(t, ok)
		assert.Equal(t, "system", price.Source)
		assert.EqualValues(t, ResellerRatioScale, price.CustomerRatio, "never fall back to the organization's discount")
		price, ok = frozen.PriceForChannel(regular)
		require.True(t, ok)
		assert.EqualValues(t, 500000, price.CustomerRatio, "personal pricing takes precedence over the organization's rate")

		draft.ExpectedRevision = 1
		draft.Items[0].OriginalPriceChannelIDs = nil
		draft.Items[0].Ratio = "0.6"
		preview, err = PreviewRealtimePricingDraft(admin.Id, "user", member.Id, draft, nil)
		require.NoError(t, err)
		assert.Contains(t, preview.Rows, RealtimePricingPreviewRow{Model: name, ChannelID: discounted, Ratio: "1", Source: "system"})
		saved, err := SaveRealtimePricing(admin.Id, "user", member.Id, draft)
		require.NoError(t, err)
		assert.Equal(t, []int{blocked, discounted}, saved.Items[0].OriginalPriceChannelIDs, "old clients preserve exceptions")
		draft.ExpectedRevision = 2
		draft.Items[0].OriginalPriceChannelIDs = []int{}
		_, err = SaveRealtimePricing(admin.Id, "user", member.Id, draft)
		require.NoError(t, err)
		current, err := LoadPersonalPricing(member.Id, name)
		require.NoError(t, err)
		price, ok = current.PriceForChannel(discounted)
		require.True(t, ok)
		assert.EqualValues(t, 600000, price.CustomerRatio)
		price, ok = frozen.PriceForChannel(discounted)
		require.True(t, ok)
		assert.EqualValues(t, ResellerRatioScale, price.CustomerRatio, "a retry keeps the original request's price")
		var history RealtimePricingHistory
		require.NoError(t, db.First(&history, "subject = ? AND subject_id = ? AND revision = ?", "user", member.Id, 2).Error)
		var snapshot []RealtimePricingItem
		require.NoError(t, common.UnmarshalJsonStr(history.Snapshot, &snapshot))
		assert.Equal(t, saved.Items, snapshot)
	})
	t.Run("discount channel blocks prevent routing and never fall back to another price", func(t *testing.T) {
		member := User{Username: "exclude-member", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: "exclude-member"}
		group := Organization{Name: "exclude-org", Status: OrganizationStatusEnabled}
		require.NoError(t, db.Create(&member).Error)
		require.NoError(t, db.Create(&group).Error)
		require.NoError(t, db.Create(&OrganizationMember{OrganizationId: group.Id, UserId: member.Id, Role: OrganizationRoleMember}).Error)
		const modelName = "openai/gpt-exclusion"
		first := Channel{Name: "exception", Models: modelName, Group: "except", Status: common.ChannelStatusEnabled}
		require.NoError(t, db.Create(&first).Error)
		require.NoError(t, first.AddAbilities(db))
		discount := RealtimePricingInput{Mode: PricingModeDiscounts, Items: []RealtimePricingItem{
			{Scope: "family", Model: "gpt", Ratio: "0.8", ExcludedChannelIDs: []int{first.Id}},
		}}
		preview, err := PreviewRealtimePricingDraft(root.Id, "organization", group.Id, discount, nil)
		require.NoError(t, err)
		assert.Contains(t, preview.Rows, RealtimePricingPreviewRow{Model: modelName, ChannelID: first.Id, Unavailable: true, Excluded: true})
		assert.Contains(t, preview.UnavailableModels, modelName)
		assert.Contains(t, preview.GroupStatus, RealtimePricingGroupStatus{Model: modelName, Group: "except", Available: false})
		_, err = SaveRealtimePricing(root.Id, "organization", group.Id, discount)
		require.NoError(t, err)
		later := Channel{Name: "new route", Models: modelName, Group: "standard", Status: common.ChannelStatusEnabled}
		require.NoError(t, db.Create(&later).Error)
		require.NoError(t, later.AddAbilities(db))
		candidates := []RealtimePricingCandidate{
			{ID: first.Id, Models: modelName + ",claude-sonnet-4"},
			{ID: later.Id, Models: modelName},
		}
		require.NoError(t, MarkOrganizationChannelBlocks(db, member.Id, candidates))
		assert.Equal(t, []string{modelName}, candidates[0].OrganizationBlockedModels)
		assert.Empty(t, candidates[1].OrganizationBlockedModels)
		display, err := LoadPersonalDisplayPricings(member.Id, []string{modelName})
		require.NoError(t, err)
		require.NotNil(t, display[modelName])
		assert.True(t, display[modelName].RestrictsChannels())
		_, ok := display[modelName].PriceForChannel(first.Id)
		assert.False(t, ok)
		names := []string{modelName, modelName + "@effort:high"}
		listed, err := FilterModelsByPricingScope(member.Id, names, []string{"except"})
		require.NoError(t, err)
		assert.Empty(t, listed)
		listed, err = FilterModelsByPricingScope(member.Id, names, []string{"standard"})
		require.NoError(t, err)
		assert.Equal(t, names, listed)
		orgRate, ok := display[modelName].PriceForChannel(later.Id)
		require.True(t, ok)
		assert.Equal(t, "organization", orgRate.Source)
		assert.EqualValues(t, 800000, orgRate.CustomerRatio)
		visible, err := DiscountedCatalogModels(display, map[string]string{"except": ""})
		require.NoError(t, err)
		assert.Empty(t, visible)
		groups := map[string]string{"except": "", "standard": ""}
		visible, err = DiscountedCatalogModels(display, groups)
		require.NoError(t, err)
		assert.True(t, visible[modelName])
		ranges, err := PersonalRatioRanges(member.Id, groups)
		require.NoError(t, err)
		assert.Contains(t, ranges, PersonalRatioRange{Model: modelName, Min: "0.8", Max: "0.8"})

		personal := RealtimePricingInput{Mode: PricingModeDiscounts, Items: []RealtimePricingItem{
			{Scope: "model", Model: modelName, Ratio: "0.5", ExcludedChannelIDs: []int{later.Id}},
		}}
		saved, err := SaveRealtimePricing(admin.Id, "user", member.Id, personal)
		require.NoError(t, err)
		assert.Empty(t, saved.Items[0].ChannelIDs)
		assert.Equal(t, []int{later.Id}, saved.Items[0].ExcludedChannelIDs)
		frozen, err := LoadPersonalPricing(member.Id, modelName+"@effort:high")
		require.NoError(t, err)
		assert.True(t, frozen.RestrictsChannels())
		assert.False(t, frozen.AllowsChannel(first.Id), "a personal rate cannot reopen a blocked pool")
		assert.False(t, frozen.AllowsChannel(later.Id), "a personal block cannot fall back to the organization rate")
		listed, err = FilterModelsByPricingScope(member.Id, names, []string{"except", "standard"})
		require.NoError(t, err)
		assert.Empty(t, listed)

		personal.ExpectedRevision = saved.Revision
		personal.Items[0].ExcludedChannelIDs = nil
		preview, err = PreviewRealtimePricingDraft(admin.Id, "user", member.Id, personal, nil)
		require.NoError(t, err)
		assert.Contains(t, preview.Rows, RealtimePricingPreviewRow{Model: modelName, ChannelID: later.Id, Unavailable: true, Excluded: true})
		assert.Contains(t, preview.UnavailableModels, modelName)
		specified := RealtimePricingInput{
			Mode: PricingModeChannels, ExpectedRevision: 1, Items: []RealtimePricingItem{{Model: modelName, Ratio: "0.9", ChannelIDs: []int{first.Id, later.Id}}},
		}
		preview, err = PreviewRealtimePricingDraft(admin.Id, "user", member.Id, specified, nil)
		require.NoError(t, err)
		assert.Contains(t, preview.Rows, RealtimePricingPreviewRow{Model: modelName, ChannelID: first.Id, Unavailable: true, Excluded: true})
		assert.NotContains(t, preview.UnavailableModels, modelName)
		_, err = SaveRealtimePricing(admin.Id, "user", member.Id, specified)
		require.NoError(t, err)
		active, err := LoadPersonalPricing(member.Id, modelName)
		require.NoError(t, err)
		assert.False(t, active.AllowsChannel(first.Id))
		assert.True(t, active.AllowsChannel(later.Id), "the inactive personal block must not apply")
		personal.ExpectedRevision = 2
		personal.Items[0].Ratio = "0.6"
		saved, err = SaveRealtimePricing(admin.Id, "user", member.Id, personal)
		require.NoError(t, err)
		assert.Equal(t, []int{later.Id}, saved.Items[0].ExcludedChannelIDs, "a legacy editor cannot erase an exception")
		assert.ElementsMatch(t, []int{first.Id, later.Id}, saved.InactiveItems[0].ChannelIDs)
		personal.ExpectedRevision = 3
		personal.Items[0].ExcludedChannelIDs = []int{}
		_, err = SaveRealtimePricing(admin.Id, "user", member.Id, personal)
		require.NoError(t, err)
		updated, err := LoadPersonalPricing(member.Id, modelName)
		require.NoError(t, err)
		restored, ok := updated.PriceForChannel(later.Id)
		require.True(t, ok)
		assert.EqualValues(t, 600000, restored.CustomerRatio)
		assert.Equal(t, "user", restored.Source)
		assert.False(t, updated.AllowsChannel(first.Id))
		assert.False(t, frozen.AllowsChannel(later.Id), "in-flight retries keep the frozen restrictions")

		for _, tc := range []struct {
			mode string
			rule RealtimePricingItem
			want error
		}{
			{"discounts", RealtimePricingItem{Scope: "family", Model: "gpt", Ratio: "0.8", ExcludedChannelIDs: []int{0}}, ErrResellerInvalid},
			{"discounts", RealtimePricingItem{Scope: "family", Model: "gpt", Ratio: "0.8", ExcludedChannelIDs: []int{first.Id, first.Id}}, ErrResellerInvalid},
			{"discounts", RealtimePricingItem{Scope: "family", Model: "gpt", Ratio: "0.8", ExcludedChannelIDs: []int{channels[0].Id}}, ErrResellerForbidden},
			{"discounts", RealtimePricingItem{Scope: "model", Model: modelName, Ratio: "0.8", ExcludedChannelIDs: []int{channels[0].Id}}, ErrResellerForbidden},
			{"channels", RealtimePricingItem{Model: modelName, Ratio: "0.8", ChannelIDs: []int{first.Id}, ExcludedChannelIDs: []int{later.Id}}, ErrResellerInvalid},
			{"discounts", RealtimePricingItem{Scope: "family", Model: "gpt", Ratio: "0.8", OriginalPriceChannelIDs: []int{-1}}, ErrResellerInvalid},
			{"discounts", RealtimePricingItem{Scope: "family", Model: "gpt", Ratio: "0.8", OriginalPriceChannelIDs: []int{first.Id, first.Id}}, ErrResellerInvalid},
			{"discounts", RealtimePricingItem{Scope: "family", Model: "gpt", Ratio: "0.8", OriginalPriceChannelIDs: []int{channels[0].Id}}, ErrResellerForbidden},
			{"discounts", RealtimePricingItem{Scope: "model", Model: modelName, Ratio: "0.8", ExcludedChannelIDs: []int{later.Id}, OriginalPriceChannelIDs: []int{later.Id}}, ErrResellerInvalid},
			{"channels", RealtimePricingItem{Model: modelName, Ratio: "0.8", ChannelIDs: []int{first.Id}, OriginalPriceChannelIDs: []int{later.Id}}, ErrResellerInvalid},
		} {
			bad := RealtimePricingInput{Mode: tc.mode, ExpectedRevision: 4, Items: []RealtimePricingItem{tc.rule}}
			_, err := PreviewRealtimePricingDraft(admin.Id, "user", member.Id, bad, nil)
			require.ErrorIs(t, err, tc.want)
			_, err = SaveRealtimePricing(admin.Id, "user", member.Id, bad)
			require.ErrorIs(t, err, tc.want)
		}
		after, err := ReadRealtimePricing(db, "user", member.Id)
		require.NoError(t, err)
		assert.EqualValues(t, 4, after.Revision)
		assert.Empty(t, after.Items[0].ExcludedChannelIDs)
	})
	t.Run("the discounted catalog checks each model's own price before using its routing alias", func(t *testing.T) {
		const variant = "A@effort:high"
		owner := User{Username: "rt-variant", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, AffCode: "rt-variant"}
		require.NoError(t, db.Create(&owner).Error)
		ch := Channel{Name: "variant", Models: variant, Group: "default", Status: common.ChannelStatusEnabled}
		require.NoError(t, db.Create(&ch).Error)
		_, err := SaveRealtimePricing(root.Id, "user", owner.Id, RealtimePricingInput{Mode: "discounts", Items: []RealtimePricingItem{
			{Scope: "model", Model: "A", Ratio: "1"},
			{Scope: "model", Model: variant, Ratio: "0.8"},
		}})
		require.NoError(t, err)
		prices, err := LoadPersonalDisplayPricings(owner.Id, []string{"A", variant})
		require.NoError(t, err)
		visible, err := DiscountedCatalogModels(prices, map[string]string{"default": ""})
		require.NoError(t, err)
		assert.Equal(t, map[string]bool{variant: true}, visible)
	})
	// Conflicts leave the global switch frozen and create no partial new rules.
	require.NoError(t, db.Model(&RealtimePricingState{}).Where("id = ?", 1).Update("phase", "frozen").Error)
	require.NoError(t, db.Model(&ResellerModelConfig{}).Where("user_id = ?", user.Id).Update("ratio", 123456).Error)
	conflicts, err = MigrateRealtimePricing(root.Id, "activate")
	require.NoError(t, err)
	require.NotEmpty(t, conflicts)
	phase, err := RealtimePricingPhase(db)
	require.NoError(t, err)
	assert.Equal(t, "frozen", phase)
	assert.Equal(t, "0.123456", conflicts[0].Ratio)
	assert.Equal(t, channels[0].Id, conflicts[0].ChannelID)
	_, err = MigrateRealtimePricing(admin.Id, "resume")
	require.ErrorIs(t, err, ErrResellerForbidden)

}

func createPricingTestCustomer(t *testing.T, db *gorm.DB, prefix string) (User, User) {
	t.Helper()
	agent := User{Username: prefix + "-agent", AffCode: prefix + "-agent", ResellerKind: "agent", Role: common.RoleCommonUser, Status: common.UserStatusEnabled}
	child := User{Username: prefix + "-child", AffCode: prefix + "-child", ResellerKind: "agent_customer", Role: common.RoleCommonUser, Status: common.UserStatusEnabled}
	require.NoError(t, db.Create(&agent).Error)
	require.NoError(t, db.Create(&child).Error)
	require.NoError(t, db.Create(&ResellerIdentity{UserID: agent.Id, Kind: "agent", Activation: "active"}).Error)
	require.NoError(t, db.Create(&ResellerIdentity{UserID: child.Id, Kind: "agent_customer", AgentUserID: agent.Id, Activation: "active"}).Error)
	require.NoError(t, db.Create(&ResellerAccount{UserID: agent.Id, Enabled: true, Balance: 1000}).Error)
	return agent, child
}

func TestRealtimePricingExcludedProcurementRate(t *testing.T) {
	snapshot := &types.PersonalPricingSnapshot{
		AgentUserID: 1,
		Channels: map[int]types.PersonalChannelPrice{
			11: {AgentRatio: 800000},
			12: {AgentRatio: 2100001},
			14: {AgentRatio: 1900001},
		},
	}
	rule := RealtimePricingItem{Scope: "family", Model: "gpt", Ratio: "0.6", ExcludedChannelIDs: []int{12, 13}, OriginalPriceChannelIDs: []int{14, 15}}
	applyRealtimeModelScope(snapshot, rule, types.PersonalChannelPrice{CustomerRatio: 600000, Source: "organization"})
	require.True(t, snapshot.RestrictsChannels())
	promoted, ok := snapshot.PriceForChannel(11)
	require.True(t, ok)
	assert.EqualValues(t, 700000, promoted.CustomerRatio, "only participating procurement rates set the floor")
	assert.Equal(t, "organization", promoted.Source)
	_, ok = snapshot.PriceForChannel(12)
	assert.False(t, ok, "blocked grants cannot be used at the procurement rate")
	assert.NotContains(t, snapshot.Channels, 12)
	_, ok = snapshot.PriceForChannel(13)
	assert.False(t, ok, "an exception cannot grant access")
	original, ok := snapshot.PriceForChannel(14)
	require.True(t, ok)
	assert.Equal(t, "agent", original.Source)
	assert.EqualValues(t, 1900001, original.CustomerRatio)
	assert.Equal(t, original.CustomerRatio, original.AgentRatio)
	assert.False(t, snapshot.AllowsChannel(15), "an original price cannot grant access")
}

func TestRealtimePricingRulePriority(t *testing.T) {
	const variant = "A@effort:high"
	org := &RealtimePricingConfig{Items: []RealtimePricingItem{
		{Model: variant, Ratio: "0.7", ChannelIDs: []int{3}},
		{Model: "A", Ratio: "0.8", ChannelIDs: []int{4}},
	}}
	for _, tc := range []struct {
		name        string
		personal    []RealtimePricingItem
		wantChannel int
		wantSource  string
	}{
		{"personal exact", []RealtimePricingItem{{Model: "A", Ratio: "0.9", ChannelIDs: []int{2}}, {Model: variant, Ratio: "1", ChannelIDs: []int{1}}}, 1, "user"},
		{"personal route name beats organization exact", []RealtimePricingItem{{Model: "A", Ratio: "0.9", ChannelIDs: []int{2}}}, 2, "user"},
		{"disabled personal exact still inherits personal route name", []RealtimePricingItem{{Model: variant, Disabled: true}, {Model: "A", Ratio: "0.9", ChannelIDs: []int{2}}}, 2, "user"},
		{"organization exact", nil, 3, "organization"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rule, price, err := effectiveRealtimeModelRule(&RealtimePricingConfig{Items: tc.personal}, org, variant)
			require.NoError(t, err)
			assert.Equal(t, []int{tc.wantChannel}, rule.ChannelIDs)
			assert.Equal(t, tc.wantSource, price.Source)
		})
	}
}
