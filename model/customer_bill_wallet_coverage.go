package model

import "sort"

// A configured cutover attests that every wallet writer is recording from
// that instant. Within that span, the observed balance can anchor accounts
// that have no new transaction of their own. An unknown event breaks the span.
func reconcileWalletAfterCutover(seconds []customerBillWalletSecond, balances []customerBillWalletBalance, cutoff int64, current *int64) {
	if cutoff <= 0 || current == nil {
		return
	}
	start := sort.Search(len(seconds), func(i int) bool { return seconds[i].at >= cutoff })
	for _, second := range seconds[start:] {
		if !second.complete || second.historical {
			return
		}
	}
	if balances[start].known {
		return
	}
	observed := make([]customerBillWalletBalance, len(balances)-start)
	reconcileCustomerBillWalletSpan(seconds[start:], observed, nil, current)
	if !observed[0].known {
		return
	}
	for i, proof := range observed {
		// Existing anchors must agree with the post-cutover wallet before the
		// observed balance can establish another anchor.
		if known := balances[start+i]; known.known && known.quota != proof.quota {
			return
		}
	}
	copy(balances[start:], observed)
}
