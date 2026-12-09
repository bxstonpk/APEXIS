// Package ports คือ interface ที่ application ของ audit ต้องการจากโลกภายนอก
package ports

import (
	"context"

	vo "apexis/backend/internal/modules/audit/domain/value_objects"
)

// Authorizer คืน domain.ErrForbidden เมื่อไม่มีสิทธิ์
type Authorizer interface {
	Authorize(ctx context.Context, userID vo.UserID, companyID vo.CompanyID, perm vo.Permission) error
}

// Members: ชื่อผู้ใช้ (สมาชิกของบริษัท — ผู้ที่ไม่ใช่สมาชิกแล้วยังคืนชื่อถ้ามี)
type Members interface {
	Names(ctx context.Context, companyID vo.CompanyID, ids []vo.UserID) (map[vo.UserID]string, error)
}
