// Package services คือ adapter ไปยัง module อื่น (identity, organization, ledger)
// เรียกผ่าน public API (uuid / primitive / platform/integration) เท่านั้น
package services

import (
	"context"
	"time"

	"github.com/google/uuid"

	"apexis/backend/internal/modules/assets/application/ports"
	domain "apexis/backend/internal/modules/assets/domain/errors"
	ds "apexis/backend/internal/modules/assets/domain/services"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
	"apexis/backend/internal/platform/integration"
	"apexis/backend/internal/platform/numbering"
)

func toUUIDs[T ~[16]byte](ids []T) []uuid.UUID {
	out := make([]uuid.UUID, len(ids))
	for i, id := range ids {
		out[i] = uuid.UUID(id)
	}
	return out
}

// ---------- identity ----------

type IdentityAccess interface {
	Authorize(ctx context.Context, userID, companyID uuid.UUID, permission string) (bool, error)
}

var _ ports.Authorizer = (*Identity)(nil)

type Identity struct{ identity IdentityAccess }

func NewIdentity(identity IdentityAccess) *Identity { return &Identity{identity: identity} }

func (a *Identity) Authorize(ctx context.Context, userID vo.UserID, companyID vo.CompanyID, perm vo.Permission) error {
	ok, err := a.identity.Authorize(ctx, uuid.UUID(userID), uuid.UUID(companyID), perm.String())
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrForbidden
	}
	return nil
}

// ---------- organization ----------

type OrganizationAccess interface {
	CompanySettings(ctx context.Context, companyID uuid.UUID) (active bool, amountDecimals, quantityDecimals int, err error)
	FiscalPeriodAt(ctx context.Context, companyID uuid.UUID, date time.Time) (periodID uuid.UUID, fiscalYear int, yearStart time.Time, open bool, err error)
	RegisterDocumentTypes(types ...integration.DocumentType)
	DocumentFormat(ctx context.Context, companyID uuid.UUID, docType string) (numbering.Format, error)
	Departments(ctx context.Context, companyID uuid.UUID, ids []uuid.UUID) ([]integration.Ref, error)
}

var _ ports.Organization = (*Organization)(nil)

type Organization struct{ org OrganizationAccess }

func NewOrganization(org OrganizationAccess) *Organization { return &Organization{org: org} }

func (o *Organization) CompanySettings(ctx context.Context, companyID vo.CompanyID) (ports.CompanySettings, error) {
	active, amount, _, err := o.org.CompanySettings(ctx, uuid.UUID(companyID))
	return ports.CompanySettings{Active: active, AmountDecimals: amount}, err
}

func (o *Organization) PeriodAt(ctx context.Context, companyID vo.CompanyID, date time.Time) (ports.Period, error) {
	id, year, _, open, err := o.org.FiscalPeriodAt(ctx, uuid.UUID(companyID), date)
	if err != nil {
		return ports.Period{}, err
	}
	if id == uuid.Nil {
		return ports.Period{}, domain.ErrNoFiscalPeriod
	}
	return ports.Period{FiscalYear: year, Open: open}, nil
}

func (o *Organization) DocumentFormat(ctx context.Context, companyID vo.CompanyID, docType vo.DocType) (numbering.Format, error) {
	return o.org.DocumentFormat(ctx, uuid.UUID(companyID), string(docType))
}

func (o *Organization) Departments(ctx context.Context, companyID vo.CompanyID, ids []vo.DepartmentID) (map[vo.DepartmentID]ports.Ref, error) {
	out := map[vo.DepartmentID]ports.Ref{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := o.org.Departments(ctx, uuid.UUID(companyID), toUUIDs(ids))
	for _, r := range rows {
		out[vo.DepartmentID(r.ID)] = ports.Ref{Code: r.Code, Name: r.Name}
	}
	return out, err
}

// ---------- ledger ----------

type LedgerAccess interface {
	PostEntry(ctx context.Context, companyID, userID, journalID uuid.UUID, date time.Time, description, reference string, lines []integration.JournalLine) (integration.PostedEntry, error)
	ReverseEntry(ctx context.Context, companyID, userID, entryID uuid.UUID, date time.Time, description string) (integration.PostedEntry, error)
	InvalidPostingAccounts(ctx context.Context, companyID uuid.UUID, accountIDs []uuid.UUID) ([]uuid.UUID, error)
	JournalUsable(ctx context.Context, companyID, journalID uuid.UUID) (bool, error)
	AccountIDsByCode(ctx context.Context, companyID uuid.UUID, codes []string) (map[string]uuid.UUID, error)
	JournalIDsByCode(ctx context.Context, companyID uuid.UUID, codes []string) (map[string]uuid.UUID, error)
	AccountRefs(ctx context.Context, companyID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]integration.Ref, error)
	JournalRefs(ctx context.Context, companyID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]integration.Ref, error)
	PostedDebitLines(ctx context.Context, companyID uuid.UUID, accountIDs []uuid.UUID, from, to *time.Time, limit int) ([]integration.LedgerDebitLine, error)
	PostedDebitLine(ctx context.Context, companyID, entryID uuid.UUID, lineNo int) (integration.LedgerDebitLine, bool, error)
}

var _ ports.Ledger = (*Ledger)(nil)

type Ledger struct{ ledger LedgerAccess }

func NewLedger(l LedgerAccess) *Ledger { return &Ledger{ledger: l} }

func (l *Ledger) InvalidAccounts(ctx context.Context, companyID vo.CompanyID, ids []vo.AccountID) ([]vo.AccountID, error) {
	bad, err := l.ledger.InvalidPostingAccounts(ctx, uuid.UUID(companyID), toUUIDs(ids))
	out := make([]vo.AccountID, len(bad))
	for i, id := range bad {
		out[i] = vo.AccountID(id)
	}
	return out, err
}

func byCode[T ~[16]byte](found map[string]uuid.UUID) map[string]T {
	out := make(map[string]T, len(found))
	for code, id := range found {
		out[code] = T(id)
	}
	return out
}

func refs[T ~[16]byte](found map[uuid.UUID]integration.Ref) map[T]ports.Ref {
	out := make(map[T]ports.Ref, len(found))
	for id, r := range found {
		out[T(id)] = ports.Ref{Code: r.Code, Name: r.Name}
	}
	return out
}

func (l *Ledger) AccountsByCode(ctx context.Context, companyID vo.CompanyID, codes []string) (map[string]vo.AccountID, error) {
	found, err := l.ledger.AccountIDsByCode(ctx, uuid.UUID(companyID), codes)
	return byCode[vo.AccountID](found), err
}

func (l *Ledger) JournalsByCode(ctx context.Context, companyID vo.CompanyID, codes []string) (map[string]vo.JournalID, error) {
	found, err := l.ledger.JournalIDsByCode(ctx, uuid.UUID(companyID), codes)
	return byCode[vo.JournalID](found), err
}

func (l *Ledger) JournalUsable(ctx context.Context, companyID vo.CompanyID, id vo.JournalID) (bool, error) {
	return l.ledger.JournalUsable(ctx, uuid.UUID(companyID), uuid.UUID(id))
}

func (l *Ledger) AccountRefs(ctx context.Context, companyID vo.CompanyID, ids []vo.AccountID) (map[vo.AccountID]ports.Ref, error) {
	found, err := l.ledger.AccountRefs(ctx, uuid.UUID(companyID), toUUIDs(ids))
	return refs[vo.AccountID](found), err
}

func (l *Ledger) JournalRefs(ctx context.Context, companyID vo.CompanyID, ids []vo.JournalID) (map[vo.JournalID]ports.Ref, error) {
	found, err := l.ledger.JournalRefs(ctx, uuid.UUID(companyID), toUUIDs(ids))
	return refs[vo.JournalID](found), err
}

func (l *Ledger) Post(ctx context.Context, companyID vo.CompanyID, userID vo.UserID, journalID vo.JournalID, date time.Time,
	description, reference string, lines []ds.JournalLine) (vo.EntryID, string, error) {
	in := make([]integration.JournalLine, len(lines))
	for i, x := range lines {
		in[i] = integration.JournalLine{AccountID: uuid.UUID(x.AccountID), Debit: x.Debit, Credit: x.Credit, Description: x.Description}
		if x.DepartmentID != nil {
			d := uuid.UUID(*x.DepartmentID)
			in[i].DepartmentID = &d
		}
	}
	e, err := l.ledger.PostEntry(ctx, uuid.UUID(companyID), uuid.UUID(userID), uuid.UUID(journalID), date, description, reference, in)
	return vo.EntryID(e.EntryID), e.EntryNo, err
}

func (l *Ledger) Reverse(ctx context.Context, companyID vo.CompanyID, userID vo.UserID, entryID vo.EntryID, date time.Time, description string) error {
	_, err := l.ledger.ReverseEntry(ctx, uuid.UUID(companyID), uuid.UUID(userID), uuid.UUID(entryID), date, description)
	return err
}

func toLine(x integration.LedgerDebitLine) ports.LedgerLine {
	out := ports.LedgerLine{EntryID: vo.EntryID(x.EntryID), LineNo: x.LineNo, EntryNo: x.EntryNo, Date: x.Date, Reference: x.Reference,
		Description: x.Description, AccountID: vo.AccountID(x.AccountID), Amount: x.Amount}
	if x.DepartmentID != nil {
		d := vo.DepartmentID(*x.DepartmentID)
		out.DepartmentID = &d
	}
	return out
}

func (l *Ledger) DebitLines(ctx context.Context, companyID vo.CompanyID, accounts []vo.AccountID, from, to *time.Time, limit int) ([]ports.LedgerLine, error) {
	rows, err := l.ledger.PostedDebitLines(ctx, uuid.UUID(companyID), toUUIDs(accounts), from, to, limit)
	out := make([]ports.LedgerLine, len(rows))
	for i, x := range rows {
		out[i] = toLine(x)
	}
	return out, err
}

func (l *Ledger) DebitLine(ctx context.Context, companyID vo.CompanyID, entryID vo.EntryID, lineNo int) (ports.LedgerLine, bool, error) {
	x, found, err := l.ledger.PostedDebitLine(ctx, uuid.UUID(companyID), uuid.UUID(entryID), lineNo)
	return toLine(x), found, err
}

// ---------- purchasing ----------

type PurchasingAccess interface {
	PurchaseDocuments(ctx context.Context, companyID uuid.UUID, entryIDs []uuid.UUID) ([]integration.PurchaseEntryDoc, error)
}

var _ ports.Purchasing = (*Purchasing)(nil)

// Purchasing: ไม่มี module จัดซื้อ (nil) = ไม่มีเอกสารซื้อ
type Purchasing struct{ src PurchasingAccess }

func NewPurchasing(p PurchasingAccess) *Purchasing { return &Purchasing{src: p} }

func (p *Purchasing) Documents(ctx context.Context, companyID vo.CompanyID, entryIDs []vo.EntryID) (map[vo.EntryID]ports.PurchaseDoc, error) {
	out := map[vo.EntryID]ports.PurchaseDoc{}
	if p.src == nil || len(entryIDs) == 0 {
		return out, nil
	}
	docs, err := p.src.PurchaseDocuments(ctx, uuid.UUID(companyID), toUUIDs(entryIDs))
	if err != nil {
		return nil, err
	}
	for _, d := range docs {
		id := vo.EntryID(d.EntryID)
		if _, dup := out[id]; dup {
			continue // ใบรับสินค้ามาก่อนใบแจ้งหนี้ของรายการเดียวกันไม่เกิด — กันไว้: ใช้เอกสารแรก
		}
		doc := ports.PurchaseDoc{EntryID: id, Type: d.Type, ID: d.ID.String(), DocumentNo: d.DocumentNo,
			Supplier: ports.Ref{Code: d.Supplier.Code, Name: d.Supplier.Name}, Items: make([]ports.PurchaseItem, len(d.Items))}
		for i, x := range d.Items {
			doc.Items[i] = ports.PurchaseItem{AccountID: vo.AccountID(x.AccountID), Item: ports.Ref{Code: x.Item.Code, Name: x.Item.Name},
				Description: x.Description, Quantity: x.Quantity, Amount: x.Amount}
		}
		out[id] = doc
	}
	return out, nil
}
