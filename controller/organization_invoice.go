package controller

import (
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func organizationInvoicePeriodFromQuery(c *gin.Context) (model.OrganizationInvoicePeriod, bool) {
	period, err := model.NewOrganizationInvoicePeriod(
		strings.TrimSpace(c.Query("start_date")),
		strings.TrimSpace(c.Query("end_date")),
		time.Now(),
	)
	if err != nil {
		common.ApiError(c, err)
		return model.OrganizationInvoicePeriod{}, false
	}
	return period, true
}

func currentManagedOrganizationId(c *gin.Context) (int, bool) {
	current, ok := requireCurrentOrganization(c)
	if !ok {
		return 0, false
	}
	if !requireOrganizationManager(c, current.Organization.Id) {
		return 0, false
	}
	return current.Organization.Id, true
}

func adminOrganizationId(c *gin.Context) (int, bool) {
	organizationId, err := strconv.Atoi(c.Param("id"))
	if err != nil || organizationId <= 0 {
		common.ApiErrorMsg(c, "invalid organization id")
		return 0, false
	}
	return organizationId, true
}

func OrganizationInvoiceStatus(admin bool) gin.HandlerFunc {
	resolve := currentManagedOrganizationId
	if admin {
		resolve = adminOrganizationId
	}
	return func(c *gin.Context) {
		id, ok := resolve(c)
		if !ok {
			return
		}
		period, ok := organizationInvoicePeriodFromQuery(c)
		if !ok {
			return
		}
		progress, err := service.GetOrganizationInvoiceProgress(c.Request.Context(), id, period)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		common.ApiSuccess(c, progress)
	}
}

// Public totals describe the entire requested period only. A partial
// publication exposes its own subtotal without mutating the stored facts.
func sendOrganizationInvoice(c *gin.Context, invoice *model.OrganizationInvoice) {
	prepareOrganizationInvoiceDelivery(invoice)
	if invoice.Coverage != nil && invoice.Coverage.Status != "complete" {
		var subtotal *int64
		if invoice.Partial() {
			subtotal = &invoice.GrossTotalQuota
		}
		common.ApiSuccess(c, struct {
			*model.OrganizationInvoice
			GrossTotalQuota          *int64 `json:"gross_total_quota"`
			GrossTotalAmountUSD      string `json:"gross_total_amount_usd"`
			CoveredSubtotalQuota     *int64 `json:"covered_subtotal_quota"`
			CoveredSubtotalAmountUSD string `json:"covered_subtotal_amount_usd,omitempty"`
		}{OrganizationInvoice: invoice, CoveredSubtotalQuota: subtotal, CoveredSubtotalAmountUSD: invoice.GrossTotalAmountUSD})
		return
	}
	common.ApiSuccess(c, invoice)
}

func getOrganizationInvoice(c *gin.Context, organizationId int) {
	period, ok := organizationInvoicePeriodFromQuery(c)
	if !ok {
		return
	}
	refresh := c.Query("refresh") == "1" || c.Query("refresh") == "true"
	view := model.InvoiceFull
	requested := c.Query("view")
	const versionChanged = "The invoice has changed. Refresh it before loading details."
	switch requested {
	case "":
	case "overview":
		view = model.InvoiceOverview
	case "details":
		if c.Query("version") == "" {
			common.ApiErrorMsg(c, versionChanged)
			return
		}
	default:
		common.ApiErrorMsg(c, "Unsupported invoice view")
		return
	}
	invoice, err := service.ReadOrganizationInvoice(c.Request.Context(), organizationId, period, refresh, view)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if requested == "details" {
		prepareOrganizationInvoiceDelivery(invoice)
		if invoice.Export == nil || invoice.Export.Version != c.Query("version") {
			common.ApiErrorMsg(c, versionChanged)
			return
		}
		common.ApiSuccess(c, gin.H{"version": invoice.Export.Version, "category_rows": invoice.CategoryRows, "model_rows": invoice.ModelRows, "discounts": invoice.Discounts})
		return
	}
	sendOrganizationInvoice(c, invoice)
}

func GetCurrentOrganizationInvoice(c *gin.Context) {
	organizationId, ok := currentManagedOrganizationId(c)
	if !ok {
		return
	}
	getOrganizationInvoice(c, organizationId)
}

func AdminGetOrganizationInvoice(c *gin.Context) {
	organizationId, ok := adminOrganizationId(c)
	if !ok {
		return
	}
	getOrganizationInvoice(c, organizationId)
}

func exportOrganizationInvoice(c *gin.Context, organizationId int) {
	period, ok := organizationInvoicePeriodFromQuery(c)
	if !ok {
		return
	}
	invoice, err := service.GetOrganizationInvoice(organizationId, period, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if invoice.GenerationStatus != model.OrganizationInvoiceGenerationStatusReady {
		common.ApiErrorMsg(c, "No published invoice data for the selected period.")
		return
	}
	switch c.Query("format") {
	case "", model.OrganizationInvoiceExportFormat, model.OrganizationInvoiceUSDDisplayExportFormat,
		model.OrganizationInvoiceHistoricalDisplayExportFormat, model.OrganizationInvoiceDiscountExportFormat,
		model.OrganizationInvoiceLegacyExportFormat, "legacy":
		exportOrganizationInvoiceReview(c, organizationId, invoice)
	default:
		common.ApiErrorMsg(c, "Unsupported invoice export format")
	}
}

func ExportCurrentOrganizationInvoice(c *gin.Context) {
	organizationId, ok := currentManagedOrganizationId(c)
	if !ok {
		return
	}
	exportOrganizationInvoice(c, organizationId)
}

func AdminExportOrganizationInvoice(c *gin.Context) {
	organizationId, ok := adminOrganizationId(c)
	if !ok {
		return
	}
	exportOrganizationInvoice(c, organizationId)
}
