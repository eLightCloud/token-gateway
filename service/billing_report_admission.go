package service

import (
	"database/sql"
	"math"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const billingReportResourceLimit = 60

// Refreshing snapshots gives way to the foreground connection pool and the
// instance's existing container-aware CPU and memory monitor.
type billingReportAdmission struct {
	pools []*sql.DB
}

var billingReportPoolLoad struct {
	sync.Mutex
	main, logs *sql.DB
	samples    [2]billingReportPoolSample
}

type billingReportPoolSample struct {
	at, busyUntil time.Time
	stats         sql.DBStats
}

func newBillingReportAdmission() *billingReportAdmission {
	gate := &billingReportAdmission{}
	if pool, err := model.DB.DB(); err == nil {
		gate.pools = append(gate.pools, pool)
		if model.LOG_DB != nil && model.LOG_DB != model.DB {
			if logs, err := model.LOG_DB.DB(); err == nil && logs != pool {
				gate.pools = append(gate.pools, logs)
			}
		}
	}
	return gate
}

func (g *billingReportAdmission) available() bool {
	now := time.Now()
	if len(g.pools) == 0 {
		return false
	}
	var logs *sql.DB
	if len(g.pools) > 1 {
		logs = g.pools[1]
	}
	billingReportPoolLoad.Lock()
	defer billingReportPoolLoad.Unlock()
	if g.pools[0] != billingReportPoolLoad.main || logs != billingReportPoolLoad.logs {
		billingReportPoolLoad.main, billingReportPoolLoad.logs = g.pools[0], logs
		billingReportPoolLoad.samples = [2]billingReportPoolSample{}
	}
	available := !billingReportEnforceHostLimits || billingReportResourcesAvailable(common.GetSystemStatus(), now)
	for i, pool := range g.pools {
		stats := pool.Stats()
		sample := &billingReportPoolLoad.samples[i]
		wait := stats.WaitCount - sample.stats.WaitCount
		duration := stats.WaitDuration - sample.stats.WaitDuration
		if !sample.at.IsZero() && now.Sub(sample.at) <= 2*time.Minute &&
			wait > 0 && duration/time.Duration(wait) > 10*time.Millisecond {
			sample.busyUntil = now.Add(10 * time.Second)
		}
		sample.stats, sample.at = stats, now
		if now.Before(sample.busyUntil) || (stats.MaxOpenConnections > 0 && stats.InUse*5 >= stats.MaxOpenConnections*4) {
			available = false
		}
	}
	return available
}

func billingReportResourcesAvailable(s common.SystemStatus, now time.Time) bool {
	return common.GetPerformanceMonitorConfig().Enabled && !s.SampledAt.IsZero() &&
		now.Sub(s.SampledAt) <= 30*time.Second && !now.Before(s.SampledAt) &&
		s.CPUAvailable && s.MemoryAvailable &&
		!math.IsNaN(s.CPUUsage) && s.CPUUsage >= 0 && s.CPUUsage <= billingReportResourceLimit &&
		!math.IsNaN(s.MemoryUsage) && s.MemoryUsage >= 0 && s.MemoryUsage <= billingReportResourceLimit
}
