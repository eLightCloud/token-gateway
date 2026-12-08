package service

import (
	"context"
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

// Each successful polling pass commits its cursor with its leased task result.
// An older result with no cursor starts a new scan at the beginning.
func lastTaskTimeoutCursor(ctx context.Context) (model.TaskTimeoutCursor, error) {
	var last model.SystemTask
	err := model.DB.WithContext(ctx).Select("result").
		Where("type = ? AND status = ?", model.SystemTaskTypeAsyncTaskPoll, model.SystemTaskStatusSucceeded).
		Order("id DESC").Limit(1).Find(&last).Error
	if err != nil {
		return model.TaskTimeoutCursor{}, fmt.Errorf("read task timeout cursor: %w", err)
	}
	var summary TaskPollSummary
	if last.Result != "" {
		if err := common.UnmarshalJsonStr(last.Result, &summary); err != nil {
			return model.TaskTimeoutCursor{}, fmt.Errorf("decode task timeout cursor: %w", err)
		}
	}
	return summary.TimeoutCursor, nil
}
