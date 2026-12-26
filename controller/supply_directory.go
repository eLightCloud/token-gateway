package controller

import (
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/model_visibility"
	"github.com/gin-gonic/gin"
)

func validateSupply(c *gin.Context, ch *model.Channel) bool {
	d, err := model.LoadSuppliers(model.DB, false)
	if err == nil {
		err = d.ValidateBinding(ch)
	}
	if err != nil {
		common.ApiError(c, err)
		return false
	}
	return true
}

func GetSupplyDirectory(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	d, err := model.LoadSuppliers(model.DB, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	catalog, err := model.BuildModelDirectory(model.GetPricing(), model.GetVendors())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	settings := model_visibility.Current()
	visitors := filterPricingByUsableGroups(catalog.Pricing, service.GetUserUsableGroups(""))
	for _, p := range visitors {
		m := catalog.Models[p.ModelName]
		m.Visitor = !settings.DomesticOnly || m.Region == model_visibility.RegionDomestic
	}
	common.ApiSuccess(c, gin.H{"supply": d, "catalog": catalog, "visibility": settings, "recommended": service.BuildModelSquareOrder(visitors).Recommended})
}

func SaveSupplier(c *gin.Context) {
	var change model.SupplierChange
	if err := common.DecodeJson(c.Request.Body, &change); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if err := model.SaveSupplier(change); err != nil {
		common.ApiError(c, err)
		return
	}
	if len(change.Confirm) > 0 {
		model.BumpSyncTopic(model.SyncTopicChannels)
		model.InitChannelCache()
	}
	recordManageAudit(c, "supplier.update", map[string]any{"id": change.Supplier.ID, "remove": change.Remove, "channels": change.Confirm})
	common.ApiSuccess(c, nil)
}

func SaveCatalogDetails(c *gin.Context) {
	var input struct {
		ID string `json:"id"`
		model.CatalogDetails
	}
	if err := common.DecodeJson(c.Request.Body, &input); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	d, err := model.BuildModelDirectory(model.GetPricing(), model.GetVendors())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if d.Models[input.ID] == nil || (input.Brand != "" && !slices.Contains(d.Manufacturers, input.Brand)) {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	input.DisplayName = strings.TrimSpace(input.DisplayName)
	if err = model.UpdateCatalogDetails(input.ID, input.CatalogDetails); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "catalog.update", map[string]any{"model": input.ID, "hidden": input.Hidden})
	common.ApiSuccess(c, nil)
}

func RejectPriceSync(c *gin.Context) {
	common.ApiErrorT(c, "Upstream price synchronization is disabled")
}
