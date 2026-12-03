package repositories

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"apexis/backend/internal/modules/hr/application/dto"
	ports "apexis/backend/internal/modules/hr/application/ports/repositories"
	"apexis/backend/internal/modules/hr/domain/entities"
	domain "apexis/backend/internal/modules/hr/domain/errors"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	gp "apexis/backend/internal/modules/hr/infrastructure/persistence/gorm"
	"apexis/backend/internal/modules/hr/infrastructure/persistence/gorm/models"
	"apexis/backend/internal/platform/database"
	"apexis/backend/internal/platform/listing"
)

var (
	_ ports.PayRunRepository = (*PayRunRepository)(nil)
	_ ports.SlipRepository   = (*SlipRepository)(nil)
)

type PayRunRepository struct{ db *gorm.DB }

func NewPayRunRepository(db *gorm.DB) *PayRunRepository { return &PayRunRepository{db: db} }

func payRunError(err error) error {
	switch database.UniqueConstraint(err) {
	case "uq_hr_pay_runs_period":
		return domain.ErrPayRunExists
	case "uq_hr_pay_runs_no":
		return domain.ErrDocumentNoUsed
	}
	return err
}

func (r *PayRunRepository) Create(ctx context.Context, x *entities.PayRun) error {
	m := gp.PayRunToModel(x)
	now := time.Now().UTC()
	m.CreatedAt, m.UpdatedAt = now, now
	return payRunError(database.Conn(ctx, r.db).Create(&m).Error)
}

func adjustmentRows(runID uuid.UUID, adj []entities.Adjustment) []models.PayRunAdjustmentModel {
	rows := make([]models.PayRunAdjustmentModel, len(adj))
	for i, a := range adj {
		rows[i] = models.PayRunAdjustmentModel{PayRunID: runID, LineNo: i + 1, ContractorID: uuidOf(a.ContractorID),
			TypeID: uuidOf(a.TypeID), Amount: a.Amount, Note: a.Note}
	}
	return rows
}

// SaveDraft — UPDATE หัว + DELETE / INSERT เงินบวก-หัก (transaction ของ use case)
func (r *PayRunRepository) SaveDraft(ctx context.Context, x *entities.PayRun) error {
	tx, err := database.TxConn(ctx)
	if err != nil {
		return err
	}
	s := x.State()
	id := uuidOf(s.ID)
	if err := tx.Model(&models.PayRunModel{}).Where("id = ?", id).
		Updates(map[string]any{"description": s.Description, "updated_at": time.Now().UTC()}).Error; err != nil {
		return err
	}
	if err := tx.Where("pay_run_id = ?", id).Delete(&models.PayRunAdjustmentModel{}).Error; err != nil {
		return err
	}
	if rows := adjustmentRows(id, s.Adjustments); len(rows) > 0 {
		return tx.CreateInBatches(rows, 500).Error
	}
	return nil
}

// SaveApproval — UPDATE หัว (สถานะ / ยอด / รายการบัญชี) + แช่ชนิด / บัญชีของเงินบวก-หัก + INSERT ใบรายคน / ยอดแยกโครงการ
func (r *PayRunRepository) SaveApproval(ctx context.Context, x *entities.PayRun) error {
	tx, err := database.TxConn(ctx)
	if err != nil {
		return err
	}
	m := gp.PayRunToModel(x)
	if err := tx.Model(&models.PayRunModel{}).Where("id = ?", m.ID).Updates(map[string]any{
		"status": m.Status, "journal_id": m.JournalID, "labor_account_id": m.LaborAccountID, "payable_account_id": m.PayableAccountID,
		"entry_id": m.EntryID, "entry_no": m.EntryNo, "days": m.Days, "ot_hours": m.OtHours, "labor": m.Labor, "ot": m.Ot,
		"lump_sum": m.LumpSum, "additions": m.Additions, "deductions": m.Deductions, "advance": m.Advance, "net": m.Net,
		"approved_by": m.ApprovedBy, "approved_at": m.ApprovedAt, "updated_at": time.Now().UTC(),
	}).Error; err != nil {
		return err
	}
	s := x.State()
	var slips []models.PaySlipModel
	var projects []models.PaySlipProjectModel
	var advances []models.AdvanceDeductionModel
	for i, sl := range s.Slips {
		for _, a := range sl.Advances {
			advances = append(advances, models.AdvanceDeductionModel{PayRunID: m.ID, AdvanceID: uuidOf(a.AdvanceID), SlipID: uuidOf(sl.ID), Amount: a.Amount})
		}
		slips = append(slips, models.PaySlipModel{ID: uuidOf(sl.ID), PayRunID: m.ID, CompanyID: m.CompanyID, ContractorID: uuidOf(sl.ContractorID),
			LineNo: i + 1, PayeeCode: sl.Payee.Code, PayeeName: sl.Payee.Name, TaxType: string(sl.Payee.TaxType), TaxID: sl.Payee.TaxID,
			BranchNo: sl.Payee.BranchNo, Address: sl.Payee.Address, Days: sl.Days, OtHours: sl.OtHours, Labor: sl.Labor, Ot: sl.Ot,
			LumpSum: sl.LumpSum, Additions: sl.Additions, Deductions: sl.Deductions, Advance: sl.Advance, Net: sl.Net, WhtRate: sl.WhtRate,
			WhtEstimate: sl.WhtEstimate, Paid: sl.Paid})
		for j, p := range sl.Projects {
			projects = append(projects, models.PaySlipProjectModel{SlipID: uuidOf(sl.ID), ProjectSiteID: uuidOf(p.ProjectSiteID), LineNo: j + 1,
				Days: p.Days, OtHours: p.OtHours, Labor: p.Labor, Ot: p.Ot, LumpSum: p.LumpSum})
		}
	}
	// แช่ชนิด / บัญชีของเงินบวก-หัก ณ วันอนุมัติ (แก้ประเภทภายหลังไม่กระทบใบนี้) — statement เดียว
	if err := tx.Exec(`UPDATE hr_pay_run_adjustments a SET kind = t.kind, account_id = t.account_id
		FROM hr_adjustment_types t WHERE t.id = a.type_id AND a.pay_run_id = ?`, m.ID).Error; err != nil {
		return err
	}
	if len(slips) > 0 {
		if err := tx.CreateInBatches(slips, 500).Error; err != nil {
			return err
		}
	}
	if len(projects) > 0 {
		if err := tx.CreateInBatches(projects, 500).Error; err != nil {
			return err
		}
	}
	if len(advances) > 0 {
		return tx.CreateInBatches(advances, 500).Error
	}
	return nil
}

// SaveStatus — ยกเลิก: คืนยอดเงินเบิกที่หักในใบนี้ (ลบแถวหัก) ใน transaction เดียวกัน
func (r *PayRunRepository) SaveStatus(ctx context.Context, x *entities.PayRun) error {
	tx, err := database.TxConn(ctx)
	if err != nil {
		return err
	}
	m := gp.PayRunToModel(x)
	if err := tx.Model(&models.PayRunModel{}).Where("id = ?", m.ID).Updates(map[string]any{
		"status": m.Status, "cancelled_by": m.CancelledBy, "cancelled_at": m.CancelledAt, "updated_at": time.Now().UTC()}).Error; err != nil {
		return err
	}
	if m.Status == string(vo.PayRunCancelled) {
		return tx.Where("pay_run_id = ?", m.ID).Delete(&models.AdvanceDeductionModel{}).Error
	}
	return nil
}

// FindForUpdate — query 3: หัว (FOR UPDATE) + เงินบวก-หัก + ยอดจ่ายของใบรายคน
func (r *PayRunRepository) FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.PayRunID) (*entities.PayRun, error) {
	conn := database.Conn(ctx, r.db)
	var m models.PayRunModel
	err := conn.Clauses(forUpdate).Where("id = ? AND company_id = ?", uuidOf(id), uuidOf(companyID)).Take(&m).Error
	if database.IsNotFound(err) {
		return nil, domain.ErrPayRunNotFound
	}
	if err != nil {
		return nil, err
	}
	var adj []models.PayRunAdjustmentModel
	if err := conn.Where("pay_run_id = ?", m.ID).Order("line_no").Find(&adj).Error; err != nil {
		return nil, err
	}
	var slips []models.PaySlipModel
	if err := conn.Select("id, contractor_id, net, paid").Where("pay_run_id = ?", m.ID).Find(&slips).Error; err != nil {
		return nil, err
	}
	return gp.PayRunToEntity(m, adj, slips), nil
}

// Get — ร่าง: หัว + เงินบวก-หัก (query 2); อนุมัติแล้ว / ยกเลิก: หัว + ใบรายคน + ยอดแยกโครงการ + เงินบวก-หัก (query 4 — แต่ละชุดเป็น one-to-many)
func (r *PayRunRepository) Get(ctx context.Context, companyID vo.CompanyID, id vo.PayRunID) (dto.PayRun, error) {
	conn := database.Conn(ctx, r.db)
	var m models.PayRunModel
	err := conn.Where("id = ? AND company_id = ?", uuidOf(id), uuidOf(companyID)).Take(&m).Error
	if database.IsNotFound(err) {
		return dto.PayRun{}, domain.ErrPayRunNotFound
	}
	if err != nil {
		return dto.PayRun{}, err
	}
	out := dto.PayRun{ID: m.ID.String(), DocumentNo: m.DocumentNo, PeriodStart: dateOnly(m.PeriodStart), PeriodEnd: dateOnly(m.PeriodEnd),
		Description: m.Description, Status: vo.PayRunStatus(m.Status), Paid: decimal.Zero,
		Totals: entities.Totals{Days: m.Days, OtHours: m.OtHours, Labor: m.Labor, Ot: m.Ot, LumpSum: m.LumpSum, Additions: m.Additions,
			Deductions: m.Deductions, Advance: m.Advance, Net: m.Net},
		CreatedBy: dto.Ref{ID: m.CreatedBy.String()}, CreatedAt: m.CreatedAt, ApprovedAt: m.ApprovedAt, CancelledAt: m.CancelledAt}
	if m.ApprovedBy != nil {
		out.ApprovedBy = &dto.Ref{ID: m.ApprovedBy.String()}
	}
	if m.CancelledBy != nil {
		out.CancelledBy = &dto.Ref{ID: m.CancelledBy.String()}
	}
	if m.JournalID != nil {
		out.Journal = &dto.Ref{ID: m.JournalID.String()}
	}
	if m.EntryID != nil {
		out.Entry = &dto.Ref{ID: m.EntryID.String(), Code: m.EntryNo}
	}
	type adjRow struct {
		models.PayRunAdjustmentModel
		TypeCode, TypeName, TypeKind string
	}
	var adj []adjRow
	if err := conn.Table("hr_pay_run_adjustments AS a").
		Select("a.pay_run_id, a.line_no, a.contractor_id, a.type_id, a.kind, a.account_id, a.amount, a.note, t.code AS type_code, t.name AS type_name, t.kind AS type_kind").
		Joins("JOIN hr_adjustment_types t ON t.id = a.type_id").Where("a.pay_run_id = ?", m.ID).Order("a.line_no").Scan(&adj).Error; err != nil {
		return out, err
	}
	if m.Status == string(vo.PayRunDraft) {
		for _, a := range adj {
			out.Adjustments = append(out.Adjustments, entities.Adjustment{ContractorID: vo.ContractorID(a.ContractorID),
				TypeID: vo.AdjustmentTypeID(a.TypeID), Amount: a.Amount, Note: a.Note})
		}
		return out, nil
	}
	var slips []models.PaySlipModel
	if err := conn.Where("pay_run_id = ?", m.ID).Order("line_no").Find(&slips).Error; err != nil {
		return out, err
	}
	var projects []models.PaySlipProjectModel
	if len(slips) > 0 {
		if err := conn.Table("hr_pay_slip_projects AS p").Select("p.*").Joins("JOIN hr_pay_slips s ON s.id = p.slip_id").
			Where("s.pay_run_id = ?", m.ID).Order("p.line_no").Scan(&projects).Error; err != nil {
			return out, err
		}
	}
	var advances []struct {
		SlipID, AdvanceID uuid.UUID
		DocumentNo        string
		DocDate           time.Time
		Amount            decimal.Decimal
	}
	if len(slips) > 0 {
		if err := conn.Table("hr_advance_deductions AS d").Select("d.slip_id, d.advance_id, a.document_no, a.doc_date, d.amount").
			Joins("JOIN hr_advances a ON a.id = d.advance_id").Where("d.pay_run_id = ?", m.ID).Order("a.doc_date, a.document_no").
			Scan(&advances).Error; err != nil {
			return out, err
		}
	}
	out.Slips = make([]dto.Slip, len(slips))
	for i, s := range slips {
		sl := dto.Slip{ID: s.ID.String(), Contractor: dto.Ref{ID: s.ContractorID.String(), Code: s.PayeeCode, Name: s.PayeeName},
			TaxType: vo.TaxType(s.TaxType), TaxID: s.TaxID, BranchNo: s.BranchNo, Address: s.Address, Days: s.Days, OtHours: s.OtHours,
			Labor: s.Labor, Ot: s.Ot, LumpSum: s.LumpSum, Additions: s.Additions, Deductions: s.Deductions, Advance: s.Advance, Net: s.Net, WhtRate: s.WhtRate,
			WhtEstimate: s.WhtEstimate, Paid: s.Paid, Outstanding: s.Net.Sub(s.Paid), Projects: []dto.SlipProject{}, Adjustments: []dto.SlipAdjustment{},
			Missing: []dto.MissingRate{}, Advances: []dto.SlipAdvance{}}
		for _, a := range advances {
			if a.SlipID == s.ID {
				sl.Advances = append(sl.Advances, dto.SlipAdvance{ID: a.AdvanceID.String(), DocumentNo: a.DocumentNo, Date: dateOnly(a.DocDate), Amount: a.Amount})
			}
		}
		for _, p := range projects {
			if p.SlipID == s.ID {
				total := p.Labor.Add(p.Ot).Add(p.LumpSum)
				sl.Projects = append(sl.Projects, dto.SlipProject{Project: dto.Ref{ID: p.ProjectSiteID.String()}, Days: p.Days, OtHours: p.OtHours,
					Labor: p.Labor, Ot: p.Ot, LumpSum: p.LumpSum, Total: total})
			}
		}
		for _, a := range adj {
			if a.ContractorID == s.ContractorID {
				kind := a.Kind
				if kind == "" {
					kind = a.TypeKind
				}
				sl.Adjustments = append(sl.Adjustments, dto.SlipAdjustment{Type: dto.Ref{ID: a.TypeID.String(), Code: a.TypeCode, Name: a.TypeName},
					Kind: vo.AdjustmentKind(kind), Amount: a.Amount, Note: a.Note})
			}
		}
		out.Paid = out.Paid.Add(s.Paid)
		out.Slips[i] = sl
	}
	return out, nil
}

type payRunRow struct {
	ID          uuid.UUID
	DocumentNo  string
	PeriodStart time.Time
	PeriodEnd   time.Time
	Description string
	Status      string
	Net         decimal.Decimal
	Contractors int
	Paid        decimal.Decimal
	CreatedAt   time.Time
	Total       int64
}

func (x payRunRow) dto() dto.PayRunSummary {
	out := dto.PayRunSummary{ID: x.ID.String(), DocumentNo: x.DocumentNo, PeriodStart: dateOnly(x.PeriodStart), PeriodEnd: dateOnly(x.PeriodEnd),
		Description: x.Description, Status: vo.PayRunStatus(x.Status), Contractors: x.Contractors, Paid: x.Paid, CreatedAt: x.CreatedAt}
	if x.Status != string(vo.PayRunDraft) {
		net := x.Net
		out.Net = &net
	}
	return out
}

// payRunColumns: จำนวนคน / ยอดจ่ายจากใบรายคนด้วย sub-select ที่ใช้ uq_hr_pay_slips_contractor (ไม่ N+1)
const payRunColumns = `r.id, r.document_no, r.period_start, r.period_end, r.description, r.status, r.net, r.created_at,
	(SELECT COUNT(*) FROM hr_pay_slips s WHERE s.pay_run_id = r.id) AS contractors,
	(SELECT COALESCE(SUM(s.paid), 0) FROM hr_pay_slips s WHERE s.pay_run_id = r.id) AS paid`

var payRunSort = map[string]string{"period": "r.period_start", "document_no": "r.document_no", "created_at": "r.created_at"}

func (r *PayRunRepository) List(ctx context.Context, companyID vo.CompanyID, f dto.PayRunFilter) (listing.Result[dto.PayRunSummary], error) {
	order, err := database.OrderBy(f.Sort, payRunSort, "r.id")
	if err != nil {
		return listing.Result[dto.PayRunSummary]{}, err
	}
	base := func() *gorm.DB {
		q := database.Conn(ctx, r.db).Table("hr_pay_runs AS r").Where("r.company_id = ?", uuidOf(companyID))
		q = search(q, f.Search, "r.document_no", "r.description")
		if len(f.Status) > 0 {
			q = q.Where("r.status IN ?", strs(f.Status))
		}
		if f.From != nil {
			q = q.Where("r.period_start >= ?", *f.From)
		}
		if f.To != nil {
			q = q.Where("r.period_start <= ?", *f.To)
		}
		return q
	}
	rows, total, err := database.FetchPage(base, payRunColumns, order, f.Page, func(x payRunRow) int64 { return x.Total })
	if err != nil {
		return listing.Result[dto.PayRunSummary]{}, err
	}
	return toResult(rows, total, f.Page, payRunRow.dto), nil
}

func (r *PayRunRepository) Locked(ctx context.Context, companyID vo.CompanyID, from, to time.Time) ([]dto.LockedPeriod, error) {
	var rows []models.PayRunModel
	err := database.Conn(ctx, r.db).Select("document_no, period_start, period_end").
		Where("company_id = ? AND status = ? AND period_start <= ? AND period_end >= ?", uuidOf(companyID), string(vo.PayRunApproved), to, from).
		Order("period_start").Find(&rows).Error
	out := make([]dto.LockedPeriod, len(rows))
	for i, m := range rows {
		out[i] = dto.LockedPeriod{Start: dateOnly(m.PeriodStart), End: dateOnly(m.PeriodEnd), DocumentNo: m.DocumentNo}
	}
	return out, err
}

// LockPeriods — pg_advisory_xact_lock ต่อรอบ (เรียงวันที่ กัน deadlock) ปลดเองเมื่อ transaction จบ
func (r *PayRunRepository) LockPeriods(ctx context.Context, companyID vo.CompanyID, starts []time.Time) error {
	tx, err := database.TxConn(ctx)
	if err != nil {
		return err
	}
	sorted := slices.Clone(starts)
	slices.SortFunc(sorted, func(a, b time.Time) int { return a.Compare(b) })
	for _, s := range sorted {
		key := fmt.Sprintf("hr.pay_period:%s:%s", uuidOf(companyID), s.Format(time.DateOnly))
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", key).Error; err != nil {
			return err
		}
	}
	return nil
}

// ---------- การตัดยอดใบรายคน (finance) ----------

type SlipRepository struct{ db *gorm.DB }

func NewSlipRepository(db *gorm.DB) *SlipRepository { return &SlipRepository{db: db} }

type balanceRow struct {
	ID               uuid.UUID
	PayRunID         uuid.UUID
	DocumentNo       string
	ContractorID     uuid.UUID
	PayeeCode        string
	PayeeName        string
	TaxType          string
	TaxID            string
	BranchNo         string
	Address          string
	PeriodEnd        time.Time
	Status           string
	PayableAccountID *uuid.UUID
	Net              decimal.Decimal
	Paid             decimal.Decimal
}

// BalancesForUpdate — query เดียว: ใบรายคน JOIN หัว (FOR UPDATE OF s — lock เฉพาะใบรายคน)
func (r *SlipRepository) BalancesForUpdate(ctx context.Context, companyID vo.CompanyID, ids []vo.PaySlipID) ([]*entities.SlipBalance, error) {
	var rows []balanceRow
	err := database.Conn(ctx, r.db).Raw(`
		SELECT s.id, s.pay_run_id, r.document_no, s.contractor_id, s.payee_code, s.payee_name, s.tax_type, s.tax_id, s.branch_no, s.address,
		       r.period_end, r.status, r.payable_account_id, s.net, s.paid
		FROM hr_pay_slips s JOIN hr_pay_runs r ON r.id = s.pay_run_id
		WHERE s.company_id = ? AND s.id IN ?
		ORDER BY s.id
		FOR UPDATE OF s`, uuidOf(companyID), uuids(ids)).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]balanceRow, len(rows))
	for _, x := range rows {
		byID[x.ID] = x
	}
	out := make([]*entities.SlipBalance, len(ids))
	for i, id := range ids {
		x, ok := byID[uuidOf(id)]
		if !ok {
			return nil, wrapID(domain.ErrPaySlipNotFound, id)
		}
		b := &entities.SlipBalance{ID: id, PayRunID: vo.PayRunID(x.PayRunID), DocumentNo: x.DocumentNo, ContractorID: vo.ContractorID(x.ContractorID),
			Payee:     entities.Payee{Code: x.PayeeCode, Name: x.PayeeName, TaxType: vo.TaxType(x.TaxType), TaxID: x.TaxID, BranchNo: x.BranchNo, Address: x.Address},
			PeriodEnd: dateOnly(x.PeriodEnd), RunStatus: vo.PayRunStatus(x.Status), Net: x.Net, Paid: x.Paid}
		if x.PayableAccountID != nil {
			b.PayableAccountID = vo.AccountID(*x.PayableAccountID)
		}
		out[i] = b
	}
	return out, nil
}

// Settle — UPDATE ยอดจ่ายต่อใบ + INSERT ประวัติเป็นชุด (CHECK paid <= net เป็นด่านสุดท้าย)
func (r *SlipRepository) Settle(ctx context.Context, companyID vo.CompanyID, doc dto.SettlementDoc, balances []*entities.SlipBalance, amounts []vo.Money) error {
	tx, err := database.TxConn(ctx)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	rows := make([]models.SettlementModel, len(balances))
	for i, b := range balances {
		if err := tx.Model(&models.PaySlipModel{}).Where("id = ?", uuidOf(b.ID)).Update("paid", b.Paid).Error; err != nil {
			return err
		}
		rows[i] = models.SettlementModel{ID: uuid.Must(uuid.NewV7()), CompanyID: uuidOf(companyID), DocumentID: uuid.UUID(doc.ID),
			DocumentNo: doc.No, DocDate: doc.Date, SlipID: uuidOf(b.ID), Amount: amounts[i], CreatedAt: now}
	}
	if len(rows) == 0 {
		return nil
	}
	return tx.CreateInBatches(rows, 500).Error
}

// Unsettle — UPDATE ใบรายคนด้วยผลรวมของเอกสาร (statement เดียว) + DELETE ประวัติ
func (r *SlipRepository) Unsettle(ctx context.Context, companyID vo.CompanyID, documentID uuid.UUID) error {
	tx, err := database.TxConn(ctx)
	if err != nil {
		return err
	}
	if err := tx.Exec(`
		UPDATE hr_pay_slips s SET paid = s.paid - x.amount
		FROM (SELECT slip_id, SUM(amount) AS amount FROM hr_pay_slip_settlements WHERE company_id = ? AND document_id = ? GROUP BY slip_id) x
		WHERE s.id = x.slip_id`, uuidOf(companyID), documentID).Error; err != nil {
		return err
	}
	return tx.Where("company_id = ? AND document_id = ?", uuidOf(companyID), documentID).Delete(&models.SettlementModel{}).Error
}

func (r *SlipRepository) Open(ctx context.Context, companyID vo.CompanyID, contractorID vo.ContractorID) ([]dto.OpenSlip, error) {
	type row struct {
		ID          uuid.UUID
		DocumentNo  string
		PeriodStart time.Time
		PeriodEnd   time.Time
		Net         decimal.Decimal
		Paid        decimal.Decimal
		WhtRate     decimal.Decimal
	}
	var rows []row
	err := database.Conn(ctx, r.db).Table("hr_pay_slips AS s").
		Select("s.id, r.document_no, r.period_start, r.period_end, s.net, s.paid, s.wht_rate").
		Joins("JOIN hr_pay_runs r ON r.id = s.pay_run_id").
		Where("s.company_id = ? AND s.contractor_id = ? AND r.status = ? AND s.paid < s.net", uuidOf(companyID), uuidOf(contractorID), string(vo.PayRunApproved)).
		Order("r.period_start, r.document_no").Scan(&rows).Error
	out := make([]dto.OpenSlip, len(rows))
	for i, x := range rows {
		out[i] = dto.OpenSlip{ID: vo.PaySlipID(x.ID), DocumentNo: x.DocumentNo, PeriodStart: dateOnly(x.PeriodStart), PeriodEnd: dateOnly(x.PeriodEnd),
			Net: x.Net, Outstanding: x.Net.Sub(x.Paid), WhtRate: x.WhtRate}
	}
	return out, err
}
