package controller

import (
	"context"
	"errors"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service/authz"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

// The queue may outlive the operator's permissions. Recheck them before
// starting any worker, and never substitute the scheduled probe account.
func (payload channelTestTaskPayload) bindManualChannelTestActor(ctx context.Context) (context.Context, error) {
	if !payload.BillActor || !payload.Notify || payload.ActorID <= 0 || payload.Mode != operation_setting.ChannelTestModeScheduledAll {
		return nil, errors.New("manual channel test requires an authorized billing account")
	}
	user, err := model.GetUserById(payload.ActorID, false)
	if err != nil {
		return nil, err
	}
	if user.Status != common.UserStatusEnabled || user.Role < common.RoleAdminUser || !authz.Can(user.Id, user.Role, authz.ChannelOperate) {
		return nil, errors.New("manual channel test operator is no longer authorized")
	}
	return withManualChannelTest(ctx, user.Id), nil
}
