package model

import (
	"context"
	"errors"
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
				require.NoError(t, db.Migrator().DropTable(&SeedanceAsset{}, &SeedanceChannelAssetGroup{}, &SeedanceAssetSchemaVersion{}, &SeedanceAssetLibrary{}, &Channel{}, &Task{}, &Ability{}))
				require.NoError(t, sqlDB.Close())
			})
			ctx := t.Context()
			require.NoError(t, db.AutoMigrate(&Channel{}, &Task{}, &Ability{}))
			verifyLegacySeedanceAssetMigration(t, db)
			require.NoError(t, migrateSeedanceAssetChannels(db))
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
			_, err = CreateSeedanceAsset(ctx, 7, 18, "upstream-image", "other account", "Image", "Active")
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
			asset, err := CreateSeedanceAsset(ctx, 42, 17, "upstream-image", "first", "Image", "Processing")
			require.NoError(t, err)
			assert.True(t, strings.HasPrefix(asset.PublicID, "ast_"))
			require.ErrorIs(t, ch.Delete(), ErrSeedanceAssetConflict)
			_, err = BatchDeleteChannels([]int{17, 18})
			require.ErrorIs(t, err, ErrSeedanceAssetConflict)
			require.NoError(t, db.Model(&ch).UpdateColumn("status", common.ChannelStatusManuallyDisabled).Error)
			_, err = DeleteDisabledChannel()
			require.ErrorIs(t, err, ErrSeedanceAssetConflict)
			require.NoError(t, db.Model(&ch).UpdateColumn("status", common.ChannelStatusEnabled).Error)
			replayed, err := CreateSeedanceAsset(ctx, 42, 17, asset.UpstreamID, "retry", "Image", "Processing")
			require.NoError(t, err)
			assert.Equal(t, asset.PublicID, replayed.PublicID)
			updated, err := MutateSeedanceAsset(ctx, 42, asset.PublicID, func(_ context.Context, row *SeedanceAsset) error {
				row.Name, row.Status, row.AssetType = "参考图", "Active", "Video"
				return nil
			}, false)
			require.NoError(t, err)
			assert.Equal(t, "Active", updated.Status)
			other, err := CreateSeedanceAsset(ctx, 43, 17, "upstream-audio", "foreign", "Audio", "Active")
			require.NoError(t, err)
			_, err = CreateSeedanceAsset(ctx, 43, 17, asset.UpstreamID, "duplicate", "Image", "Active")
			require.Error(t, err)
			_, err = CreateSeedanceAsset(ctx, 42, 17, "upstream-video", "pending", "Video", "Processing")
			require.NoError(t, err)
			_, err = GetSeedanceAsset(ctx, 42, other.PublicID)
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			_, err = GetSeedanceAsset(ctx, 42, asset.UpstreamID)
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			_, err = MutateSeedanceAsset(ctx, 42, other.PublicID, func(context.Context, *SeedanceAsset) error {
				t.Fatal("a foreign ID reached the provider callback")
				return nil
			}, true)
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			page, total, err := ListSeedanceAssets(ctx, 42, 2, 1, "")
			require.NoError(t, err)
			require.Len(t, page, 1)
			assert.EqualValues(t, 2, total)
			assert.Equal(t, asset.PublicID, page[0].PublicID)
			page, total, err = ListSeedanceAssets(ctx, 42, 1, 20, "Active")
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
			_, _, err = ListSeedanceAssets(ctx, 42, 1, 21, "")
			assert.Error(t, err)

			require.NoError(t, migrateSeedanceAssetChannels(db))
			library, err := GetSeedanceChannelAssetGroup(ctx, 17)
			require.NoError(t, err)
			assert.Equal(t, "upstream-group", library.GroupID)
			saved, err := GetSeedanceAsset(ctx, 42, asset.PublicID)
			require.NoError(t, err)
			assert.Equal(t, asset.UpstreamID, saved.UpstreamID)
			assert.Equal(t, "Active", saved.Status)
			assert.Equal(t, "Video", saved.AssetType)

			started, finish := make(chan struct{}), make(chan struct{})
			failed := errors.New("provider refused deletion")
			go func() {
				_, err := MutateSeedanceAsset(ctx, 42, asset.PublicID, func(context.Context, *SeedanceAsset) error {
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
			_, err = GetSeedanceAsset(ctx, 42, asset.PublicID)
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			_, err = MutateSeedanceAsset(ctx, 42, asset.PublicID, func(context.Context, *SeedanceAsset) error {
				t.Error("concurrent delete reached provider")
				return nil
			}, true)
			assert.ErrorIs(t, err, ErrSeedanceAssetConflict)
			close(finish)
			require.ErrorIs(t, <-results, failed)
			_, err = GetSeedanceAsset(ctx, 42, asset.PublicID)
			require.NoError(t, err)
			_, err = MutateSeedanceAsset(ctx, 42, asset.PublicID, func(context.Context, *SeedanceAsset) error { return ErrSeedanceAssetDeleteUnconfirmed }, true)
			require.ErrorIs(t, err, ErrSeedanceAssetDeleteUnconfirmed)
			_, err = GetSeedanceAsset(ctx, 42, asset.PublicID)
			require.ErrorIs(t, err, gorm.ErrRecordNotFound)
			_, err = MutateSeedanceAsset(ctx, 42, asset.PublicID, func(context.Context, *SeedanceAsset) error { return failed }, true)
			require.ErrorIs(t, err, failed)
			_, err = GetSeedanceAsset(ctx, 42, asset.PublicID)
			require.ErrorIs(t, err, gorm.ErrRecordNotFound)
			_, err = MutateSeedanceAsset(ctx, 42, asset.PublicID, func(context.Context, *SeedanceAsset) error { return nil }, true)
			require.NoError(t, err)
			_, err = GetSeedanceAsset(ctx, 42, asset.PublicID)
			assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
			_, err = CreateSeedanceAsset(ctx, 42, 17, asset.UpstreamID, "late completion", "Video", "Active")
			assert.ErrorIs(t, err, ErrSeedanceAssetConflict)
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
	got, err := GetSeedanceAsset(t.Context(), 8, old.PublicID)
	require.NoError(t, err)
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
