package model

import (
	"context"
	"errors"
	"slices"

	"github.com/QuantumNous/new-api/common"
)

// TaskTimeoutCursor identifies the last inspected row in a pass. Keeping its
// cutoff fixed lets the scan wrap even as more tasks reach their deadline.
type TaskTimeoutCursor struct {
	SubmitTime int64 `json:"submit_time"`
	ID         int64 `json:"id"`
	Cutoff     int64 `json:"cutoff"`
}

func (task *Task) UsesSeedanceDualBilling() bool {
	billing := task.PrivateData.BillingContext
	return billing != nil && billing.SeedanceBillingVersion == SeedanceAdditiveBilling
}

func timedOutTaskPage(ctx context.Context, cutoff int64, limit int, after *TaskTimeoutCursor) ([]*Task, error) {
	query := DB.WithContext(ctx).
		Where("status NOT IN ?", []TaskStatus{TaskStatusFailure, TaskStatusSuccess}).
		Where("submit_time < ?", cutoff)
	if after != nil {
		query = query.Where("(submit_time > ? OR (submit_time = ? AND id > ?))", after.SubmitTime, after.SubmitTime, after.ID)
	}
	var tasks []*Task
	err := query.Order("submit_time, id").Limit(limit).Find(&tasks).Error
	return tasks, err
}

// ScanTimedOutGenerationTasks reads one page of unfinished tasks, including
// protected ones in the page budget. Status writers recheck protection under
// lock, since an execution can finish after this snapshot.
func ScanTimedOutGenerationTasks(ctx context.Context, cutoff int64, limit int, after TaskTimeoutCursor) ([]*Task, TaskTimeoutCursor, error) {
	if limit <= 0 {
		return nil, after, errors.New("task timeout scan requires a positive limit")
	}
	var start *TaskTimeoutCursor
	if after.ID != 0 {
		// A longer configured timeout must take effect immediately.
		cutoff = min(cutoff, after.Cutoff)
		start = &after
	}
	tasks, err := timedOutTaskPage(ctx, cutoff, limit, start)
	if err != nil {
		return nil, after, err
	}
	var next TaskTimeoutCursor
	if len(tasks) == limit {
		last := tasks[len(tasks)-1]
		next = TaskTimeoutCursor{SubmitTime: last.SubmitTime, ID: last.ID, Cutoff: cutoff}
	}

	var dualIDs []int64
	for _, task := range tasks {
		if task.UsesSeedanceDualBilling() {
			dualIDs = append(dualIDs, task.ID)
		}
	}
	if len(dualIDs) == 0 {
		return tasks, next, nil
	}

	// Match public task IDs in the database (using its collation), but
	// apply protection only to the dual-billed task rows in this page.
	var executions []struct {
		TaskRowID int64
		SeedanceEnhanceExecution
	}
	err = DB.WithContext(ctx).Model(&SeedanceEnhanceExecution{}).
		Select("tasks.id AS task_row_id, seedance_enhance_executions.stage, seedance_enhance_executions.lease_until").
		Joins("JOIN tasks ON tasks.task_id = seedance_enhance_executions.task_id").
		Where("tasks.id IN ?", dualIDs).Find(&executions).Error
	if err != nil {
		return nil, after, err
	}
	now := common.GetTimestamp()
	protected := make(map[int64]bool, len(executions))
	for _, execution := range executions {
		if execution.ProtectsCompletedVideo(now) {
			protected[execution.TaskRowID] = true
		}
	}
	tasks = slices.DeleteFunc(tasks, func(task *Task) bool { return protected[task.ID] })
	return tasks, next, nil
}
