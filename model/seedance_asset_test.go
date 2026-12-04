package model

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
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
				driver = mysql.Open(dsn)
			case "postgres":
				dsn := os.Getenv("TEST_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN is not configured")
				}
				driver = postgres.Open(dsn)
			}
			db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: "sa_test_"}})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			previous := DB
			DB = db
			t.Cleanup(func() {
				DB = previous
				require.NoError(t, db.Migrator().DropTable(&SeedanceAsset{}, &SeedanceAssetLibrary{}))
				require.NoError(t, sqlDB.Close())
			})
			ctx := t.Context()
			require.NoError(t, db.AutoMigrate(&SeedanceAssetLibrary{}, &SeedanceAsset{}))
			_, err = GetSeedanceAssetLibrary(ctx)
			require.ErrorIs(t, err, gorm.ErrRecordNotFound)

			start := make(chan struct{})
			results := make(chan error, 2)
			for range 2 {
				go func() {
					<-start
					_, err := ConfigureSeedanceAssetLibrary(ctx, 17, "default")
					if err == nil {
						_, err = BindSeedanceAssetGroup(ctx, 17, "default", "upstream-group")
					}
					results <- err
				}()
			}
			close(start)
			for range 2 {
				require.NoError(t, <-results)
			}
			var groups int64
			require.NoError(t, db.Model(&SeedanceAssetLibrary{}).Count(&groups).Error)
			assert.EqualValues(t, 1, groups)
			_, err = ConfigureSeedanceAssetLibrary(ctx, 18, "default")
			assert.ErrorIs(t, err, ErrSeedanceAssetConflict)
			_, err = BindSeedanceAssetGroup(ctx, 17, "Default", "other-group")
			assert.ErrorIs(t, err, ErrSeedanceAssetConflict)
			_, err = BindSeedanceAssetGroup(ctx, 17, "default", "other-group")
			assert.ErrorIs(t, err, ErrSeedanceAssetConflict)

			asset, err := CreateSeedanceAsset(ctx, 42, "upstream-image", "first", "Image", "Processing")
			require.NoError(t, err)
			assert.True(t, strings.HasPrefix(asset.PublicID, "ast_"))
			replayed, err := CreateSeedanceAsset(ctx, 42, asset.UpstreamID, "retry", "Image", "Processing")
			require.NoError(t, err)
			assert.Equal(t, asset.PublicID, replayed.PublicID)
			updated, err := MutateSeedanceAsset(ctx, 42, asset.PublicID, func(_ context.Context, row *SeedanceAsset) error {
				row.Name, row.Status, row.AssetType = "参考图", "Active", "Video"
				return nil
			}, false)
			require.NoError(t, err)
			assert.Equal(t, "Active", updated.Status)
			other, err := CreateSeedanceAsset(ctx, 43, "upstream-audio", "foreign", "Audio", "Active")
			require.NoError(t, err)
			_, err = CreateSeedanceAsset(ctx, 43, asset.UpstreamID, "duplicate", "Image", "Active")
			require.Error(t, err)
			_, err = CreateSeedanceAsset(ctx, 42, "upstream-video", "pending", "Video", "Processing")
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

			require.NoError(t, db.AutoMigrate(&SeedanceAssetLibrary{}, &SeedanceAsset{}))
			library, err := GetSeedanceAssetLibrary(ctx)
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
			_, err = CreateSeedanceAsset(ctx, 42, asset.UpstreamID, "late completion", "Video", "Active")
			assert.ErrorIs(t, err, ErrSeedanceAssetConflict)
		})
	}
}
