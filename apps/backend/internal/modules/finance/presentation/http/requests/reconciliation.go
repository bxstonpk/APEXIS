package requests

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"apexis/backend/internal/modules/finance/application/dto"
	"apexis/backend/internal/modules/finance/domain/entities"
	vo "apexis/backend/internal/modules/finance/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

// ---------- กระทบยอดธนาคาร ----------

// maxImportLines: จำนวนบรรทัดสูงสุดต่อไฟล์
const maxImportLines = 20000

// StatementLine: POST / PUT /bank-statement-lines — amount + เงินเข้า / − เงินออก
type StatementLine struct {
	CashAccountID string   `json:"cash_account_id"`
	Date          string   `json:"date"`
	Description   string   `json:"description"`
	Reference     string   `json:"reference"`
	Amount        *Decimal `json:"amount"`
	Balance       *Decimal `json:"balance"`
}

func (r StatementLine) data(prefix string) (entities.StatementLineData, error) {
	d, err := date(prefix+"date", r.Date)
	if err != nil {
		return entities.StatementLineData{}, err
	}
	amt, err := r.Amount.required(prefix + "amount")
	if err != nil {
		return entities.StatementLineData{}, err
	}
	out := entities.StatementLineData{Date: d, Description: strings.TrimSpace(r.Description), Reference: strings.TrimSpace(r.Reference), Amount: amt}
	if r.Balance != nil && r.Balance.set {
		b := r.Balance.v
		out.Balance = &b
	}
	return out, nil
}

func (r StatementLine) ToInput(a dto.Actor) (dto.StatementInput, error) {
	acct, err := reqID[vo.CashAccountID]("cash_account_id", r.CashAccountID)
	if err != nil {
		return dto.StatementInput{}, err
	}
	d, err := r.data("")
	return dto.StatementInput{Actor: a, CashAccountID: acct, Data: d}, err
}

func (r StatementLine) ToUpdate(a dto.Actor, id vo.StatementLineID) (dto.StatementUpdate, error) {
	d, err := r.data("")
	return dto.StatementUpdate{Actor: a, ID: id, Data: d}, err
}

// StatementEntry: POST /bank-statement-lines/{lineID}/entries — บรรทัดฝั่งตรงข้ามบัญชีธนาคาร (ด้านเดียวต่อบรรทัด)
type StatementEntry struct {
	Description string `json:"description"`
	Lines       []struct {
		AccountID string   `json:"account_id"`
		Debit     *Decimal `json:"debit"`
		Credit    *Decimal `json:"credit"`
	} `json:"lines"`
}

func (r StatementEntry) ToInput(a dto.Actor, id vo.StatementLineID) (dto.StatementEntryInput, error) {
	desc := strings.TrimSpace(r.Description)
	if len([]rune(desc)) > 500 {
		return dto.StatementEntryInput{}, invalid("description must be at most 500 characters")
	}
	lines := make([]entities.EntryLine, len(r.Lines))
	for i, l := range r.Lines {
		acc, err := reqID[vo.GLAccountID]("lines["+strconv.Itoa(i)+"].account_id", l.AccountID)
		if err != nil {
			return dto.StatementEntryInput{}, err
		}
		lines[i] = entities.EntryLine{AccountID: acc, Debit: l.Debit.orZero(), Credit: l.Credit.orZero()}
	}
	return dto.StatementEntryInput{Actor: a, LineID: id, Description: desc, Lines: lines}, nil
}

// ImportFormat: คอลัมน์นับจาก 0, -1 = ไม่มี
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

func (f ImportFormat) toDTO() (dto.ImportFormat, error) {
	if f.Encoding != "utf-8" && f.Encoding != "windows-874" {
		return dto.ImportFormat{}, invalid("format.encoding must be utf-8 or windows-874")
	}
	if f.Delimiter != "," && f.Delimiter != ";" && f.Delimiter != "\t" && f.Delimiter != "|" {
		return dto.ImportFormat{}, invalid("format.delimiter must be , ; | or tab")
	}
	switch f.DateFormat {
	case "dd/mm/yyyy", "mm/dd/yyyy", "yyyy-mm-dd", "dd-mm-yyyy":
	default:
		return dto.ImportFormat{}, invalid("format.date_format must be dd/mm/yyyy, mm/dd/yyyy, yyyy-mm-dd or dd-mm-yyyy")
	}
	if f.SkipRows < 0 || f.SkipRows > 100 {
		return dto.ImportFormat{}, invalid("format.skip_rows must be 0-100")
	}
	cols := map[string]int{"date_column": f.DateColumn, "description_column": f.DescriptionColumn, "reference_column": f.ReferenceColumn,
		"withdrawal_column": f.WithdrawalColumn, "deposit_column": f.DepositColumn, "amount_column": f.AmountColumn, "balance_column": f.BalanceColumn}
	for k, v := range cols {
		if v < -1 || v > 200 {
			return dto.ImportFormat{}, invalid("format.%s must be -1 to 200", k)
		}
	}
	if f.DateColumn < 0 {
		return dto.ImportFormat{}, invalid("format.date_column is required")
	}
	switch f.AmountMode {
	case "split":
		if f.WithdrawalColumn < 0 || f.DepositColumn < 0 {
			return dto.ImportFormat{}, invalid("format.withdrawal_column and format.deposit_column are required")
		}
	case "signed":
		if f.AmountColumn < 0 {
			return dto.ImportFormat{}, invalid("format.amount_column is required")
		}
	default:
		return dto.ImportFormat{}, invalid("format.amount_mode must be split or signed")
	}
	return dto.ImportFormat(f), nil
}

// StatementImport: POST /bank-statement-imports — หน้าเว็บอ่านไฟล์แล้วส่งบรรทัดมา (ไม่ต้องส่ง cash_account_id ในบรรทัด)
type StatementImport struct {
	CashAccountID string          `json:"cash_account_id"`
	FileName      string          `json:"file_name"`
	Format        *ImportFormat   `json:"format"`
	Lines         []StatementLine `json:"lines"`
}

func (r StatementImport) ToInput(a dto.Actor) (dto.ImportInput, error) {
	acct, err := reqID[vo.CashAccountID]("cash_account_id", r.CashAccountID)
	if err != nil {
		return dto.ImportInput{}, err
	}
	if len(r.Lines) == 0 {
		return dto.ImportInput{}, invalid("lines is required")
	}
	if len(r.Lines) > maxImportLines {
		return dto.ImportInput{}, invalid("lines must not exceed %d", maxImportLines)
	}
	name := strings.TrimSpace(r.FileName)
	if len([]rune(name)) > 255 {
		return dto.ImportInput{}, invalid("file_name must not exceed 255 characters")
	}
	in := dto.ImportInput{Actor: a, CashAccountID: acct, FileName: name, Lines: make([]entities.StatementLineData, len(r.Lines))}
	if r.Format != nil {
		f, err := r.Format.toDTO()
		if err != nil {
			return in, err
		}
		in.Format = &f
	}
	for i, l := range r.Lines {
		if in.Lines[i], err = l.data("lines[" + strconv.Itoa(i) + "]."); err != nil {
			return in, err
		}
	}
	return in, nil
}

// BookKey: บรรทัดของรายการบัญชี
type BookKey struct {
	EntryID string `json:"entry_id"`
	LineNo  int    `json:"line_no"`
}

// Match: POST /bank-matches — opening_item_ids = รายการค้างของยอดยกมาสำหรับกระทบยอด (ฝั่งบัญชี)
type Match struct {
	CashAccountID    string    `json:"cash_account_id"`
	StatementLineIDs []string  `json:"statement_line_ids"`
	BookLines        []BookKey `json:"book_lines"`
	OpeningItemIDs   []string  `json:"opening_item_ids"`
}

func (r Match) ToInput(a dto.Actor) (dto.MatchInput, error) {
	acct, err := reqID[vo.CashAccountID]("cash_account_id", r.CashAccountID)
	if err != nil {
		return dto.MatchInput{}, err
	}
	if len(r.StatementLineIDs)+len(r.BookLines)+len(r.OpeningItemIDs) > 500 {
		return dto.MatchInput{}, invalid("a match must not exceed 500 lines")
	}
	in := dto.MatchInput{Actor: a, CashAccountID: acct}
	for i, raw := range r.StatementLineIDs {
		id, err := reqID[vo.StatementLineID]("statement_line_ids["+strconv.Itoa(i)+"]", raw)
		if err != nil {
			return in, err
		}
		in.StatementIDs = append(in.StatementIDs, id)
	}
	for i, b := range r.BookLines {
		e, err := reqID[vo.EntryID]("book_lines["+strconv.Itoa(i)+"].entry_id", b.EntryID)
		if err != nil {
			return in, err
		}
		if b.LineNo < 1 {
			return in, invalid("book_lines[%d].line_no must be at least 1", i)
		}
		in.Book = append(in.Book, vo.BookKey{EntryID: e, LineNo: b.LineNo})
	}
	for i, raw := range r.OpeningItemIDs {
		id, err := reqID[vo.OpeningItemID]("opening_item_ids["+strconv.Itoa(i)+"]", raw)
		if err != nil {
			return in, err
		}
		in.Book = append(in.Book, vo.OpeningKey(id))
	}
	return in, nil
}

// OpeningItem: รายการค้างฝั่งบัญชี ณ วันที่ยกมา — amount แบบบรรทัดบัญชี (+ เงินฝากระหว่างทาง / − เช็คจ่ายที่ยังไม่ขึ้นเงิน)
type OpeningItem struct {
	Date        string   `json:"date"`
	Description string   `json:"description"`
	Reference   string   `json:"reference"`
	Amount      *Decimal `json:"amount"`
}

// BankOpening: PUT /bank-reconciliation-openings/{cashAccountID} — แทนที่ทั้งก้อน
type BankOpening struct {
	Date             string        `json:"date"`
	StatementBalance *Decimal      `json:"statement_balance"`
	Items            []OpeningItem `json:"items"`
}

func (r BankOpening) ToInput(a dto.Actor, account vo.CashAccountID) (dto.OpeningInput, error) {
	d, err := date("date", r.Date)
	if err != nil {
		return dto.OpeningInput{}, err
	}
	bal, err := r.StatementBalance.required("statement_balance")
	if err != nil {
		return dto.OpeningInput{}, err
	}
	if len(r.Items) > entities.MaxOpeningItems {
		return dto.OpeningInput{}, invalid("items must not exceed %d", entities.MaxOpeningItems)
	}
	data := entities.OpeningData{Date: d, StatementBalance: bal, Items: make([]entities.OpeningItemData, len(r.Items))}
	for i, it := range r.Items {
		prefix := "items[" + strconv.Itoa(i) + "]."
		if data.Items[i].Date, err = date(prefix+"date", it.Date); err != nil {
			return dto.OpeningInput{}, err
		}
		if data.Items[i].Amount, err = it.Amount.required(prefix + "amount"); err != nil {
			return dto.OpeningInput{}, err
		}
		data.Items[i].Description, data.Items[i].Reference = strings.TrimSpace(it.Description), strings.TrimSpace(it.Reference)
	}
	return dto.OpeningInput{Actor: a, CashAccountID: account, Data: data}, nil
}

// DateParam: ?date=YYYY-MM-DD (บังคับ)
func DateParam(v url.Values) (time.Time, error) { return date("date", v.Get("date")) }

// ParsePeriod: "YYYY-MM"
func ParsePeriod(field, raw string) (vo.Period, error) {
	y, m, ok := strings.Cut(raw, "-")
	if !ok || len(y) != 4 || len(m) != 2 {
		return vo.Period{}, invalid("%s must be YYYY-MM", field)
	}
	yi, err1 := strconv.Atoi(y)
	mi, err2 := strconv.Atoi(m)
	if err1 != nil || err2 != nil {
		return vo.Period{}, invalid("%s must be YYYY-MM", field)
	}
	return vo.NewPeriod(yi, mi)
}

// Workspace: GET /bank-reconciliations/workspace?cash_account_id=&period=YYYY-MM (period ว่าง = เดือนที่ต้องกระทบถัดไป)
func Workspace(v url.Values) (vo.CashAccountID, *vo.Period, error) {
	acct, err := reqID[vo.CashAccountID]("cash_account_id", v.Get("cash_account_id"))
	if err != nil || v.Get("period") == "" {
		return acct, nil, err
	}
	p, err := ParsePeriod("period", v.Get("period"))
	return acct, &p, err
}

// AccountParam: ?cash_account_id= (บังคับ)
func AccountParam(v url.Values) (vo.CashAccountID, error) {
	return reqID[vo.CashAccountID]("cash_account_id", v.Get("cash_account_id"))
}

// PeriodBody: POST /bank-reconciliations/auto-match
type PeriodBody struct {
	CashAccountID string `json:"cash_account_id"`
	Period        string `json:"period"`
}

func (r PeriodBody) ToInput(a dto.Actor) (dto.PeriodInput, error) {
	acct, err := reqID[vo.CashAccountID]("cash_account_id", r.CashAccountID)
	if err != nil {
		return dto.PeriodInput{}, err
	}
	p, err := ParsePeriod("period", r.Period)
	return dto.PeriodInput{Actor: a, CashAccountID: acct, Period: p}, err
}

// CloseReconciliation: POST /bank-reconciliations — statement_balance = ยอดคงเหลือตามใบแจ้งยอดธนาคาร ณ สิ้นเดือน
type CloseReconciliation struct {
	PeriodBody
	StatementBalance *Decimal `json:"statement_balance"`
}

func (r CloseReconciliation) ToInput(a dto.Actor) (dto.CloseInput, error) {
	p, err := r.PeriodBody.ToInput(a)
	if err != nil {
		return dto.CloseInput{}, err
	}
	bal, err := r.StatementBalance.required("statement_balance")
	return dto.CloseInput{PeriodInput: p, StatementBalance: bal}, err
}

// ParseReconFilter: GET /bank-reconciliations?cash_account_id=&year=&status=&sort=period|closed_at&page=&page_size=
func ParseReconFilter(v url.Values) (dto.ReconFilter, error) {
	var f dto.ReconFilter
	var err error
	if raw := v.Get("cash_account_id"); raw != "" {
		id, err := reqID[vo.CashAccountID]("cash_account_id", raw)
		if err != nil {
			return f, err
		}
		f.CashAccountID = &id
	}
	if v.Get("year") != "" {
		y, err := TaxYear(v)
		if err != nil {
			return f, err
		}
		f.Year = &y
	}
	if f.Statuses, err = listing.ParseList(v, "status", vo.ParseReconStatus); err != nil {
		return f, err
	}
	if f.Sort, err = listing.ParseSort(v, dto.ReconSortKeys, dto.DefaultReconSort); err != nil {
		return f, err
	}
	f.Page, err = listing.ParsePage(v)
	return f, err
}
