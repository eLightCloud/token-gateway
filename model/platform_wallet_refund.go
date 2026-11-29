package model

import (
	"errors"
	"regexp"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const platformWalletRefundLogPrefix = "platform-wallet-refund:"

var platformRefundNumber = regexp.MustCompile(`^[A-Z0-9][A-Z0-9._-]{0,63}$`)

// PlatformWalletRefund is the durable finance approval and wallet display fact.
type PlatformWalletRefund struct {
	Number         string `gorm:"size:64;primaryKey" json:"refund_number"`
	RequestID      string `gorm:"size:64;not null;index" json:"request_id"`
	EffectiveAt    int64  `gorm:"not null;index:platform_refund_customer_time,priority:2" json:"effective_at"`
	RemainingBase  int    `gorm:"not null" json:"remaining_base"`
	PreviousBase   int64  `json:"previous_base"`
	RequestVersion int64  `json:"request_version"`
	CustomerID     int    `gorm:"not null;index:platform_refund_customer_time,priority:1" json:"customer_id"`
	Model          string `gorm:"type:text" json:"model"`
	RefundQuota    int64  `json:"refund_quota"`
	ApprovedBy     int    `json:"approved_by,omitempty"`
	ApprovedAt     int64  `json:"approved_at,omitempty"`
}

type PlatformWalletRefundInput struct {
	RequestID      string `json:"request_id"`
	Number         string `json:"refund_number"`
	RemainingBase  *int   `json:"remaining_base"`
	EffectiveAt    int64  `json:"effective_at"`
	RequestVersion int64  `json:"request_version"`
}

func (f *PlatformWalletRefundInput) Normalize() error {
	f.RequestID = strings.TrimSpace(f.RequestID)
	f.Number = strings.ToUpper(strings.TrimSpace(f.Number))
	if f.RequestID == "" || len(f.RequestID) > 64 || !platformRefundNumber.MatchString(f.Number) ||
		f.RemainingBase == nil || *f.RemainingBase < 0 || *f.RemainingBase > common.MaxQuota ||
		f.EffectiveAt <= 0 || f.EffectiveAt > common.GetTimestamp() || f.RequestVersion < 0 {
		return ErrResellerInvalid
	}
	return nil
}

func QuotePlatformWalletRefund(input PlatformWalletRefundInput) (*PlatformWalletRefund, error) {
	if err := input.Normalize(); err != nil {
		return nil, err
	}
	var quote *PlatformWalletRefund
	err := DB.Transaction(func(tx *gorm.DB) error {
		var err error
		quote, _, err = platformWalletRefundQuoteTx(tx, input, false)
		return err
	})
	return quote, err
}

func platformWalletRefundQuoteTx(tx *gorm.DB, input PlatformWalletRefundInput, approve bool) (*PlatformWalletRefund, *types.PersonalBillingFact, error) {
	var state ResellerRequest
	query := tx
	if approve {
		query = lockForUpdate(tx)
	}
	if err := query.First(&state, "id = ?", input.RequestID).Error; err != nil {
		return nil, nil, err
	}
	if state.ID != input.RequestID {
		return nil, nil, gorm.ErrRecordNotFound
	}
	var previous PlatformWalletRefund
	err := tx.First(&previous, "number = ?", input.Number).Error
	if err == nil {
		if previous.RequestID != input.RequestID || previous.RemainingBase != *input.RemainingBase || previous.EffectiveAt != input.EffectiveAt {
			return nil, nil, ErrResellerConflict
		}
		return &previous, nil, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, err
	}
	if state.AgentUserID <= 0 || state.OriginalOperationID == "" || state.CustomerQuota == nil || state.AgentQuota == nil || state.BaseQuota <= 0 || state.BaseQuota > int64(common.MaxQuota) ||
		(state.State != "settled" && state.State != "partially_refunded") {
		return nil, nil, ErrResellerForbidden
	}
	identity, err := GetResellerIdentity(tx, state.CustomerUserID)
	if err != nil {
		return nil, nil, err
	}
	if identity == nil || identity.Kind != "agent_customer" || identity.AgentUserID != state.AgentUserID {
		return nil, nil, ErrResellerForbidden
	}
	var funding ResellerFundingSnapshot
	if err := tx.First(&funding, "request_id = ?", state.ID).Error; err != nil {
		return nil, nil, err
	}
	if funding.BillingSource != "wallet" {
		return nil, nil, ErrResellerForbidden
	}
	if input.EffectiveAt < state.OccurredAt || int64(*input.RemainingBase) >= state.BaseQuota {
		return nil, nil, ErrResellerInvalid
	}
	if input.RequestVersion != 0 && input.RequestVersion != state.Version {
		return nil, nil, ErrResellerConflict
	}
	var fact types.PersonalBillingFact
	if err := common.UnmarshalJsonStr(state.Snapshot, &fact); err != nil {
		return nil, nil, err
	}
	var original ResellerBillingReceipt
	if err := tx.First(&original, "operation_id = ?", state.OriginalOperationID).Error; err != nil {
		return nil, nil, err
	}
	var price types.PersonalBillingFact
	if err := common.UnmarshalJsonStr(original.Fact, &price); err != nil {
		return nil, nil, err
	}
	if price.RequestID != state.ID || price.OperationID != original.OperationID || price.Kind != "settle" ||
		price.UserID != state.CustomerUserID || price.AgentUserID != state.AgentUserID ||
		price.CustomerRatio != fact.CustomerRatio || price.PricingVersion != fact.PricingVersion {
		return nil, nil, ErrResellerConflict
	}
	previousAmount, previousClamp, err := RealtimeCustomerQuota(int(state.BaseQuota), price.CustomerRatio, price.PricingVersion)
	if err != nil || previousClamp != nil || int64(previousAmount) != *state.CustomerQuota {
		return nil, nil, ErrResellerConflict
	}
	amount, clamp, err := RealtimeCustomerQuota(*input.RemainingBase, price.CustomerRatio, price.PricingVersion)
	if err != nil {
		return nil, nil, err
	}
	// Only the customer wallet is adjusted. Retain the original procurement,
	// token allowance and task funding, and require a positive wallet credit.
	if clamp != nil || int64(amount) >= *state.CustomerQuota {
		return nil, nil, ErrResellerInvalid
	}
	if fact.RequestID != state.ID || fact.UserID != state.CustomerUserID || fact.AgentUserID != state.AgentUserID ||
		fact.CustomerTarget != *state.CustomerQuota || fact.BaseQuota != state.BaseQuota || fact.AgentTarget != *state.AgentQuota {
		return nil, nil, ErrResellerConflict
	}
	quote := &PlatformWalletRefund{
		Number: input.Number, RequestID: state.ID, EffectiveAt: input.EffectiveAt, RemainingBase: *input.RemainingBase,
		PreviousBase: state.BaseQuota, RequestVersion: state.Version, CustomerID: state.CustomerUserID,
		Model: state.Model, RefundQuota: *state.CustomerQuota - int64(amount),
	}
	fact.Kind = "refund"
	fact.OperationID = PersonalOperationID(state.ID, platformWalletRefundLogPrefix+input.Number)
	fact.ExpectedState = state.State
	fact.PlatformRefundAt = input.EffectiveAt
	fact.BaseQuota, fact.CustomerTarget = int64(*input.RemainingBase), int64(amount)
	return quote, &fact, nil
}

func ApprovePlatformWalletRefund(actor int, input PlatformWalletRefundInput) (*PlatformWalletRefund, *TaskSettlementJournal, error) {
	if err := input.Normalize(); err != nil || input.RequestVersion < 1 || actor <= 0 {
		return nil, nil, ErrResellerInvalid
	}
	var quote *PlatformWalletRefund
	var applied *TaskSettlementJournal
	created := false
	err := DB.Transaction(func(tx *gorm.DB) error {
		var operator User
		if err := lockForUpdate(tx).Select("id", "role", "status").First(&operator, actor).Error; err != nil {
			return err
		}
		if operator.Role != common.RoleRootUser || operator.Status != common.UserStatusEnabled {
			return ErrResellerForbidden
		}
		var fact *types.PersonalBillingFact
		var err error
		quote, fact, err = platformWalletRefundQuoteTx(tx, input, true)
		if err != nil {
			return err
		}
		key := platformWalletRefundLogPrefix + PersonalOperationID(quote.RequestID, platformWalletRefundLogPrefix+quote.Number)
		if fact == nil {
			var pending TaskSettlementJournal
			err := tx.First(&pending, "request_id = ?", key).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			applied = &pending
			return err
		}
		quote.ApprovedBy, quote.ApprovedAt = actor, common.GetTimestamp()
		insert := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(quote)
		if insert.Error != nil {
			return insert.Error
		}
		if insert.RowsAffected != 1 {
			return ErrResellerConflict
		}
		encoded, err := common.Marshal(fact)
		if err != nil {
			return err
		}
		other := NewLogOther()
		other.SetPublic("billing_source", "wallet")
		content, err := common.Marshal([]*common.Message{common.NewMessage("Platform approved wallet refund")})
		if err != nil {
			return err
		}
		log, err := common.Marshal(RecordTaskBillingLogParams{
			UserId: quote.CustomerID, CreatedAt: quote.EffectiveAt, LogType: LogTypeRefund, ModelName: quote.Model,
			ChannelId: fact.ChannelID, Quota: int(quote.RefundQuota), RequestId: quote.RequestID,
			Content: string(content), Other: other,
		})
		if err != nil {
			return err
		}
		journal := &TaskSettlementJournal{
			PersonalFact: string(encoded), RequestId: key, Operation: TaskSettlementOperationRefund,
			ExpectedQuota: int(fact.CustomerTarget + quote.RefundQuota), FinalQuota: int(fact.CustomerTarget),
			UserId: quote.CustomerID, ChannelId: fact.ChannelID, BillingSource: "wallet",
			Delta: -int(quote.RefundQuota), LogPayload: string(log),
		}
		if _, err := ensureTaskSettlementJournalTx(tx, journal); err != nil {
			return err
		}
		applied, created, err = ApplyTaskSettlementJournal(key, tx)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	if created {
		invalidateBillingBalanceCaches(quote.CustomerID, 0, "wallet", false)
	}
	return quote, applied, nil
}

// DeliverPlatformWalletRefundClickHouseLog serializes delivery of this finance
// event when the log store has no relational unique constraint. Both immediate
// delivery and the recovery worker use the same journal lock.
func DeliverPlatformWalletRefundClickHouseLog(params RecordTaskBillingLogParams) (bool, error) {
	if !common.UsingLogDatabase(common.DatabaseTypeClickHouse) || !strings.HasPrefix(params.OperationId, platformWalletRefundLogPrefix) {
		return false, nil
	}
	// Warm the main-DB capability lookup before acquiring the journal connection.
	organizationInvoiceSourceTablesAvailable()
	return true, DB.Transaction(func(tx *gorm.DB) error {
		var journal TaskSettlementJournal
		err := lockForUpdate(tx).Where("request_id = ? AND applied = ?", params.OperationId, true).First(&journal).Error
		if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && journal.LogDone) {
			return nil
		}
		if err != nil {
			return err
		}
		var log Log
		if err := LOG_DB.Where("billing_operation_id = ?", params.OperationId).Limit(1).Find(&log).Error; err != nil {
			return err
		}
		if log.BillingOperationId == nil {
			var username string
			if err := tx.Model(&User{}).Select("username").Where("id = ?", params.UserId).Scan(&username).Error; err != nil {
				return err
			}
			log = Log{UserId: params.UserId, Username: username, CreatedAt: params.CreatedAt, Type: LogTypeRefund,
				Content: params.Content, ModelName: params.ModelName, Quota: params.Quota, ChannelId: params.ChannelId,
				RequestId: params.RequestId, BillingOperationId: &params.OperationId, BillingSource: "wallet", Other: params.Other.JSONString()}
			if err := LOG_DB.Create(&log).Error; err != nil {
				return err
			}
		}
		if err := acknowledgeOrganizationInvoiceLog(&log, tx); err != nil {
			return err
		}
		return markTaskSettlementLogDone(tx, params.OperationId)
	})
}
