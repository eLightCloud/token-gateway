package controller

import (
	"context"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func PlatformBillOverview(c *gin.Context) {
	var period *model.BillingStatementFilter
	if c.Query("from") != "" || c.Query("until") != "" {
		filter, ok := billingStatementFilter(c, model.BillingStatementPlatform)
		if !ok {
			return
		}
		period = &filter
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	overview, err := model.ReadPlatformBillOverview(ctx, period)
	if err != nil {
		billingStatementError(c, err)
		return
	}
	common.ApiSuccess(c, overview)
}
