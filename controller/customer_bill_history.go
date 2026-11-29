package controller

import (
	"context"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func PlatformCustomerBillHistory(c *gin.Context) {
	customer, customerErr := strconv.Atoi(c.Query("customer_id"))
	page, pageErr := strconv.Atoi(c.DefaultQuery("page", "1"))
	if customerErr != nil || pageErr != nil || customer <= 0 || page < 1 || page > 2000 {
		common.ApiErrorMsg(c, "Invalid billing statement filters")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	history, err := model.ReadCustomerBillHistory(ctx, customer, page)
	if err != nil {
		billingStatementError(c, err)
		return
	}
	common.ApiSuccess(c, history)
}
