package service

import (
	"context"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

// StartSeedanceUsagePublication reconciles confirmed enhanced-video orders into
// the log database. Billing and task completion do not depend on its availability.
func StartSeedanceUsagePublication() {
	if !common.IsMasterNode {
		return
	}
	go func() {
		var after uint
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			next, err := model.SyncSeedanceUsageBatch(ctx, after, 32)
			cancel()
			after = next
			if err != nil {
				common.SysError(common.LogText("Failed to publish Seedance usage logs: %s", err.Error()))
			}
			if next == 0 || err != nil {
				<-ticker.C
			}
		}
	}()
}
