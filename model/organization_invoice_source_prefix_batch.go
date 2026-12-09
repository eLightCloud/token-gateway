package model

import (
	"context"
	"database/sql"

	"gorm.io/gorm"
)

type organizationInvoicePrefixBatchKey struct{}

type organizationInvoicePrefixWindow struct {
	from, until, head int64
}

type organizationInvoicePrefixPage struct {
	cursor         OrganizationInvoiceSourceCursor
	headers        []Log
	candidates     []organizationInvoiceExpenseLog
	checkedThrough int64
}

type organizationInvoicePrefixBatch struct {
	followingUsers []int
	pages          map[int]organizationInvoicePrefixPage
	timedOut       map[organizationInvoicePrefixWindow]bool
}

const organizationInvoicePrefixPageBatch = 8

func firstOrganizationInvoicePrefixPage(ctx context.Context, cursor OrganizationInvoiceSourceCursor, through int64, rows int, span int64) (organizationInvoicePrefixPage, error) {
	group, _ := ctx.Value(organizationInvoicePrefixBatchKey{}).(*organizationInvoicePrefixBatch)
	window := organizationInvoicePrefixWindow{cursor.FromAt, cursor.PrefixUntil, through}
	cursors := []OrganizationInvoiceSourceCursor{cursor}
	if group != nil {
		if prepared, ok := group.pages[cursor.UserId]; ok {
			delete(group.pages, cursor.UserId)
			prior := prepared.cursor
			if prior.OrganizationId == cursor.OrganizationId && prior.Version == cursor.Version && prior.Revision == cursor.Revision &&
				prior.FromAt == cursor.FromAt && prior.PrefixUntil == cursor.PrefixUntil && prior.PrefixHead == through &&
				cursor.ReadHead >= through {
				return prepared, nil
			}
		}
		if group.timedOut[window] {
			return organizationInvoicePrefixPage{}, context.DeadlineExceeded
		}
		if len(group.followingUsers) > 0 {
			var others []OrganizationInvoiceSourceCursor
			err := DB.WithContext(ctx).
				Where("organization_id = ? AND user_id IN ? AND user_id <> ? AND version = ? AND from_at = ? AND prefix_until = ? AND prefix_head = ? AND prefix_log_id = ? AND read_head >= prefix_head",
					cursor.OrganizationId, group.followingUsers[:min(len(group.followingUsers), 64)], cursor.UserId, cursor.Version, window.from, window.until, window.head, 0).
				Order("user_id").Limit(organizationInvoicePrefixPageBatch - 1).Find(&others).Error
			if err != nil {
				return organizationInvoicePrefixPage{}, err
			}
			for _, other := range others {
				if _, alreadyPrepared := group.pages[other.UserId]; !alreadyPrepared {
					other.LogId, other.prefix = 0, true
					cursors = append(cursors, other)
				}
			}
		}
	}

	if len(cursors) > 1 {
		// Keep a group small even when candidates carry large log bodies.
		rows = min(rows, 256)
	}
	pages := make(map[int]organizationInvoicePrefixPage, len(cursors))
	err := withOrganizationInvoiceHeavyLogQuery(ctx, func(tx *gorm.DB) error {
		var bounds struct {
			First int64
			Last  int64
			Rows  int64
		}
		// Keep MIN/MAX on the date scan and share this work only among
		// pages read in the same repeatable-read snapshot.
		if err := tx.Model(&Log{}).Select("COALESCE(MIN(id),0) AS first, COALESCE(MAX(id),0) AS last, COUNT(*) AS rows").
			Where("created_at >= ? AND created_at < ? AND id <= ?", window.from, window.until, through).Scan(&bounds).Error; err != nil {
			return err
		}
		for _, member := range cursors {
			page := organizationInvoicePrefixPage{cursor: member, checkedThrough: through}
			if bounds.Rows != 0 {
				first, last := max(int64(1), bounds.First), min(through, bounds.Last)
				var memberIds []int64
				if err := tx.Model(&Log{}).Where("user_id = ? AND id >= ? AND id <= ?", member.UserId, first, last).
					Order("id DESC").Limit(1).Pluck("id", &memberIds).Error; err != nil {
					return err
				}
				if len(memberIds) > 0 {
					var err error
					page, err = readOrganizationInvoicePrefixSpan(tx, member, first, memberIds[0], through, rows, span)
					if err != nil {
						return err
					}
				}
			}
			pages[member.UserId] = page
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		if group != nil && isOrganizationInvoiceSliceTimeout(err) {
			if group.timedOut == nil {
				group.timedOut = make(map[organizationInvoicePrefixWindow]bool)
			}
			group.timedOut[window] = true
		}
		return organizationInvoicePrefixPage{}, err
	}
	page := pages[cursor.UserId]
	if group != nil {
		if group.pages == nil {
			group.pages = make(map[int]organizationInvoicePrefixPage)
		}
		delete(pages, cursor.UserId)
		for id, prepared := range pages {
			group.pages[id] = prepared
		}
	}
	return page, nil
}

func readOrganizationInvoicePrefixSpan(tx *gorm.DB, cursor OrganizationInvoiceSourceCursor, first, last, through int64, rows int, span int64) (organizationInvoicePrefixPage, error) {
	page := organizationInvoicePrefixPage{cursor: cursor, checkedThrough: through}
	end := first + min(last-first, span-1)
	if end < last {
		page.checkedThrough = end
	}
	err := readOrganizationInvoiceSourceHeaders(tx, cursor, first, end, rows, true, &page.headers)
	if err == nil && len(page.headers) > 0 && cursor.UserId > 0 {
		err = readOrganizationInvoiceSourceCandidates(tx, cursor, first, int64(page.headers[len(page.headers)-1].Id), &page.candidates)
	}
	return page, err
}
