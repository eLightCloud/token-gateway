package controller

import (
	"errors"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func PlatformWalletRefundHandler(approve bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var input model.PlatformWalletRefundInput
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
		if common.DecodeJson(c.Request.Body, &input) != nil || input.Normalize() != nil {
			platformWalletRefundError(c, model.ErrResellerInvalid)
			return
		}
		if !approve {
			quote, err := model.QuotePlatformWalletRefund(input)
			if err != nil {
				platformWalletRefundError(c, err)
				return
			}
			common.ApiSuccess(c, quote)
			return
		}
		payload, err := common.Marshal(input)
		if err != nil {
			platformWalletRefundError(c, err)
			return
		}
		if middleware.RequireSecurityProof(c, service.VerificationOperation{Scope: service.VerificationScopePlatformWalletRefund, Context: payload}) == nil {
			return
		}
		approval, pending, err := service.ApprovePlatformWalletRefund(c.Request.Context(), c.GetInt("id"), input)
		if err != nil {
			platformWalletRefundError(c, err)
			return
		}
		common.ApiSuccess(c, gin.H{"approval": approval, "log_pending": pending})
	}
}

func platformWalletRefundError(c *gin.Context, err error) {
	var status int
	var message string
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		status, message = http.StatusNotFound, "Original request or funding evidence was not found."
	case errors.Is(err, model.ErrResellerForbidden):
		status, message = http.StatusForbidden, "This request is not eligible for an agent customer wallet refund."
	case errors.Is(err, model.ErrResellerConflict):
		status, message = http.StatusConflict, "The refund number is already in use or the original request has changed."
	case errors.Is(err, model.ErrResellerInvalid):
		status, message = http.StatusBadRequest, "Check the refund number, remaining base quota and effective time. The refund must credit the wallet."
	case errors.Is(err, model.ErrWalletQuotaOutOfRange):
		status, message = http.StatusConflict, "The refund would exceed the wallet balance limit."
	default:
		common.SysError("platform wallet refund: " + err.Error())
		status, message = http.StatusInternalServerError, "Unable to process the wallet refund"
	}
	c.JSON(status, gin.H{"success": false, "message": message})
}
