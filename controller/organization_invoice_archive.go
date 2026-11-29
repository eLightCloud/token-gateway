package controller

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type organizationInvoiceArchiveBuffer struct{ bytes.Buffer }

func (buffer *organizationInvoiceArchiveBuffer) Write(p []byte) (int, error) {
	if len(p) > model.OrganizationInvoiceArchiveMaxCSVBytes-buffer.Len() {
		return 0, model.ErrBillingReadLimit
	}
	return buffer.Buffer.Write(p)
}

func OrganizationInvoiceIssue(admin bool) gin.HandlerFunc {
	scope := currentManagedOrganizationId
	if admin {
		scope = adminOrganizationId
	}
	return func(c *gin.Context) {
		org, ok := scope(c)
		if !ok {
			return
		}
		c.Header("Cache-Control", "private, no-store")
		var request struct {
			Version    string `json:"version"`
			Supersedes string `json:"supersedes"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
		if err := common.DecodeJson(c.Request.Body, &request); err != nil ||
			!organizationInvoiceHexID(request.Version, 64) ||
			(request.Supersedes != "" && !organizationInvoiceHexID(request.Supersedes, 32)) {
			common.ApiErrorMsg(c, "Invalid invoice issuance request.")
			return
		}
		period, ok := organizationInvoicePeriodFromQuery(c)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), billingCSVTimeBudget)
		defer cancel()
		existing, err := model.FindOrganizationInvoiceArchiveVersion(ctx, org, period, request.Version)
		if err == nil {
			common.ApiSuccess(c, existing)
			return
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			organizationInvoiceArchiveError(c, err)
			return
		}
		if !model.OrganizationInvoiceIssuanceEnabled() {
			organizationInvoiceArchiveError(c, model.ErrOrganizationInvoiceIssueBlocked)
			return
		}
		invoice, err := service.GetOrganizationInvoice(org, period, false)
		if err != nil {
			organizationInvoiceArchiveError(c, err)
			return
		}
		details, err := prepareOrganizationInvoiceDelivery(org, invoice)
		if err != nil {
			organizationInvoiceArchiveError(c, err)
			return
		}
		if invoice.Export == nil || invoice.Export.Version != request.Version {
			organizationInvoiceArchiveError(c, errBillingExportVersionChanged)
			return
		}
		if !invoice.Export.CanIssue {
			organizationInvoiceArchiveError(c, model.ErrOrganizationInvoiceIssueBlocked)
			return
		}
		archive := &model.OrganizationInvoiceArchive{
			Number: common.GetUUID(), OrganizationId: org, PeriodStart: period.StartTimestamp, PeriodEnd: period.EndTimestamp,
			Version: request.Version, Supersedes: request.Supersedes, Format: model.OrganizationInvoiceExportFormat,
			IssuedAt: common.GetTimestamp(), IssuedBy: c.GetInt("id"),
		}
		var file organizationInvoiceArchiveBuffer
		file.WriteString("\xEF\xBB\xBF")
		writer := csv.NewWriter(&file)
		if err := writeOrganizationInvoiceDeliveryFile(writer, details, invoice, archive, archive.Format); err != nil {
			organizationInvoiceArchiveError(c, err)
			return
		}
		writer.Flush()
		if err := writer.Error(); err != nil {
			organizationInvoiceArchiveError(c, err)
			return
		}
		result, err := model.SaveOrganizationInvoiceArchive(ctx, archive, invoice, file.Bytes(), !admin)
		if err != nil {
			organizationInvoiceArchiveError(c, err)
			return
		}
		common.ApiSuccess(c, result)
	}
}

func OrganizationInvoiceOriginals(admin bool) gin.HandlerFunc {
	scope := currentManagedOrganizationId
	if admin {
		scope = adminOrganizationId
	}
	return func(c *gin.Context) {
		org, ok := scope(c)
		if !ok {
			return
		}
		period, ok := organizationInvoicePeriodFromQuery(c)
		if !ok {
			return
		}
		originals, err := model.ListOrganizationInvoiceArchives(c.Request.Context(), org, period)
		if err != nil {
			organizationInvoiceArchiveError(c, err)
			return
		}
		c.Header("Cache-Control", "private, no-store")
		common.ApiSuccess(c, originals)
	}
}

func OrganizationInvoiceOriginal(admin bool) gin.HandlerFunc {
	scope := currentManagedOrganizationId
	if admin {
		scope = adminOrganizationId
	}
	return func(c *gin.Context) {
		org, ok := scope(c)
		if !ok {
			return
		}
		number := c.Param("number")
		if !organizationInvoiceHexID(number, 32) {
			common.ApiErrorMsg(c, "Invoice original not found.")
			return
		}
		file, err := model.ReadOrganizationInvoiceOriginal(c.Request.Context(), org, number)
		if err != nil {
			organizationInvoiceArchiveError(c, err)
			return
		}
		c.Header("Cache-Control", "private, no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=organization-%d-invoice-%s.csv", org, number))
		c.Data(http.StatusOK, "text/csv; charset=utf-8", file)
	}
}

func organizationInvoiceHexID(value string, length int) bool {
	if len(value) != length {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func organizationInvoiceArchiveError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, model.ErrOrganizationInvoiceArchiveChanged), errors.Is(err, errBillingExportVersionChanged):
		common.ApiErrorMsg(c, errBillingExportVersionChanged.Error())
	case errors.Is(err, model.ErrOrganizationInvoiceIssueBlocked):
		common.ApiErrorMsg(c, model.ErrOrganizationInvoiceIssueBlocked.Error())
	case errors.Is(err, model.ErrBillingReadLimit):
		common.ApiErrorMsg(c, "Export contains too many records. Shorten the date range or narrow the filters.")
	case errors.Is(err, gorm.ErrRecordNotFound):
		common.ApiErrorMsg(c, "Invoice original not found.")
	default:
		common.SysError("organization invoice archive: " + err.Error())
		common.ApiErrorMsg(c, "Unable to deliver the invoice. Please try again.")
	}
}
