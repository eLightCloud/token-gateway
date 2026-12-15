package model

import (
	"context"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const usageLogModelIndex = "idx_logs_model_created_at_id"

// MaintainUsageLogModelIndex is explicit maintenance on the selected log
// database, never a startup migration. A matching index under another name
// already serves this query, including indexes with extra trailing columns.
func MaintainUsageLogModelIndex(ctx context.Context, db *gorm.DB, kind common.DatabaseType, phase string) error {
	if phase != "prepare" && phase != "verify" {
		return organizationLogIndexMaintenanceError("usage-model supports only verify and prepare")
	}
	db = db.WithContext(ctx)
	ready, err := hasUsageLogModelIndex(db, kind)
	if err != nil || ready {
		return err
	}
	if phase == "verify" {
		return organizationLogIndexMaintenanceError("missing usable logs (model_name, created_at, id) index; use prepare to create it")
	}
	statement := "CREATE INDEX " + usageLogModelIndex + " ON logs (model_name, created_at, id)"
	switch kind {
	case common.DatabaseTypePostgreSQL:
		statement = "CREATE INDEX CONCURRENTLY " + usageLogModelIndex + " ON logs (model_name, created_at, id)"
	case common.DatabaseTypeMySQL:
		statement = "ALTER TABLE logs ADD INDEX " + usageLogModelIndex + " (model_name, created_at, id), ALGORITHM=INPLACE, LOCK=NONE"
	}
	if err := db.Exec(statement).Error; err != nil {
		return err
	}
	ready, err = hasUsageLogModelIndex(db, kind)
	if err == nil && !ready {
		return organizationLogIndexMaintenanceError("usage-model index is not ready after preparation")
	}
	return err
}

func hasUsageLogModelIndex(db *gorm.DB, kind common.DatabaseType) (bool, error) {
	// SHOW INDEX works on both MySQL 5.7 and 8.0. Visible is absent in 5.7.
	// Use its first three key positions to compare the same shape on all engines.
	var rows []struct {
		Name      string `gorm:"column:Key_name"`
		Position  int    `gorm:"column:Seq_in_index"`
		Column    string `gorm:"column:Column_name"`
		Direction string `gorm:"column:Collation"`
		Type      string `gorm:"column:Index_type"`
		Prefix    int    `gorm:"column:Sub_part"`
		Visible   string `gorm:"column:Visible"`
	}
	var query string
	switch kind {
	case common.DatabaseTypePostgreSQL:
		query = `SELECT idx.relname AS "Key_name", k.ord AS "Seq_in_index", a.attname AS "Column_name",
			CASE WHEN (i.indoption[k.ord-1] & 1) = 0 THEN 'A' ELSE 'D' END AS "Collation",
			upper(am.amname) AS "Index_type",
			CASE WHEN i.indisvalid AND i.indisready AND i.indpred IS NULL AND
				i.indcollation[k.ord-1] = a.attcollation AND op.opcdefault THEN 'YES' ELSE 'NO' END AS "Visible"
			FROM pg_index i JOIN pg_class idx ON idx.oid = i.indexrelid
			JOIN pg_am am ON am.oid = idx.relam
			CROSS JOIN LATERAL unnest(i.indkey) WITH ORDINALITY AS k(attnum, ord)
			LEFT JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = k.attnum
			LEFT JOIN pg_opclass op ON op.oid = i.indclass[k.ord-1]
			WHERE i.indrelid = to_regclass('logs')
			AND k.ord <= LEAST(3,COALESCE((to_jsonb(i)->>'indnkeyatts')::integer,i.indnatts))`
	case common.DatabaseTypeSQLite:
		query = `SELECT i.name AS Key_name, k.seqno+1 AS Seq_in_index, k.name AS Column_name,
			CASE WHEN k.[desc] THEN 'D' ELSE 'A' END AS Collation, 'BTREE' AS Index_type,
			CASE WHEN i.partial OR k.coll <> 'BINARY' THEN 'NO' ELSE 'YES' END AS Visible
			FROM pragma_index_list('logs') i JOIN pragma_index_xinfo(i.name) k
			WHERE k.[key] = 1 AND k.seqno < 3`
	case common.DatabaseTypeMySQL:
		query = "SHOW INDEX FROM logs"
	default:
		return false, organizationLogIndexMaintenanceError("usage-model index is unsupported for %s", kind)
	}
	if err := db.Raw(query).Scan(&rows).Error; err != nil {
		return false, err
	}
	expected := [3]string{"model_name", "created_at", "id"}
	indexes := make(map[string][3]string)
	for _, row := range rows {
		keys := indexes[row.Name]
		if row.Position >= 1 && row.Position <= 3 && row.Type == "BTREE" && row.Prefix == 0 &&
			row.Visible != "NO" && row.Column == expected[row.Position-1] {
			keys[row.Position-1] = row.Direction
		}
		indexes[row.Name] = keys
	}
	// Equality on model_name permits either scan direction. Both time and id
	// must be ordered together to serve ORDER BY created_at DESC, id DESC.
	ready := false
	for name, keys := range indexes {
		if keys[0] != "" && keys[1] != "" && keys[1] == keys[2] {
			ready = true
		} else if strings.EqualFold(name, usageLogModelIndex) {
			return false, organizationLogIndexMaintenanceError("%s is unusable or has unexpected key order; refusing replacement", usageLogModelIndex)
		}
	}
	return ready, nil
}
