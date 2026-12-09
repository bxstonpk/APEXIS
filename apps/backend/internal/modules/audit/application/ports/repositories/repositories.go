// Package repositories คือ port ของการอ่าน audit log (การเขียนทำโดย trigger ของฐานข้อมูล)
package repositories

import (
	"context"

	"apexis/backend/internal/modules/audit/application/dto"
	vo "apexis/backend/internal/modules/audit/domain/value_objects"
)

type LogRepository interface {
	// Events: หัวเหตุการณ์ตามเงื่อนไข ล่าสุดก่อน แบ่งหน้าใน DB (GROUP BY ทรานแซกชัน + รายการ)
	Events(ctx context.Context, companyID vo.CompanyID, f dto.EventFilter) ([]dto.EventHead, int64, error)
	// Rows: แถวทั้งหมดของเหตุการณ์ที่ขอ ตามลำดับที่เกิด
	Rows(ctx context.Context, companyID vo.CompanyID, keys []dto.EventKey) ([]dto.LogRow, error)
}
