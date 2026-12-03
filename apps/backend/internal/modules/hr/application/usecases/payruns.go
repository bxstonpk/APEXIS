package usecases

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/hr/application/dto"
	"apexis/backend/internal/modules/hr/domain/entities"
	domain "apexis/backend/internal/modules/hr/domain/errors"
	"apexis/backend/internal/modules/hr/domain/services"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

type PayRunUseCases struct{ base }

func (uc *PayRunUseCases) List(ctx context.Context, a dto.Actor, f dto.PayRunFilter) (listing.Result[dto.PayRunSummary], error) {
	return read(ctx, uc.base, a, vo.PermPayRunRead, func() (listing.Result[dto.PayRunSummary], error) {
		return uc.runs.List(ctx, a.CompanyID, f)
	})
}

// Get: ร่าง = คำนวณใบรายคนสดจากลงงาน / งานเหมา / อัตรา (query 5 — ชุดข้อมูลแยกกัน รวมใน Go เพราะอัตราขึ้นกับวันที่และโครงการ);
// อนุมัติแล้ว = ยอดที่แช่ไว้ (query 1); + ชื่อโครงการ (organization 1) + ชื่อผู้ใช้ (identity 1)
func (uc *PayRunUseCases) Get(ctx context.Context, in dto.ByPayRun) (dto.PayRun, error) {
	return read(ctx, uc.base, in.Actor, vo.PermPayRunRead, func() (dto.PayRun, error) {
		r, err := uc.runs.Get(ctx, in.CompanyID, in.ID)
		if err != nil {
			return r, err
		}
		if r.Status == vo.PayRunDraft {
			s, err := uc.settings.Get(ctx, in.CompanyID)
			if err != nil {
				return r, err
			}
			dec, err := uc.decimals(ctx, in.CompanyID)
			if err != nil {
				return r, err
			}
			c, err := uc.compute(ctx, in.CompanyID, periodOf(r), r.Adjustments, dec, false)
			if err != nil {
				return r, err
			}
			r.Slips = c.slips(dec)
			r.Totals = entities.SumTotals(c.pays)
			if s.JournalID != nil {
				r.Journal = &dto.Ref{ID: s.JournalID.String()}
			}
		}
		var projects, users []*dto.Ref
		for i := range r.Slips {
			for j := range r.Slips[i].Projects {
				projects = append(projects, &r.Slips[i].Projects[j].Project)
			}
			for j := range r.Slips[i].Missing {
				projects = append(projects, &r.Slips[i].Missing[j].Project)
			}
		}
		if err := uc.projectRefs(ctx, in.CompanyID, projects); err != nil {
			return r, err
		}
		users = append(users, &r.CreatedBy, r.ApprovedBy, r.CancelledBy)
		return r, uc.userRefs(ctx, in.CompanyID, users)
	})
}

func periodOf(r dto.PayRun) vo.PayPeriod { return vo.PayPeriodOf(r.PeriodStart) }

func (uc *PayRunUseCases) decimals(ctx context.Context, companyID vo.CompanyID) (int, error) {
	s, err := uc.org.CompanySettings(ctx, companyID)
	return s.AmountDecimals, err
}

// Create: รอบ = วันที่ 1 หรือ 16; เลขที่ตามปีบัญชีของวันสิ้นรอบ; รอบซ้ำ = 409 (partial unique index)
func (uc *PayRunUseCases) Create(ctx context.Context, in dto.PayRunInput) (dto.PayRun, error) {
	var id vo.PayRunID
	err := uc.writeWith(ctx, in.Actor, vo.PermPayRunManage, func(ctx context.Context, _ int) error {
		period, err := vo.NewPayPeriod(in.PeriodStart)
		if err != nil {
			return err
		}
		no, err := uc.number(ctx, in.CompanyID, vo.DocPayRun, period.End())
		if err != nil {
			return err
		}
		r, err := entities.NewPayRun(in.CompanyID, no, period, in.Description, in.UserID)
		if err != nil {
			return err
		}
		id = r.ID()
		return uc.runs.Create(ctx, r)
	})
	if err != nil {
		return dto.PayRun{}, err
	}
	return uc.Get(ctx, dto.ByPayRun{Actor: in.Actor, ID: id})
}

// Update แก้ร่าง: ประเภทเงินบวก / หักต้องมีอยู่และใช้งานอยู่, ผู้รับเหมาต้องมีงานในรอบ
func (uc *PayRunUseCases) Update(ctx context.Context, in dto.PayRunUpdate) (dto.PayRun, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermPayRunManage, func(ctx context.Context, dec int) error {
		r, err := uc.runs.FindForUpdate(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		if err := r.UpdateDraft(in.Description, in.Adjustments, dec); err != nil {
			return err
		}
		if len(in.Adjustments) > 0 {
			if _, err := uc.compute(ctx, in.CompanyID, r.State().Period, r.State().Adjustments, dec, false); err != nil {
				return err
			}
		}
		return uc.runs.SaveDraft(ctx, r)
	})
	if err != nil {
		return dto.PayRun{}, err
	}
	return uc.Get(ctx, dto.ByPayRun{Actor: in.Actor, ID: in.ID})
}

// Approve ใน transaction เดียว: lock ใบ + รอบ -> ค่าตั้ง / บัญชี / สมุด -> คำนวณ (ไม่มีอัตรา / ติดลบ / ว่าง = 422)
// -> แช่ยอดใบรายคน -> ลงบัญชีตั้งค้างจ่าย ณ วันสิ้นรอบ (งวดต้องเปิด) -> บันทึก
func (uc *PayRunUseCases) Approve(ctx context.Context, in dto.ByPayRun) (dto.PayRun, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermPayRunApprove, func(ctx context.Context, dec int) error {
		r, err := uc.runs.FindForUpdate(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		st := r.State()
		if st.Status != vo.PayRunDraft {
			return domain.ErrPayRunNotDraft
		}
		s, err := uc.settings.Get(ctx, in.CompanyID)
		if err != nil {
			return err
		}
		if err := s.Require(); err != nil {
			return err
		}
		if err := uc.checkAccounts(ctx, in.CompanyID, []vo.AccountID{*s.LaborAccountID, *s.PayableAccountID}); err != nil {
			return err
		}
		if ok, err := uc.ledger.JournalUsable(ctx, in.CompanyID, *s.JournalID); err != nil || !ok {
			if err != nil {
				return err
			}
			return domain.ErrJournalInvalid
		}
		if err := uc.runs.LockPeriods(ctx, in.CompanyID, []time.Time{st.Period.Start()}); err != nil {
			return err
		}
		c, err := uc.compute(ctx, in.CompanyID, st.Period, st.Adjustments, dec, true)
		if err != nil {
			return err
		}
		payees, rates := c.payees()
		posting := entities.Posting{JournalID: *s.JournalID, LaborAccountID: *s.LaborAccountID, PayableAccountID: *s.PayableAccountID}
		if err := r.Approve(c.pays, payees, rates, posting, in.UserID, uc.now(), dec); err != nil {
			return err
		}
		var advanceAccount vo.AccountID
		if entities.SumTotals(c.pays).Advance.IsPositive() {
			if advanceAccount, err = s.RequireAdvance(); err != nil {
				return err
			}
		}
		if lines := services.PayRunJournal(c.pays, *s.LaborAccountID, *s.PayableAccountID, advanceAccount); len(lines) > 0 {
			entryID, entryNo, err := uc.ledger.Post(ctx, in.CompanyID, in.UserID, *s.JournalID, st.Period.End(),
				"Contractor pay run "+st.DocumentNo, st.DocumentNo, lines)
			if err != nil {
				return err
			}
			r.SetEntry(entryID, entryNo)
		}
		return uc.runs.SaveApproval(ctx, r)
	})
	if err != nil {
		return dto.PayRun{}, err
	}
	return uc.Get(ctx, in)
}

// Cancel: ร่าง (สิทธิ์ manage) / อนุมัติแล้วที่ยังไม่มีการจ่าย (+ สิทธิ์ approve) — กลับรายการบัญชี ณ วันสิ้นรอบ
func (uc *PayRunUseCases) Cancel(ctx context.Context, in dto.ByPayRun) (dto.PayRun, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermPayRunManage, func(ctx context.Context, _ int) error {
		r, err := uc.runs.FindForUpdate(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		st := r.State()
		if st.Status == vo.PayRunApproved {
			if err := uc.auth.Authorize(ctx, in.UserID, in.CompanyID, vo.PermPayRunApprove); err != nil {
				return err
			}
		}
		reverse, err := r.Cancel(in.UserID, uc.now())
		if err != nil {
			return err
		}
		if reverse {
			if err := uc.ledger.Reverse(ctx, in.CompanyID, in.UserID, *st.Posting.EntryID, st.Period.End(),
				"Cancel contractor pay run "+st.DocumentNo); err != nil {
				return err
			}
		}
		return uc.runs.SaveStatus(ctx, r)
	})
	if err != nil {
		return dto.PayRun{}, err
	}
	return uc.Get(ctx, in)
}

// ---------- คำนวณ ----------

type computed struct {
	pays        []services.Pay
	contractors map[vo.ContractorID]entities.ContractorState
	adjTypes    map[vo.AdjustmentTypeID]entities.AdjustmentTypeState
}

// compute: ลงงาน (เฉพาะวันทำงาน) + งานเหมาของรอบ, ผู้รับเหมา, อัตรา, ประเภทเงินบวก / หัก, เงินเบิกคงค้าง (query 6)
// -> ค่าแรงรายคนเรียงตามรหัส; เงินบวก / หัก: ประเภทต้องมีอยู่และใช้งานอยู่, ผู้รับเหมาต้องมีงานในรอบ
// lock: อนุมัติ = lock แถวเงินเบิก (กันยกเลิกเงินเบิกพร้อมกัน)
func (uc *PayRunUseCases) compute(ctx context.Context, companyID vo.CompanyID, p vo.PayPeriod, adjustments []entities.Adjustment, dec int, lock bool) (computed, error) {
	var c computed
	work, err := uc.logs.Rows(ctx, companyID, p.Start(), p.End())
	if err != nil {
		return c, err
	}
	jobs, err := uc.jobs.Rows(ctx, companyID, p.Start(), p.End())
	if err != nil {
		return c, err
	}
	var ids []vo.ContractorID
	add := func(id vo.ContractorID) {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	for _, w := range work {
		add(w.ContractorID)
	}
	for _, j := range jobs {
		add(j.ContractorID)
	}
	if c.contractors, err = uc.contractors.States(ctx, companyID, ids); err != nil {
		return c, err
	}
	rates, err := uc.rates.ForContractors(ctx, companyID, ids, p.End())
	if err != nil {
		return c, err
	}
	typeIDs := make([]vo.AdjustmentTypeID, 0, len(adjustments))
	for _, a := range adjustments {
		if !slices.Contains(typeIDs, a.TypeID) {
			typeIDs = append(typeIDs, a.TypeID)
		}
	}
	c.adjTypes = map[vo.AdjustmentTypeID]entities.AdjustmentTypeState{}
	if len(typeIDs) > 0 {
		if c.adjTypes, err = uc.adjTypes.States(ctx, companyID, typeIDs); err != nil {
			return c, err
		}
	}
	rows := make([]services.AdjustmentRow, len(adjustments))
	for i, a := range adjustments {
		t, ok := c.adjTypes[a.TypeID]
		if !ok {
			return c, wrap(domain.ErrAdjustmentTypeNotFound, a.TypeID.String())
		}
		if t.Status != vo.StatusActive {
			return c, wrap(domain.ErrAdjustmentTypeInactive, t.Code)
		}
		if !slices.Contains(ids, a.ContractorID) {
			return c, wrap(domain.ErrContractorNotInRun, fmt.Sprintf("adjustments[%d]", i+1))
		}
		rows[i] = services.AdjustmentRow{ContractorID: a.ContractorID, TypeID: a.TypeID, Kind: t.Kind, AccountID: t.AccountID, Amount: a.Amount, Note: a.Note}
	}
	order := slices.Clone(ids)
	sort.SliceStable(order, func(i, j int) bool { return c.contractors[order[i]].Code < c.contractors[order[j]].Code })
	advances, err := uc.advances.Outstanding(ctx, companyID, ids, p.End(), lock)
	if err != nil {
		return c, err
	}
	c.pays = services.Calculate(work, jobs, rates, rows, advances, order, dec)
	return c, nil
}

func (c computed) payees() (map[vo.ContractorID]entities.Payee, map[vo.ContractorID]vo.Money) {
	payees := make(map[vo.ContractorID]entities.Payee, len(c.contractors))
	rates := make(map[vo.ContractorID]vo.Money, len(c.contractors))
	for id, s := range c.contractors {
		payees[id] = entities.Payee{Code: s.Code, Name: s.Name, TaxType: s.TaxType, TaxID: s.TaxID, BranchNo: s.BranchNo, Address: s.Address}
		rates[id] = s.WhtRate
	}
	return payees, rates
}

// slips: ใบรายคนของร่าง (ยังไม่มี id / ยอดจ่าย)
func (c computed) slips(dec int) []dto.Slip {
	payees, rates := c.payees()
	out := make([]dto.Slip, len(c.pays))
	for i, p := range c.pays {
		payee := payees[p.ContractorID]
		s := entities.PaySlip{ContractorID: p.ContractorID, Payee: payee, Pay: p, WhtRate: rates[p.ContractorID],
			WhtEstimate: services.WhtEstimate(p.Net, rates[p.ContractorID], dec), Paid: decimal.Zero}
		out[i] = SlipView(s, c.adjTypes)
		out[i].ID = ""
	}
	return out
}

// SlipView แปลงใบรายคนเป็น read model (ชื่อประเภทเงินบวก / หักจาก types; โครงการมีแค่ ID)
func SlipView(s entities.PaySlip, types map[vo.AdjustmentTypeID]entities.AdjustmentTypeState) dto.Slip {
	out := dto.Slip{ID: s.ID.String(), Contractor: dto.Ref{ID: s.ContractorID.String(), Code: s.Payee.Code, Name: s.Payee.Name},
		TaxType: s.Payee.TaxType, TaxID: s.Payee.TaxID, BranchNo: s.Payee.BranchNo, Address: s.Payee.Address,
		Days: s.Days, OtHours: s.OtHours, Labor: s.Labor, Ot: s.Ot, LumpSum: s.LumpSum, Additions: s.Additions, Deductions: s.Deductions,
		Advance: s.Advance, Advances: make([]dto.SlipAdvance, len(s.Advances)),
		Net: s.Net, WhtRate: s.WhtRate, WhtEstimate: s.WhtEstimate, Paid: s.Paid, Outstanding: s.Outstanding(),
		Projects: make([]dto.SlipProject, len(s.Projects)), Adjustments: make([]dto.SlipAdjustment, len(s.Adjustments)),
		Missing: make([]dto.MissingRate, len(s.Missing))}
	for i, p := range s.Projects {
		out.Projects[i] = dto.SlipProject{Project: dto.Ref{ID: p.ProjectSiteID.String()}, Days: p.Days, OtHours: p.OtHours,
			Labor: p.Labor, Ot: p.Ot, LumpSum: p.LumpSum, Total: p.Total()}
	}
	for i, a := range s.Adjustments {
		t := types[a.TypeID]
		out.Adjustments[i] = dto.SlipAdjustment{Type: dto.Ref{ID: a.TypeID.String(), Code: t.Code, Name: t.Name}, Kind: a.Kind, Amount: a.Amount, Note: a.Note}
	}
	for i, a := range s.Advances {
		out.Advances[i] = dto.SlipAdvance{ID: a.AdvanceID.String(), DocumentNo: a.DocumentNo, Date: a.Date, Amount: a.Amount}
	}
	for i, m := range s.Missing {
		out.Missing[i] = dto.MissingRate{Project: dto.Ref{ID: m.ProjectSiteID.String()}, Date: m.Date}
	}
	return out
}
