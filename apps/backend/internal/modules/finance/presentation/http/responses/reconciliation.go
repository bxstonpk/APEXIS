package responses

import (
	"time"

	"github.com/google/uuid"

	"apexis/backend/internal/modules/finance/application/dto"
	"apexis/backend/internal/modules/finance/domain/entities"
	"apexis/backend/internal/platform/httpx"
	"apexis/backend/internal/platform/listing"
)

// ---------- กระทบยอดธนาคาร ----------

type ImportFormat struct {
	Encoding          string `json:"encoding"`
	Delimiter         string `json:"delimiter"`
	SkipRows          int    `json:"skip_rows"`
	DateColumn        int    `json:"date_column"`
	DateFormat        string `json:"date_format"`
	DescriptionColumn int    `json:"description_column"`
	ReferenceColumn   int    `json:"reference_column"`
	AmountMode        string `json:"amount_mode"`
	WithdrawalColumn  int    `json:"withdrawal_column"`
	DepositColumn     int    `json:"deposit_column"`
	AmountColumn      int    `json:"amount_column"`
	BalanceColumn     int    `json:"balance_column"`
}

// FromImportFormat: found = false -> null
func FromImportFormat(f dto.ImportFormat, found bool) *ImportFormat {
	if !found {
		return nil
	}
	x := ImportFormat(f)
	return &x
}

type StatementImport struct {
	ID        string    `json:"id"`
	FileName  string    `json:"file_name"`
	Lines     int       `json:"lines"`
	Skipped   int       `json:"skipped"`
	FirstDate *string   `json:"first_date"`
	LastDate  *string   `json:"last_date"`
	CreatedAt time.Time `json:"created_at"`
	CreatedBy string    `json:"created_by"`
}

func optDay(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := date(*t)
	return &s
}

func FromImport(i dto.StatementImport) StatementImport {
	return StatementImport{ID: i.ID, FileName: i.FileName, Lines: i.Lines, Skipped: i.Skipped, FirstDate: optDay(i.FirstDate),
		LastDate: optDay(i.LastDate), CreatedAt: i.CreatedAt, CreatedBy: uid(i.CreatedByID)}
}

func FromImports(in []dto.StatementImport) []StatementImport {
	out := make([]StatementImport, len(in))
	for i, x := range in {
		out[i] = FromImport(x)
	}
	return out
}

type ImportResult struct {
	Import   *StatementImport `json:"import"`
	Imported int              `json:"imported"`
	Skipped  int              `json:"skipped"`
}

func FromImportResult(r dto.ImportResult) ImportResult {
	out := ImportResult{Imported: r.Imported, Skipped: r.Skipped}
	if r.Imported > 0 {
		i := FromImport(r.Import)
		out.Import = &i
	}
	return out
}

type MatchRef struct {
	ID   string `json:"id"`
	Date string `json:"date"`
}

func matchRef(m *dto.MatchRef) *MatchRef {
	if m == nil {
		return nil
	}
	return &MatchRef{ID: m.ID, Date: date(m.Date)}
}

type StatementRow struct {
	ID          string    `json:"id"`
	Date        string    `json:"date"`
	Description string    `json:"description"`
	Reference   string    `json:"reference"`
	Amount      string    `json:"amount"`
	Balance     *string   `json:"balance"`
	Imported    bool      `json:"imported"`
	Match       *MatchRef `json:"match"`
}

func statementRows(in []dto.StatementRow) []StatementRow {
	out := make([]StatementRow, len(in))
	for i, s := range in {
		out[i] = StatementRow{ID: s.ID.String(), Date: date(s.Date), Description: s.Description, Reference: s.Reference, Amount: str(s.Amount),
			Imported: s.Imported, Match: matchRef(s.Match)}
		if s.Balance != nil {
			b := str(*s.Balance)
			out[i].Balance = &b
		}
	}
	return out
}

type BookRow struct {
	EntryID     string    `json:"entry_id"`
	LineNo      int       `json:"line_no"`
	EntryNo     string    `json:"entry_no"`
	Date        string    `json:"date"`
	Reference   string    `json:"reference"`
	Description string    `json:"description"`
	Amount      string    `json:"amount"`
	ReversalOf  *string   `json:"reversal_of_id"`
	Match       *MatchRef `json:"match"`
}

func bookRows(in []dto.BookRow) []BookRow {
	out := make([]BookRow, len(in))
	for i, b := range in {
		out[i] = BookRow{EntryID: uid(b.Key.EntryID), LineNo: b.Key.LineNo, EntryNo: b.EntryNo, Date: date(b.Date), Reference: b.Reference,
			Description: b.Description, Amount: str(b.Amount), Match: matchRef(b.Match)}
		if b.ReversalOf != nil {
			s := uid(*b.ReversalOf)
			out[i].ReversalOf = &s
		}
	}
	return out
}

type MatchView struct {
	ID        string         `json:"id"`
	Date      string         `json:"date"`
	Auto      bool           `json:"auto"`
	Entry     bool           `json:"entry"`
	Statement []StatementRow `json:"statement"`
	Book      []BookRow      `json:"book"`
	CreatedAt time.Time      `json:"created_at"`
}

type AccountRef struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	BankName  string `json:"bank_name"`
	AccountNo string `json:"account_no"`
}

// ReconTotals: ยอดตาม statement / บัญชี + รายการกระทบยอด 4 กลุ่ม (ยอดบวก) + ยอดที่ปรับแล้วสองฝั่ง + ผลต่าง
type ReconTotals struct {
	StatementBalance    string `json:"statement_balance"`
	BookBalance         string `json:"book_balance"`
	DepositsInTransit   string `json:"deposits_in_transit"`
	PaymentsOutstanding string `json:"outstanding_payments"`
	BankCredits         string `json:"bank_credits"`
	BankDebits          string `json:"bank_debits"`
	AdjustedStatement   string `json:"adjusted_statement"`
	AdjustedBook        string `json:"adjusted_book"`
	Difference          string `json:"difference"`
}

func totals(t entities.ReconTotals) ReconTotals {
	return ReconTotals{StatementBalance: str(t.StatementBalance), BookBalance: str(t.BookBalance), DepositsInTransit: str(t.DepositsInTransit),
		PaymentsOutstanding: str(t.PaymentsOutstanding), BankCredits: str(t.BankCredits), BankDebits: str(t.BankDebits),
		AdjustedStatement: str(t.AdjustedStatement()), AdjustedBook: str(t.AdjustedBook()), Difference: str(t.Difference())}
}

type ReconSummary struct {
	ID         string      `json:"id"`
	Account    AccountRef  `json:"cash_account"`
	Period     string      `json:"period"`
	EndDate    string      `json:"end_date"`
	Totals     ReconTotals `json:"totals"`
	Status     string      `json:"status"`
	ItemCount  int         `json:"item_count"`
	ClosedBy   string      `json:"closed_by"`
	ClosedAt   time.Time   `json:"closed_at"`
	ReopenedAt *time.Time  `json:"reopened_at"`
}

func period(y, m int) string {
	return time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
}

func FromReconSummary(r dto.ReconSummary) ReconSummary {
	return ReconSummary{ID: r.ID, Account: AccountRef(r.Account), Period: period(r.Period.Year, r.Period.Month), EndDate: date(r.EndDate),
		Totals: totals(r.Totals), Status: string(r.Status), ItemCount: r.ItemCount, ClosedBy: uid(r.ClosedBy), ClosedAt: r.ClosedAt,
		ReopenedAt: r.ReopenedAt}
}

type ReconItem struct {
	Side            string  `json:"side"`
	EntryID         *string `json:"entry_id"`
	LineNo          *int    `json:"line_no"`
	StatementLineID *string `json:"statement_line_id"`
	Date            string  `json:"date"`
	EntryNo         string  `json:"entry_no"`
	Description     string  `json:"description"`
	Reference       string  `json:"reference"`
	Amount          string  `json:"amount"`
}

type Reconciliation struct {
	ReconSummary
	Items []ReconItem `json:"items"`
}

func FromReconciliation(r dto.Reconciliation) Reconciliation {
	out := Reconciliation{ReconSummary: FromReconSummary(r.ReconSummary), Items: make([]ReconItem, len(r.Items))}
	for i, it := range r.Items {
		x := ReconItem{Side: string(it.Side), Date: date(it.Date), EntryNo: it.EntryNo, Description: it.Description, Reference: it.Reference,
			Amount: str(it.Amount)}
		if it.Book != nil {
			e, n := uid(it.Book.EntryID), it.Book.LineNo
			x.EntryID, x.LineNo = &e, &n
		}
		if it.StatementID != nil {
			s := it.StatementID.String()
			x.StatementLineID = &s
		}
		out.Items[i] = x
	}
	return out
}

func FromReconList(r listing.Result[dto.ReconSummary]) httpx.List[ReconSummary] {
	return httpx.ToList(r, FromReconSummary)
}

type Workspace struct {
	Account             AccountRef     `json:"cash_account"`
	Period              string         `json:"period"`
	EndDate             string         `json:"end_date"`
	Latest              *ReconSummary  `json:"latest"`
	LastImportedBalance *string        `json:"last_imported_balance"`
	Totals              ReconTotals    `json:"totals"`
	Statement           []StatementRow `json:"statement"`
	Book                []BookRow      `json:"book"`
	Matches             []MatchView    `json:"matches"`
}

func FromWorkspace(w dto.Workspace) Workspace {
	out := Workspace{Account: AccountRef(w.Account), Period: period(w.Period.Year, w.Period.Month), EndDate: date(w.Period.End()),
		Totals: totals(w.Totals), Statement: statementRows(w.Statement), Book: bookRows(w.Book), Matches: make([]MatchView, len(w.Matches))}
	if w.Latest != nil {
		s := FromReconSummary(*w.Latest)
		out.Latest = &s
	}
	if w.LastImportedBalance != nil {
		s := str(*w.LastImportedBalance)
		out.LastImportedBalance = &s
	}
	for i, m := range w.Matches {
		out.Matches[i] = MatchView{ID: m.ID, Date: date(m.Date), Auto: m.Auto, Entry: m.Entry, Statement: statementRows(m.Statement), Book: bookRows(m.Book),
			CreatedAt: m.CreatedAt}
	}
	return out
}

func uid[T ~[16]byte](id T) string { return uuid.UUID(id).String() }

// StatementEntry: ผลการสร้างรายการบัญชีจากบรรทัด statement
type StatementEntry struct {
	MatchID string `json:"match_id"`
	EntryID string `json:"entry_id"`
	EntryNo string `json:"entry_no"`
}

func FromStatementEntry(r dto.StatementEntryResult) StatementEntry {
	return StatementEntry{MatchID: r.MatchID.String(), EntryID: uid(r.EntryID), EntryNo: r.EntryNo}
}
