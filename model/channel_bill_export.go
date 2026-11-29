package model

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const channelBillExportBatch = 4000

type ChannelBillExportJob struct {
	ID       string `gorm:"size:64;primaryKey"`
	From     int64  `gorm:"column:range_start"`
	Until    int64  `gorm:"column:range_end"`
	Channel  *int
	Source   string `gorm:"size:12"`
	Version  string `gorm:"size:100"`
	State    string `gorm:"size:16;index"`
	LastAt   int64
	LastID   int64
	RetryAt  int64
	Chunks   int
	Deadline int64 `gorm:"index"`
}

type ChannelBillExportChunk struct {
	JobID   string `gorm:"size:64;primaryKey"`
	Number  int    `gorm:"primaryKey;autoIncrement:false"`
	Payload []byte `gorm:"not null"`
}

func findChannelBillExport(ctx context.Context, scope ChannelBillScope, version, source string) (*ChannelBillExportJob, error) {
	read := ChannelBillRead{Tests: source == "tests", Calls: source == "calls"}
	if _, err := ReadPublishedChannelBill(ctx, scope, version, read); err != nil {
		return nil, err
	}
	payload, err := common.Marshal([]any{common.BillingReportFormat, scope, version, source})
	if err != nil {
		return nil, err
	}
	return &ChannelBillExportJob{ID: fmt.Sprintf("%x", sha256.Sum256(payload)), From: scope.From, Until: scope.Until,
		Channel: scope.ChannelID, Version: version, Source: source, State: "queued", Deadline: common.GetTimestamp() + 3600}, nil
}

func ReadPreparedChannelBillExport(ctx context.Context, scope ChannelBillScope, version, source string) (*ChannelBillExportJob, error) {
	job, err := findChannelBillExport(ctx, scope, version, source)
	if err != nil {
		return nil, err
	}
	var published ChannelBillExportJob
	if err := DB.WithContext(ctx).Where("id = ? AND deadline > ?", job.ID, common.GetTimestamp()).Limit(1).Find(&published).Error; err != nil {
		return nil, err
	}
	return &published, nil
}

func QueueChannelBillExport(ctx context.Context, scope ChannelBillScope, version, source string) (*ChannelBillExportJob, error) {
	job, err := findChannelBillExport(ctx, scope, version, source)
	if err != nil {
		return nil, err
	}
	now := common.GetTimestamp()
	err = DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(job).Error; err != nil {
			return err
		}
		if err := lockForUpdate(tx).First(job, "id = ?", job.ID).Error; err != nil {
			return err
		}
		if job.Deadline > now {
			return nil
		}
		if err := tx.Where("job_id = ?", job.ID).Delete(&ChannelBillExportChunk{}).Error; err != nil {
			return err
		}
		job.State, job.LastAt, job.LastID, job.RetryAt, job.Chunks, job.Deadline = "queued", 0, 0, 0, 0, now+3600
		return tx.Select("state", "last_at", "last_id", "retry_at", "chunks", "deadline").Updates(job).Error
	})
	return job, err
}

func BuildNextChannelBillExport(ctx context.Context) (bool, error) {
	now := common.GetTimestamp()
	var job ChannelBillExportJob
	query := DB.WithContext(ctx).Where("state = ? AND deadline > ? AND retry_at <= ?", "queued", now, now).Order("deadline, id").Limit(1)
	if err := query.Find(&job).Error; err != nil || job.ID == "" {
		return false, err
	}
	var buf bytes.Buffer
	compressed := gzip.NewWriter(&buf)
	writer := csv.NewWriter(compressed)
	if job.Chunks == 0 {
		if _, err := compressed.Write([]byte("\xef\xbb\xbf")); err != nil {
			return false, err
		}
	}
	scope := ChannelBillScope{From: job.From, Until: job.Until, ChannelID: job.Channel}
	read := ChannelBillRead{View: "entries", Tests: job.Source == "tests", Calls: job.Source == "calls",
		AfterAt: job.LastAt, AfterID: job.LastID, BatchLimit: channelBillExportBatch}
	if job.Chunks == 0 {
		read.Begin = func(bill *ChannelBill) error {
			if err := WriteChannelBillCSVMetadata(writer, scope, bill, job.Source); err != nil {
				return err
			}
			return writer.Write(ChannelBillDetailCSVHeader(job.Source))
		}
	}
	seen, lastAt, lastID := 0, job.LastAt, job.LastID
	read.Emit = func(row ChannelBillEntry) error {
		seen++
		lastAt, lastID = row.At, row.Key
		return writer.Write(ChannelBillDetailCSVRow(row, job.Source, common.BillingCSVText))
	}
	if _, err := ReadPublishedChannelBill(ctx, scope, job.Version, read); err != nil {
		if err == ErrChannelBillVersionChanged {
			return true, DB.WithContext(ctx).Model(&job).Where("state = ?", "queued").Update("state", "expired").Error
		}
		if ctx.Err() == nil {
			retryErr := DB.WithContext(ctx).Model(&job).Where("state = ? AND chunks = ?", "queued", job.Chunks).Update("retry_at", now+60).Error
			if retryErr != nil {
				return false, fmt.Errorf("channel bill export retry: %w", errors.Join(err, retryErr))
			}
		}
		return false, err
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return false, err
	}
	if err := compressed.Close(); err != nil {
		return false, err
	}
	state := "queued"
	if seen < channelBillExportBatch {
		state = "ready"
	}
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := validateHeavyStatsPermitTx(tx, ctx); err != nil {
			return err
		}
		var current ChannelBillExportJob
		if err := lockForUpdate(tx).First(&current, "id = ?", job.ID).Error; err != nil {
			return err
		}
		if current.State != "queued" || current.Chunks != job.Chunks || current.Deadline != job.Deadline {
			return nil
		}
		if err := tx.Create(&ChannelBillExportChunk{JobID: job.ID, Number: job.Chunks, Payload: buf.Bytes()}).Error; err != nil {
			return err
		}
		return tx.Model(&current).Updates(map[string]any{"state": state, "last_at": lastAt, "last_id": lastID, "chunks": job.Chunks + 1, "deadline": now + 3600}).Error
	})
	return err == nil, err
}

func ChannelBillDetailCSVHeader(source string) []string {
	amount := "消费金额"
	if source != "" {
		amount = "成本金额"
	}
	header := []string{"时间（北京时间）", "渠道编号", "渠道", "模型", "输入 Token", "输出 Token", amount, "币种", "请求 ID", "上游请求 ID", "原始额度"}
	if source != "" {
		header = append(header, "派发编号", "派发状态", "成本依据", "原币金额", "原币币种", "费用凭证", "USD换算汇率", "汇率依据", "发起人编号", "触发方式", "任务编号")
	}
	return header
}

func ChannelBillDetailCSVRow(row ChannelBillEntry, source string, escape func(string) string) []string {
	prompt, completion, quota := strconv.FormatInt(row.Prompt, 10), strconv.FormatInt(row.Completion, 10), strconv.FormatInt(row.Quota, 10)
	if source == "calls" || (source == "tests" && row.AttemptID != "" && row.Outcome != "test_completed") {
		prompt, completion = "", ""
	}
	item := []string{time.Unix(row.At, 0).In(BillingDailyPilotZone).Format(time.DateTime), strconv.Itoa(row.ChannelID), escape(row.Channel), escape(row.Model),
		prompt, completion, row.Amount, "USD", escape(row.Request), escape(row.Upstream), quota}
	if source != "" {
		if source != "tests" || row.AttemptID != "" {
			item[10] = ""
		}
		item = append(item, escape(row.AttemptID), escape(row.Outcome))
		if cost := row.Cost; cost != nil {
			item = append(item, channelBillCostSourceText(cost.Source), cost.Original, cost.Currency, escape(cost.Reference), cost.Rate, escape(cost.RateReference))
		} else {
			item = append(item, "待确认", "", "", "", "", "")
		}
		actor := ""
		if row.ActorID > 0 {
			actor = strconv.Itoa(row.ActorID)
		}
		item = append(item, actor, escape(row.Trigger), escape(row.TaskID))
	}
	return item
}

func WritePreparedChannelBillExport(ctx context.Context, job *ChannelBillExportJob, out io.Writer) error {
	if job.State != "ready" {
		return fmt.Errorf("channel bill export is still being prepared")
	}
	for number := range job.Chunks {
		var chunk ChannelBillExportChunk
		if err := DB.WithContext(ctx).First(&chunk, "job_id = ? AND number = ?", job.ID, number).Error; err != nil {
			return err
		}
		reader, err := gzip.NewReader(bytes.NewReader(chunk.Payload))
		if err != nil {
			return err
		}
		_, err = io.Copy(out, reader)
		reader.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func ChannelBillExportWorkDue() bool {
	if DB == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	var job ChannelBillExportJob
	now := common.GetTimestamp()
	err := DB.WithContext(ctx).Select("id").Where("state = ? AND deadline > ? AND retry_at <= ?", "queued", now, now).Limit(1).Find(&job).Error
	return err == nil && job.ID != ""
}

func channelBillCostSourceText(source string) string {
	switch source {
	case "reconciled":
		return "已对账"
	case "provider":
		return "上游报告"
	case "estimate":
		return "估算"
	default:
		return "待确认"
	}
}
