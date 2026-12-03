package services_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/hr/domain/services"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func day(s string) time.Time {
	t, _ := time.Parse(time.DateOnly, s)
	return t
}

func TestResolveRate(t *testing.T) {
	a, b := vo.ProjectSiteID(uuid.New()), vo.ProjectSiteID(uuid.New())
	c := vo.ContractorID(uuid.New())
	rates := []services.RateRow{
		{ContractorID: c, EffectiveFrom: day("2026-01-01"), DailyRate: d("400")},
		{ContractorID: c, EffectiveFrom: day("2026-12-10"), DailyRate: d("450")},
		{ContractorID: c, ProjectSiteID: &a, EffectiveFrom: day("2026-12-05"), DailyRate: d("500")},
	}
	cases := []struct {
		project vo.ProjectSiteID
		date    string
		want    string
		ok      bool
	}{
		{a, "2026-12-04", "400", true}, // ก่อนอัตราโครงการเริ่ม -> ทั่วไป
		{a, "2026-12-05", "500", true}, // อัตราเฉพาะโครงการ
		{a, "2026-12-20", "500", true}, // โครงการชนะทั่วไปที่ใหม่กว่า
		{b, "2026-12-09", "400", true}, // โครงการอื่น = ทั่วไป
		{b, "2026-12-10", "450", true}, // ทั่วไปล่าสุด
		{b, "2025-12-31", "", false},   // ก่อนทุกอัตรา
	}
	for _, tc := range cases {
		r, ok := services.ResolveRate(rates, tc.project, day(tc.date))
		if ok != tc.ok || (ok && !r.DailyRate.Equal(d(tc.want))) {
			t.Fatalf("%s: got %v %v, want %s %v", tc.date, r.DailyRate, ok, tc.want, tc.ok)
		}
	}
}

func TestCalculateAndJournal(t *testing.T) {
	a, b := vo.ProjectSiteID(uuid.New()), vo.ProjectSiteID(uuid.New())
	somchai, somsri, nobody := vo.ContractorID(uuid.New()), vo.ContractorID(uuid.New()), vo.ContractorID(uuid.New())
	rates := []services.RateRow{
		{ContractorID: somchai, EffectiveFrom: day("2026-01-01"), DailyRate: d("400"), OtHourlyRate: d("75")},
		{ContractorID: somchai, ProjectSiteID: &b, EffectiveFrom: day("2026-01-01"), DailyRate: d("500"), OtHourlyRate: d("90")},
	}
	work := []services.WorkRow{
		{ContractorID: somchai, ProjectSiteID: a, Date: day("2026-12-02"), Days: d("1"), OtHours: d("2")},
		{ContractorID: somchai, ProjectSiteID: a, Date: day("2026-12-01"), Days: d("0.5"), OtHours: d("0")},
		{ContractorID: somchai, ProjectSiteID: b, Date: day("2026-12-03"), Days: d("1"), OtHours: d("1.5")},
		{ContractorID: somsri, ProjectSiteID: a, Date: day("2026-12-03"), Days: d("1"), OtHours: d("0")}, // ไม่มีอัตรา
	}
	jobs := []services.JobRow{{ContractorID: somsri, ProjectSiteID: b, Amount: d("3000")}}
	travel, advance := vo.AccountID(uuid.New()), vo.AccountID(uuid.New())
	adj := []services.AdjustmentRow{
		{ContractorID: somchai, Kind: vo.Addition, AccountID: travel, Amount: d("100")},
		{ContractorID: somchai, Kind: vo.Deduction, AccountID: advance, Amount: d("500")},
		{ContractorID: nobody, Kind: vo.Addition, AccountID: travel, Amount: d("999")}, // ไม่มีงาน -> ไม่นับ
	}
	pays := services.Calculate(work, jobs, rates, adj, nil, []vo.ContractorID{somsri, somchai}, 2)
	if len(pays) != 2 || pays[0].ContractorID != somsri || pays[1].ContractorID != somchai {
		t.Fatalf("order = %+v", pays)
	}
	sc := pays[1]
	// A: 1.5 วัน × 400 = 600, OT 2 × 75 = 150; B: 1 × 500 = 500, OT 1.5 × 90 = 135
	if !sc.Days.Equal(d("2.5")) || !sc.Labor.Equal(d("1100")) || !sc.Ot.Equal(d("285")) || !sc.Net.Equal(d("985")) || len(sc.Projects) != 2 {
		t.Fatalf("somchai = %+v", sc)
	}
	if sc.Projects[0].ProjectSiteID != a || !sc.Projects[0].Total().Equal(d("750")) {
		t.Fatalf("somchai A = %+v", sc.Projects[0])
	}
	ss := pays[0]
	if len(ss.Missing) != 1 || !ss.LumpSum.Equal(d("3000")) || !ss.Net.Equal(d("3000")) {
		t.Fatalf("somsri = %+v", ss)
	}

	labor, payable := vo.AccountID(uuid.New()), vo.AccountID(uuid.New())
	lines := services.PayRunJournal(pays, labor, payable, vo.AccountID(uuid.New()))
	dr, cr := decimal.Zero, decimal.Zero
	byProject := map[vo.ProjectSiteID]decimal.Decimal{}
	for _, l := range lines {
		dr, cr = dr.Add(l.Debit), cr.Add(l.Credit)
		if l.ProjectSiteID != nil {
			byProject[*l.ProjectSiteID] = l.Debit
		}
	}
	if !dr.Equal(cr) || !byProject[a].Equal(d("750")) || !byProject[b].Equal(d("3635")) {
		t.Fatalf("journal = %+v", lines)
	}
	if got := services.WhtEstimate(d("985"), d("3"), 2); !got.Equal(d("29.55")) {
		t.Fatalf("wht = %s", got)
	}
}

func TestPayPeriods(t *testing.T) {
	if _, err := vo.NewPayPeriod(day("2026-12-02")); err == nil {
		t.Fatal("day 2 accepted")
	}
	p, _ := vo.NewPayPeriod(day("2026-02-16"))
	if p.End() != day("2026-02-28") {
		t.Fatalf("end = %v", p.End())
	}
	ps := vo.PayPeriodsBetween(day("2026-12-10"), day("2027-01-02"))
	if len(ps) != 3 || ps[0].Start() != day("2026-12-01") || ps[2].Start() != day("2027-01-01") {
		t.Fatalf("periods = %v", ps)
	}
	if err := vo.CheckRange(day("2026-12-01"), day("2026-12-31")); err != nil {
		t.Fatal(err)
	}
	if err := vo.CheckRange(day("2026-12-01"), day("2027-01-01")); err == nil {
		t.Fatal("32 days accepted")
	}
}

// เงินเบิก: หักตามลำดับวันเบิก ไม่เกินสุทธิ — ส่วนที่เหลือยกไปรอบหน้า; บัญชี Cr เงินทดรองจ่าย
func TestAdvanceDeduction(t *testing.T) {
	a := vo.ProjectSiteID(uuid.New())
	c := vo.ContractorID(uuid.New())
	rates := []services.RateRow{{ContractorID: c, EffectiveFrom: day("2026-01-01"), DailyRate: d("500")}}
	work := []services.WorkRow{
		{ContractorID: c, ProjectSiteID: a, Date: day("2026-12-01"), Days: d("1"), OtHours: d("0")},
		{ContractorID: c, ProjectSiteID: a, Date: day("2026-12-02"), Days: d("1"), OtHours: d("0")},
	}
	a1, a2 := vo.AdvanceID(uuid.New()), vo.AdvanceID(uuid.New())
	advances := []services.AdvanceRow{
		{ContractorID: c, AdvanceID: a1, Date: day("2026-12-01"), Outstanding: d("600")},
		{ContractorID: c, AdvanceID: a2, Date: day("2026-12-05"), Outstanding: d("700")},
	}
	pays := services.Calculate(work, nil, rates, nil, advances, nil, 2)
	p := pays[0]
	if !p.Advance.Equal(d("1000")) || !p.Net.IsZero() || len(p.Advances) != 2 || !p.Advances[1].Amount.Equal(d("400")) {
		t.Fatalf("pay = %+v", p)
	}
	adv := vo.AccountID(uuid.New())
	lines := services.PayRunJournal(pays, vo.AccountID(uuid.New()), vo.AccountID(uuid.New()), adv)
	if len(lines) != 2 || lines[1].AccountID != adv || !lines[1].Credit.Equal(d("1000")) {
		t.Fatalf("journal = %+v", lines)
	}
}
