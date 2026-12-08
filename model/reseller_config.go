package model

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const ResellerRatioScale int64 = 1_000_000

var resellerRatioPattern = regexp.MustCompile(`^[0-9](\.[0-9]{1,6})?$`)

func ParseResellerRatio(value string) (int64, error) {
	return parseResellerRatio(value, maxResellerConsumptionRatio)
}

func parseResellerRatio(value string, maxRatio int64) (int64, error) {
	if !resellerRatioPattern.MatchString(value) {
		return 0, ErrResellerInvalid
	}
	whole, fraction, _ := strings.Cut(value, ".")
	integer, _ := strconv.ParseInt(whole, 10, 64)
	fraction += strings.Repeat("0", 6-len(fraction))
	part, _ := strconv.ParseInt(fraction, 10, 64)
	ratio := integer*ResellerRatioScale + part
	if ratio < 1 || ratio > maxRatio {
		return 0, ErrResellerInvalid
	}
	return ratio, nil
}

type ResellerConfigHead struct {
	UserID   int   `gorm:"primaryKey;autoIncrement:false" json:"user_id"`
	Revision int64 `json:"revision"`
}
type ResellerConfigItem struct {
	Model                   string `json:"model"`
	ChannelID               int    `json:"channel_id"`
	ChannelName             string `json:"channel_name,omitempty"`
	RequiredBaseModel       string `json:"required_base_model,omitempty"`
	Unavailable             bool   `json:"unavailable,omitempty"`
	OutsideProcurementScope bool   `json:"outside_procurement_scope,omitempty"`
	EffectiveCustomerRatio  string `json:"effective_customer_ratio,omitempty"`
	Authorized              bool   `json:"authorized"`
	Ratio                   string `json:"ratio"`
	RatioConfigured         *bool  `json:"ratio_configured,omitempty"`
}
type ResellerConfigInput struct {
	ExpectedRevision int64                 `json:"expected_revision"`
	Items            []ResellerConfigItem  `json:"items"`
	RealtimePricing  *RealtimePricingInput `json:"realtime_pricing,omitempty"`
}
type ResellerConfigView struct {
	Revision        int64                  `json:"revision"`
	Items           []ResellerConfigItem   `json:"items"`
	RealtimePricing *RealtimePricingConfig `json:"realtime_pricing,omitempty"`
}

// ResellerManageTarget scopes every dedicated resource before reading its data.
func ResellerManageTarget(tx *gorm.DB, operatorID, targetID int, admin bool) error {
	var operator User
	if err := tx.First(&operator, operatorID).Error; err != nil {
		return fmt.Errorf("%w: %w", ErrDatabase, err)
	}
	if operator.Status != common.UserStatusEnabled {
		return ErrResellerForbidden
	}
	identity, err := GetResellerIdentity(tx, targetID)
	if err != nil {
		return err
	}
	if admin {
		if operator.ResellerKind != "" || operator.Role < common.RoleAdminUser {
			return ErrResellerForbidden
		}
		if identity != nil && identity.Kind == "agent_customer" {
			return ErrResellerForbidden
		}
		var target User
		if err := tx.First(&target, targetID).Error; err != nil {
			return fmt.Errorf("%w: %w", ErrDatabase, err)
		}
		return nil
	}
	parent, err := GetResellerIdentity(tx, operatorID)
	if err != nil {
		return err
	}
	if parent == nil || parent.Kind != "agent" || parent.Activation != "active" {
		return ErrResellerForbidden
	}
	var account ResellerAccount
	if err := tx.First(&account, "user_id = ?", operatorID).Error; err != nil {
		return fmt.Errorf("%w: %w", ErrDatabase, err)
	}
	if !account.Enabled {
		return ErrResellerForbidden
	}
	if identity == nil || identity.Kind != "agent_customer" || identity.AgentUserID != operatorID {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func ReadResellerConfig(tx *gorm.DB, userID int) (*ResellerConfigView, error) {
	maxRatio, err := resellerConfigMaxRatio(tx, userID)
	if err != nil {
		return nil, err
	}
	return readResellerConfig(tx, userID, maxRatio)
}

func readResellerConfig(tx *gorm.DB, userID int, maxRatio int64) (*ResellerConfigView, error) {
	var head ResellerConfigHead
	err := tx.First(&head, "user_id = ?", userID).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("%w: %w", ErrDatabase, err)
	}
	var rows []ResellerModelConfig
	if err := tx.Where("user_id = ?", userID).Order("id").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDatabase, err)
	}
	view := &ResellerConfigView{Revision: head.Revision, Items: make([]ResellerConfigItem, 0, len(rows))}
	for _, row := range rows {
		if row.ModelKey != fmt.Sprintf("%x", sha256.Sum256([]byte(row.Model))) || row.Ratio < 1 || row.Ratio > maxRatio {
			return nil, ErrResellerDataCorrupt
		}
		view.Items = append(view.Items, ResellerConfigItem{Model: row.Model, ChannelID: row.ChannelID, Authorized: row.Authorized, Ratio: formatPersonalRatio(row.Ratio), RatioConfigured: row.ProcurementBaseRatioConfigured})
	}
	return view, nil
}

// SaveResellerConfig replaces one subject's matrix under an optimistic revision.
// Revoked parent grants remain stored on the child and may be restored later.
func SaveResellerConfig(operatorID, userID int, admin bool, input ResellerConfigInput) (*ResellerConfigView, error) {
	if input.ExpectedRevision < 0 || len(input.Items) > 10000 || (admin && input.RealtimePricing != nil) {
		return nil, ErrResellerInvalid
	}
	var saved *ResellerConfigView
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := ResellerManageTarget(tx, operatorID, userID, admin); err != nil {
			return err
		}
		if err := guardRealtimeLegacyWriteTx(tx, userID, input); err != nil {
			return err
		}
		maxRatio, err := resellerConfigMaxRatio(tx, userID)
		if err != nil {
			return err
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&ResellerConfigHead{UserID: userID}).Error; err != nil {
			return err
		}
		result := tx.Model(&ResellerConfigHead{}).Where("user_id = ? AND revision = ?", userID, input.ExpectedRevision).Update("revision", gorm.Expr("revision + 1"))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			var head ResellerConfigHead
			if err := lockForUpdate(tx).First(&head, "user_id = ?", userID).Error; err != nil {
				return err
			}
			return &ResellerRevisionConflictError{Revision: head.Revision}
		}
		var previous []ResellerModelConfig
		if err := tx.Where("user_id = ?", userID).Find(&previous).Error; err != nil {
			return err
		}
		parent := map[string]int64{}
		legacyCustomerPricing := false
		old := map[string]ResellerModelConfig{}
		for _, item := range previous {
			old[fmt.Sprintf("%s:%d", item.Model, item.ChannelID)] = item
		}
		if !admin {
			phase, err := RealtimePricingPhase(tx)
			if err != nil {
				return err
			}
			legacyCustomerPricing = phase == "legacy"
			var rows []ResellerModelConfig
			if err := tx.Where("user_id = ? AND authorized = ?", operatorID, true).Find(&rows).Error; err != nil {
				return err
			}
			for _, row := range rows {
				parent[fmt.Sprintf("%s:%d", row.Model, row.ChannelID)] = row.Ratio
			}
		}
		rows := make([]ResellerModelConfig, 0, len(input.Items))
		seen := map[string]bool{}
		normalized := make([]ResellerConfigItem, 0, len(input.Items))
		for _, item := range input.Items {
			item.ChannelName, item.EffectiveCustomerRatio, item.Unavailable = "", "", false
			item.RequiredBaseModel = ""
			item.OutsideProcurementScope = false
			value := item.Ratio
			if value == "" {
				value = "1"
			}
			ratio, err := parseResellerRatio(value, maxRatio)
			if err != nil || item.Model == "" || len(item.Model) > 512 || item.ChannelID <= 0 {
				return ErrResellerInvalid
			}
			key := fmt.Sprintf("%s:%d", item.Model, item.ChannelID)
			if seen[key] {
				return ErrResellerInvalid
			}
			seen[key] = true
			prior, existed := old[key]
			configured, err := procurementBaseRatioConfigured(item, ratio, prior.hasConfiguredProcurementBaseRatio(), maxRatio == maxResellerProcurementRatio)
			if err != nil {
				return err
			}
			item.RatioConfigured = nil
			if configured {
				item.RatioConfigured = &configured
			}
			procurement, granted := parent[key]
			if !admin && item.Authorized && !granted && (!existed || !prior.Authorized || prior.Ratio != ratio || configured != prior.hasConfiguredProcurementBaseRatio()) {
				return ErrResellerForbidden
			}
			if legacyCustomerPricing && granted && (ratio != ResellerRatioScale || configured) {
				if err := validateLegacyResellerPromotion(item, prior, existed, configured, ratio, procurement); err != nil {
					return err
				}
			}
			if maxRatio == maxResellerConsumptionRatio {
				var channel Channel
				if err := tx.Select("id", "models").First(&channel, item.ChannelID).Error; err != nil {
					if !errors.Is(err, gorm.ErrRecordNotFound) {
						return err
					}
					if !existed || !canRetainUnavailableResellerChannel(prior, item.Authorized, ratio, configured, false) {
						return ErrResellerInvalid
					}
				} else if !existed && !strings.Contains(","+channel.Models+",", ","+item.Model+",") {
					return ErrResellerInvalid
				}
			}
			item.Ratio = formatPersonalRatio(ratio)
			normalized = append(normalized, item)
			rows = append(rows, ResellerModelConfig{UserID: userID, ModelKey: fmt.Sprintf("%x", sha256.Sum256([]byte(item.Model))), Model: item.Model, ChannelID: item.ChannelID, Authorized: item.Authorized, Ratio: ratio, ProcurementBaseRatioConfigured: item.RatioConfigured, Revision: input.ExpectedRevision + 1})
		}
		if maxRatio == maxResellerProcurementRatio {
			if err := validateResellerAuthorizationAvailability(tx, rows, old); err != nil {
				return err
			}
		}
		if err := tx.Where("user_id = ?", userID).Delete(&ResellerModelConfig{}).Error; err != nil {
			return err
		}
		if len(rows) > 0 {
			if err := tx.Create(&rows).Error; err != nil {
				return err
			}
		}
		snapshot, err := common.Marshal(normalized)
		if err != nil {
			return err
		}
		saved = &ResellerConfigView{Revision: input.ExpectedRevision + 1, Items: normalized}
		if err := tx.Create(&ResellerConfigRevision{UserID: userID, Revision: saved.Revision, OperatorID: operatorID, Snapshot: string(snapshot), CreatedAt: common.GetTimestamp()}).Error; err != nil {
			return err
		}
		if input.RealtimePricing != nil {
			saved.RealtimePricing, err = saveCustomerModelPricing(tx, operatorID, userID, *input.RealtimePricing)
		}
		return err
	})
	if err != nil {
		return nil, resellerWriteError(err)
	}
	return saved, nil
}
