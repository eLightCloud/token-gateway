package controller

import (
	"encoding/csv"
	"gorm.io/gorm"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func ListResellerUsers(c *gin.Context) {
	after, err := strconv.Atoi(c.DefaultQuery("after", "0"))
	if err != nil {
		resellerResponse(c, nil, model.ErrResellerInvalid)
		return
	}
	data, err := model.ListResellerUsers(c.GetInt("id"), c.GetBool("reseller_admin"), after, c.Query("search"), c.Query("activation"), c.Query("service_status"), 50)
	resellerResponse(c, data, err)
}

func GetResellerWorkspace(c *gin.Context) {
	userID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		resellerResponse(c, nil, model.ErrResellerInvalid)
		return
	}
	var result gin.H
	var readErr error
	err = model.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		result, readErr = readResellerWorkspace(tx, c.GetInt("id"), userID, c.GetBool("reseller_admin"))
		return readErr
	}, pricingWorkspaceReadOptions())
	if err != nil && readErr == nil {
		// Begin and commit failures come from the database, outside the workspace read.
		err = model.ErrDatabase
	}
	resellerResponse(c, result, err)
}

func readResellerWorkspace(tx *gorm.DB, operator, userID int, admin bool) (gin.H, error) {
	if err := model.ResellerManageTarget(tx, operator, userID, admin); err != nil {
		return nil, err
	}
	config, err := model.ReadResellerConfig(tx, userID)
	if err != nil {
		return nil, err
	}
	var user model.User
	fields := []string{"id", "username", "email", "display_name", "quota", "status", "remark", "group"}
	if err := tx.Select(fields).First(&user, userID).Error; err != nil {
		return nil, err
	}
	identity, err := model.GetResellerIdentity(tx, userID)
	if err != nil {
		return nil, err
	}
	view := model.ResellerUserView{UserID: user.Id, Username: user.Username, Email: user.Email, DisplayName: user.DisplayName, Quota: user.Quota, PlatformDisabled: user.Status != common.UserStatusEnabled}
	if identity != nil {
		view.Activation = identity.Activation
		view.AgentDisabled = identity.AgentDisabled
		view.AwaitingEnablement = identity.AwaitingEnablement
		view.Phone = identity.Phone
		view.Remark = user.Remark
	}
	if admin && identity != nil && identity.Kind == "agent" {
		var account model.ResellerAccount
		if err := tx.First(&account, "user_id = ?", userID).Error; err != nil {
			return nil, err
		}
		view.Account = &account
	}
	agentID := 0
	if !admin {
		agentID = operator
	}
	authorization := !admin || (identity != nil && identity.Kind == "agent")
	candidates, err := model.ResellerAuthorizationCandidates(tx, agentID, config, authorization)
	if err != nil {
		return nil, err
	}
	var history []model.ResellerConfigHistoryItem
	if err := tx.Model(&model.ResellerConfigRevision{}).Select("revision", "operator_id", "created_at").Where("user_id = ?", userID).Order("revision DESC").Limit(50).Find(&history).Error; err != nil {
		return nil, err
	}
	phase, err := model.RealtimePricingPhase(tx)
	if err != nil {
		return nil, err
	}
	result := gin.H{"user": view, "config": config, "candidates": candidates, "history": history, "pricing_phase": phase}
	if !admin && phase == "active" {
		pricing, err := model.ReadCustomerWorkspacePricing(tx, operator, user, config, candidates, realtimePricingGroups(user.Group))
		if err != nil {
			return nil, err
		}
		result["realtime_pricing"] = pricing
	}
	return result, nil
}

func SaveResellerConfiguration(c *gin.Context) {
	userID, err := strconv.Atoi(c.Param("id"))
	var input model.ResellerConfigInput
	if err != nil || common.DecodeJson(c.Request.Body, &input) != nil {
		resellerResponse(c, nil, model.ErrResellerInvalid)
		return
	}
	data, err := model.SaveResellerConfig(c.GetInt("id"), userID, c.GetBool("reseller_admin"), input)
	if err == nil {
		revisions := map[string]any{"revision": data.Revision}
		if data.RealtimePricing != nil {
			revisions["pricing_revision"] = data.RealtimePricing.Revision
		}
		recordManageAuditFor(c, userID, "reseller.config.save", revisions)
	}
	resellerResponse(c, data, err)
}

func ChangeResellerEnabled(c *gin.Context) {
	userID, err := strconv.Atoi(c.Param("id"))
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	if err != nil || common.DecodeJson(c.Request.Body, &input) != nil || input.Enabled == nil {
		resellerResponse(c, nil, model.ErrResellerInvalid)
		return
	}
	err = model.SetResellerEnabled(c.GetInt("id"), userID, c.GetBool("reseller_admin"), *input.Enabled)
	if err == nil {
		recordManageAuditFor(c, userID, "reseller.enabled.change", map[string]any{"enabled": *input.Enabled})
	}
	resellerResponse(c, nil, err)
}

func GetResellerAdjustments(c *gin.Context) {
	userID, err := strconv.Atoi(c.Param("id"))
	after, parseErr := strconv.ParseInt(c.DefaultQuery("after", "0"), 10, 64)
	if err != nil || parseErr != nil {
		resellerResponse(c, nil, model.ErrResellerInvalid)
		return
	}
	rows, err := model.ReadResellerAdjustments(c.GetInt("id"), userID, c.GetBool("reseller_admin"), after, 101)
	var next int64
	if len(rows) > 100 {
		rows = rows[:100]
		next = rows[len(rows)-1].ID
	}
	resellerResponse(c, gin.H{"items": rows, "next_cursor": next}, err)
}

func resellerBillingFilter(c *gin.Context) (model.ResellerBillingFilter, error) {
	values := []string{c.DefaultQuery("customer_id", "0"), c.DefaultQuery("after", "0"), c.DefaultQuery("from", "0"), c.DefaultQuery("until", strconv.FormatInt(common.GetTimestamp()+1, 10))}
	parsed := make([]int64, len(values))
	for i, value := range values {
		number, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return model.ResellerBillingFilter{}, model.ErrResellerInvalid
		}
		parsed[i] = number
	}
	var revision *int64
	if value, exists := c.GetQuery("projection_revision"); exists {
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return model.ResellerBillingFilter{}, model.ErrResellerInvalid
		}
		revision = &parsed
	}
	return model.ResellerBillingFilter{RequestID: c.Query("request_id"), IncludeReservations: c.GetBool("reseller_procurement"), ProjectionRevision: revision, CustomerID: int(parsed[0]), After: parsed[1], From: parsed[2], Until: parsed[3], Model: c.Query("model"), Kind: c.Query("kind"), Posting: c.Query("posting"), Limit: 100}, nil
}
func GetResellerBilling(c *gin.Context) {
	filter, err := resellerBillingFilter(c)
	if err != nil {
		resellerResponse(c, nil, err)
		return
	}
	if common.UsesCurrentBillingReportFormat(c.Query("format")) || c.Query("format") == service.BillingDiscountCSVFormat || c.Query("format") == service.BillingDisplayCSVFormat {
		filter.DiscountSummary = true
		var data *model.ResellerBillingPage
		err := model.WithBillingStatementMainRead(c.Request.Context(), func(tx *gorm.DB) error {
			var err error
			data, err = model.QueryResellerBilling(tx, c.GetInt("id"), filter)
			return err
		})
		resellerResponse(c, data, err)
		return
	}
	data, err := model.QueryResellerBilling(model.DB, c.GetInt("id"), filter)
	resellerResponse(c, data, err)
}

func ExportResellerBilling(c *gin.Context) {
	filter, err := resellerBillingFilter(c)
	if err != nil {
		resellerResponse(c, nil, err)
		return
	}
	if common.UsesCurrentBillingReportFormat(c.Query("format")) || c.Query("format") == "reconciliation" || c.Query("format") == service.BillingDiscountCSVFormat || c.Query("format") == service.BillingDisplayCSVFormat {
		exportResellerStatementActivity(c, filter)
		return
	}
	resellerCSVExport(c, "reseller-billing.csv", func(tx *gorm.DB, writer *csv.Writer) error {
		if err := writer.Write([]string{"id", "request_id", "customer_id", "model", "channel_id", "kind", "base_quota", "customer_charge", "procurement_expense", "margin", "reserve_delta", "spend_delta", "occurred_at", "processed_at", "cutoff", "published_revision", "original_operation_id", "customer_ratio", "agent_ratio", "usage"}); err != nil {
			return err
		}
		for {
			page, err := model.QueryResellerBilling(tx, c.GetInt("id"), filter)
			if err != nil {
				return err
			}
			for _, row := range page.Items {
				usage, err := common.Marshal(row.Usage)
				if err != nil {
					return err
				}
				fields := []string{strconv.FormatInt(row.ID, 10), common.BillingCSVText(row.RequestID), strconv.Itoa(row.CustomerID), common.BillingCSVText(row.Model), strconv.Itoa(row.ChannelID), row.Kind, strconv.FormatInt(row.BaseQuota, 10), strconv.FormatInt(row.CustomerDelta, 10), strconv.FormatInt(row.SpendDelta, 10), resellerCSVQuota(row.Margin), strconv.FormatInt(row.ReserveDelta, 10), strconv.FormatInt(row.SpendDelta, 10), strconv.FormatInt(row.OccurredAt, 10), strconv.FormatInt(row.ProcessedAt, 10), strconv.FormatInt(filter.Until, 10), strconv.FormatInt(page.ProjectionRevision, 10), row.OriginalOperationID, row.CustomerRatio, row.AgentRatio, string(usage)}
				if row.Kind == "reserve" {
					fields[7] = ""
					fields[8] = ""
					fields[9] = ""
				}
				if err := writer.Write(fields); err != nil {
					return err
				}
			}
			writer.Flush()
			if err := writer.Error(); err != nil {
				return err
			}
			if c.Request.Context().Err() != nil {
				return c.Request.Context().Err()
			}
			if page.NextCursor == 0 {
				return nil
			}
			filter.After = page.NextCursor
		}
	})
}

func GetPersonalRatioRanges(c *gin.Context) {
	var user model.User
	if err := model.DB.First(&user, c.GetInt("id")).Error; err != nil {
		resellerResponse(c, nil, err)
		return
	}
	data, err := model.PersonalRatioRanges(user.Id, service.GetUserUsableGroups(user.Group))
	resellerResponse(c, data, err)
}

func PreviewResellerConfiguration(c *gin.Context) {
	userID, err := strconv.Atoi(c.Param("id"))
	var input model.ResellerConfigInput
	if err != nil || common.DecodeJson(c.Request.Body, &input) != nil {
		resellerResponse(c, nil, model.ErrResellerInvalid)
		return
	}
	data, err := model.PreviewResellerConfig(c.GetInt("id"), userID, input)
	resellerResponse(c, data, err)
}

func GetPersonalRatioHistory(c *gin.Context) {
	before, err := strconv.ParseInt(c.DefaultQuery("before", "0"), 10, 64)
	if err != nil || before < 0 {
		resellerResponse(c, nil, model.ErrResellerInvalid)
		return
	}
	data, err := model.ReadPersonalRatioHistory(c.GetInt("id"), before, c.Query("cursor"))
	resellerResponse(c, data, err)
}

func resellerCSVQuota(value *int64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatInt(*value, 10)
}

func GetResellerProcurement(c *gin.Context) {
	filter, err := resellerBillingFilter(c)
	if err != nil {
		resellerResponse(c, nil, err)
		return
	}
	data, err := model.QueryResellerProcurementAdjustments(model.DB, c.GetInt("id"), filter.After, filter.From, filter.Until, 100)
	resellerResponse(c, data, err)
}
func ExportResellerProcurement(c *gin.Context) {
	filter, err := resellerBillingFilter(c)
	if err != nil {
		resellerResponse(c, nil, err)
		return
	}
	current := common.UsesCurrentBillingReportFormat(c.Query("format"))
	display := current || c.Query("format") == service.BillingDisplayCSVFormat
	filename := "reseller-procurement.csv"
	if display {
		filename = "reseller-settlement-ledger.csv"
	}
	resellerCSVExport(c, filename, func(tx *gorm.DB, writer *csv.Writer) error {
		if current {
			if err := common.WriteBillingReportMetadata(writer, "报表", "代理额度调整", "代理 ID", strconv.Itoa(c.GetInt("id")),
				"账期开始（北京时间）", common.BillingReportTime(filter.From), "数据截至（北京时间）", common.BillingReportTime(filter.Until-1)); err != nil {
				return err
			}
		}
		var amounts service.BillingExportAmountFormatter
		if display {
			var err error
			amounts, err = service.NewBillingDisplayAmountFormatter()
			if err != nil {
				return err
			}
			if err := writer.Write([]string{"时间（北京时间）", "交易类型", "调整金额", "调整前余额", "调整后余额", "金额单位", "原因", "操作编号", "操作人 ID", "数据截至（北京时间）"}); err != nil {
				return err
			}
		} else {
			if err := writer.Write([]string{"id", "operation_id", "operator_id", "mode", "quota", "before", "after", "reason", "occurred_at", "cutoff"}); err != nil {
				return err
			}
		}
		after := int64(0)
		for {
			page, err := model.QueryResellerProcurementAdjustments(tx, c.GetInt("id"), after, filter.From, filter.Until, 500)
			if err != nil {
				return err
			}
			for _, row := range page.Items {
				if display {
					zone := common.BeijingBillingLocation
					kind := "扣减额度"
					if row.Mode == "add" {
						kind = "增加额度"
					}
					if err := writer.Write([]string{time.Unix(row.OccurredAt, 0).In(zone).Format(time.DateTime), kind, amounts.Amount(row.Quota), amounts.Amount(row.Before),
						amounts.Amount(row.After), amounts.Currency, common.BillingCSVText(row.Reason), common.BillingCSVText(row.OperationID), strconv.Itoa(row.OperatorID), time.Unix(page.Until-1, 0).In(zone).Format(time.DateTime)}); err != nil {
						return err
					}
					continue
				}
				if err := writer.Write([]string{strconv.FormatInt(row.ID, 10), common.BillingCSVText(row.OperationID), strconv.Itoa(row.OperatorID), row.Mode, strconv.FormatInt(row.Quota, 10), strconv.FormatInt(row.Before, 10), strconv.FormatInt(row.After, 10), common.BillingCSVText(row.Reason), strconv.FormatInt(row.OccurredAt, 10), strconv.FormatInt(filter.Until, 10)}); err != nil {
					return err
				}
			}
			if c.Request.Context().Err() != nil {
				return c.Request.Context().Err()
			}
			if page.NextCursor == 0 {
				return nil
			}
			after = page.NextCursor
		}
	})
}
