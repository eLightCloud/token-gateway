package model

import (
	"os"
	"sync"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func TestPluginRuntimeOptions(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			db := useSystemTaskMatrixDB(t, dialect)
			require.NoError(t, db.AutoMigrate(&Option{}))
			oldMap, oldType := common.OptionMap, common.MainDatabaseType()
			settings := config.GlobalConfig.Get("plugin_runtime_setting")
			previous, err := config.ConfigToMap(settings)
			require.NoError(t, err)
			common.OptionMap = make(map[string]string)
			common.SetMainDatabaseType(common.DatabaseType(dialect))
			t.Cleanup(func() {
				common.OptionMap = oldMap
				common.SetMainDatabaseType(oldType)
				require.NoError(t, config.UpdateConfigFromMap(settings, previous))
				operation_setting.PublishPluginRuntimeSetting()
				require.NoError(t, db.Migrator().DropTable(&Option{}))
			})

			const key = "plugin_runtime_setting.concurrency"
			require.NoError(t, UpdateOptionsBulk(map[string]string{
				key: "2", "plugin_runtime_setting.max_parked": "3", "plugin_runtime_setting.idle_pool_size": "1",
			}))
			assert.Equal(t, operation_setting.PluginRuntimeSetting{Concurrency: 2, MaxParked: 3, IdlePoolSize: 1}, operation_setting.GetPluginRuntimeSetting())
			for _, value := range []string{"-1", "1.5", "18446744073709551616"} {
				assert.Error(t, UpdateOption(key, value))
			}
			assert.Equal(t, "2", requireOptionValue(t, db, key))
			assert.Equal(t, 2, operation_setting.GetPluginRuntimeSetting().Concurrency)
			require.NoError(t, UpdateOption(key, "0"))
			assert.Equal(t, 0, operation_setting.GetPluginRuntimeSetting().Concurrency)
		})
	}
}

func TestTaskPluginEnabledOptionUpdatesRegistry(t *testing.T) {
	originalEnabled := constant.TaskPluginEnabled
	originalMap := common.OptionMap
	common.OptionMap = map[string]string{}
	const key = "option-master-off"
	source := `
export const meta = {apiVersion: 1, key: "option-master-off", name: "Option Master", version: "1.0.0", author: {name: "Test"}, models: ["option-master-model"], fetchMode: "per_task"};
export function buildSubmitRequest() { return {}; }
export function parseSubmitResponse() { return {}; }
export function buildQueryRequest() { return {}; }
export function parseTaskResult() { return {}; }
`
	_, err := jsplugin.DefaultRegistry.RegisterFactory(source, jsplugin.Options{})
	require.NoError(t, err)
	t.Cleanup(func() {
		constant.TaskPluginEnabled = originalEnabled
		jsplugin.DefaultRegistry.SetEnabled(originalEnabled)
		common.OptionMap = originalMap
	})

	_, ok := jsplugin.DefaultRegistry.Get(key)
	require.True(t, ok)

	require.NoError(t, updateOptionMap("TaskPluginEnabled", "false"))

	assert.False(t, constant.TaskPluginEnabled)
	assert.EqualValues(t, "false", common.OptionMap["TaskPluginEnabled"])
	_, ok = jsplugin.DefaultRegistry.Get(key)
	assert.False(t, ok)

	require.NoError(t, updateOptionMap("TaskPluginEnabled", "true"))
	_, ok = jsplugin.DefaultRegistry.Get(key)
	assert.True(t, ok)
}

func TestTaskPluginDisabledFactoryKeysOptionUpdatesRegistry(t *testing.T) {
	originalMap := common.OptionMap
	common.OptionMap = map[string]string{}
	const key = "option-factory-off"
	source := `
export const meta = {apiVersion: 1, key: "option-factory-off", name: "Option Factory", version: "1.0.0", author: {name: "Test"}, models: ["option-factory-model"], fetchMode: "per_task"};
export function buildSubmitRequest() { return {}; }
export function parseSubmitResponse() { return {}; }
export function buildQueryRequest() { return {}; }
export function parseTaskResult() { return {}; }
`
	_, err := jsplugin.DefaultRegistry.RegisterFactory(source, jsplugin.Options{})
	require.NoError(t, err)
	t.Cleanup(func() {
		jsplugin.DefaultRegistry.SetDisabledFactoryKeys(nil)
		common.OptionMap = originalMap
	})

	_, ok := jsplugin.DefaultRegistry.Get(key)
	require.True(t, ok)

	require.NoError(t, updateOptionMap(setting.TaskPluginDisabledFactoryKeysKey, `["option-factory-off"]`))

	assert.EqualValues(t, `["option-factory-off"]`, common.OptionMap[setting.TaskPluginDisabledFactoryKeysKey])
	_, ok = jsplugin.DefaultRegistry.Get(key)
	assert.False(t, ok)
	assert.EqualValues(t, []string{key}, jsplugin.DefaultRegistry.Snapshot().DisabledFactory)
}

func TestTaskPluginGatewayIDConvergesUnderConcurrentCreation(t *testing.T) {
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
			db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: "gateway_id_test_"}})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			if dialect == "sqlite" {
				// Each connection to :memory: is a separate database.
				sqlDB.SetMaxOpenConns(1)
			}
			previousDB := DB
			DB = db
			t.Cleanup(func() {
				require.NoError(t, db.Migrator().DropTable(&Option{}))
				DB = previousDB
				require.NoError(t, sqlDB.Close())
			})
			require.NoError(t, db.AutoMigrate(&Option{}))
			var version string
			query := "SELECT version()"
			if dialect == "sqlite" {
				query = "SELECT sqlite_version()"
			}
			require.NoError(t, db.Raw(query).Scan(&version).Error)
			t.Logf("database version: %s", version)

			const callers = 8
			ids := make([]string, callers)
			errs := make([]error, callers)
			start := make(chan struct{})
			var callersDone sync.WaitGroup
			for i := range callers {
				callersDone.Go(func() {
					<-start
					ids[i], errs[i] = GetTaskPluginGatewayID()
				})
			}
			close(start)
			callersDone.Wait()

			for i := range callers {
				require.NoError(t, errs[i])
				assert.Equal(t, ids[0], ids[i])
			}
			assert.Regexp(t, `^[0-9a-f]{64}$`, ids[0])
			var rows int64
			require.NoError(t, db.Model(&Option{}).Where(&Option{Key: TaskPluginGatewayIDKey}).Count(&rows).Error)
			assert.EqualValues(t, 1, rows)
			again, err := GetTaskPluginGatewayID()
			require.NoError(t, err)
			assert.Equal(t, ids[0], again)
		})
	}
}
