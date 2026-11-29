package model

import (
	"errors"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// Existing snapshots were displayed at the configured quota basis. Preserve
// their last published value on upgrade before the background builder restarts.
func seedChannelBillPublishedQuotaBasis(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var option Option
		err := tx.Where(&Option{Key: "QuotaPerUnit"}).Take(&option).Error
		var unit decimal.Decimal
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			unit, err = channelBillUnit()
		case err == nil:
			unit, err = decimal.NewFromString(option.Value)
			if err == nil && !unit.IsPositive() {
				unit, err = channelBillUnit()
			}
		}
		if err != nil {
			return err
		}
		if err := tx.Model(&ChannelBillDay{}).Where("generation <> '' AND COALESCE(quota_per_usd, '') = ''").
			Update("quota_per_usd", unit.String()).Error; err != nil {
			return err
		}
		return tx.Model(&ChannelBillDay{}).Where("generation <> '' AND COALESCE(consumption_generation, '') = ''").Updates(map[string]any{
			"consumption_generation": gorm.Expr("generation"),
			"consumption_dirty_at":   gorm.Expr("dirty_at"),
		}).Error
	})
}
