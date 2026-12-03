// Package gormpersistence คือ adapter ของ hr กับ gorm (transaction / migrate / mapper)
package gormpersistence

import (
	"context"

	"gorm.io/gorm"

	"apexis/backend/internal/modules/hr/application/ports"
	"apexis/backend/internal/modules/hr/infrastructure/persistence/gorm/models"
	"apexis/backend/internal/platform/database"
)

var _ ports.TransactionManager = (*TransactionManager)(nil)

// TransactionManager เปิด transaction ให้ use case แล้วส่ง tx ผ่าน ctx (join ของเดิมได้ — เช่นใบจ่ายของการเงิน)
type TransactionManager struct{ db *gorm.DB }

func NewTransactionManager(db *gorm.DB) *TransactionManager { return &TransactionManager{db: db} }

func (tm *TransactionManager) WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	return database.WithinTransaction(ctx, tm.db, fn)
}

// Migrate สร้างตารางของ hr
func Migrate(db *gorm.DB) error { return models.AutoMigrate(db) }
