// Package services คือ adapter ไปยัง module อื่น (identity, organization, ledger)
// เรียกผ่าน public API (uuid / primitive / platform/integration) เท่านั้น
package services

import (
	"context"
	"time"

	"github.com/google/uuid"

	"apexis/backend/internal/modules/hr/application/ports"
	domain "apexis/backend/internal/modules/hr/domain/errors"
	ds "apexis/backend/internal/modules/hr/domain/services"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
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
	MemberNames(ctx context.Context, companyID uuid.UUID, userIDs []uuid.UUID) (map[uuid.UUID]string, error)
}

var (
	_ ports.Authorizer = (*Identity)(nil)
	_ ports.Members    = (*Identity)(nil)
)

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

func (a *Identity) Names(ctx context.Context, companyID vo.CompanyID, ids []vo.UserID) (map[vo.UserID]string, error) {
	found, err := a.identity.MemberNames(ctx, uuid.UUID(companyID), toUUIDs(ids))
	out := make(map[vo.UserID]string, len(found))
	for id, n := range found {
		out[vo.UserID(id)] = n
	}
	return out, err
}

// ---------- organization ----------

type OrganizationAccess interface {
	CompanySettings(ctx context.Context, companyID uuid.UUID) (active bool, amountDecimals, quantityDecimals int, err error)
	FiscalPeriodAt(ctx context.Context, companyID uuid.UUID, date time.Time) (periodID uuid.UUID, fiscalYear int, yearStart time.Time, open bool, err error)
	RegisterDocumentTypes(types ...integration.DocumentType)
	DocumentFormat(ctx context.Context, companyID uuid.UUID, docType string) (numbering.Format, error)
	ProjectSites(ctx context.Context, companyID uuid.UUID, ids []uuid.UUID) ([]integration.ProjectSite, error)
	Departments(ctx context.Context, companyID uuid.UUID, ids []uuid.UUID) ([]integration.Ref, error)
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

func (o *Organization) Projects(ctx context.Context, companyID vo.CompanyID, ids []vo.ProjectSiteID) (map[vo.ProjectSiteID]ports.Project, error) {
	out := map[vo.ProjectSiteID]ports.Project{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := o.org.ProjectSites(ctx, uuid.UUID(companyID), toUUIDs(ids))
	for _, p := range rows {
		id := vo.ProjectSiteID(p.ID)
		out[id] = ports.Project{ID: id, Code: p.Code, Name: p.Name, Status: p.Status, StartDate: p.StartDate, EndDate: p.EndDate}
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

func (l *Ledger) AccountsByCode(ctx context.Context, companyID vo.CompanyID, codes []string) (map[string]vo.AccountID, error) {
	found, err := l.ledger.AccountIDsByCode(ctx, uuid.UUID(companyID), codes)
	out := make(map[string]vo.AccountID, len(found))
	for code, id := range found {
		out[code] = vo.AccountID(id)
	}
	return out, err
}

func (l *Ledger) AccountRefs(ctx context.Context, companyID vo.CompanyID, ids []vo.AccountID) (map[vo.AccountID]ports.Ref, error) {
	found, err := l.ledger.AccountRefs(ctx, uuid.UUID(companyID), toUUIDs(ids))
	out := make(map[vo.AccountID]ports.Ref, len(found))
	for id, r := range found {
		out[vo.AccountID(id)] = ports.Ref{Code: r.Code, Name: r.Name}
	}
	return out, err
}

func (l *Ledger) JournalUsable(ctx context.Context, companyID vo.CompanyID, id vo.JournalID) (bool, error) {
	return l.ledger.JournalUsable(ctx, uuid.UUID(companyID), uuid.UUID(id))
}

func (l *Ledger) JournalsByCode(ctx context.Context, companyID vo.CompanyID, codes []string) (map[string]vo.JournalID, error) {
	found, err := l.ledger.JournalIDsByCode(ctx, uuid.UUID(companyID), codes)
	out := make(map[string]vo.JournalID, len(found))
	for code, id := range found {
		out[code] = vo.JournalID(id)
	}
	return out, err
}

func (l *Ledger) JournalRefs(ctx context.Context, companyID vo.CompanyID, ids []vo.JournalID) (map[vo.JournalID]ports.Ref, error) {
	found, err := l.ledger.JournalRefs(ctx, uuid.UUID(companyID), toUUIDs(ids))
	out := make(map[vo.JournalID]ports.Ref, len(found))
	for id, r := range found {
		out[vo.JournalID(id)] = ports.Ref{Code: r.Code, Name: r.Name}
	}
	return out, err
}

func (l *Ledger) Post(ctx context.Context, companyID vo.CompanyID, userID vo.UserID, journalID vo.JournalID, date time.Time,
	description, reference string, lines []ds.JournalLine) (vo.EntryID, string, error) {
	in := make([]integration.JournalLine, len(lines))
	for i, x := range lines {
		in[i] = integration.JournalLine{AccountID: uuid.UUID(x.AccountID), Debit: x.Debit, Credit: x.Credit, Description: x.Description}
		if x.ProjectSiteID != nil {
			p := uuid.UUID(*x.ProjectSiteID)
			in[i].ProjectSiteID = &p
		}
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

// ---------- เงินสดย่อย (pettycash) ----------

type PettyCashAccess interface {
	IssueVoucher(ctx context.Context, companyID, userID uuid.UUID, in integration.PettyCashVoucher) (integration.IssuedDocument, error)
	CancelVoucher(ctx context.Context, companyID, voucherID uuid.UUID) error
}

var _ ports.PettyCash = (*PettyCash)(nil)

type PettyCash struct{ pc PettyCashAccess }

func NewPettyCash(pc PettyCashAccess) *PettyCash { return &PettyCash{pc: pc} }

func (p *PettyCash) Issue(ctx context.Context, companyID vo.CompanyID, userID vo.UserID, v ports.PettyCashVoucher) (vo.VoucherID, string, error) {
	doc, err := p.pc.IssueVoucher(ctx, uuid.UUID(companyID), uuid.UUID(userID), integration.PettyCashVoucher{FundID: uuid.UUID(v.FundID), Date: v.Date,
		PayeeName: v.PayeeName, PayeeTaxID: v.PayeeTaxID, AccountID: uuid.UUID(v.AccountID), Description: v.Description, Amount: v.Amount})
	return vo.VoucherID(doc.ID), doc.DocumentNo, err
}

func (p *PettyCash) Cancel(ctx context.Context, companyID vo.CompanyID, id vo.VoucherID) error {
	return p.pc.CancelVoucher(ctx, uuid.UUID(companyID), uuid.UUID(id))
}
