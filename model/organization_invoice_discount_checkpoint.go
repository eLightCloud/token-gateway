package model

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const organizationInvoiceDiscountCheckpointScope = "discount-progress-v2:"

// The ordinary discount day cache stays shareable. Progress for a particular
// invoice generation has its own keys and stays disposable like the day cache.
type organizationInvoiceDiscountCheckpoint struct {
	CreatedAt int64                          `json:"created_at"`
	LogId     int64                          `json:"log_id"`
	Complete  bool                           `json:"complete,omitempty"`
	Day       organizationInvoiceDiscountDay `json:"day"`
}

func organizationInvoiceDiscountCheckpointKey(source *organizationInvoiceSource) string {
	generation := fmt.Sprintf("%d:%d:%s", source.owner.Id, source.owner.Revision, source.scopeHash)
	return fmt.Sprintf("%s%x:", organizationInvoiceDiscountCheckpointScope, sha256.Sum256([]byte(generation)))
}

func organizationInvoiceDiscountCheckpointParts(db *gorm.DB, day *OrganizationInvoiceDayCache, key string) *gorm.DB {
	return db.Model(&OrganizationInvoiceDayCache{}).
		Where("organization_id = ? AND start_at = ? AND end_at = ? AND version = ? AND scope_hash LIKE ?",
			day.OrganizationId, day.StartAt, day.EndAt, day.Version, key+"%")
}

func loadOrganizationInvoiceDiscountCheckpoint(ctx context.Context, day *OrganizationInvoiceDayCache, source *organizationInvoiceSource) (organizationInvoiceDiscountCheckpoint, error) {
	var checkpoint organizationInvoiceDiscountCheckpoint
	if day == nil || source.owner == nil {
		return checkpoint, nil
	}
	key := organizationInvoiceDiscountCheckpointKey(source)
	var parts []OrganizationInvoiceDayCache
	err := organizationInvoiceDiscountCheckpointParts(DB.WithContext(ctx), day, key).
		Select("scope_hash,usage,log_id,evidence_at").Order("scope_hash").Find(&parts).Error
	if err != nil || len(parts) == 0 {
		return checkpoint, err
	}
	var payload bytes.Buffer
	for i, part := range parts {
		if part.ScopeHash != fmt.Sprintf("%s%010d", key, i) || len(part.Usage) == 0 ||
			part.LogId != source.logId || part.EvidenceAt != source.evidenceAt {
			// Invalidation clears these disposable fragments along with the
			// day cache. Any missing or stale fragment restarts the day.
			return checkpoint, nil
		}
		payload.Write(part.Usage)
	}
	err = common.Unmarshal(payload.Bytes(), &checkpoint)
	return checkpoint, err
}

func saveOrganizationInvoiceDiscountCheckpoint(ctx context.Context, day *OrganizationInvoiceDayCache, source *organizationInvoiceSource, checkpoint organizationInvoiceDiscountCheckpoint) error {
	if day == nil || source.owner == nil {
		return nil
	}
	payload, err := common.Marshal(checkpoint)
	if err != nil {
		return err
	}
	key := organizationInvoiceDiscountCheckpointKey(source)
	now := common.GetTimestamp()
	err = DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := validateHeavyStatsPermitTx(tx, ctx); err != nil {
			return err
		}
		var owner OrganizationInvoicePeriodSummary
		err := lockForUpdate(tx).Select("id").Where("id = ? AND revision = ? AND status = ?", source.owner.Id, source.owner.Revision, OrganizationInvoiceSummaryStatusBuilding).First(&owner).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrOrganizationInvoiceBuildSuperseded
		}
		if err != nil {
			return err
		}
		upsert := clause.OnConflict{
			Columns:   []clause.Column{{Name: "organization_id"}, {Name: "start_at"}, {Name: "end_at"}, {Name: "scope_hash"}, {Name: "version"}},
			DoUpdates: clause.AssignmentColumns([]string{"usage", "log_id", "evidence_at", "updated_at"}),
		}
		number := 0
		for start := 0; start < len(payload); start += organizationInvoiceDiscountCacheMaxBytes {
			end := min(start+organizationInvoiceDiscountCacheMaxBytes, len(payload))
			part := OrganizationInvoiceDayCache{
				OrganizationId: day.OrganizationId, StartAt: day.StartAt, EndAt: day.EndAt, Version: day.Version,
				ScopeHash: fmt.Sprintf("%s%010d", key, number), Usage: payload[start:end], SourceStartId: source.owner.Id,
				LogId: source.logId, EvidenceAt: source.evidenceAt, UpdatedAt: now,
			}
			if err := tx.Clauses(upsert).Create(&part).Error; err != nil {
				return err
			}
			number++
		}
		return organizationInvoiceDiscountCheckpointParts(tx, day, key).
			Where("scope_hash >= ?", fmt.Sprintf("%s%010d", key, number)).Delete(&OrganizationInvoiceDayCache{}).Error
	})
	if err == nil {
		recordOrganizationStatsProgress(ctx)
	}
	return err
}
