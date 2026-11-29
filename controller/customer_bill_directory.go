package controller

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func PlatformCustomerBillDirectory(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	keyword := c.Query("keyword")
	var result *model.CustomerBillDirectory
	var filter model.BillingStatementFilter
	var err error
	page, paginated := c.GetQuery("p")
	_, hasFrom := c.GetQuery("from")
	_, hasUntil := c.GetQuery("until")
	withAmounts := hasFrom || hasUntil
	if withAmounts {
		if !paginated {
			common.ApiErrorMsg(c, "Invalid billing statement filters")
			return
		}
		var ok bool
		filter, ok = billingStatementFilter(c, model.BillingStatementPlatform)
		if !ok {
			return
		}
	}
	if paginated {
		pageNumber, pageErr := strconv.Atoi(page)
		pageSize, sizeErr := strconv.Atoi(c.DefaultQuery("page_size", strconv.Itoa(common.ItemsPerPage)))
		if pageErr != nil || sizeErr != nil || c.Query("before_id") != "" || c.Query("before_rank") != "" {
			common.ApiErrorMsg(c, "Invalid billing statement filters")
			return
		}
		result, err = model.ReadCustomerBillDirectoryPage(ctx, keyword, pageNumber, pageSize)
	} else {
		result, err = readCustomerBillDirectoryCursor(c, ctx, keyword)
	}
	if errors.Is(err, model.ErrResellerInvalid) {
		common.ApiErrorMsg(c, "Invalid billing statement filters")
		return
	}
	if err != nil {
		billingStatementError(c, err)
		return
	}
	if withAmounts {
		if err := result.LoadAmounts(ctx, filter.From, filter.Until, filter.AsOf); err != nil {
			billingStatementError(c, err)
			return
		}
	}
	common.ApiSuccess(c, result)
}

func readCustomerBillDirectoryCursor(c *gin.Context, ctx context.Context, keyword string) (*model.CustomerBillDirectory, error) {
	beforeID, err := strconv.Atoi(c.DefaultQuery("before_id", "0"))
	if err != nil {
		return nil, model.ErrResellerInvalid
	}
	var beforeRank *int
	if raw, ok := c.GetQuery("before_rank"); ok {
		rank, err := strconv.Atoi(raw)
		if err != nil {
			return nil, model.ErrResellerInvalid
		}
		beforeRank = &rank
	}
	return model.ReadCustomerBillDirectory(ctx, keyword, beforeID, beforeRank)
}
