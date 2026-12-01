package model

// An older client can round-trip a stored 1 without sending the explicit flag.
// The flag distinguishes a configured base price from the authorization default.
func procurementBaseRatioConfigured(item ResellerConfigItem, ratio int64, previous bool, procurement bool) (bool, error) {
	if !procurement {
		if item.RatioConfigured != nil {
			return false, ErrResellerInvalid
		}
		return false, nil
	}
	if item.RatioConfigured == nil {
		return item.Ratio != "" && ratio == ResellerRatioScale && previous, nil
	}
	if !*item.RatioConfigured {
		if ratio != ResellerRatioScale {
			return false, ErrResellerInvalid
		}
		return false, nil
	}
	if item.Ratio == "" {
		return false, ErrResellerInvalid
	}
	return ratio == ResellerRatioScale, nil
}

func (row ResellerModelConfig) hasConfiguredProcurementBaseRatio() bool {
	return row.ProcurementBaseRatioConfigured != nil && *row.ProcurementBaseRatioConfigured
}

// A reseller can preserve or revoke an existing unavailable grant, and clear
// its rate. Ordinary user pricing preserves only unchanged missing channels.
func canRetainUnavailableResellerChannel(prior ResellerModelConfig, authorized bool, ratio int64, configured, reseller bool) bool {
	if authorized && !prior.Authorized {
		return false
	}
	unchangedRate := ratio == prior.Ratio && configured == prior.hasConfiguredProcurementBaseRatio()
	if reseller {
		return unchangedRate || (ratio == ResellerRatioScale && !configured)
	}
	return unchangedRate && authorized == prior.Authorized
}
