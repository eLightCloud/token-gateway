package controller

import "strconv"

func procurementMovementCSV(customer, procurement *int64, kind string) []string {
	if customer == nil || procurement == nil || kind == "reserve" || kind == "wallet_reserve" || kind == "release" {
		return []string{"", "", ""}
	}
	charged := strconv.FormatInt(max(0, *procurement), 10)
	returned := strconv.FormatInt(max(0, -*procurement), 10)
	return []string{charged, returned, strconv.FormatInt(*customer-*procurement, 10)}
}
