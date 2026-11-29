package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"gorm.io/gorm"
)

// Failed diagnostic deliveries are stored on the node that observed the call.
// Main-database outages can otherwise prevent both the write and its recovery
// record. Use the existing local log directory so retries survive restarts.
type channelBillDiagnosticDelivery struct {
	Attempts []model.ChannelBillAttempt
	Cost     *model.ChannelBillCost
}

func channelBillDiagnosticRetryDir() string {
	return filepath.Join(*common.LogDir, "channel-bill-diagnostic-retry")
}

func saveChannelBillDiagnosticRetry(dir string, delivery channelBillDiagnosticDelivery) error {
	payload, err := common.Marshal(delivery)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".pending-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(payload); err != nil {
		_ = file.Close()
		return err
	}
	syncErr := file.Sync()
	closeErr := file.Close()
	if syncErr != nil {
		return syncErr
	}
	if closeErr != nil {
		return closeErr
	}
	id := delivery.Attempts[len(delivery.Attempts)-1].ID
	return os.Rename(file.Name(), filepath.Join(dir, id+".json"))
}

func replayChannelBillDiagnosticRetries(ctx context.Context, db *gorm.DB, dir string) {
	files, err := os.ReadDir(dir)
	if err != nil {
		if !os.IsNotExist(err) {
			common.ReportOperationsFault("channel_bill_test_dispatch_retry_read")
		}
		return
	}
	processed := 0
	for _, entry := range files {
		if ctx.Err() != nil || processed >= 64 {
			return
		}
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		payload, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		var delivery channelBillDiagnosticDelivery
		if err != nil || common.Unmarshal(payload, &delivery) != nil || len(delivery.Attempts) == 0 {
			common.ReportOperationsFault("channel_bill_test_dispatch_retry_read")
			continue
		}
		write, cancel := context.WithTimeout(ctx, time.Second)
		err = model.SaveChannelBillDiagnostic(write, db, delivery.Attempts, delivery.Cost)
		cancel()
		processed++
		if err != nil {
			common.ReportOperationsFault("channel_bill_test_dispatch_write")
			logger.LogWarn(ctx, fmt.Sprintf("channel diagnostic retry %s remains pending: %v", entry.Name(), err))
			continue
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			common.ReportOperationsFault("channel_bill_test_dispatch_retry_remove")
		}
	}
}

func StartChannelBillDiagnosticRecovery() {
	db, dir := model.DB, channelBillDiagnosticRetryDir()
	if db == nil {
		return
	}
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			replayChannelBillDiagnosticRetries(ctx, db, dir)
			cancel()
			<-ticker.C
		}
	}()
}
