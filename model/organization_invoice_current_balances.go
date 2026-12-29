package model

import (
	"errors"
	"math"

	"github.com/QuantumNous/new-api/common"
)

func validateOrganizationInvoiceQuotaUnit() error {
	if common.QuotaPerUnit <= 0 || math.IsNaN(common.QuotaPerUnit) || math.IsInf(common.QuotaPerUnit, 0) {
		return errors.New("organization invoice quota unit is invalid")
	}
	return nil
}
