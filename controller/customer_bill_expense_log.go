package controller

import (
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func PlatformCustomerBillExpenseLog(c *gin.Context) {
	customer, err := strconv.Atoi(c.Query("customer_id"))
	request, operation, kind := c.Query("request_id"), c.Query("operation"), c.Query("kind")
	wallet := kind == "usage" || kind == "wallet_reserve" || kind == "movement_return"
	maxOperationLength := 128
	if wallet {
		maxOperationLength = 160
	}
	if err != nil || customer <= 0 || len(request) > 256 || len(operation) > maxOperationLength || (!wallet && kind != "settle" && kind != "refund") {
		common.ApiErrorMsg(c, "Invalid billing statement filters")
		return
	}
	ctx, release, ok := beginLogRead(c, true, logHistoryReadTimeout)
	if !ok {
		return
	}
	defer release()
	var log *model.Log
	if wallet {
		log, err = model.ReadCustomerBillWalletExpenseLog(ctx, customer, request, operation, kind)
	} else {
		log, err = model.ReadCustomerBillExpenseLog(ctx, customer, request, operation, kind == "refund")
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"log": log})
}
