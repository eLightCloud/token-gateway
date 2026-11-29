package model

import "context"

// ReadPlatformAgentStatement is for the Root-only platform route. The
// selected agent owns the settlement facts and need not be actively trading.
func ReadPlatformAgentStatement(ctx context.Context, filter BillingStatementFilter, page int) (*BillingStatement, error) {
	return readPlatformAgentStatement(ctx, filter, page, true)
}

func readPlatformAgentStatement(ctx context.Context, filter BillingStatementFilter, page int, detail bool) (*BillingStatement, error) {
	if filter.Agent <= 0 || filter.Customer != 0 || filter.Ownership != "" {
		return nil, ErrResellerInvalid
	}
	filter.View = BillingStatementProcurement
	filter.Viewer, filter.Agent = filter.Agent, 0
	filter.USDOnly = true
	filter.platformProcurement = true
	return ReadBillingStatement(ctx, filter, page, detail)
}
