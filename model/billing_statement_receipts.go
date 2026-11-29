package model

import (
	"slices"
	"sort"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/types"
	"gorm.io/gorm"
)

type directStatementChange struct {
	kind  string
	quota int64
}

// Receipts contain cumulative targets. The request, rather than the current
// query batch, owns the history used to reconstruct an incremental change.
func directStatementChanges(tx *gorm.DB, states map[string]ResellerRequest, facts []types.PersonalBillingFact, until int64) (map[string]directStatementChange, error) {
	followups := make(map[string]bool)
	for _, fact := range facts {
		state, ok := states[fact.RequestID]
		if ok && state.CustomerUserID == fact.UserID && state.AgentUserID == 0 && state.OriginalOperationID != "" && state.OriginalOperationID != fact.OperationID &&
			(fact.Kind == "settle" || fact.Kind == "refund") {
			followups[fact.RequestID] = true
		}
	}
	result := make(map[string]directStatementChange)
	err := scanDirectStatementHistories(tx, followups, until, func(id string, chain []directStatementReceipt) {
		first := states[id].OriginalOperationID
		chain = slices.DeleteFunc(chain, func(row directStatementReceipt) bool {
			return row.fact.UserID != states[id].CustomerUserID || row.fact.CustomerTarget < 0 ||
				row.fact.CustomerTarget > int64(common.MaxQuota) || (row.fact.Kind != "settle" && row.fact.Kind != "refund")
		})
		sort.Slice(chain, func(i, j int) bool {
			if chain[i].at != chain[j].at {
				return chain[i].at < chain[j].at
			}
			return chain[i].fact.OperationID == first && chain[j].fact.OperationID != first
		})
		if len(chain) == 0 || chain[0].fact.OperationID != first || chain[0].fact.Kind != "settle" {
			return
		}
		target := chain[0].fact.CustomerTarget
		for index := 1; index < len(chain); index++ {
			next := chain[index]
			if index+1 < len(chain) && next.at == chain[index+1].at {
				break
			}
			delta := next.fact.CustomerTarget - target
			if next.fact.Kind == "refund" && delta > 0 {
				break
			}
			result[next.fact.OperationID] = directStatementChange{next.fact.Kind, delta}
			target = next.fact.CustomerTarget
		}
	})
	return result, err
}

type directStatementReceipt struct {
	fact types.PersonalBillingFact
	at   int64
}

func scanDirectStatementHistories(tx *gorm.DB, requests map[string]bool, until int64, visit func(string, []directStatementReceipt)) error {
	ids := make([]string, 0, len(requests))
	for id := range requests {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for batch := range slices.Chunk(ids, 64) {
		if err := readDirectStatementHistories(tx, batch, until, visit); err != nil {
			return err
		}
	}
	return nil
}

func readDirectStatementHistories(tx *gorm.DB, ids []string, until int64, visit func(string, []directStatementReceipt)) error {
	const historyLimit = 10000
	conditions := make([]string, 0, len(ids))
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		pattern, err := billingReceiptTextPattern("request_id", id)
		if err != nil {
			return err
		}
		conditions = append(conditions, "fact LIKE ? ESCAPE '!'")
		args = append(args, pattern)
	}
	var rows []ResellerBillingReceipt
	if err := tx.Where("occurred_at < ?", until).Where("fact LIKE ?", `%"agent_user_id":0,%`).
		Where("("+strings.Join(conditions, " OR ")+")", args...).Limit(historyLimit + 1).Find(&rows).Error; err != nil {
		return err
	}
	if len(rows) > historyLimit {
		if len(ids) == 1 {
			// Only this original request lacks a complete bounded history.
			return nil
		}
		middle := len(ids) / 2
		if err := readDirectStatementHistories(tx, ids[:middle], until, visit); err != nil {
			return err
		}
		return readDirectStatementHistories(tx, ids[middle:], until, visit)
	}
	history := make(map[string][]directStatementReceipt, len(ids))
	for _, row := range rows {
		var fact types.PersonalBillingFact
		if err := common.UnmarshalJsonStr(row.Fact, &fact); err != nil {
			return err
		}
		if fact.AgentUserID == 0 && fact.OperationID == row.OperationID {
			history[fact.RequestID] = append(history[fact.RequestID], directStatementReceipt{fact, row.OccurredAt})
		}
	}
	for _, id := range ids {
		visit(id, history[id])
	}
	return nil
}

var billingReceiptLikeEscape = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

func billingReceiptTextPattern(field, value string) (string, error) {
	encoded, err := common.Marshal(value)
	if err != nil {
		return "", err
	}
	return "%\"" + field + "\":" + billingReceiptLikeEscape.Replace(string(encoded)) + ",%", nil
}

// Awaiting confirmation is measured at the period's end, including requests
// started before the period. Only complete, unambiguous histories are counted.
func readDirectStatementPending(tx *gorm.DB, f BillingStatementFilter, groups map[int]*BillingStatementTotal) error {
	q := tx.Model(&ResellerRequest{}).Select("id,customer_user_id,model,channel_id,occurred_at").
		Where("agent_user_id = 0 AND customer_user_id > 0 AND created_at < ?", f.Until).
		Where("occurred_at >= ? OR occurred_at = 0 OR (occurred_at < ? AND state IN ?)", f.Until, f.Until, []string{"reserved", "pending", "outcome_unknown"})
	if f.Customer > 0 {
		q = q.Where("customer_user_id = ?", f.Customer)
	}
	if f.Request != "" {
		q = q.Where("id = ?", f.Request)
	}
	if f.Model != "" {
		q = q.Where("model = ? OR occurred_at >= ? OR occurred_at = 0", f.Model, f.Until)
	}
	if f.Channel > 0 {
		q = q.Where("channel_id = ? OR occurred_at >= ? OR occurred_at = 0", f.Channel, f.Until)
	}
	var candidates []ResellerRequest
	if err := q.Limit(billingStatementLimit + 1).Find(&candidates).Error; err != nil {
		return err
	}
	if len(candidates) > billingStatementLimit {
		return ErrBillingReadLimit
	}
	requests := make(map[string]bool)
	for _, state := range candidates {
		if f.Request != "" && state.ID != f.Request {
			continue
		}
		if state.OccurredAt > 0 && state.OccurredAt < f.Until {
			if directStatementFactMatches(types.PersonalBillingFact{RequestID: state.ID, UserID: state.CustomerUserID, Model: state.Model, ChannelID: state.ChannelID}, f) {
				statementGroup(groups, state.CustomerUserID).Pending++
			}
			continue
		}
		requests[state.ID] = true
	}
	return scanDirectStatementHistories(tx, requests, f.Until, func(_ string, history []directStatementReceipt) {
		var latest directStatementReceipt
		var settled bool
		for _, receipt := range history {
			if receipt.at > latest.at {
				latest = receipt
				settled = false
			}
			if receipt.at == latest.at && (receipt.fact.Kind == "settle" || receipt.fact.Kind == "refund") {
				settled = true
			}
		}
		if !settled && latest.at > 0 && directStatementFactMatches(latest.fact, f) &&
			(latest.fact.Kind == "reserve" || latest.fact.Kind == "pending") {
			statementGroup(groups, latest.fact.UserID).Pending++
		}
	})
}

func directStatementFactMatches(fact types.PersonalBillingFact, f BillingStatementFilter) bool {
	return fact.UserID > 0 && fact.RequestID != "" &&
		(f.Customer == 0 || fact.UserID == f.Customer) &&
		(f.Request == "" || fact.RequestID == f.Request) &&
		(f.Model == "" || fact.Model == f.Model) &&
		(f.Channel == 0 || fact.ChannelID == f.Channel)
}
