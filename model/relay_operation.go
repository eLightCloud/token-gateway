package model

// RelayOperation preserves the existing table and historical data. New relay
// requests are accounted for by their gateway-generated request ID only.
type RelayOperation struct {
	KeyHash     string `gorm:"primaryKey;size:64"`
	RequestHash string `gorm:"size:64;not null"`
	RequestID   string `gorm:"size:64;not null"`
	Result      []byte
	CompletedAt *int64
	CreatedAt   int64
}
