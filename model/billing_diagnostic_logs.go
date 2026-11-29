package model

import (
	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// legacyBillingDiagnosticSQL recognizes the original consumer-log signature.
func legacyBillingDiagnosticSQL() (string, []any) {
	name, content := "COALESCE(token_name, '')", "COALESCE(content, '')"
	if common.UsingLogDatabase(common.DatabaseTypeMySQL) {
		name, content = "BINARY "+name, "BINARY "+content
	}
	return "(type = ? AND COALESCE(token_id, 0) = 0 AND " + name + " = ? AND " + content + " = ?)",
		[]any{LogTypeConsume, "Model test", "Model test"}
}

func excludeLegacyBillingDiagnostics(query *gorm.DB) *gorm.DB {
	condition, args := legacyBillingDiagnosticSQL()
	return query.Where("NOT "+condition, args...)
}
