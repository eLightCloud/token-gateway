package model

import (
	"testing"

	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateOptionValueRequiresPositiveFiniteBillingValues(t *testing.T) {
	keys := []string{
		"QuotaPerUnit",
		"USDExchangeRate",
		"general_setting.custom_currency_exchange_rate",
	}
	invalidValues := []string{"", "0", "-1", "NaN", "+Inf", "invalid"}

	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			for _, value := range invalidValues {
				err := validateOptionValue(key, value)
				require.Error(t, err)
				assert.Contains(t, err.Error(), key)
			}
			require.NoError(t, validateOptionValue(key, "0.0001"))
			if key != "general_setting.custom_currency_exchange_rate" {
				for _, value := range []string{"7.123456789", "1e100", "0.000000001"} {
					require.Error(t, validateOptionValue(key, value))
				}
				require.NoError(t, validateOptionValue(key, "7.12345678"))
			}
		})
	}
}

func TestCustomerWalletReceiptCutoffRejectsUndocumentedNegativeValues(t *testing.T) {
	key := operation_setting.CustomerWalletReceiptCutoffOptionKey
	require.Error(t, validateOptionValue(key, "-1"))
	require.NoError(t, validateOptionValue(key, "0"))
	require.NoError(t, validateOptionValue(key, "1764450000"))
}
