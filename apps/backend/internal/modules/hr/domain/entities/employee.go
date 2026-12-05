package entities

import (
	"fmt"
	"regexp"
	"time"

	"github.com/shopspring/decimal"

	domain "apexis/backend/internal/modules/hr/domain/errors"
	"apexis/backend/internal/modules/hr/domain/services"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
)

// ---------- พนักงาน ----------

type EmployeeData struct {
	Code         string
	Title        string // คำนำหน้า (นาย / นาง / นางสาว) — ใช้ในแบบ ภ.ง.ด.1 / สปส.
	FirstName    string
	LastName     string
	NationalID   string // เลขประจำตัวประชาชน 13 หลัก (บังคับ — ใช้ยื่นภาษี / ประกันสังคม)
	Address      string
	Phone        string
	DepartmentID *vo.DepartmentID
	Position     string
	StartDate    time.Time
	EndDate      *time.Time // วันพ้นสภาพ (วันสุดท้ายที่ทำงาน)
	Schedule     vo.PaySchedule
	SSOEnrolled  bool     // เป็นผู้ประกันตน
	PFRate       vo.Money // กองทุนสำรองเลี้ยงชีพ: % สะสมของพนักงาน (0 = ไม่เป็นสมาชิก)
	PFEmployer   vo.Money // % สมทบของนายจ้าง
	Bank         BankAccount
	Status       vo.Status
}

type EmployeeState struct {
	ID        vo.EmployeeID
	CompanyID vo.CompanyID
	EmployeeData
}

func (s EmployeeState) FullName() string { return s.Title + s.FirstName + " " + s.LastName }

// Employee คือพนักงานประจำ (เงินเดือน — เงินได้ตามมาตรา 40(1))
type Employee struct{ s EmployeeState }

func NewEmployee(companyID vo.CompanyID, d EmployeeData) (*Employee, error) {
	e := &Employee{s: EmployeeState{ID: vo.NewID[vo.EmployeeID](), CompanyID: companyID}}
	return e, e.Update(d)
}

func RehydrateEmployee(s EmployeeState) *Employee { return &Employee{s: s} }

func (e *Employee) ID() vo.EmployeeID    { return e.s.ID }
func (e *Employee) State() EmployeeState { return e.s }

var percentMax = decimal.NewFromInt(15) // กองทุนสำรองเลี้ยงชีพ: 2–15% ของค่าจ้าง (0 = ไม่เป็นสมาชิก)

func (e *Employee) Update(d EmployeeData) error {
	var err error
	if d.Code, err = vo.NewCode(d.Code); err != nil {
		return err
	}
	if d.FirstName, err = vo.NewName(d.FirstName, 100); err != nil {
		return err
	}
	if d.LastName, err = vo.NewName(d.LastName, 100); err != nil {
		return err
	}
	if d.NationalID, err = vo.OptionalTaxID(d.NationalID); err != nil {
		return err
	}
	if d.NationalID == "" {
		return domain.ErrInvalidTaxID
	}
	for _, t := range []struct {
		p   *string
		max int
	}{{&d.Title, 20}, {&d.Address, 500}, {&d.Phone, 50}, {&d.Position, 100}, {&d.Bank.BankName, 100}, {&d.Bank.AccountNo, 50}, {&d.Bank.AccountName, 200}} {
		if *t.p, err = vo.OptionalText(*t.p, t.max); err != nil {
			return err
		}
	}
	if !vo.IsDateOnly(d.StartDate) || (d.EndDate != nil && (!vo.IsDateOnly(*d.EndDate) || d.EndDate.Before(d.StartDate))) {
		return domain.ErrInvalidDate
	}
	if _, err = vo.ParsePaySchedule(string(d.Schedule)); err != nil {
		return err
	}
	for _, r := range []vo.Money{d.PFRate, d.PFEmployer} {
		if r.IsNegative() || r.GreaterThan(percentMax) || !vo.FitsCompany(r, 2) {
			return fmt.Errorf("%w: provident fund rate must be 0 to 15%%", domain.ErrInvalidAmount)
		}
	}
	if d.Status == "" {
		d.Status = vo.StatusActive
	}
	if _, err = vo.ParseStatus(string(d.Status)); err != nil {
		return err
	}
	e.s.EmployeeData = d
	return nil
}

// EmployedDays: จำนวนวันที่เป็นพนักงานในช่วง [from, to] (รวมหัวท้าย)
func (s EmployeeState) EmployedDays(from, to time.Time) int {
	if s.StartDate.After(from) {
		from = s.StartDate
	}
	if s.EndDate != nil && s.EndDate.Before(to) {
		to = *s.EndDate
	}
	if to.Before(from) {
		return 0
	}
	return int(to.Sub(from).Hours()/24) + 1
}

// ---------- เงินเดือน ----------

type SalaryState struct {
	ID            vo.RateID
	CompanyID     vo.CompanyID
	EmployeeID    vo.EmployeeID
	EffectiveFrom time.Time
	Amount        vo.Money // เงินเดือนต่อเดือน
	Note          string
}

func NewSalary(companyID vo.CompanyID, employeeID vo.EmployeeID, from time.Time, amount vo.Money, note string, dec int) (SalaryState, error) {
	s := SalaryState{ID: vo.NewID[vo.RateID](), CompanyID: companyID, EmployeeID: employeeID, EffectiveFrom: from, Amount: amount}
	return s, s.Validate(note, dec)
}

func (s *SalaryState) Validate(note string, dec int) error {
	var err error
	if !vo.IsDateOnly(s.EffectiveFrom) {
		return domain.ErrInvalidDate
	}
	if !s.Amount.IsPositive() || !vo.FitsCompany(s.Amount, dec) {
		return fmt.Errorf("%w: salary must be positive with at most %d decimal places", domain.ErrInvalidAmount, dec)
	}
	s.Note, err = vo.OptionalText(note, 300)
	return err
}

// ---------- ค่าลดหย่อนภาษี (ล.ย.01) ต่อปีภาษี ----------

type TaxAllowance struct {
	Year             int
	Spouse           bool     // คู่สมรสไม่มีเงินได้ (60,000)
	Children         int      // บุตร (30,000 ต่อคน)
	Parents          int      // บิดามารดาของผู้มีเงินได้และคู่สมรส อายุ 60+ (30,000 ต่อคน, สูงสุด 4)
	LifeInsurance    vo.Money // ≤ 100,000
	HealthInsurance  vo.Money // ≤ 25,000 (รวมกับประกันชีวิตไม่เกิน 100,000)
	HomeLoanInterest vo.Money // ≤ 100,000
	Other            vo.Money // ค่าลดหย่อนอื่น (เช่น SSF / RMF / ประกันสุขภาพบิดามารดา) — ผู้ใช้กรอกยอดที่ใช้ได้แล้ว
	Opening          YTDOpening
}

// YTDOpening คือยอดยกมาของปีภาษีก่อนเริ่มใช้ระบบ (เริ่มใช้กลางปี): ม.ค. ถึงเดือน Month (0 = ไม่มี)
// — งวดของเดือนหลัง Month นับยอดนี้เป็นยอดสะสม; ภ.ง.ด.1ก / 50 ทวิ รวมยอดนี้
type YTDOpening struct {
	Month  int      // 1–11
	Income vo.Money // เงินได้ที่คิดภาษี (รวมเงินได้ไม่ประจำ)
	Tax    vo.Money
	SSO    vo.Money
	PF     vo.Money
}

// Allowances: ค่าลดหย่อนสำหรับคำนวณภาษี
func (a TaxAllowance) Allowances() services.Allowances {
	return services.Allowances{Spouse: a.Spouse, Children: a.Children, Parents: a.Parents, LifeInsurance: a.LifeInsurance,
		HealthInsurance: a.HealthInsurance, HomeLoanInterest: a.HomeLoanInterest, Other: a.Other}
}

// AddTo: บวกยอดยกมาเข้ายอดสะสมของงวดที่อยู่หลังเดือนยกมา
func (o YTDOpening) AddTo(y services.YTD, month int) services.YTD {
	if o.Month == 0 || month <= o.Month {
		return y
	}
	return services.YTD{Taxable: y.Taxable.Add(o.Income), Tax: y.Tax.Add(o.Tax), SSO: y.SSO.Add(o.SSO), PF: y.PF.Add(o.PF)}
}

func (a TaxAllowance) Validate() error {
	bad := func(f string) error { return fmt.Errorf("%w: %s", domain.ErrInvalidAllowance, f) }
	switch {
	case a.Year < 2000 || a.Year > 2200:
		return bad("year")
	case a.Children < 0 || a.Children > 20:
		return bad("children")
	case a.Parents < 0 || a.Parents > 4:
		return bad("parents must be 0 to 4")
	}
	if a.Opening.Month < 0 || a.Opening.Month > 11 {
		return bad("opening month must be 0 to 11")
	}
	o := a.Opening
	if o.Month == 0 && (!o.Income.IsZero() || !o.Tax.IsZero() || !o.SSO.IsZero() || !o.PF.IsZero()) {
		return bad("opening amounts need an opening month")
	}
	for name, v := range map[string]vo.Money{"life_insurance": a.LifeInsurance, "health_insurance": a.HealthInsurance,
		"home_loan_interest": a.HomeLoanInterest, "other": a.Other, "opening.income": o.Income, "opening.tax": o.Tax, "opening.sso": o.SSO,
		"opening.pf": o.PF} {
		if v.IsNegative() || !vo.FitsCompany(v, 2) {
			return bad(name)
		}
	}
	return nil
}

// ---------- ประเภทลา / การลา ----------

type LeaveTypeState struct {
	ID        vo.LeaveTypeID
	CompanyID vo.CompanyID
	Code      string
	Name      string
	Paid      bool     // ได้รับค่าจ้าง (ภายในสิทธิ์)
	Quota     vo.Money // สิทธิ์วันต่อปี (0 = ไม่จำกัด สำหรับลาที่ได้ค่าจ้าง / ไม่เกี่ยวสำหรับลาไม่รับค่าจ้าง)
	Status    vo.Status
}

func (t *LeaveTypeState) Validate() error {
	var err error
	if t.Code, err = vo.NewCode(t.Code); err != nil {
		return err
	}
	if t.Name, err = vo.NewName(t.Name, 100); err != nil {
		return err
	}
	if t.Quota.IsNegative() || t.Quota.GreaterThan(decimal.NewFromInt(366)) || !vo.FitsCompany(t.Quota, 1) {
		return fmt.Errorf("%w: quota must be 0 to 366 days", domain.ErrInvalidAmount)
	}
	if t.Status == "" {
		t.Status = vo.StatusActive
	}
	_, err = vo.ParseStatus(string(t.Status))
	return err
}

type LeaveState struct {
	ID          vo.LeaveID
	CompanyID   vo.CompanyID
	EmployeeID  vo.EmployeeID
	TypeID      vo.LeaveTypeID
	From, To    time.Time
	Days        vo.Money // วันลา (ทีละ ½ วัน, ไม่เกินจำนวนวันในช่วง)
	Note        string
	CreatedBy   vo.UserID
	CancelledAt *time.Time
}

func (l *LeaveState) Validate() error {
	var err error
	if !vo.IsDateOnly(l.From) || !vo.IsDateOnly(l.To) || l.To.Before(l.From) {
		return fmt.Errorf("%w: to must not be before from", domain.ErrInvalidLeave)
	}
	if l.From.Year() != l.To.Year() {
		return fmt.Errorf("%w: a leave must stay within one year", domain.ErrInvalidLeave)
	}
	span := decimal.NewFromInt(int64(l.To.Sub(l.From).Hours()/24) + 1)
	if !l.Days.IsPositive() || l.Days.GreaterThan(span) || !l.Days.Mul(decimal.NewFromInt(2)).IsInteger() {
		return fmt.Errorf("%w: days must be in steps of 0.5 and at most %s", domain.ErrInvalidLeave, span)
	}
	l.Note, err = vo.OptionalText(l.Note, 300)
	return err
}

// ---------- ลงเวลา ----------

var clock = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// Minutes: "HH:MM" -> นาทีนับจากเที่ยงคืน ("" = -1)
func Minutes(hhmm string) (int, error) {
	if hhmm == "" {
		return -1, nil
	}
	if !clock.MatchString(hhmm) {
		return 0, domain.ErrInvalidTime
	}
	var h, m int
	_, _ = fmt.Sscanf(hhmm, "%d:%d", &h, &m)
	return h*60 + m, nil
}

var otMultipliers = []string{"1", "1.5", "2", "3"}

// TimeRecord คือเวลาเข้า-ออก + OT ของพนักงาน 1 คน 1 วัน (unique บริษัท + พนักงาน + วันที่)
type TimeRecord struct {
	ID           vo.TimeRecordID
	EmployeeID   vo.EmployeeID
	Date         time.Time
	CheckIn      string // HH:MM ("" = ไม่ได้บันทึก)
	CheckOut     string
	LateMinutes  int      // คำนวณจากเวลาเข้างานในค่าตั้ง
	OtHours      vo.Money // ชั่วโมง OT ที่อนุมัติ
	OtMultiplier vo.Money // 1 / 1.5 / 2 / 3 เท่าของค่าจ้างรายชั่วโมง
	Note         string
}

// TimeSheet คือการลงเวลาของทุกคนในวันเดียว — บันทึกแทนที่ทั้งวัน
type TimeSheet struct {
	Date    time.Time
	Entries []TimeRecord
}

// NewTimeSheet: พนักงานไม่ซ้ำ, เวลา HH:MM (ออก > เข้า), OT 0–24 ชม. ทศนิยม 2, อัตรา OT 1 / 1.5 / 2 / 3; สาย = เข้า - เวลาเข้างาน
func NewTimeSheet(date time.Time, entries []TimeRecord, workStart string) (*TimeSheet, error) {
	if !vo.IsDateOnly(date) {
		return nil, domain.ErrInvalidDate
	}
	start, err := Minutes(workStart)
	if err != nil {
		return nil, err
	}
	seen := map[vo.EmployeeID]bool{}
	out := make([]TimeRecord, len(entries))
	for i, e := range entries {
		n := i + 1
		if seen[e.EmployeeID] {
			return nil, fmt.Errorf("%w: entry %d", domain.ErrDuplicateContractorIn, n)
		}
		seen[e.EmployeeID] = true
		in, err := Minutes(e.CheckIn)
		if err != nil {
			return nil, err
		}
		outM, err := Minutes(e.CheckOut)
		if err != nil {
			return nil, err
		}
		if in >= 0 && outM >= 0 && outM <= in {
			return nil, fmt.Errorf("%w: entry %d: check-out must be after check-in", domain.ErrInvalidEntry, n)
		}
		if e.OtHours.IsNegative() || e.OtHours.GreaterThan(maxOt) || !vo.FitsCompany(e.OtHours, 2) {
			return nil, fmt.Errorf("%w: entry %d: ot_hours must be 0 to 24", domain.ErrInvalidEntry, n)
		}
		if e.OtMultiplier.IsZero() {
			e.OtMultiplier = decimal.RequireFromString("1.5")
		}
		okMul := false
		for _, m := range otMultipliers {
			okMul = okMul || e.OtMultiplier.Equal(decimal.RequireFromString(m))
		}
		if !okMul {
			return nil, fmt.Errorf("%w: entry %d: ot_multiplier must be 1, 1.5, 2 or 3", domain.ErrInvalidEntry, n)
		}
		if e.Note, err = vo.OptionalText(e.Note, 200); err != nil {
			return nil, err
		}
		e.LateMinutes = 0
		if in >= 0 && start >= 0 && in > start {
			e.LateMinutes = in - start
		}
		e.ID, e.Date = vo.NewID[vo.TimeRecordID](), date
		out[i] = e
	}
	return &TimeSheet{Date: date, Entries: out}, nil
}

// ---------- ประเภทเงินได้ / เงินหัก ----------

type IncomeTypeState struct {
	ID        vo.IncomeTypeID
	CompanyID vo.CompanyID
	Code      string
	Name      string
	Kind      vo.IncomeKind
	Taxable   bool // เงินได้: คิดภาษี / เงินหัก: ลดเงินได้ที่คิดภาษี
	SSO       bool // เงินได้: เป็นค่าจ้างที่คิดประกันสังคม / เงินหัก: ลดค่าจ้างที่คิดประกันสังคม
	Irregular bool // เงินได้ไม่ประจำ (โบนัส) — ภาษีส่วนเพิ่มหักทั้งหมดในเดือนที่จ่าย
	AccountID vo.AccountID
	Status    vo.Status
}

func (t *IncomeTypeState) Validate() error {
	var err error
	if t.Code, err = vo.NewCode(t.Code); err != nil {
		return err
	}
	if t.Name, err = vo.NewName(t.Name, 100); err != nil {
		return err
	}
	if _, err = vo.ParseIncomeKind(string(t.Kind)); err != nil {
		return err
	}
	if t.Kind == vo.IncomeDeduction {
		t.Irregular = false
	}
	if t.Status == "" {
		t.Status = vo.StatusActive
	}
	_, err = vo.ParseStatus(string(t.Status))
	return err
}

// ---------- เงินกู้ / เบิกล่วงหน้าพนักงาน ----------

type LoanState struct {
	ID          vo.LoanID
	CompanyID   vo.CompanyID
	DocumentNo  string
	EmployeeID  vo.EmployeeID
	Date        time.Time
	Amount      vo.Money
	Installment vo.Money // หักต่องวดเงินเดือน (= ยอดเงิน → หักครั้งเดียว)
	FundID      vo.FundID
	VoucherID   vo.VoucherID
	VoucherNo   string
	Note        string
	Status      vo.AdvanceStatus
	CreatedBy   vo.UserID
	CancelledAt *time.Time
}

func (l *LoanState) Validate(dec int) error {
	var err error
	if !vo.IsDateOnly(l.Date) {
		return domain.ErrInvalidDate
	}
	if !l.Amount.IsPositive() || !vo.FitsCompany(l.Amount, dec) {
		return fmt.Errorf("%w: amount must be positive", domain.ErrInvalidAmount)
	}
	if l.Installment.IsZero() {
		l.Installment = l.Amount
	}
	if !l.Installment.IsPositive() || l.Installment.GreaterThan(l.Amount) || !vo.FitsCompany(l.Installment, dec) {
		return fmt.Errorf("%w: installment must be positive and not more than the amount", domain.ErrInvalidAmount)
	}
	l.Note, err = vo.OptionalText(l.Note, 300)
	return err
}

// ---------- ค่าตั้งเงินเดือน ----------

// PayrollSettings คือค่าตั้งเงินเดือนของบริษัท (ตั้งให้อัตโนมัติตอนสร้างบริษัท / เริ่มโปรแกรม)
type PayrollSettings struct {
	SalaryAccountID      *vo.AccountID // Dr เงินเดือน (แยกมิติแผนก)
	OtAccountID          *vo.AccountID // Dr ค่าล่วงเวลา
	SSOExpenseAccountID  *vo.AccountID // Dr เงินสมทบประกันสังคมฝ่ายนายจ้าง
	SSOPayableAccountID  *vo.AccountID // Cr ประกันสังคมรอนำส่ง (ลูกจ้าง + นายจ้าง)
	TaxPayableAccountID  *vo.AccountID // Cr ภาษี ภ.ง.ด.1
	PFExpenseAccountID   *vo.AccountID // Dr เงินสมทบกองทุนสำรองเลี้ยงชีพ
	PFPayableAccountID   *vo.AccountID // Cr กองทุนสำรองเลี้ยงชีพรอนำส่ง
	LoanAccountID        *vo.AccountID // Dr ตอนเบิก / Cr ตอนหัก — เงินให้กู้ยืมพนักงาน
	SalaryPayableAccount *vo.AccountID // Cr เงินเดือนค้างจ่าย (การเงินตัดตอนจ่าย)
	SSORate              vo.Money      // % (5)
	SSOFloor             vo.Money      // ค่าจ้างขั้นต่ำที่ใช้คำนวณ (1,650)
	SSOCeiling           vo.Money      // ค่าจ้างสูงสุดที่ใช้คำนวณ (17,500 ตั้งแต่ 2569)
	SSOAccountNo         string        // เลขที่บัญชีนายจ้าง (สปส.) 10 หลัก
	SSOBranchNo          string        // ลำดับสาขา 6 หลัก
	WorkStart            string        // เวลาเข้างาน HH:MM (คิดสาย)
	LateDeduction        bool          // หักเงินตามนาทีที่สาย
}

func (s PayrollSettings) Require() error {
	for name, id := range map[string]*vo.AccountID{"salary_account_id": s.SalaryAccountID, "ot_account_id": s.OtAccountID,
		"sso_expense_account_id": s.SSOExpenseAccountID, "sso_payable_account_id": s.SSOPayableAccountID,
		"tax_payable_account_id": s.TaxPayableAccountID, "pf_expense_account_id": s.PFExpenseAccountID,
		"pf_payable_account_id": s.PFPayableAccountID, "loan_account_id": s.LoanAccountID, "salary_payable_account_id": s.SalaryPayableAccount} {
		if id == nil {
			return fmt.Errorf("%w: %s", domain.ErrSettingsMissing, name)
		}
	}
	return nil
}

func (s *PayrollSettings) Validate() error {
	var err error
	if s.SSORate.IsNegative() || s.SSORate.GreaterThan(vo.Hundred) || s.SSOFloor.IsNegative() || s.SSOCeiling.LessThan(s.SSOFloor) {
		return fmt.Errorf("%w: social security rate / wage range", domain.ErrInvalidAmount)
	}
	if _, err = Minutes(s.WorkStart); err != nil {
		return err
	}
	if s.SSOAccountNo, err = vo.OptionalText(s.SSOAccountNo, 10); err != nil {
		return err
	}
	s.SSOBranchNo, err = vo.OptionalText(s.SSOBranchNo, 6)
	return err
}

// DefaultPayrollSettings: อัตราประกันสังคม 5% ค่าจ้าง 1,650–17,500 (ตั้งแต่ 1 ม.ค. 2569), เข้างาน 08:30
func DefaultPayrollSettings() PayrollSettings {
	return PayrollSettings{SSORate: decimal.NewFromInt(5), SSOFloor: decimal.NewFromInt(1650), SSOCeiling: decimal.NewFromInt(17500),
		SSOBranchNo: "000000", WorkStart: "08:30"}
}
