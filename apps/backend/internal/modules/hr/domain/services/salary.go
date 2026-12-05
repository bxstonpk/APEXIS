package services

import (
	"time"

	"github.com/shopspring/decimal"

	vo "apexis/backend/internal/modules/hr/domain/value_objects"
)

// ---------- ภาษีเงินได้บุคคลธรรมดา (มาตรา 40(1)) ----------

var (
	d0      = decimal.Zero
	daysMon = decimal.NewFromInt(30)
	hoursD  = decimal.NewFromInt(8)
	minsH   = decimal.NewFromInt(60)
)

func dec(v int64) decimal.Decimal { return decimal.NewFromInt(v) }

// อัตราภาษีก้าวหน้า: [ขอบบนของขั้น, อัตรา %]
var taxBrackets = []struct {
	upTo decimal.Decimal
	rate decimal.Decimal
}{
	{dec(150_000), dec(0)}, {dec(300_000), dec(5)}, {dec(500_000), dec(10)}, {dec(750_000), dec(15)},
	{dec(1_000_000), dec(20)}, {dec(2_000_000), dec(25)}, {dec(5_000_000), dec(30)},
}

// IncomeTax: ภาษีตามอัตราก้าวหน้าของเงินได้สุทธิทั้งปี (ไม่ปัด)
func IncomeTax(net decimal.Decimal) decimal.Decimal {
	if !net.IsPositive() {
		return d0
	}
	tax, lower := d0, d0
	for _, b := range taxBrackets {
		if net.LessThanOrEqual(lower) {
			return tax
		}
		part := decimal.Min(net, b.upTo).Sub(lower)
		tax = tax.Add(part.Mul(b.rate).Div(vo.Hundred))
		lower = b.upTo
	}
	return tax.Add(net.Sub(lower).Mul(dec(35)).Div(vo.Hundred))
}

// Allowances คือค่าลดหย่อนของปีภาษี (ล.ย.01)
type Allowances struct {
	Spouse           bool
	Children         int
	Parents          int
	LifeInsurance    vo.Money
	HealthInsurance  vo.Money
	HomeLoanInterest vo.Money
	Other            vo.Money
}

// NetTaxable: เงินได้ทั้งปี - ค่าใช้จ่าย 50% (≤ 100,000) - ส่วนตัว 60,000 - ค่าลดหย่อน - ประกันสังคม - กองทุนสำรองเลี้ยงชีพ (≤ 15% ≤ 500,000)
func NetTaxable(income vo.Money, a Allowances, sso, pf vo.Money) vo.Money {
	if !income.IsPositive() {
		return d0
	}
	expense := decimal.Min(income.Div(dec(2)), dec(100_000))
	allow := dec(60_000).Add(dec(30_000).Mul(dec(int64(a.Children)))).Add(dec(30_000).Mul(dec(int64(min(a.Parents, 4)))))
	if a.Spouse {
		allow = allow.Add(dec(60_000))
	}
	health := decimal.Min(a.HealthInsurance, dec(25_000))
	allow = allow.Add(decimal.Min(a.LifeInsurance.Add(health), dec(100_000)))
	allow = allow.Add(decimal.Min(a.HomeLoanInterest, dec(100_000))).Add(a.Other).Add(sso)
	allow = allow.Add(decimal.Min(pf, decimal.Min(income.Mul(dec(15)).Div(vo.Hundred), dec(500_000))))
	return decimal.Max(income.Sub(expense).Sub(allow), d0)
}

// ---------- เงินเดือนรายคน ----------

// OtRow คือ OT 1 รายการ (ชั่วโมง × อัตรา)
type OtRow struct {
	Hours      vo.Money
	Multiplier vo.Money
}

// IncomeLine คือเงินได้ / เงินหักที่กรอกในงวด (ประเภทถูก resolve แล้ว)
type IncomeLine struct {
	TypeID    vo.IncomeTypeID
	Kind      vo.IncomeKind
	Taxable   bool
	SSO       bool
	Irregular bool
	AccountID vo.AccountID
	Amount    vo.Money
	Note      string
}

// LoanRow คือเงินกู้ / เบิกล่วงหน้าที่ยังผ่อนไม่หมด (เรียงตามวันที่)
type LoanRow struct {
	LoanID      vo.LoanID
	DocumentNo  string
	Date        time.Time
	Outstanding vo.Money
	Installment vo.Money
}

type LoanDeduction struct {
	LoanID     vo.LoanID
	DocumentNo string
	Date       time.Time
	Amount     vo.Money
}

// FirstHalf คือยอดของรอบ 1–15 (เงินเดือน 2 รอบ) ที่รอบ 16–สิ้นเดือนนำมารวมคิดภาษี / ประกันสังคม
type FirstHalf struct {
	Salary    vo.Money // เงินเดือนที่จ่ายรอบแรก (ก่อนหักลา / สาย)
	Taxable   vo.Money // เงินได้ประจำที่คิดภาษี
	Irregular vo.Money // เงินได้ไม่ประจำที่คิดภาษี
	SSOWage   vo.Money
	PFWage    vo.Money
}

// YTD คือยอดสะสมของปีภาษีก่อนเดือนนี้ (จากงวดที่อนุมัติแล้ว)
type YTD struct {
	Taxable vo.Money
	Tax     vo.Money
	SSO     vo.Money
	PF      vo.Money
}

// SalaryInput คือข้อมูลของพนักงาน 1 คนในงวด
type SalaryInput struct {
	Part          vo.PayrollPart
	Month         int      // 1–12 (เดือนของงวด)
	MonthSalary   vo.Money // เงินเดือนเต็มเดือน
	EmployedDays  int      // วันที่เป็นพนักงานในส่วนของงวด (ทั้งเดือน / 1–15 / 16–สิ้นเดือน)
	PartDays      int      // จำนวนวันของส่วนนั้น
	MonthEmployed int      // วันที่เป็นพนักงานทั้งเดือน (คิดเงินเดือนทั้งเดือนตามสัดส่วน)
	MonthDays     int
	UnpaidDays    vo.Money // ลาไม่รับค่าจ้าง / ลาเกินสิทธิ์ในส่วนของงวด
	LateMinutes   int
	OT            []OtRow
	Lines         []IncomeLine
	First         *FirstHalf // รอบ 16–สิ้นเดือนของเงินเดือน 2 รอบ
	YTD           YTD
	Allowances    Allowances
	Loans         []LoanRow
	SSOEnrolled   bool
	PFRate        vo.Money
	PFEmployer    vo.Money
	SSORate       vo.Money
	SSOFloor      vo.Money
	SSOCeiling    vo.Money
	LateDeduction bool
}

// SalaryPay คือผลคำนวณเงินเดือนของพนักงาน 1 คนในงวด
type SalaryPay struct {
	Salary      vo.Money // เงินเดือนของส่วนนี้ (ตามวันที่เป็นพนักงาน)
	Unpaid      vo.Money // หักลาไม่รับค่าจ้าง
	Late        vo.Money // หักสาย
	OtHours     vo.Money
	Ot          vo.Money
	Earnings    vo.Money // เงินได้อื่นรวม
	Deductions  vo.Money // เงินหักอื่นรวม
	Gross       vo.Money // เงินเดือน - ลา - สาย + OT + เงินได้อื่น
	Taxable     vo.Money // เงินได้ที่คิดภาษีของรอบนี้ (ประจำ)
	Irregular   vo.Money // เงินได้ไม่ประจำที่คิดภาษีของรอบนี้
	SSOWage     vo.Money // ค่าจ้างที่คิดประกันสังคมของรอบนี้
	PFWage      vo.Money // ค่าจ้างที่คิดกองทุนของรอบนี้ (เงินเดือนหลังหักลา / สาย)
	SSO         vo.Money // ลูกจ้าง (คิดทั้งเดือนในรอบ full / second)
	SSOEmployer vo.Money
	PF          vo.Money
	PFEmployer  vo.Money
	Tax         vo.Money
	Loan        vo.Money
	Loans       []LoanDeduction
	Net         vo.Money
}

func round(v vo.Money, d int) vo.Money { return v.Round(int32(d)) }

// CalculateSalary: เงินเดือนตามวันที่เป็นพนักงาน (เต็มเดือน = เต็มจำนวน, ไม่เต็ม = เงินเดือน ÷ 30 × วัน),
// หักลาไม่รับค่าจ้าง (÷ 30 × วัน), สาย (÷ 30 ÷ 8 ÷ 60 × นาที), OT (÷ 30 ÷ 8 × ชม. × อัตรา);
// รอบ full / second: ประกันสังคม (อัตรา × ค่าจ้างทั้งเดือนในช่วงต่ำสุด–สูงสุด ปัดเป็นบาท), กองทุน, ภาษี ภ.ง.ด.1 (ประมาณทั้งปี
// เฉลี่ยตามเดือนที่เหลือ + ภาษีส่วนเพิ่มของเงินได้ไม่ประจำทั้งจำนวน), ผ่อนเงินกู้ (ไม่เกินสุทธิคงเหลือ)
func CalculateSalary(in SalaryInput, decimals int) SalaryPay {
	var p SalaryPay
	daily := in.MonthSalary.Div(daysMon)
	switch {
	case in.Part == vo.PartFirst:
		p.Salary = round(decimal.Min(daily.Mul(dec(int64(in.EmployedDays))), in.MonthSalary.Div(dec(2))), decimals)
	case in.MonthEmployed >= in.MonthDays:
		p.Salary = in.MonthSalary
	default:
		p.Salary = round(decimal.Min(daily.Mul(dec(int64(in.MonthEmployed))), in.MonthSalary), decimals)
	}
	if in.Part == vo.PartSecond && in.First != nil {
		p.Salary = decimal.Max(p.Salary.Sub(in.First.Salary), d0)
	}
	p.Unpaid = round(decimal.Min(daily.Mul(in.UnpaidDays), p.Salary), decimals)
	hourly := daily.Div(hoursD)
	if in.LateDeduction && in.LateMinutes > 0 {
		p.Late = round(hourly.Div(minsH).Mul(dec(int64(in.LateMinutes))), decimals)
	} else {
		p.Late = d0
	}
	p.OtHours, p.Ot = d0, d0
	for _, o := range in.OT {
		p.OtHours = p.OtHours.Add(o.Hours)
		p.Ot = p.Ot.Add(round(hourly.Mul(o.Hours).Mul(o.Multiplier), decimals))
	}
	base := p.Salary.Sub(p.Unpaid).Sub(p.Late)
	p.Taxable, p.Irregular, p.SSOWage, p.PFWage = base.Add(p.Ot), d0, base.Add(p.Ot), base
	p.Earnings, p.Deductions = d0, d0
	for _, l := range in.Lines {
		if l.Kind == vo.IncomeEarning {
			p.Earnings = p.Earnings.Add(l.Amount)
			switch {
			case l.Taxable && l.Irregular:
				p.Irregular = p.Irregular.Add(l.Amount)
			case l.Taxable:
				p.Taxable = p.Taxable.Add(l.Amount)
			}
			if l.SSO {
				p.SSOWage = p.SSOWage.Add(l.Amount)
			}
			continue
		}
		p.Deductions = p.Deductions.Add(l.Amount)
		if l.Taxable {
			p.Taxable = p.Taxable.Sub(l.Amount)
		}
		if l.SSO {
			p.SSOWage = p.SSOWage.Sub(l.Amount)
		}
	}
	p.Gross = base.Add(p.Ot).Add(p.Earnings)
	p.SSO, p.SSOEmployer, p.PF, p.PFEmployer, p.Tax, p.Loan = d0, d0, d0, d0, d0, d0
	if in.Part != vo.PartFirst {
		monthTaxable, monthIrregular, ssoWage, pfWage := p.Taxable, p.Irregular, p.SSOWage, p.PFWage
		if in.First != nil {
			monthTaxable = monthTaxable.Add(in.First.Taxable)
			monthIrregular = monthIrregular.Add(in.First.Irregular)
			ssoWage, pfWage = ssoWage.Add(in.First.SSOWage), pfWage.Add(in.First.PFWage)
		}
		if in.SSOEnrolled && ssoWage.IsPositive() {
			w := decimal.Min(decimal.Max(ssoWage, in.SSOFloor), in.SSOCeiling)
			p.SSO = w.Mul(in.SSORate).Div(vo.Hundred).Round(0)
			p.SSOEmployer = p.SSO
		}
		if pfWage.IsPositive() {
			p.PF = round(pfWage.Mul(in.PFRate).Div(vo.Hundred), decimals)
			p.PFEmployer = round(pfWage.Mul(in.PFEmployer).Div(vo.Hundred), decimals)
		}
		p.Tax = MonthlyTax(in.Month, monthTaxable, monthIrregular, p.SSO, p.PF, in.YTD, in.Allowances, decimals)
	}
	p.Net = p.Gross.Sub(p.Deductions).Sub(p.SSO).Sub(p.PF).Sub(p.Tax)
	if in.Part != vo.PartFirst {
		for _, l := range in.Loans {
			if !p.Net.IsPositive() {
				break
			}
			amount := decimal.Min(decimal.Min(l.Installment, l.Outstanding), p.Net)
			if !amount.IsPositive() {
				continue
			}
			p.Loans = append(p.Loans, LoanDeduction{LoanID: l.LoanID, DocumentNo: l.DocumentNo, Date: l.Date, Amount: amount})
			p.Loan, p.Net = p.Loan.Add(amount), p.Net.Sub(amount)
		}
	}
	return p
}

// MonthlyTax: ภาษีหัก ณ ที่จ่ายของเดือน (วิธีของกรมสรรพากร)
//
//	เงินได้ทั้งปีโดยประมาณ = สะสม + เงินได้ประจำเดือนนี้ × เดือนที่เหลือ (รวมเดือนนี้)
//	ภาษีประจำเดือน = (ภาษีทั้งปี - ภาษีที่หักแล้ว) ÷ เดือนที่เหลือ; เงินได้ไม่ประจำ = ภาษีส่วนเพิ่มทั้งจำนวนในเดือนนี้
func MonthlyTax(month int, regular, irregular, sso, pf vo.Money, ytd YTD, a Allowances, decimals int) vo.Money {
	remain := dec(int64(13 - month))
	income := ytd.Taxable.Add(regular.Mul(remain))
	ssoYear, pfYear := ytd.SSO.Add(sso.Mul(remain)), ytd.PF.Add(pf.Mul(remain))
	t1 := IncomeTax(NetTaxable(income, a, ssoYear, pfYear))
	t2 := IncomeTax(NetTaxable(income.Add(irregular), a, ssoYear, pfYear))
	regularTax := decimal.Max(t1.Sub(ytd.Tax), d0).Div(remain)
	return round(regularTax.Add(decimal.Max(t2.Sub(t1), d0)), decimals)
}
