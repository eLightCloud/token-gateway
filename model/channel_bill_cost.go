package model

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
	"golang.org/x/text/currency"
	"gorm.io/gorm"
)

var (
	ErrChannelBillCostInvalid  = errors.New("Invalid channel cost evidence")
	ErrChannelBillCostConflict = errors.New("Channel cost evidence has changed")
	channelBillMoneyPattern    = regexp.MustCompile(`^[0-9]{1,15}(\.[0-9]{1,18})?$`)
	channelBillCurrency        = regexp.MustCompile(`^[A-Z]{3}$`)
)

type ChannelBillCost struct {
	Revision      int    `json:"revision"`
	Source        string `json:"source"`
	Original      string `json:"original_amount"`
	Currency      string `json:"currency"`
	Reference     string `json:"reference"`
	Rate          string `json:"usd_rate,omitempty"`
	RateReference string `json:"rate_reference,omitempty"`
	USD           string `json:"usd,omitempty"`
}

type ChannelBillCostEvidence struct {
	AttemptID string `gorm:"size:36;primaryKey"`
	Revision  int    `gorm:"primaryKey;autoIncrement:false"`
	At        int64
	ActorID   int
	Payload   string `gorm:"type:text;not null"`
}

func normalizeChannelBillCost(input ChannelBillCost) (ChannelBillCost, error) {
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.Original = strings.TrimSpace(input.Original)
	input.Reference = strings.TrimSpace(input.Reference)
	input.Rate = strings.TrimSpace(input.Rate)
	input.RateReference = strings.TrimSpace(input.RateReference)
	input.USD = ""
	if channelBillCostRank(input.Source) == 0 || input.Revision < 0 ||
		!channelBillCurrency.MatchString(input.Currency) || !channelBillMoneyPattern.MatchString(input.Original) ||
		len(input.Reference) == 0 || len(input.Reference) > 256 || len(input.RateReference) > 256 {
		return ChannelBillCost{}, ErrChannelBillCostInvalid
	}
	unit, err := currency.ParseISO(input.Currency)
	if err != nil || unit.String() == "XXX" {
		return ChannelBillCost{}, ErrChannelBillCostInvalid
	}
	amount, err := decimal.NewFromString(input.Original)
	if err != nil {
		return ChannelBillCost{}, ErrChannelBillCostInvalid
	}
	input.Original = amount.String()
	if input.Currency == "USD" {
		if input.Rate != "" || input.RateReference != "" {
			return ChannelBillCost{}, ErrChannelBillCostInvalid
		}
		input.USD = input.Original
		return input, nil
	}
	if input.Rate == "" && input.RateReference == "" {
		return input, nil
	}
	if !channelBillMoneyPattern.MatchString(input.Rate) || input.RateReference == "" {
		return ChannelBillCost{}, ErrChannelBillCostInvalid
	}
	rate, err := decimal.NewFromString(input.Rate)
	if err != nil || !rate.IsPositive() {
		return ChannelBillCost{}, ErrChannelBillCostInvalid
	}
	input.Rate = rate.String()
	input.USD = amount.Mul(rate).String()
	return input, nil
}

func channelBillCostRank(source string) int {
	switch source {
	case "reconciled":
		return 3
	case "provider":
		return 2
	case "estimate":
		return 1
	default:
		return 0
	}
}

// RecordChannelBillCost changes the current reference and the day's dirty
// marker in one transaction. Previous evidence remains available for audit.
func RecordChannelBillCost(ctx context.Context, db *gorm.DB, attemptID string, actorID int, input ChannelBillCost) (*ChannelBillCost, error) {
	input, err := normalizeChannelBillCost(input)
	if err != nil {
		return nil, err
	}
	if db == nil || len(attemptID) == 0 || len(attemptID) > 36 {
		return nil, ErrChannelBillCostInvalid
	}
	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var attempt ChannelBillAttempt
		if err := lockForUpdate(tx).First(&attempt, "id = ?", attemptID).Error; err != nil {
			return err
		}
		now := time.Now()
		if attempt.CostRevision > 0 {
			var stored ChannelBillCostEvidence
			if err := tx.First(&stored, "attempt_id = ? AND revision = ?", attemptID, attempt.CostRevision).Error; err != nil {
				return err
			}
			var current ChannelBillCost
			if err := common.UnmarshalJsonStr(stored.Payload, &current); err != nil {
				return err
			}
			originalRevision := input.Revision
			input.Revision = current.Revision
			if input == current {
				return nil
			}
			input.Revision = originalRevision
			if channelBillCostRank(input.Source) < channelBillCostRank(current.Source) {
				return ErrChannelBillCostConflict
			}
		}
		if input.Revision != attempt.CostRevision {
			return ErrChannelBillCostConflict
		}
		input.Revision++
		payload, err := common.Marshal(input)
		if err != nil {
			return err
		}
		if err := tx.Create(&ChannelBillCostEvidence{AttemptID: attemptID, Revision: input.Revision, At: now.Unix(), ActorID: actorID, Payload: string(payload)}).Error; err != nil {
			return err
		}
		if err := tx.Model(&attempt).Update("cost_revision", input.Revision).Error; err != nil {
			return err
		}
		day := BillingCalendarDay(time.Unix(attempt.OccurredAt, 0)).Unix()
		return tx.Model(&ChannelBillDay{}).Where("day_start = ? AND dirty_at < ?", day, now.UnixNano()).Update("dirty_at", now.UnixNano()).Error
	})
	if err != nil {
		return nil, err
	}
	return &input, nil
}

func ReadChannelBillCostHistory(ctx context.Context, attemptID string) ([]ChannelBillCostEvidence, error) {
	rows := []ChannelBillCostEvidence{}
	err := WithBillingStatementMainRead(ctx, func(tx *gorm.DB) error {
		var attempt ChannelBillAttempt
		if err := tx.First(&attempt, "id = ?", attemptID).Error; err != nil {
			return err
		}
		return tx.Where("attempt_id = ?", attemptID).Order("revision DESC").Limit(50).Find(&rows).Error
	})
	return rows, err
}

func (total *ChannelBillTotals) addCost(entry ChannelBillTotals) error {
	total.CostEvidence += entry.CostEvidence
	total.CostKnown += entry.CostKnown
	for _, pair := range []struct {
		total  *string
		amount string
	}{
		{&total.CostUSD, entry.CostUSD},
		{&total.CostReconciled, entry.CostReconciled},
		{&total.CostReported, entry.CostReported},
		{&total.CostEstimated, entry.CostEstimated},
	} {
		if pair.amount == "" {
			continue
		}
		if *pair.total == "" {
			*pair.total = pair.amount
			continue
		}
		sum, err := decimal.NewFromString(*pair.total)
		if err != nil {
			return err
		}
		amount, err := decimal.NewFromString(pair.amount)
		if err != nil {
			return err
		}
		*pair.total = sum.Add(amount).String()
	}
	return nil
}
