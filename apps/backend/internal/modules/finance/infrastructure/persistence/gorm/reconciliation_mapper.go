package gormpersistence

import (
	"time"

	"github.com/google/uuid"

	"apexis/backend/internal/modules/finance/domain/entities"
	vo "apexis/backend/internal/modules/finance/domain/value_objects"
	"apexis/backend/internal/modules/finance/infrastructure/persistence/gorm/models"
)

// ---------- กระทบยอดธนาคาร ----------

func StatementToModel(l *entities.StatementLine, rowNo int) models.BankStatementModel {
	return models.BankStatementModel{ID: uuid.UUID(l.ID), CompanyID: uuid.UUID(l.CompanyID), CashAccountID: uuid.UUID(l.CashAccountID),
		ImportID: OptUUID(l.ImportID), Date: l.Data.Date, Description: l.Data.Description, Reference: l.Data.Reference, Amount: l.Data.Amount,
		Balance: l.Data.Balance, RowNo: rowNo, CreatedBy: uuid.UUID(l.CreatedBy), CreatedAt: l.CreatedAt}
}

func StatementToEntity(m models.BankStatementModel) *entities.StatementLine {
	var importID *vo.StatementImportID
	if m.ImportID != nil {
		id := vo.StatementImportID(*m.ImportID)
		importID = &id
	}
	return &entities.StatementLine{ID: vo.StatementLineID(m.ID), CompanyID: vo.CompanyID(m.CompanyID), CashAccountID: vo.CashAccountID(m.CashAccountID),
		ImportID: importID, Data: entities.StatementLineData{Date: dateOnly(m.Date), Description: m.Description, Reference: m.Reference,
			Amount: m.Amount, Balance: m.Balance}, CreatedBy: vo.UserID(m.CreatedBy), CreatedAt: m.CreatedAt}
}

// dateOnly: คอลัมน์ date อ่านกลับมาเป็นเที่ยงคืน UTC
func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func MatchToModel(m *entities.Match) models.BankMatchModel {
	return models.BankMatchModel{ID: uuid.UUID(m.ID), CompanyID: uuid.UUID(m.CompanyID), CashAccountID: uuid.UUID(m.CashAccountID), Date: m.Date,
		Auto: m.Auto, EntryID: optEntry(m.EntryID), CreatedBy: uuid.UUID(m.CreatedBy), CreatedAt: m.CreatedAt}
}

func optEntry(id *vo.EntryID) *uuid.UUID {
	if id == nil {
		return nil
	}
	u := uuid.UUID(*id)
	return &u
}

func ReconToModel(r *entities.Reconciliation) models.BankReconModel {
	t := r.Totals
	return models.BankReconModel{ID: uuid.UUID(r.ID), CompanyID: uuid.UUID(r.CompanyID), CashAccountID: uuid.UUID(r.CashAccountID),
		Year: r.Period.Year, Month: r.Period.Month, Status: string(r.Status), StatementBalance: t.StatementBalance, BookBalance: t.BookBalance,
		DepositsInTransit: t.DepositsInTransit, PaymentsOutstanding: t.PaymentsOutstanding, BankCredits: t.BankCredits, BankDebits: t.BankDebits,
		ClosedBy: uuid.UUID(r.ClosedBy), ClosedAt: r.ClosedAt, ReopenedBy: OptUUID(r.ReopenedBy), ReopenedAt: r.ReopenedAt}
}

func ReconToEntity(m models.BankReconModel, items []models.BankReconItemModel) *entities.Reconciliation {
	r := &entities.Reconciliation{ID: vo.ReconciliationID(m.ID), CompanyID: vo.CompanyID(m.CompanyID), CashAccountID: vo.CashAccountID(m.CashAccountID),
		Period: vo.Period{Year: m.Year, Month: m.Month}, Status: vo.ReconStatus(m.Status), ClosedBy: vo.UserID(m.ClosedBy), ClosedAt: m.ClosedAt,
		ReopenedAt: m.ReopenedAt, Totals: entities.ReconTotals{StatementBalance: m.StatementBalance, BookBalance: m.BookBalance,
			DepositsInTransit: m.DepositsInTransit, PaymentsOutstanding: m.PaymentsOutstanding, BankCredits: m.BankCredits, BankDebits: m.BankDebits}}
	if m.ReopenedBy != nil {
		by := vo.UserID(*m.ReopenedBy)
		r.ReopenedBy = &by
	}
	for _, it := range items {
		r.Items = append(r.Items, ReconItemToEntity(it))
	}
	return r
}

func ReconItemsToModel(r *entities.Reconciliation) []models.BankReconItemModel {
	out := make([]models.BankReconItemModel, len(r.Items))
	for i, it := range r.Items {
		m := models.BankReconItemModel{ReconciliationID: uuid.UUID(r.ID), Seq: i + 1, Side: string(it.Side), Date: it.Date, EntryNo: it.EntryNo,
			Description: it.Description, Reference: it.Reference, Amount: it.Amount, StatementLineID: OptUUID(it.StatementID)}
		if it.Book != nil {
			e, n := uuid.UUID(it.Book.EntryID), it.Book.LineNo
			m.EntryID, m.LineNo = &e, &n
		}
		out[i] = m
	}
	return out
}

func ReconItemToEntity(m models.BankReconItemModel) entities.ReconItem {
	it := entities.ReconItem{Side: entities.ReconSide(m.Side), Date: dateOnly(m.Date), EntryNo: m.EntryNo, Description: m.Description,
		Reference: m.Reference, Amount: m.Amount}
	if m.EntryID != nil && m.LineNo != nil {
		it.Book = &vo.BookKey{EntryID: vo.EntryID(*m.EntryID), LineNo: *m.LineNo}
	}
	if m.StatementLineID != nil {
		id := vo.StatementLineID(*m.StatementLineID)
		it.StatementID = &id
	}
	return it
}
