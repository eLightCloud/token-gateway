package controller

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func PlatformChannelBillCostHistory(c *gin.Context) {
	if _, ok := middleware.GetSessionAuthIdentity(c); !ok {
		billingChannelCostError(c, gorm.ErrRecordNotFound)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	rows, err := model.ReadChannelBillCostHistory(ctx, c.Param("attempt"))
	if err != nil {
		billingChannelCostError(c, err)
		return
	}
	type revision struct {
		Cost    model.ChannelBillCost `json:"cost"`
		ActorID int                   `json:"actor_id"`
		At      int64                 `json:"at"`
	}
	result := make([]revision, 0, len(rows))
	for _, row := range rows {
		var cost model.ChannelBillCost
		if err := common.UnmarshalJsonStr(row.Payload, &cost); err != nil {
			billingChannelCostError(c, err)
			return
		}
		result = append(result, revision{Cost: cost, ActorID: row.ActorID, At: row.At})
	}
	common.ApiSuccess(c, result)
}

func SavePlatformChannelBillCost(c *gin.Context) {
	identity, ok := middleware.GetSessionAuthIdentity(c)
	if !ok {
		billingChannelCostError(c, gorm.ErrRecordNotFound)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var input model.ChannelBillCost
	if err := common.DecodeJson(c.Request.Body, &input); err != nil {
		billingChannelCostError(c, model.ErrChannelBillCostInvalid)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	cost, err := model.RecordChannelBillCost(ctx, model.DB, c.Param("attempt"), identity.UserID, input)
	if err != nil {
		billingChannelCostError(c, err)
		return
	}
	common.ApiSuccess(c, cost)
}

func billingChannelCostError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		common.ApiErrorStatus(c, http.StatusNotFound, common.NewMessage("Channel dispatch was not found"))
	case errors.Is(err, model.ErrChannelBillCostInvalid):
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid channel cost evidence"))
	case errors.Is(err, model.ErrChannelBillCostConflict):
		common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("Channel cost evidence has changed"))
	default:
		billingStatementError(c, err)
	}
}
