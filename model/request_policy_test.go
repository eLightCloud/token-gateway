package model

import (
	"errors"
	"maps"
	"math"
	"os"
	"strconv"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func TestRequestPolicyDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var driver gorm.Dialector
			switch dialect {
			case "sqlite":
				driver = sqlite.Open(":memory:")
			case "mysql":
				dsn := os.Getenv("TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_MYSQL_DSN not configured")
				}
				driver = mysql.Open(dsn)
			case "postgres":
				dsn := os.Getenv("TEST_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN not configured")
				}
				driver = postgres.Open(dsn)
			}
			db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: "policy_test_"}})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			sqlDB.SetMaxOpenConns(1)
			previousPolicy := requestPolicySnapshot.Load()
			previousDB, previousType, previousSnapshot := DB, common.MainDatabaseType(), CurrentRequestPolicy()
			common.OptionMapRWMutex.Lock()
			previousOptions := maps.Clone(common.OptionMap)
			common.OptionMap = maps.Clone(previousSnapshot.Options)
			common.OptionMapRWMutex.Unlock()
			DB = db
			common.SetMainDatabaseType(common.DatabaseType(dialect))
			initCol()
			t.Cleanup(func() {
				require.NoError(t, db.Migrator().DropTable(&Option{}, &SystemTask{}))
				for k, v := range previousSnapshot.Options {
					require.NoError(t, updateOptionMap(k, v))
				}
				if previousPolicy == nil {
					requestPolicySnapshot.Store(nil)
					operation_setting.PublishRelayTimeoutSettings(nil)
				} else {
					publishRequestPolicySnapshot(previousPolicy)
				}
				common.OptionMapRWMutex.Lock()
				common.OptionMap = previousOptions
				common.OptionMapRWMutex.Unlock()
				DB = previousDB
				common.SetMainDatabaseType(previousType)
				initCol()
				require.NoError(t, sqlDB.Close())
			})
			require.NoError(t, db.AutoMigrate(&Option{}, &SystemTask{}))
			var version string
			query := "SELECT version()"
			if dialect == "sqlite" {
				query = "SELECT sqlite_version()"
			}
			require.NoError(t, db.Raw(query).Scan(&version).Error)
			t.Logf("database version: %s", version)
			defaults, err := BuildRequestPolicy(nil)
			require.NoError(t, err)
			assert.False(t, defaults.ClaudeRecovery.Allows(175))
			require.NoError(t, UpdateRequestPolicyOptions(map[string]string{claudeRecoveryEnabled: "true", claudeRecoveryChannels: "175, 180"}))
			require.NoError(t, LoadOptionsFromDatabase())
			assert.True(t, CurrentRequestPolicy().ClaudeRecovery.Allows(175))
			assert.True(t, CurrentRequestPolicy().ClaudeRecovery.Allows(180))
			assert.False(t, CurrentRequestPolicy().ClaudeRecovery.Allows(17))
			for _, bad := range []string{"0", "01", "1,", "abc", "-2", "9007199254740992"} {
				assert.Error(t, UpdateRequestPolicyOptions(map[string]string{claudeRecoveryChannels: bad, claudeRecoveryEnabled: "false"}))
			}
			assert.Error(t, UpdateOption(claudeRecoveryEnabled, "1"))
			require.NoError(t, LoadOptionsFromDatabase())
			assert.True(t, CurrentRequestPolicy().ClaudeRecovery.Allows(175))
			require.NoError(t, UpdateOption(claudeRecoveryChannels, ""))
			assert.True(t, CurrentRequestPolicy().ClaudeRecovery.Allows(17))
			require.NoError(t, UpdateOption(claudeRecoveryEnabled, "false"))
			assert.False(t, CurrentRequestPolicy().ClaudeRecovery.Allows(175))
			rules := `[{"name":"session","model_regex":[".*"],"key_sources":[{"type":"request_header","key":"X-Session"}],"ttl_seconds":0,"skip_retry_on_failure":false,"include_using_group":false,"param_override_template":{"temperature":0},"future_field":{"enabled":false}}]`
			require.NoError(t, UpdateRequestPolicyOptions(map[string]string{"RetryTimes": "2", "channel_affinity_setting.rules": rules}))
			assert.Equal(t, 2, CurrentRequestPolicy().RetryTimes)
			assert.Equal(t, 2, common.RetryTimes, "the runtime global follows the same write")
			require.NoError(t, UpdateOption("AutomaticRetryStatusCodes", "429,500-503"))
			assert.Equal(t, "429,500-503", CurrentRequestPolicy().Options["AutomaticRetryStatusCodes"])
			assert.Equal(t, "429,500-503", operation_setting.AutomaticRetryStatusCodesToString())
			assert.Error(t, UpdateRequestPolicyOptions(map[string]string{"request_policy_setting.mode": "off"}), "the removed mode switch is not a policy option")
			assert.False(t, CurrentRequestPolicy().Affinity.Rules[0].SkipRetryOnFailure)
			assert.Equal(t, rules, CurrentRequestPolicy().Options["channel_affinity_setting.rules"])
			LoadOptionsFromDatabase()
			LoadOptionsFromDatabase()
			assert.Equal(t, rules, CurrentRequestPolicy().Options["channel_affinity_setting.rules"], "legacy rule JSON survives reloads without dropping extension fields")
			require.NoError(t, UpdateRequestPolicyOptions(map[string]string{"channel_affinity_setting.session_mode": "strict"}))
			LoadOptionsFromDatabase()
			LoadOptionsFromDatabase()
			assert.Equal(t, "strict", CurrentRequestPolicy().Affinity.SessionMode)
			assert.Equal(t, rules, CurrentRequestPolicy().Options["channel_affinity_setting.rules"], "a global mode never rewrites rule fields")

			const (
				total  = "relay_timeout_setting.total_seconds"
				header = "relay_timeout_setting.response_header_seconds"
				idle   = "relay_timeout_setting.stream_idle_seconds"
				drain  = "relay_timeout_setting.disconnect_drain_seconds"
			)
			timeouts := map[string]string{total: "0", header: "1800", idle: "420", drain: "90"}
			want := operation_setting.RelayTimeoutSetting{
				TotalSeconds: 0, ResponseHeaderSeconds: 1800, StreamIdleSeconds: 420, DisconnectDrainSeconds: 90,
			}
			require.NoError(t, UpdateOptionsBulk(timeouts))
			assert.Equal(t, want, operation_setting.GetRelayTimeoutSetting())
			assert.Subset(t, CurrentRequestPolicy().Options, timeouts)
			for _, invalid := range []map[string]string{
				{total: "-1", header: "0"},
				{total: "600", header: "86401"},
				{total: "600", idle: "0"},
				{total: "600", drain: "0"},
				{total: "600", drain: "1.5"},
			} {
				assert.Error(t, UpdateOptionsBulk(invalid))
				assert.Equal(t, want, operation_setting.GetRelayTimeoutSetting())
				assert.Subset(t, CurrentRequestPolicy().Options, timeouts)
			}
			// Clear local timeout values so a reload must read the committed batch.
			common.OptionMapRWMutex.Lock()
			maps.Copy(common.OptionMap, operation_setting.RelayTimeoutDefaults())
			common.OptionMapRWMutex.Unlock()
			operation_setting.PublishRelayTimeoutSettings(nil)
			require.NoError(t, LoadOptionsFromDatabase())
			assert.Equal(t, want, operation_setting.GetRelayTimeoutSetting())
			assert.Subset(t, CurrentRequestPolicy().Options, timeouts)
			require.NoError(t, UpdateOption(header, "0"))
			want.ResponseHeaderSeconds = 0
			assert.Equal(t, want, operation_setting.GetRelayTimeoutSetting())
			require.NoError(t, UpdateRequestPolicyOptions(map[string]string{total: "86400", drain: "1"}))
			want.TotalSeconds, want.DisconnectDrainSeconds = 86400, 1
			assert.Equal(t, want, operation_setting.GetRelayTimeoutSetting())
			require.NoError(t, LoadOptionsFromDatabase())
			assert.Equal(t, want, operation_setting.GetRelayTimeoutSetting())

			snapshot := CurrentRequestPolicy()
			assert.Error(t, UpdateRequestPolicyOptions(map[string]string{"channel_affinity_setting.session_mode": "unknown"}))
			assert.Same(t, snapshot, CurrentRequestPolicy())
			for _, value := range []string{"-1", "1.5", "bad", strconv.Itoa(math.MaxInt)} {
				assert.Error(t, UpdateRequestPolicyOptions(map[string]string{"RetryTimes": value}))
				assert.Same(t, snapshot, CurrentRequestPolicy())
			}
			assert.Error(t, UpdateRequestPolicyOptions(map[string]string{"channel_affinity_setting.rules": "[", "RetryTimes": "8"}))
			assert.Same(t, snapshot, CurrentRequestPolicy())
			var option Option
			require.NoError(t, db.Where(map[string]any{"key": "RetryTimes"}).First(&option).Error)
			assert.Equal(t, "2", option.Value)
			require.NoError(t, db.Callback().Update().Before("gorm:update").Register("policy_fail", func(tx *gorm.DB) {
				if tx.Statement.Table == "policy_test_options" {
					tx.AddError(errors.New("save rejected"))
				}
			}))
			assert.Error(t, UpdateRequestPolicyOptions(map[string]string{"RetryTimes": "8", "channel_affinity_setting.session_mode": "off", total: "90"}))
			assert.Same(t, snapshot, CurrentRequestPolicy())
			assert.Equal(t, want, operation_setting.GetRelayTimeoutSetting())
			require.NoError(t, db.Callback().Update().Remove("policy_fail"))
			option = Option{}
			require.NoError(t, db.Where(map[string]any{"key": "RetryTimes"}).First(&option).Error)
			assert.Equal(t, "2", option.Value)
			require.NoError(t, LoadOptionsFromDatabase())
			assert.Equal(t, "strict", CurrentRequestPolicy().Affinity.SessionMode, "a failed save keeps the persisted global mode")
			assert.Equal(t, want, operation_setting.GetRelayTimeoutSetting())
		})
	}
}
