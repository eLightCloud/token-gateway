package model

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func TestSeedanceAssetLibraryAndOwnership(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var driver gorm.Dialector
			switch dialect {
			case "sqlite":
				driver = sqlite.Open(filepath.Join(t.TempDir(), "assets.db") + "?_pragma=busy_timeout(5000)")
			case "mysql":
				dsn := os.Getenv("TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_MYSQL_DSN is not configured")
				}
				driver = mysqlMigrationDialector{mysql.Dialector{Config: &mysql.Config{DSN: dsn}}}
			case "postgres":
				dsn := os.Getenv("TEST_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN is not configured")
				}
				driver = postgresMigrationDialector{postgres.Dialector{Config: &postgres.Config{DSN: dsn, PreferSimpleProtocol: true}}}
			}
			db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: "sa_test_"}})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			previous := DB
			previousType := common.MainDatabaseType()
			common.SetMainDatabaseType(common.DatabaseType(dialect))
			DB = db
			t.Cleanup(func() {
				DB = previous
				common.SetMainDatabaseType(previousType)
				require.NoError(t, db.Migrator().DropTable(&SeedanceAsset{}, &SeedanceChannelAssetGroup{}, &SeedanceAssetSchemaVersion{}, &SeedanceAssetLibrary{}, &Channel{}, &Task{}, &Ability{}, &Token{}))
				require.NoError(t, sqlDB.Close())
			})
			ctx := t.Context()
			require.NoError(t, db.AutoMigrate(&Channel{}, &Task{}, &Ability{}, &Token{}))
			_, _, err = ListDashboardSeedanceAssets(ctx, 1, SeedanceDashboardFilter{Page: 1, PageSize: 20})
			require.ErrorIs(t, err, ErrSeedanceAssetSchemaPending)
			verifyLegacySeedanceAssetMigration(t, db)
			verifySeedanceAssetTokenMigration(t, db)
			require.NoError(t, migrateSeedanceAssetChannels(db))
			require.NoError(t, db.Delete(&SeedanceAssetSchemaVersion{}, 2).Error)
			require.Error(t, checkSeedanceAssetSchema(db), "a follower must reject an incomplete ownership migration")
			require.NoError(t, migrateSeedanceAssetChannels(db))
			require.NoError(t, checkSeedanceAssetSchema(db))
			_, err = GetSeedanceChannelAssetGroup(ctx, 17)
			require.ErrorIs(t, err, gorm.ErrRecordNotFound)

			ch := Channel{Id: 17, Type: constant.ChannelTypeTaskPlugin, Key: "test-account", Status: common.ChannelStatusEnabled}
			otherChannel := Channel{Id: 18, Key: "other-account", Status: common.ChannelStatusEnabled}
			require.NoError(t, db.Create(&ch).Error)
			require.NoError(t, db.Create(&otherChannel).Error)
			ability := Ability{ChannelId: 17, Group: "overseas", Model: "seedance-private", Enabled: true}
			require.NoError(t, db.Create(&ability).Error)
			routes, err := SeedanceAssetRoutes(ctx, []string{"overseas"}, ability.Model, 0)
			require.NoError(t, err)
			require.Len(t, routes, 1)
			assert.Equal(t, 17, routes[0].Channel.Id)
			assert.Equal(t, ability.Model, routes[0].PublicModel)
			assert.Empty(t, routes[0].Channel.Key)
			routes, err = SeedanceAssetRoutes(ctx, []string{"other-group"}, ability.Model, 0)
			require.NoError(t, err)
			assert.Empty(t, routes)
			var calls atomic.Int64
			provision := func(context.Context, *SeedanceChannelAssetGroup) (string, error) {
				calls.Add(1)
				return "upstream-group", nil
			}
			start := make(chan struct{})
			results := make(chan error, 2)
			for range 2 {
				go func() {
					<-start
					_, err := EnsureSeedanceChannelAssetGroup(ctx, 17, "default", "kopix", SeedanceAssetChannelVersion(&ch), false, provision)
					results <- err
				}()
			}
			close(start)
			for range 2 {
				require.NoError(t, <-results)
			}
			require.EqualValues(t, 1, calls.Load())
			_, err = EnsureSeedanceChannelAssetGroup(ctx, 18, "default", "kopix", SeedanceAssetChannelVersion(&otherChannel), false, provision)
			require.ErrorIs(t, err, ErrSeedanceAssetConflict)
			_, err = EnsureSeedanceChannelAssetGroup(ctx, 18, "default", "kopix", SeedanceAssetChannelVersion(&otherChannel), false, provision)
			require.ErrorIs(t, err, ErrSeedanceAssetConflict)
			require.EqualValues(t, 2, calls.Load())
			_, err = EnsureSeedanceChannelAssetGroup(ctx, 18, "default", "kopix", SeedanceAssetChannelVersion(&otherChannel), true, func(context.Context, *SeedanceChannelAssetGroup) (string, error) { return "second-account-group", nil })
			require.NoError(t, err)
			_, err = CreateSeedanceAsset(ctx, SeedanceAssetOwner{UserID: 7, TokenID: 71}, 18, "upstream-image", "other account", "Image", "Active")
			require.NoError(t, err)
			retiring := Channel{Id: 19, Type: constant.ChannelTypeTaskPlugin, Key: "isolated", Status: common.ChannelStatusEnabled}
			require.NoError(t, db.Create(&retiring).Error)
			task := Task{TaskID: "test-running-seedance", ChannelId: 19, Platform: "doubao", Status: TaskStatusInProgress}
			require.NoError(t, db.Create(&task).Error)
			require.ErrorIs(t, retiring.Delete(), ErrSeedanceAssetConflict)
			require.NoError(t, db.Model(&task).UpdateColumn("status", TaskStatusSuccess).Error)
			require.NoError(t, db.Model(&task).UpdateColumn("usage_pending", true).Error)
			require.ErrorIs(t, retiring.Delete(), ErrSeedanceAssetConflict)
			require.NoError(t, db.Delete(&task).Error)
			_, err = EnsureSeedanceChannelAssetGroup(ctx, 19, "default", "isolated-provider", SeedanceAssetChannelVersion(&retiring), false, provision)
			require.NoError(t, err) // a different namespace is allowed to return the very same group ID
			require.NoError(t, db.Model(&retiring).UpdateColumn("key", "rotated").Error)
			require.NoError(t, db.First(&retiring, 19).Error)
			_, err = EnsureSeedanceChannelAssetGroup(ctx, 19, "default", "isolated-provider", SeedanceAssetChannelVersion(&retiring), false, func(_ context.Context, prior *SeedanceChannelAssetGroup) (string, error) {
				assert.Equal(t, "upstream-group", prior.GroupID)
				return "a-group-from-another-account", nil
			})
			require.ErrorIs(t, err, ErrSeedanceAssetConflict)
			_, err = EnsureSeedanceChannelAssetGroup(ctx, 19, "default", "isolated-provider", SeedanceAssetChannelVersion(&retiring), true, provision)
			require.NoError(t, err)
			require.NoError(t, BeginSeedanceAssetUpload(ctx, 19, SeedanceAssetChannelVersion(&retiring)))
			require.ErrorIs(t, retiring.Delete(), ErrSeedanceAssetConflict)
			owner := SeedanceAssetOwner{UserID: 42, TokenID: 1}
			sibling := SeedanceAssetOwner{UserID: 42, TokenID: 2}
			foreign := SeedanceAssetOwner{UserID: 43, TokenID: 3}
			asset, err := CreateSeedanceAsset(ctx, owner, 17, "upstream-image", "first", "Image", "Processing")
			require.NoError(t, err)
			assert.True(t, strings.HasPrefix(asset.PublicID, "ast_"))
			require.NotNil(t, asset.TokenID)
			assert.Equal(t, owner.TokenID, *asset.TokenID)
			for _, invalid := range []SeedanceAssetOwner{{UserID: 42}, {UserID: 42, TokenID: -1}, {TokenID: 1}} {
				_, err = CreateSeedanceAsset(ctx, invalid, 17, "invalid", "invalid", "Image", "Active")
				require.Error(t, err)
				_, _, err = ListSeedanceAssets(ctx, invalid, 1, 20, "")
				require.Error(t, err)
				_, err = GetSeedanceAsset(ctx, invalid, asset.PublicID)
				assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			}
			_, err = CreateSeedanceAsset(ctx, sibling, 17, asset.UpstreamID, "duplicate", "Image", "Active")
			require.ErrorIs(t, err, ErrSeedanceAssetConflict)
			_, err = CreateSeedanceAsset(ctx, sibling, 17, "sibling-image", "sibling", "Image", "Active")
			require.NoError(t, err)
			for _, denied := range []SeedanceAssetOwner{sibling, {UserID: 43, TokenID: owner.TokenID}} {
				_, err = GetSeedanceAsset(ctx, denied, asset.PublicID)
				assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
				_, err = SeedanceAssetRoutingAnchor(ctx, denied, asset.PublicID)
				assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
				_, err = MutateSeedanceAsset(ctx, denied, asset.PublicID, func(context.Context, *SeedanceAsset) error {
					t.Fatal("another token reached the provider callback")
					return nil
				}, false)
				assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			}
			require.ErrorIs(t, ch.Delete(), ErrSeedanceAssetConflict)
			_, err = BatchDeleteChannels([]int{17, 18})
			require.ErrorIs(t, err, ErrSeedanceAssetConflict)
			require.NoError(t, db.Model(&ch).UpdateColumn("status", common.ChannelStatusManuallyDisabled).Error)
			_, err = DeleteDisabledChannel()
			require.ErrorIs(t, err, ErrSeedanceAssetConflict)
			require.NoError(t, db.Model(&ch).UpdateColumn("status", common.ChannelStatusEnabled).Error)
			replayed, err := CreateSeedanceAsset(ctx, owner, 17, asset.UpstreamID, "retry", "Image", "Processing")
			require.NoError(t, err)
			assert.Equal(t, asset.PublicID, replayed.PublicID)
			updated, err := MutateSeedanceAsset(ctx, owner, asset.PublicID, func(_ context.Context, row *SeedanceAsset) error {
				row.Name, row.Status, row.AssetType = "参考图", "Active", "Video"
				return nil
			}, false)
			require.NoError(t, err)
			assert.Equal(t, "Active", updated.Status)
			other, err := CreateSeedanceAsset(ctx, foreign, 17, "upstream-audio", "foreign", "Audio", "Active")
			require.NoError(t, err)
			_, err = CreateSeedanceAsset(ctx, foreign, 17, asset.UpstreamID, "duplicate", "Image", "Active")
			require.Error(t, err)
			_, err = CreateSeedanceAsset(ctx, owner, 17, "upstream-video", "pending", "Video", "Processing")
			require.NoError(t, err)
			_, err = GetSeedanceAsset(ctx, owner, other.PublicID)
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			_, err = GetSeedanceAsset(ctx, owner, asset.UpstreamID)
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			_, err = MutateSeedanceAsset(ctx, owner, other.PublicID, func(context.Context, *SeedanceAsset) error {
				t.Fatal("a foreign ID reached the provider callback")
				return nil
			}, true)
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			page, total, err := ListSeedanceAssets(ctx, owner, 2, 1, "")
			require.NoError(t, err)
			require.Len(t, page, 1)
			assert.EqualValues(t, 2, total)
			assert.Equal(t, asset.PublicID, page[0].PublicID)
			page, total, err = ListSeedanceAssets(ctx, owner, 1, 20, "Active")
			require.NoError(t, err)
			require.Len(t, page, 1)
			assert.EqualValues(t, 1, total)
			payload, err := common.Marshal(page[0])
			require.NoError(t, err)
			var fields map[string]any
			require.NoError(t, common.Unmarshal(payload, &fields))
			assert.Len(t, fields, 6)
			assert.Equal(t, asset.PublicID, fields["id"])
			assert.Equal(t, "参考图", fields["name"])
			_, _, err = ListSeedanceAssets(ctx, owner, 1, 21, "")
			assert.Error(t, err)

			require.NoError(t, migrateSeedanceAssetChannels(db))
			library, err := GetSeedanceChannelAssetGroup(ctx, 17)
			require.NoError(t, err)
			assert.Equal(t, "upstream-group", library.GroupID)
			saved, err := GetSeedanceAsset(ctx, owner, asset.PublicID)
			require.NoError(t, err)
			assert.Equal(t, asset.UpstreamID, saved.UpstreamID)
			assert.Equal(t, "Active", saved.Status)
			assert.Equal(t, "Video", saved.AssetType)

			started, finish := make(chan struct{}), make(chan struct{})
			failed := errors.New("provider refused deletion")
			go func() {
				_, err := MutateSeedanceAsset(ctx, owner, asset.PublicID, func(context.Context, *SeedanceAsset) error {
					close(started)
					<-finish
					return failed
				}, true)
				results <- err
			}()
			select {
			case <-started:
			case err := <-results:
				t.Fatalf("delete failed before contacting provider: %v", err)
			}
			_, err = GetSeedanceAsset(ctx, owner, asset.PublicID)
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			_, err = MutateSeedanceAsset(ctx, owner, asset.PublicID, func(context.Context, *SeedanceAsset) error {
				t.Error("concurrent delete reached provider")
				return nil
			}, true)
			assert.ErrorIs(t, err, ErrSeedanceAssetConflict)
			close(finish)
			require.ErrorIs(t, <-results, failed)
			_, err = GetSeedanceAsset(ctx, owner, asset.PublicID)
			require.NoError(t, err)
			_, err = MutateSeedanceAsset(ctx, owner, asset.PublicID, func(context.Context, *SeedanceAsset) error { return ErrSeedanceAssetDeleteUnconfirmed }, true)
			require.ErrorIs(t, err, ErrSeedanceAssetDeleteUnconfirmed)
			_, err = GetSeedanceAsset(ctx, owner, asset.PublicID)
			require.ErrorIs(t, err, gorm.ErrRecordNotFound)
			_, err = MutateSeedanceAsset(ctx, owner, asset.PublicID, func(context.Context, *SeedanceAsset) error { return failed }, true)
			require.ErrorIs(t, err, failed)
			_, err = GetSeedanceAsset(ctx, owner, asset.PublicID)
			require.ErrorIs(t, err, gorm.ErrRecordNotFound)
			_, err = MutateSeedanceAsset(ctx, owner, asset.PublicID, func(context.Context, *SeedanceAsset) error { return nil }, true)
			require.NoError(t, err)
			_, err = GetSeedanceAsset(ctx, owner, asset.PublicID)
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			_, err = CreateSeedanceAsset(ctx, owner, 17, asset.UpstreamID, "late completion", "Video", "Active")
			assert.ErrorIs(t, err, ErrSeedanceAssetConflict)

			t.Run("dashboard", func(t *testing.T) {
				keys := []Token{
					{Id: 41, UserId: 52, Key: "fixture-first", Name: "First", UnlimitedQuota: true},
					{Id: 42, UserId: 52, Key: "fixture-disabled", Name: "Disabled", Status: common.TokenStatusDisabled, UnlimitedQuota: true},
					{Id: 43, UserId: 52, Key: "fixture-expired", Name: "Expired", ExpiredTime: 1, UnlimitedQuota: true},
					{Id: 44, UserId: 52, Key: "fixture-empty", Name: "Empty"},
					{Id: 45, UserId: 52, Key: "fixture-deleted", Name: "Removed", UnlimitedQuota: true},
					{Id: 46, UserId: 53, Key: "fixture-foreign", Name: "Foreign", UnlimitedQuota: true},
				}
				require.NoError(t, db.Create(&keys).Error)
				require.NoError(t, db.Delete(&Token{}, 45).Error)
				options, err := SeedanceDashboardKeys(ctx, 52, nil)
				require.NoError(t, err)
				assert.Equal(t, []SeedanceDashboardKey{
					{ID: 44, Name: "Empty"}, {ID: 43, Name: "Expired"}, {ID: 42, Name: "Disabled"},
					{ID: 41, Name: "First", Enabled: true},
				}, options)
				options, err = SeedanceDashboardKeys(ctx, 52, []int{41, 45, 46})
				require.NoError(t, err)
				assert.Equal(t, []SeedanceDashboardKey{{ID: 41, Name: "First", Enabled: true}}, options)
				assets := []SeedanceAsset{
					{UserID: 52, TokenID: &keys[0].Id, Name: "演示!%_原图", AssetType: "Image", Status: "Active", CreatedAt: 101},
					{UserID: 52, TokenID: &keys[1].Id, Name: "演示!%A原图", AssetType: "Video", Status: "Failed", CreatedAt: 102},
					{UserID: 52, TokenID: &keys[4].Id, Name: "演示!A_原图", AssetType: "Audio", Status: "Processing", CreatedAt: 103},
					{UserID: 52, Name: "历史", AssetType: "Image", Status: "Active", CreatedAt: 104},
					{UserID: 52, TokenID: &keys[0].Id, Name: "pending", AssetType: "Image", Status: "Active", Operation: "verify"},
					{UserID: 52, TokenID: &keys[0].Id, Name: "removed", AssetType: "Image", Status: "Active", Operation: "deleted"},
					{UserID: 53, TokenID: &keys[5].Id, Name: "演示!%_原图", AssetType: "Image", Status: "Active", CreatedAt: 101},
				}
				for i := range assets {
					assets[i].PublicID = fmt.Sprintf("ast_%032x", i+1)
					assets[i].ChannelID = 17
					assets[i].UpstreamID = fmt.Sprintf("dashboard-%d", i)
					assets[i].UpstreamHash = assets[i].UpstreamID
				}
				require.NoError(t, db.Create(&assets).Error)
				for _, tc := range []struct {
					filter SeedanceDashboardFilter
					want   []int
				}{
					{SeedanceDashboardFilter{}, []int{3, 2, 1, 0}},
					{SeedanceDashboardFilter{TokenID: 41}, []int{0}},
					{SeedanceDashboardFilter{TokenID: 46}, nil},
					{SeedanceDashboardFilter{Unbound: true}, []int{3}},
					{SeedanceDashboardFilter{DeletedKey: true}, []int{2}},
					{SeedanceDashboardFilter{Keyword: "  !%_  "}, []int{0}},
					{SeedanceDashboardFilter{Keyword: assets[2].PublicID}, []int{2}},
					{SeedanceDashboardFilter{Keyword: assets[6].PublicID}, nil},
					{SeedanceDashboardFilter{Start: 102, End: 103}, []int{2, 1}},
					{SeedanceDashboardFilter{Status: "Failed"}, []int{1}},
					{SeedanceDashboardFilter{AssetType: "Video", Status: "Active"}, nil},
					{SeedanceDashboardFilter{AssetType: "Image", Status: "Active", End: 103}, []int{0}},
				} {
					tc.filter.Page, tc.filter.PageSize = 1, 20
					items, count, err := ListDashboardSeedanceAssets(ctx, 52, tc.filter)
					require.NoError(t, err)
					assert.EqualValues(t, len(tc.want), count, "%+v", tc.filter)
					require.Len(t, items, len(tc.want), "%+v", tc.filter)
					for i, index := range tc.want {
						assert.Equal(t, assets[index].PublicID, items[i].PublicID, "%+v", tc.filter)
					}
				}
				items, count, err := ListDashboardSeedanceAssets(ctx, 52, SeedanceDashboardFilter{Page: 2, PageSize: 1, Status: "Active"})
				require.NoError(t, err)
				assert.EqualValues(t, 2, count)
				require.Len(t, items, 1)
				assert.Equal(t, assets[0].PublicID, items[0].PublicID)
				_, _, err = ListDashboardSeedanceAssets(ctx, 52, SeedanceDashboardFilter{Page: 1, PageSize: 20, Start: 103, End: 102})
				assert.ErrorIs(t, err, gorm.ErrInvalidData)
			})
		})
	}
}

// Match the pre-channel asset schema, including its global upstream index.
type legacySeedanceAssetRow struct {
	ID             int64  `gorm:"primaryKey"`
	PublicID       string `gorm:"size:36;uniqueIndex;not null"`
	UserID         int    `gorm:"index;not null"`
	UpstreamID     string `gorm:"size:255;not null"`
	UpstreamHash   string `gorm:"size:64;uniqueIndex;not null"`
	Name           string `gorm:"type:text;not null"`
	AssetType      string `gorm:"size:16;not null"`
	Status         string `gorm:"size:16;not null"`
	Operation      string `gorm:"size:8;not null"`
	OperationOwner string `gorm:"size:32;not null"`
	OperationUntil int64  `gorm:"not null"`
	CreatedAt      int64
	UpdatedAt      int64
}

func verifyLegacySeedanceAssetMigration(t *testing.T, db *gorm.DB) {
	t.Helper()
	oldTables := []any{&SeedanceAsset{}, &SeedanceAssetSchemaVersion{}, &SeedanceChannelAssetGroup{}, &SeedanceAssetLibrary{}}
	require.NoError(t, db.Migrator().DropTable(oldTables...))
	require.NoError(t, db.AutoMigrate(&SeedanceAssetLibrary{}))
	table := db.NamingStrategy.TableName("SeedanceAsset")
	require.NoError(t, db.Table(table).AutoMigrate(&legacySeedanceAssetRow{}))
	old := legacySeedanceAssetRow{PublicID: "ast_00000000000000000000000000000001", UserID: 8, UpstreamID: "old-image", UpstreamHash: "old-hash", Name: "legacy", Status: "Active", AssetType: "Image"}
	require.NoError(t, db.Table(table).Create(&old).Error)
	deleted := old
	deleted.ID, deleted.PublicID, deleted.UpstreamID, deleted.UpstreamHash, deleted.Operation = 0, "ast_00000000000000000000000000000002", "deleted-id", "deleted-hash", "verify"
	require.NoError(t, db.Table(table).Create(&deleted).Error)
	require.ErrorContains(t, migrateSeedanceAssetChannels(db), "no attributable legacy group")

	legacySetting := `{"task_plugin_key":"doubao","test_extension":123}`
	legacyChannel := Channel{Id: 99, Key: "legacy-key", Setting: &legacySetting}
	require.NoError(t, db.Create(&legacyChannel).Error)
	require.NoError(t, db.Create(&SeedanceAssetLibrary{ID: 1, ChannelID: 99, Project: "default", GroupID: "legacy-group"}).Error)
	require.NoError(t, migrateSeedanceAssetChannels(db))
	require.NoError(t, migrateSeedanceAssetChannels(db))
	require.NoError(t, checkSeedanceAssetSchema(db))
	got, err := GetDashboardSeedanceAsset(t.Context(), 8, old.PublicID)
	require.NoError(t, err)
	assert.Nil(t, got.TokenID)
	assert.Equal(t, 99, got.ChannelID)
	assert.Equal(t, old.ID, got.ID)
	assert.Equal(t, old.CreatedAt, got.CreatedAt)
	assert.Equal(t, old.UpstreamID, got.UpstreamID)
	var tombstone SeedanceAsset
	require.NoError(t, db.First(&tombstone, deleted.ID).Error)
	assert.Equal(t, "verify", tombstone.Operation)
	assert.Equal(t, 99, tombstone.ChannelID)
	assert.False(t, db.Migrator().HasIndex(&SeedanceAsset{}, db.NamingStrategy.IndexName(table, "UpstreamHash")))
	assert.True(t, db.Migrator().HasIndex(&SeedanceAsset{}, db.NamingStrategy.IndexName(table, "channel_upstream")))
	columns, err := db.Migrator().ColumnTypes(&SeedanceAsset{})
	require.NoError(t, err)
	for _, column := range columns {
		if column.Name() == "channel_id" {
			nullable, known := column.Nullable()
			assert.True(t, known)
			assert.False(t, nullable)
		}
	}
	group, err := GetSeedanceChannelAssetGroup(t.Context(), 99)
	require.NoError(t, err)
	require.NotNil(t, group.PhysicalKey)
	assert.Equal(t, "legacy-group", group.GroupID)
	assert.Empty(t, group.VerifiedVersion)
	require.NoError(t, db.First(&legacyChannel, 99).Error)
	require.NotNil(t, legacyChannel.Setting)
	assert.JSONEq(t, `{"task_plugin_key":"doubao","test_extension":123,"seedance_asset_protocol":"kopix"}`, *legacyChannel.Setting)
	require.NoError(t, db.Delete(&legacyChannel).Error)
	require.NoError(t, db.Migrator().DropTable(oldTables...))
}

func verifySeedanceAssetTokenMigration(t *testing.T, db *gorm.DB) {
	t.Helper()
	ctx := t.Context()
	// Version 1 installations already have a channel and upstream identity
	// index, but no record of which key uploaded each asset.
	table := db.NamingStrategy.TableName("SeedanceAsset")
	require.NoError(t, db.AutoMigrate(&SeedanceAssetSchemaVersion{}, &SeedanceChannelAssetGroup{}))
	require.NoError(t, db.Create(&SeedanceAssetSchemaVersion{Version: 1}).Error)
	require.NoError(t, db.Table(table).AutoMigrate(&legacySeedanceAssetRow{}))
	m := db.Migrator()
	require.NoError(t, m.AddColumn(&SeedanceAsset{}, "ChannelID"))
	require.NoError(t, m.CreateIndex(&SeedanceAsset{}, db.NamingStrategy.IndexName(table, "channel_upstream")))
	require.NoError(t, m.DropIndex(&SeedanceAsset{}, db.NamingStrategy.IndexName(table, "UpstreamHash")))
	old := SeedanceAsset{PublicID: "ast_" + common.GetUUID(), UserID: 8, ChannelID: 99, UpstreamID: "legacy", UpstreamHash: "legacy-hash", Name: "previous", AssetType: "Image", Status: "Active"}
	require.NoError(t, db.Omit("TokenID").Create(&old).Error)
	require.Error(t, checkSeedanceAssetSchema(db))
	require.NoError(t, migrateSeedanceAssetChannels(db))
	require.NoError(t, migrateSeedanceAssetChannels(db))
	require.NoError(t, checkSeedanceAssetSchema(db))
	assert.True(t, m.HasIndex(&SeedanceAsset{}, db.NamingStrategy.IndexName(table, "asset_owner")))
	owner := SeedanceAssetOwner{UserID: old.UserID, TokenID: 11}
	page, total, err := ListSeedanceAssets(ctx, owner, 1, 20, "")
	require.NoError(t, err)
	assert.Empty(t, page)
	assert.Zero(t, total)
	_, err = GetSeedanceAsset(ctx, owner, old.PublicID)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	_, err = GetDashboardSeedanceAsset(ctx, 9, old.PublicID)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	got, err := GetDashboardSeedanceAsset(ctx, old.UserID, old.PublicID)
	require.NoError(t, err)
	assert.Equal(t, old, *got)

	tokens := []Token{
		{Id: 11, UserId: 8, Key: "active", UnlimitedQuota: true},
		{Id: 12, UserId: 8, Key: "limited", RemainQuota: 1},
		{Id: 13, UserId: 9, Key: "foreign", UnlimitedQuota: true},
		{Id: 14, UserId: 8, Key: "expired", ExpiredTime: 1, UnlimitedQuota: true},
		{Id: 15, UserId: 8, Key: "disabled", Status: common.TokenStatusDisabled, UnlimitedQuota: true},
		{Id: 16, UserId: 8, Key: "exhausted"},
		{Id: 17, UserId: 8, Key: "removed", UnlimitedQuota: true},
	}
	require.NoError(t, db.Create(&tokens).Error)
	require.NoError(t, db.Delete(&Token{}, 17).Error)
	for _, tokenID := range []int{0, 13, 14, 15, 16, 17, 18} {
		require.ErrorIs(t, BindLegacySeedanceAsset(ctx, 8, old.PublicID, tokenID), gorm.ErrRecordNotFound)
	}
	require.ErrorIs(t, BindLegacySeedanceAsset(ctx, 9, old.PublicID, 13), gorm.ErrRecordNotFound)
	_, err = MutateDashboardSeedanceAsset(ctx, 8, old.PublicID, func(_ context.Context, row *SeedanceAsset) error {
		require.ErrorIs(t, BindLegacySeedanceAsset(ctx, 8, old.PublicID, 11), ErrSeedanceAssetConflict)
		row.Name = "renamed"
		return nil
	}, false)
	require.NoError(t, err)

	start := make(chan struct{})
	results := make(chan error, 2)
	for _, tokenID := range []int{11, 12} {
		go func() {
			<-start
			results <- BindLegacySeedanceAsset(ctx, 8, old.PublicID, tokenID)
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	require.NoError(t, first)
	require.ErrorIs(t, second, ErrSeedanceAssetConflict)
	require.NoError(t, migrateSeedanceAssetChannels(db))
	got, err = GetDashboardSeedanceAsset(ctx, 8, old.PublicID)
	require.NoError(t, err)
	require.NotNil(t, got.TokenID)
	require.Contains(t, []int{11, 12}, *got.TokenID)
	for _, tokenID := range []int{11, 12} {
		owner.TokenID = tokenID
		asset, err := GetSeedanceAsset(ctx, owner, old.PublicID)
		if tokenID == *got.TokenID {
			require.NoError(t, err)
			assert.Equal(t, "renamed", asset.Name)
			assert.Equal(t, old.ID, asset.ID)
		} else {
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
		}
		require.ErrorIs(t, BindLegacySeedanceAsset(ctx, 8, old.PublicID, tokenID), ErrSeedanceAssetConflict)
	}
	require.NoError(t, m.DropTable(&SeedanceAsset{}, &SeedanceChannelAssetGroup{}, &SeedanceAssetSchemaVersion{}))
}
