package model

import "context"

// A single bounded ClickHouse response can show the newest rows and supply the
// effective export range without treating its synthetic IDs as cursor keys.
func readOrganizationUsageClickHousePreview(ctx context.Context, windows []OrganizationMember, query OrganizationUsageLogPageQuery, page *OrganizationUsageLogPage) error {
	if err := scanOrganizationUsageLogBatch(LOG_DB.WithContext(ctx), windows, query, &page.Items); err != nil {
		return err
	}
	if len(page.Items) > query.Limit {
		page.PreviewTruncated = true
		page.Items = page.Items[:query.Limit]
	}
	for i := range page.Items {
		row := &page.Items[i]
		row.Id = i + 1
	}
	projectOrganizationUsageBillingEvidence(ctx, page.Items)
	return nil
}
