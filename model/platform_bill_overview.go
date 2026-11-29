package model

import (
	"context"
	"errors"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

type PlatformBillOverview struct {
	Customers          int64  `json:"customers"`
	Agents             int64  `json:"agents"`
	Organizations      int64  `json:"organizations"`
	Channels           int64  `json:"channels"`
	Consumption        string `json:"consumption,omitempty"`
	Records            *int64 `json:"records,omitempty"`
	ConsumptionLimited bool   `json:"consumption_limited,omitempty"`
}

// ReadPlatformBillOverview returns platform-wide account and channel counts. A period
// also includes customer-facing totals from the platform transaction statement.
func ReadPlatformBillOverview(ctx context.Context, period *BillingStatementFilter) (*PlatformBillOverview, error) {
	overview := &PlatformBillOverview{}
	err := WithBillingStatementMainRead(ctx, func(tx *gorm.DB) error {
		if err := customerBillCustomers(tx).Count(&overview.Customers).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Model(&User{}).Joins("JOIN reseller_identities ON reseller_identities.user_id = users.id").
			Where("users.role = ? AND reseller_identities.kind = ?", common.RoleCommonUser, "agent").
			Count(&overview.Agents).Error; err != nil {
			return err
		}
		if err := tx.Model(&Organization{}).Count(&overview.Organizations).Error; err != nil {
			return err
		}
		return tx.Model(&Channel{}).Count(&overview.Channels).Error
	})
	if err != nil {
		return nil, err
	}
	if period == nil {
		return overview, nil
	}
	usd, err := customerBillUSDFormatter()
	if err != nil {
		return nil, err
	}
	filter := BillingStatementFilter{
		View: BillingStatementPlatform, From: period.From, Until: period.Until, AsOf: period.AsOf, USDOnly: true,
	}
	if err := ValidateBillingStatementFilter(filter); err != nil {
		return nil, err
	}
	statement, err := ReadBillingStatement(ctx, filter, 0, false)
	if errors.Is(err, ErrBillingReadLimit) {
		overview.ConsumptionLimited = true
		return overview, nil
	}
	if err != nil {
		return nil, err
	}
	overview.Consumption = usd(statement.Totals.Confirmed)
	overview.Records = &statement.Totals.Records
	return overview, nil
}
