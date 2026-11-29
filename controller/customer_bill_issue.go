package controller

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

var customerBillIssueOrigin = http.NewCrossOriginProtection()

// IssuePlatformCustomerBill is the only HTTP entry point that commits a new
// official bill. The GET endpoint only delivers an existing archive.
func IssuePlatformCustomerBill(c *gin.Context) {
	if customerBillIssueOrigin.Check(c.Request) != nil {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	var request struct {
		Version string `json:"version"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
	if c.ContentType() != "application/json" || common.DecodeJson(c.Request.Body, &request) != nil ||
		request.Version == "" || c.Query("as_of") == "" {
		common.ApiError(c, errBillingExportVersionChanged)
		return
	}
	filter, ok := platformCustomerBillFilter(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), billingCSVTimeBudget)
	defer cancel()
	original, err := model.ReadCustomerBillIssue(ctx, filter, request.Version)
	if err != nil {
		billingStatementError(c, err)
		return
	}
	if original != nil {
		common.ApiSuccess(c, nil)
		return
	}
	bill, err := model.ReadCustomerBill(ctx, filter, 0, 0, "")
	if err != nil {
		billingStatementError(c, err)
		return
	}
	if bill.Version != request.Version {
		common.ApiError(c, errBillingExportVersionChanged)
		return
	}
	if bill.UnderReview {
		common.ApiError(c, errCustomerBillUnderReview)
		return
	}
	var file bytes.Buffer
	if err := writeBillingCSV(&file, func(writer *csv.Writer) error {
		return writePlatformCustomerBillCSV(writer, bill, common.BeijingBillingLocation)
	}); err != nil {
		billingStatementError(c, err)
		return
	}
	if err := model.SaveCustomerBillIssue(ctx, bill, file.Bytes(), c.GetInt("id")); errors.Is(err, model.ErrCustomerBillIssueChanged) {
		common.ApiError(c, errBillingExportVersionChanged)
		return
	} else if err != nil {
		billingStatementError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}
