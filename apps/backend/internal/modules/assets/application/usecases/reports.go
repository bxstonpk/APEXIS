package usecases

import (
	"context"

	"apexis/backend/internal/modules/assets/application/dto"
	"apexis/backend/internal/modules/assets/application/ports/repositories"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
)

type ReportUseCases struct {
	base
	reports repositories.ReportRepository
}

// Register: ทะเบียนทรัพย์สิน ณ วันที่ (ราคาทุน / ค่าเสื่อมสะสม / มูลค่าตามบัญชี) — แบ่งหน้า + ยอดรวมใน query เดียว
func (uc *ReportUseCases) Register(ctx context.Context, a dto.Actor, f dto.RegisterFilter) (dto.RegisterReport, error) {
	return read(ctx, uc.base, a, vo.PermReportRead, func() (dto.RegisterReport, error) { return uc.reports.Register(ctx, a.CompanyID, f) })
}
