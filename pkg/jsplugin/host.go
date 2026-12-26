package jsplugin

import (
	"context"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/pluginkit"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

// reservedRouteNamespaces are host paths a plugin route may never enter:
// console pages, assets and the generic task routes. The other host
// namespaces, such as /api, follow the outer router's static routes and are
// decided at admission.
var reservedRouteNamespaces = []string{
	"/assets",
	"/setup",
	"/v1/tasks",
	"/console",
	"/login",
	"/forbidden",
	"/sign-in",
	"/sign-up",
	"/forgot-password",
	"/oauth",
	"/otp",
	"/register",
	"/reset",
	"/privacy-policy",
	"/user-agreement",
	"/about",
	"/pricing",
	"/rankings",
	"/user",
	"/401",
	"/403",
	"/404",
	"/500",
	"/503",
	"/chat2link",
	"/system-settings",
	"/admin",
	"/channels",
	"/chat",
	"/dashboard",
	"/errors",
	"/keys",
	"/models",
	"/organization",
	"/playground",
	"/profile",
	"/reconciliation",
	"/redemption-codes",
	"/request-processing",
	"/reseller",
	"/security",
	"/seedance-assets",
	"/subscriptions",
	"/system-info",
	"/task-plugins",
	"/usage-logs",
	"/users",
	"/wallet",
}

// The settings are read on every use, so values loaded from system settings or the environment
// after this runs still apply.
func init() {
	pluginkit.Configure(pluginkit.Host{
		MemoryLimit:             func() int64 { return int64(max(constant.PluginMemoryLimitMB, 0)) << 20 },
		Concurrency:             func() int { return operation_setting.GetPluginRuntimeSetting().Concurrency },
		MaxParked:               func() int { return operation_setting.GetPluginRuntimeSetting().MaxParked },
		IdlePoolSize:            func() int { return operation_setting.GetPluginRuntimeSetting().IdlePoolSize },
		MaxRequestBodyBytes:     func() int { return constant.MaxRequestBodyMB << 20 },
		MaxStreamEventBytes:     func() int { return constant.StreamScannerMaxBufferMB << 20 },
		ReservedRouteNamespaces: reservedRouteNamespaces,
		ReservedKeys:            []string{"api"},
		Debug:                   logger.LogDebug,
	})
}

// ReplayFixture compiles a plugin, admits its routes as the registry does, and
// runs every fixture case in declaration order (pluginkit.ReplayFixture).
func ReplayFixture(ctx context.Context, source string, data []byte) (FixtureReport, error) {
	return pluginkit.ReplayFixtureWith(ctx, NewRegistry().Register, source, data)
}
