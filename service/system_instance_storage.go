package service

import "github.com/QuantumNous/new-api/common"

func instanceStorageMetrics(sample common.DeploymentDisk, monitor common.PerformanceMonitorConfig) *SystemInstanceStorageMetrics {
	if !monitor.Enabled || monitor.DiskPath == "" || sample.Path != monitor.DiskPath || sample.Space == nil || sample.Space.Total == 0 {
		return nil
	}
	return &SystemInstanceStorageMetrics{
		TotalBytes: sample.Space.Total, UsedBytes: sample.Space.Used,
		FreeBytes: sample.Space.Free, UsedPercent: sample.Space.UsedPercent,
	}
}
