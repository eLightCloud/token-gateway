package model

import (
	"cmp"
	"context"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const OrganizationBillingDisplayExportMaxRows = 20000

func ReadOrganizationBillingDisplayExport(ctx context.Context, organizationId int, filters OrganizationBillingFilters) ([]*Log, error) {
	rows := []*Log{}
	err := WithBillingStatementMainRead(ctx, func(main *gorm.DB) error {
		query := main.Where("organization_id = ?", organizationId)
		if filters.UserId > 0 {
			query = query.Where("user_id = ?", filters.UserId)
		}
		var members []OrganizationMember
		if err := query.Find(&members).Error; err != nil {
			return err
		}
		read := func(logs *gorm.DB) error {
			batchSize := organizationUsageLogWindowBatchSize
			clickHouse := common.UsingLogDatabase(common.DatabaseTypeClickHouse)
			if clickHouse {
				// Keep the single bounded read for a log store without a relational row ID.
				batchSize = max(len(members), 1)
			}
			seen := make(map[int]bool)
			for members := range slices.Chunk(members, batchSize) {
				windows := logs.Session(&gorm.Session{NewDB: true})
				found := false
				for _, member := range members {
					scope, ok, err := applyOrganizationLogFilters(logs.Session(&gorm.Session{NewDB: true}), member, filters)
					if err != nil {
						return err
					}
					if ok {
						windows = windows.Or(scope)
						found = true
					}
				}
				if !found {
					continue
				}
				var batch []*Log
				if err := logs.Model(&Log{}).Where(windows).
					Select("id,created_at,user_id,username,model_name,quota,type,prompt_tokens,completion_tokens,request_id,other,billing_operation_id").
					Order(organizationLogOrder()).Limit(OrganizationBillingDisplayExportMaxRows + 1).Find(&batch).Error; err != nil {
					return err
				}
				for _, row := range batch {
					if !clickHouse {
						if seen[row.Id] {
							continue
						}
						seen[row.Id] = true
					}
					rows = append(rows, row)
					if len(rows) > OrganizationBillingDisplayExportMaxRows {
						return ErrBillingReadLimit
					}
				}
			}
			if !clickHouse {
				slices.SortFunc(rows, func(a, b *Log) int {
					if order := cmp.Compare(b.CreatedAt, a.CreatedAt); order != 0 {
						return order
					}
					return cmp.Compare(b.Id, a.Id)
				})
			}
			return nil
		}
		if DB == LOG_DB {
			return read(main)
		}
		if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
			return read(LOG_DB.WithContext(ctx))
		}
		return withBillingStatementRead(ctx, LOG_DB, common.LogDatabaseType(), read)
	})
	return rows, err
}
