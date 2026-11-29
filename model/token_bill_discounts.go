package model

import (
	"context"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const tokenBillDiscountColumns = "id,user_id,channel_id,created_at,type,request_id,billing_operation_id,model_name,quota,other"

// Token billing logs can outlive their original configuration. Resolve any
// matching original reseller settlements by request in bounded batches.
func tokenBillLogDiscounts(main, logDB *gorm.DB, logs []*Log) ([]*BillingStatementPricing, bool) {
	prices, duplicates, err := projectOriginalBillingLogDiscounts(logDB, logs)
	if err != nil {
		return prices, false
	}
	var unmatched []int
	for i, log := range logs {
		if !originalBillingConsumeLog(*log) || duplicates[*log.BillingOperationId] || BillingLogDiscountStatus(*log, nil) == "pending" {
			continue
		}
		if prices[i] == nil {
			unmatched = append(unmatched, i)
		}
	}
	for batch := range slices.Chunk(unmatched, 400) {
		requests := make([]string, 0, len(batch))
		for _, i := range batch {
			requests = append(requests, logs[i].RequestId)
		}
		var events []ResellerEvent
		if err := main.Where("request_id IN ? AND kind = ? AND operation_id = original_operation_id", requests, "settle").Find(&events).Error; err != nil {
			return prices, false
		}
		byRequest := make(map[string]ResellerEvent, len(events))
		for _, event := range events {
			byRequest[event.RequestID] = event
		}
		for _, i := range batch {
			log := logs[i]
			event, found := byRequest[log.RequestId]
			if found && event.CustomerUserID == log.UserId && event.ChannelID == log.ChannelId && event.Model == log.ModelName && event.CustomerDelta == int64(log.Quota) {
				prices[i] = resellerStatementEventPricing(event)
			}
		}
	}
	return prices, true
}

func projectTokenBillDiscounts(main, logDB *gorm.DB, entries []TokenBillEntry, logs []*Log) {
	prices, _ := tokenBillLogDiscounts(main, logDB, logs)
	for i := range entries {
		entries[i].Pricing = prices[i]
		entries[i].PricingStatus = BillingLogDiscountStatus(*logs[i], prices[i])
	}
}

type tokenBillDiscountGroup struct {
	user, channel int
	model         string
}

type tokenBillDiscountRequest struct {
	group   tokenBillDiscountGroup
	request billingStatementRequest
}

func readTokenBillDiscountCoverage(query *gorm.DB, dimension string, groups []TokenBillGroupRow) (map[tokenBillDiscountGroup]BillingDiscountCoverage, bool) {
	ctx, cancel := context.WithTimeout(query.Statement.Context, 5*time.Second)
	defer cancel()
	query = query.WithContext(ctx).Session(&gorm.Session{}).Where("type = ?", LogTypeConsume)
	if len(groups) > 0 {
		keys := LOG_DB.Session(&gorm.Session{NewDB: true})
		for _, row := range groups {
			clause := LOG_DB.Session(&gorm.Session{NewDB: true}).Where("user_id = ?", row.UserId)
			switch dimension {
			case TokenBillDimensionUserModel:
				clause = clause.Where("model_name = ?", row.ModelName)
			case TokenBillDimensionUserChannel:
				clause = clause.Where("channel_id = ?", row.ChannelId)
			}
			keys = keys.Or(clause)
		}
		query = query.Where(keys)
	}
	const limit = tokenBillClickHouseExportMaxRows
	var logs []*Log
	if err := query.Select(tokenBillDiscountColumns).Order(tokenBillOrder()).Limit(limit + 1).Find(&logs).Error; err != nil || len(logs) > limit {
		return nil, false
	}
	prices, complete := tokenBillLogDiscounts(DB.WithContext(ctx), LOG_DB.WithContext(ctx), logs)
	coverage := make(map[tokenBillDiscountGroup]BillingDiscountCoverage)
	seen := make(map[tokenBillDiscountRequest]bool)
	for i, log := range logs {
		if BillingLogDiscountStatus(*log, prices[i]) == "pending" {
			continue
		}
		var group tokenBillDiscountGroup
		if len(groups) > 0 {
			group.user = log.UserId
			switch dimension {
			case TokenBillDimensionUserModel:
				group.model = log.ModelName
			case TokenBillDimensionUserChannel:
				group.channel = log.ChannelId
			}
		}
		if originalBillingConsumeLog(*log) {
			key := tokenBillDiscountRequest{group, billingStatementRequest{log.UserId, log.RequestId}}
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		total := coverage[group]
		total.Observe(prices[i], int64(log.Quota))
		coverage[group] = total
	}
	return coverage, complete && common.LogConsumeEnabled
}
