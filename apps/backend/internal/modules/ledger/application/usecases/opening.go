package usecases

import (
	"context"
	"fmt"
	"strings"
	"time"

	"apexis/backend/internal/modules/ledger/application/dto"
	"apexis/backend/internal/modules/ledger/application/ports"
	"apexis/backend/internal/modules/ledger/application/ports/repositories"
	"apexis/backend/internal/modules/ledger/domain/entities"
	domain "apexis/backend/internal/modules/ledger/domain/errors"
	vo "apexis/backend/internal/modules/ledger/domain/value_objects"
)

// OpeningUseCases: งบทดลองยกมา ณ วันเริ่มใช้ระบบ
//
//   - ลงเป็นรายการบัญชีเดียวที่ผ่านรายการทันที (ต้องสมดุล) — ที่ผ่านแล้วมีได้ 1 รายการต่อบริษัท
//   - แก้ไขด้วยการกลับรายการเดิม (POST /journal-entries/{id}/reversals) แล้วลงใหม่
//   - ยอดลูกหนี้ / เจ้าหนี้ / ภาษีที่ยังไม่ถึงกำหนด ที่ลงรายตัวในเอกสารยกมาของขาย / ซื้อ ใช้บัญชีพักแทนบัญชีคุม
//     ยอดบัญชีพักที่เหลือ (GET) จึงควรเป็นศูนย์เมื่อลงยกมาครบทุกด้าน
type OpeningUseCases struct {
	base
	entries  *EntryUseCases
	accounts repositories.AccountRepository
	reports  repositories.ReportRepository
}

// Get: รายการยกมาที่ผ่านแล้ว + บัญชีพักที่ยังมียอด — 3 query (id รายการยกมา, รายการ, ยอดบัญชีพัก + ผังบัญชี)
func (uc *OpeningUseCases) Get(ctx context.Context, a dto.Actor) (dto.OpeningBalances, error) {
	return read(ctx, uc.base, a, vo.PermEntryRead, func() (dto.OpeningBalances, error) {
		var out dto.OpeningBalances
		id, err := uc.entries.entries.ActiveOpening(ctx, a.CompanyID)
		if err != nil {
			return out, err
		}
		if id != nil {
			e, err := uc.entries.entries.Get(ctx, a.CompanyID, *id)
			if err != nil {
				return out, err
			}
			out.Entry = &e
		}
		// ยอดคงเหลือปัจจุบัน (รวมเอกสารยกมาของขาย / ซื้อที่ลงหลังวันยกมา) — วันที่สูงสุดที่ระบบรับได้
		out.Suspense, err = suspenseBalances(ctx, uc.reports, uc.accounts, a.CompanyID, time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC))
		return out, err
	})
}

// Create ลงงบทดลองยกมา — 1 transaction: สิทธิ์ลง + ผ่านรายการ -> ยังไม่มียอดยกมา -> แปลงรหัสบัญชี -> สร้าง + ผ่านรายการ
// (unique index uq_ledger_entries_opening คือด่านสุดท้ายเมื่อมีคำขอซ้อนกัน)
func (uc *OpeningUseCases) Create(ctx context.Context, in dto.CreateOpening) (dto.Entry, error) {
	var e *entities.Entry
	err := uc.writeWith(ctx, in.Actor, vo.PermEntryManage, func(ctx context.Context, s ports.CompanySettings) error {
		if err := uc.authorize(ctx, in.Actor, vo.PermEntryPost); err != nil {
			return err
		}
		active, err := uc.entries.entries.ActiveOpening(ctx, in.CompanyID)
		if err != nil {
			return err
		}
		if active != nil {
			return domain.ErrOpeningExists
		}
		lines, err := uc.resolve(ctx, in.CompanyID, in.Lines)
		if err != nil {
			return err
		}
		if e, err = entities.NewEntry(in.CompanyID, in.UserID, entities.EntryData{
			JournalID: in.JournalID, Date: in.Date, Description: in.Description, Reference: in.Reference, Lines: lines,
		}, s.AmountDecimals); err != nil {
			return err
		}
		e.MarkOpening()
		journal, err := uc.entries.checkRefs(ctx, in.CompanyID, e, true)
		if err != nil {
			return err
		}
		if err := uc.entries.post(ctx, in.Actor, e, journal); err != nil {
			return err
		}
		return uc.entries.entries.Create(ctx, e)
	})
	if err != nil {
		return dto.Entry{}, err
	}
	return uc.entries.entries.Get(ctx, in.CompanyID, e.ID())
}

// resolve แปลงรหัสบัญชีเป็น id ด้วย query เดียว — รหัสที่ไม่พบ / เป็นบัญชีคุม / ไม่ active = ผิดที่บรรทัดนั้น
func (uc *OpeningUseCases) resolve(ctx context.Context, companyID vo.CompanyID, in []dto.OpeningLine) ([]entities.LineData, error) {
	var codes []string
	for _, l := range in {
		if c := strings.TrimSpace(l.AccountCode); c != "" {
			codes = append(codes, c)
		}
	}
	ids, err := uc.accounts.PostableIDsByCode(ctx, companyID, codes)
	if err != nil {
		return nil, err
	}
	out := make([]entities.LineData, len(in))
	for i, l := range in {
		out[i] = l.Line
		c := strings.TrimSpace(l.AccountCode)
		if c == "" {
			continue
		}
		id, ok := ids[c]
		if !ok {
			return nil, fmt.Errorf("%w: line %d account %s", domain.ErrAccountNotPostable, i+1, c)
		}
		out[i].AccountID = id
	}
	return out, nil
}
