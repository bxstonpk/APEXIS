package services_test

import (
	"testing"

	"github.com/google/uuid"

	"apexis/backend/internal/modules/hr/domain/services"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
)

func TestIncomeTax(t *testing.T) {
	for net, want := range map[string]string{"150000": "0", "300000": "7500", "429500": "20450", "1000000": "115000", "6000000": "1615000"} {
		if got := services.IncomeTax(d(net)); !got.Equal(d(want)) {
			t.Fatalf("tax(%s) = %s, want %s", net, got, want)
		}
	}
}

// เงินเดือน 50,000 เต็มเดือน ไม่มีค่าลดหย่อนอื่น:
// ทั้งปี 600,000 - ค่าใช้จ่าย 100,000 - ส่วนตัว 60,000 - ประกันสังคม 10,500 = 429,500 -> ภาษี 20,450 / 12 = 1,704.17
func TestCalculateSalaryFullMonth(t *testing.T) {
	p := services.CalculateSalary(services.SalaryInput{
		Part: vo.PartFull, Month: 1, MonthSalary: d("50000"), MonthEmployed: 31, MonthDays: 31,
		SSOEnrolled: true, SSORate: d("5"), SSOFloor: d("1650"), SSOCeiling: d("17500"),
	}, 2)
	if !p.Salary.Equal(d("50000")) || !p.SSO.Equal(d("875")) || !p.SSOEmployer.Equal(d("875")) || !p.Tax.Equal(d("1704.17")) || !p.Net.Equal(d("47420.83")) {
		t.Fatalf("pay = %+v", p)
	}
}

// เข้างานกลางเดือน + ลาไม่รับค่าจ้าง + สาย + OT + โบนัส (ไม่ประจำ) + กองทุน + ผ่อนเงินกู้
func TestCalculateSalaryDetails(t *testing.T) {
	loan := vo.LoanID(uuid.New())
	p := services.CalculateSalary(services.SalaryInput{
		Part: vo.PartFull, Month: 12, MonthSalary: d("30000"), MonthEmployed: 20, MonthDays: 31,
		UnpaidDays: d("1"), LateMinutes: 30, LateDeduction: true,
		OT:     []services.OtRow{{Hours: d("4"), Multiplier: d("1.5")}},
		Lines:  []services.IncomeLine{{Kind: vo.IncomeEarning, Taxable: true, Irregular: true, Amount: d("10000")}},
		Loans:  []services.LoanRow{{LoanID: loan, Outstanding: d("1500"), Installment: d("1000")}},
		PFRate: d("5"), PFEmployer: d("5"),
		SSOEnrolled: true, SSORate: d("5"), SSOFloor: d("1650"), SSOCeiling: d("17500"),
	}, 2)
	// เงินเดือน 30,000 / 30 × 20 = 20,000; ลา 1,000; สาย 1,000/8/60 × 30 = 62.50; OT 125 × 4 × 1.5 = 750
	if !p.Salary.Equal(d("20000")) || !p.Unpaid.Equal(d("1000")) || !p.Late.Equal(d("62.5")) || !p.Ot.Equal(d("750")) {
		t.Fatalf("salary parts = %+v", p)
	}
	// ค่าจ้างประกันสังคม = 18,937.50 + 750 = 19,687.50 -> เพดาน 17,500 -> 875; กองทุน 5% ของ 18,937.50 = 946.88
	if !p.SSO.Equal(d("875")) || !p.PF.Equal(d("946.88")) || !p.Loan.Equal(d("1000")) || len(p.Loans) != 1 {
		t.Fatalf("deductions = %+v", p)
	}
	// เข้างานเดือน ธ.ค. — เงินได้ทั้งปีไม่ถึงเกณฑ์เสียภาษี
	if !p.Net.Equal(d("26865.62")) || !p.Tax.IsZero() {
		t.Fatalf("net = %+v", p)
	}
}

// เงินเดือน 2 รอบ: รอบแรกครึ่งเดือนไม่หักอะไร; รอบสองได้ส่วนที่เหลือและหักประกันสังคม / ภาษีจากยอดทั้งเดือน
func TestCalculateSalarySemiMonthly(t *testing.T) {
	base := services.SalaryInput{Month: 1, MonthSalary: d("50000"), MonthEmployed: 31, MonthDays: 31, PartDays: 15, EmployedDays: 15,
		SSOEnrolled: true, SSORate: d("5"), SSOFloor: d("1650"), SSOCeiling: d("17500")}
	first := base
	first.Part = vo.PartFirst
	p1 := services.CalculateSalary(first, 2)
	if !p1.Salary.Equal(d("25000")) || !p1.SSO.IsZero() || !p1.Tax.IsZero() || !p1.Net.Equal(d("25000")) {
		t.Fatalf("first half = %+v", p1)
	}
	second := base
	second.Part = vo.PartSecond
	second.First = &services.FirstHalf{Salary: p1.Salary, Taxable: p1.Taxable, SSOWage: p1.SSOWage, PFWage: p1.PFWage}
	p2 := services.CalculateSalary(second, 2)
	if !p2.Salary.Equal(d("25000")) || !p2.SSO.Equal(d("875")) || !p2.Tax.Equal(d("1704.17")) {
		t.Fatalf("second half = %+v", p2)
	}
}
