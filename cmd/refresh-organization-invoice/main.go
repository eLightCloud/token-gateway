package main

// refresh-organization-invoice 使用控制台相同的版本校验重算指定组织的月账单。
// 供运维在账期结束、数据补齐后定稿账单使用；
// OA 侧只读引用，不触发本命令。
//
// 用法示例：
//
//	go run ./cmd/refresh-organization-invoice -organization-id 1 -month 2026-08
//
// 升级已发布的日快照。在旧版账单进程停用后执行一次，保留账单版次。
//
//	go run ./cmd/refresh-organization-invoice -migrate-snapshots

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
)

func main() {
	organizationId := flag.Int("organization-id", 0, "organization ID")
	month := flag.String("month", "", "natural month in YYYY-MM (Asia/Shanghai)")
	waitSeconds := flag.Int("wait", 180, "seconds to wait for the async build")
	migrate := flag.Bool("migrate-snapshots", false, "split existing daily invoice snapshots without recalculating")
	flag.Parse()

	if *migrate {
		if *organizationId != 0 || *month != "" {
			fmt.Fprintln(os.Stderr, "snapshot migration applies to all daily publications; omit organization-id and month")
			os.Exit(1)
		}
		common.InitEnv()
		common.IsMasterNode = false
		if err := model.InitDB(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		count, err := model.MigrateOrganizationInvoiceDays(context.Background())
		fmt.Printf("converted daily invoices=%d\n", count)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := run(*organizationId, *month, *waitSeconds); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
}

func run(organizationId int, month string, waitSeconds int) error {
	if organizationId <= 0 || len(month) != 7 {
		return errors.New("organization-id and month (YYYY-MM) are required")
	}
	start, err := time.ParseInLocation("2006-01", month, common.BeijingBillingLocation)
	if err != nil {
		return err
	}
	period, err := model.NewOrganizationInvoicePeriod(start.Format(time.DateOnly), start.AddDate(0, 1, -1).Format(time.DateOnly), time.Now())
	if err != nil {
		return err
	}

	common.InitEnv()
	common.IsMasterNode = false
	if err := model.InitDB(); err != nil {
		return err
	}

	if err := model.InitLogDB(); err != nil {
		return err
	}
	invoice, err := service.ReadOrganizationInvoice(context.Background(), organizationId, period, false, model.InvoiceOverview)
	if err != nil {
		return err
	}
	if invoice.RecalculationToken == "" {
		return errors.New("invoice period is outside the organization's billing history")
	}
	if _, err := service.RecalculateOrganizationInvoice(context.Background(), organizationId, period, invoice.RecalculationToken); err != nil {
		return fmt.Errorf("enqueue refresh: %w", err)
	}

	deadline := time.Now().Add(time.Duration(waitSeconds) * time.Second)
	for {
		time.Sleep(2 * time.Second)
		progress, err := service.GetOrganizationInvoiceProgress(context.Background(), organizationId, period)
		if err != nil {
			return err
		}
		if !progress.Generating {
			published, err := service.ReadOrganizationInvoice(context.Background(), organizationId, period, false, model.InvoiceOverview)
			if err != nil {
				return err
			}
			if published.Coverage == nil || published.GenerationStatus != model.OrganizationInvoiceGenerationStatusReady || published.PreviousPublication || published.FailureReason != "" {
				return fmt.Errorf("invoice refresh incomplete: %s %s", published.GenerationStatus, published.FailureReason)
			}
			fmt.Printf("coverage=%s subtotal_usd=%s covered=%v missing=%v\n", published.Coverage.Status, published.GrossTotalAmountUSD, published.Coverage.CoveredIntervals, published.Coverage.MissingIntervals)
			return nil
		}
		fmt.Printf("day=%s stage=%s\n", progress.Build.Period.StartDate, progress.Build.Stage)
		if time.Now().After(deadline) {
			return errors.New("build did not finish before timeout")
		}
	}
}
