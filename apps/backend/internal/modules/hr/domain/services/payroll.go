// Package services คือ domain service ของ hr: เลือกอัตราค่าจ้าง, คำนวณค่าแรงรายคน, รายการบัญชีของใบสรุปค่าแรง
package services

import (
	"slices"
	"sort"
	"time"

	"github.com/shopspring/decimal"

	vo "apexis/backend/internal/modules/hr/domain/value_objects"
)

// RateRow คืออัตราค่าจ้าง (ข้อมูลที่ใช้คำนวณ)
type RateRow struct {
	ContractorID  vo.ContractorID
	ProjectSiteID *vo.ProjectSiteID
	EffectiveFrom time.Time
	DailyRate     vo.Money
	OtHourlyRate  vo.Money
}

// ResolveRate: อัตราเฉพาะโครงการที่เริ่มใช้ล่าสุดไม่เกินวันทำงาน ไม่มี -> อัตราทั่วไปล่าสุด; ไม่มีทั้งคู่ = false
// rates ต้องเป็นของผู้รับเหมาคนนี้
func ResolveRate(rates []RateRow, project vo.ProjectSiteID, date time.Time) (RateRow, bool) {
	var best, general *RateRow
	for i := range rates {
		r := &rates[i]
		if r.EffectiveFrom.After(date) {
			continue
		}
		if r.ProjectSiteID != nil {
			if *r.ProjectSiteID == project && (best == nil || r.EffectiveFrom.After(best.EffectiveFrom)) {
				best = r
			}
		} else if general == nil || r.EffectiveFrom.After(general.EffectiveFrom) {
			general = r
		}
	}
	if best != nil {
		return *best, true
	}
	if general != nil {
		return *general, true
	}
	return RateRow{}, false
}

// WorkRow คือการลงงาน 1 วัน
type WorkRow struct {
	ContractorID  vo.ContractorID
	ProjectSiteID vo.ProjectSiteID
	Date          time.Time
	Days          vo.Money
	OtHours       vo.Money
}

// JobRow คืองานเหมาที่ตรวจรับในรอบ
type JobRow struct {
	ContractorID  vo.ContractorID
	ProjectSiteID vo.ProjectSiteID
	Amount        vo.Money
}

// AdjustmentRow คือเงินบวก / หักรายคน (ประเภทถูก resolve แล้ว)
type AdjustmentRow struct {
	ContractorID vo.ContractorID
	TypeID       vo.AdjustmentTypeID
	Kind         vo.AdjustmentKind
	AccountID    vo.AccountID
	Amount       vo.Money
	Note         string
}

// ProjectPay คือค่าแรงของผู้รับเหมาคนหนึ่งในโครงการหนึ่ง
type ProjectPay struct {
	ProjectSiteID vo.ProjectSiteID
	Days          vo.Money
	OtHours       vo.Money
	Labor         vo.Money // วัน × ค่าแรงต่อวัน
	Ot            vo.Money // ชั่วโมง OT × ค่า OT ต่อชั่วโมง
	LumpSum       vo.Money // งานเหมา
}

func (p ProjectPay) Total() vo.Money { return p.Labor.Add(p.Ot).Add(p.LumpSum) }

// MissingRate คือวันทำงานที่ไม่มีอัตราค่าจ้าง
type MissingRate struct {
	ProjectSiteID vo.ProjectSiteID
	Date          time.Time
}

// AdvanceRow คือเงินเบิกที่ยังหักไม่หมด (ยอดคงค้าง) — เรียงตามวันที่เบิก
type AdvanceRow struct {
	ContractorID vo.ContractorID
	AdvanceID    vo.AdvanceID
	DocumentNo   string
	Date         time.Time
	Outstanding  vo.Money
}

// AdvanceDeduction คือยอดที่หักคืนจากเงินเบิกหนึ่งใบในรอบนี้
type AdvanceDeduction struct {
	AdvanceID  vo.AdvanceID
	DocumentNo string
	Date       time.Time
	Amount     vo.Money
}

// Pay คือค่าแรงรายคนของรอบ
type Pay struct {
	ContractorID vo.ContractorID
	Projects     []ProjectPay // เรียงตามลำดับที่พบโครงการ
	Adjustments  []AdjustmentRow
	Days         vo.Money
	OtHours      vo.Money
	Labor        vo.Money
	Ot           vo.Money
	LumpSum      vo.Money
	Additions    vo.Money
	Deductions   vo.Money
	Advance      vo.Money // หักเงินเบิกล่วงหน้า
	Advances     []AdvanceDeduction
	Net          vo.Money // ค่าแรง + OT + งานเหมา + เงินบวก - เงินหัก - เงินเบิก
	Missing      []MissingRate
}

func (p Pay) Gross() vo.Money { return p.Labor.Add(p.Ot).Add(p.LumpSum) }

// Calculate คำนวณค่าแรงรายคน: ต่อวันปัดตามทศนิยมบริษัท (ค่าแรง = วัน × อัตรา, OT = ชั่วโมง × อัตรา OT)
// เงินเบิก (advances): หักคืนตามลำดับวันเบิก ไม่เกินยอดคงเหลือหลังบวก / หัก (สุทธิไม่ติดลบเพราะเงินเบิก — ส่วนที่เหลือยกไปรอบหน้า)
// ผู้รับเหมาที่มีเฉพาะเงินบวก / หัก (ไม่มีงานในรอบ) ไม่ถูกนับ — use case ปฏิเสธตอนบันทึกร่าง
// ผลเรียงตาม order (ลำดับผู้รับเหมาที่ use case ต้องการ เช่น ตามรหัส); คนที่ไม่อยู่ใน order ต่อท้ายตามลำดับที่พบ
func Calculate(work []WorkRow, jobs []JobRow, rates []RateRow, adjustments []AdjustmentRow, advances []AdvanceRow, order []vo.ContractorID, dec int) []Pay {
	byContractor := map[vo.ContractorID][]RateRow{}
	for _, r := range rates {
		byContractor[r.ContractorID] = append(byContractor[r.ContractorID], r)
	}
	pays := map[vo.ContractorID]*Pay{}
	var seen []vo.ContractorID
	payOf := func(id vo.ContractorID) *Pay {
		if p, ok := pays[id]; ok {
			return p
		}
		z := decimal.Zero
		p := &Pay{ContractorID: id, Days: z, OtHours: z, Labor: z, Ot: z, LumpSum: z, Additions: z, Deductions: z, Advance: z, Net: z}
		pays[id] = p
		seen = append(seen, id)
		return p
	}
	projectOf := func(p *Pay, project vo.ProjectSiteID) *ProjectPay {
		for i := range p.Projects {
			if p.Projects[i].ProjectSiteID == project {
				return &p.Projects[i]
			}
		}
		z := decimal.Zero
		p.Projects = append(p.Projects, ProjectPay{ProjectSiteID: project, Days: z, OtHours: z, Labor: z, Ot: z, LumpSum: z})
		return &p.Projects[len(p.Projects)-1]
	}
	sorted := slices.Clone(work)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Date.Before(sorted[j].Date) })
	for _, w := range sorted {
		p := payOf(w.ContractorID)
		pp := projectOf(p, w.ProjectSiteID)
		pp.Days, pp.OtHours = pp.Days.Add(w.Days), pp.OtHours.Add(w.OtHours)
		rate, ok := ResolveRate(byContractor[w.ContractorID], w.ProjectSiteID, w.Date)
		if !ok {
			p.Missing = append(p.Missing, MissingRate{ProjectSiteID: w.ProjectSiteID, Date: w.Date})
			continue
		}
		pp.Labor = pp.Labor.Add(w.Days.Mul(rate.DailyRate).Round(int32(dec)))
		pp.Ot = pp.Ot.Add(w.OtHours.Mul(rate.OtHourlyRate).Round(int32(dec)))
	}
	for _, j := range jobs {
		pp := projectOf(payOf(j.ContractorID), j.ProjectSiteID)
		pp.LumpSum = pp.LumpSum.Add(j.Amount)
	}
	for _, a := range adjustments {
		p, ok := pays[a.ContractorID]
		if !ok {
			continue
		}
		p.Adjustments = append(p.Adjustments, a)
		if a.Kind == vo.Deduction {
			p.Deductions = p.Deductions.Add(a.Amount)
		} else {
			p.Additions = p.Additions.Add(a.Amount)
		}
	}
	rank := make(map[vo.ContractorID]int, len(order))
	for i, id := range order {
		rank[id] = i
	}
	sort.SliceStable(seen, func(i, j int) bool {
		ri, okI := rank[seen[i]]
		rj, okJ := rank[seen[j]]
		switch {
		case okI && okJ:
			return ri < rj
		case okI != okJ:
			return okI
		}
		return false
	})
	out := make([]Pay, len(seen))
	for i, id := range seen {
		p := pays[id]
		for _, pp := range p.Projects {
			p.Days, p.OtHours = p.Days.Add(pp.Days), p.OtHours.Add(pp.OtHours)
			p.Labor, p.Ot, p.LumpSum = p.Labor.Add(pp.Labor), p.Ot.Add(pp.Ot), p.LumpSum.Add(pp.LumpSum)
		}
		p.Net = p.Gross().Add(p.Additions).Sub(p.Deductions)
		for _, a := range advances {
			if a.ContractorID != id || !p.Net.IsPositive() || !a.Outstanding.IsPositive() {
				continue
			}
			amount := decimal.Min(a.Outstanding, p.Net)
			p.Advances = append(p.Advances, AdvanceDeduction{AdvanceID: a.AdvanceID, DocumentNo: a.DocumentNo, Date: a.Date, Amount: amount})
			p.Advance, p.Net = p.Advance.Add(amount), p.Net.Sub(amount)
		}
		out[i] = *p
	}
	return out
}

// WhtEstimate: ภาษีหัก ณ ที่จ่ายโดยประมาณ = ยอดสุทธิ × อัตรา / 100 (ปัดตามทศนิยมบริษัท; สุทธิ ≤ 0 = 0)
// ภาษีจริงคิดที่การเงินตอนจ่าย (ตามประเภทภาษีที่เลือก)
func WhtEstimate(net, rate vo.Money, dec int) vo.Money {
	if !net.IsPositive() || !rate.IsPositive() {
		return decimal.Zero
	}
	return net.Mul(rate).Div(vo.Hundred).Round(int32(dec))
}

// JournalLine คือบรรทัดรายการบัญชี (เดบิตหรือเครดิตด้านเดียว) — ProjectSiteID = มิติโครงการ
type JournalLine struct {
	AccountID     vo.AccountID
	ProjectSiteID *vo.ProjectSiteID
	DepartmentID  *vo.DepartmentID
	Debit         vo.Money
	Credit        vo.Money
	Description   string
}

// PayRunJournal: Dr ค่าแรง (แยกตามโครงการ) + Dr บัญชีเงินบวก / Cr บัญชีเงินหัก (รวมตามบัญชี) + Cr เงินทดรองจ่าย (หักเงินเบิก)
// + Cr ค่าแรงค้างจ่าย (สุทธิ) — ไม่มีบรรทัดยอดศูนย์; เดบิต = เครดิตเสมอ (สุทธิ = ค่าแรง + บวก - หัก - เงินเบิก)
func PayRunJournal(pays []Pay, labor, payable, advance vo.AccountID) []JournalLine {
	var lines []JournalLine
	projects := map[vo.ProjectSiteID]int{}
	adjust := map[vo.AccountID]vo.Money{}
	var adjOrder []vo.AccountID
	net, adv := decimal.Zero, decimal.Zero
	for _, p := range pays {
		adv = adv.Add(p.Advance)
		for _, pp := range p.Projects {
			amount := pp.Total()
			if amount.IsZero() {
				continue
			}
			if i, ok := projects[pp.ProjectSiteID]; ok {
				lines[i].Debit = lines[i].Debit.Add(amount)
				continue
			}
			id := pp.ProjectSiteID
			projects[id] = len(lines)
			lines = append(lines, JournalLine{AccountID: labor, ProjectSiteID: &id, Debit: amount, Credit: decimal.Zero, Description: "Contractor labor"})
		}
		for _, a := range p.Adjustments {
			signed := a.Amount
			if a.Kind == vo.Deduction {
				signed = signed.Neg()
			}
			if _, ok := adjust[a.AccountID]; !ok {
				adjOrder = append(adjOrder, a.AccountID)
				adjust[a.AccountID] = decimal.Zero
			}
			adjust[a.AccountID] = adjust[a.AccountID].Add(signed)
		}
		net = net.Add(p.Net)
	}
	for _, acc := range adjOrder {
		v := adjust[acc]
		switch {
		case v.IsPositive():
			lines = append(lines, JournalLine{AccountID: acc, Debit: v, Credit: decimal.Zero, Description: "Pay additions"})
		case v.IsNegative():
			lines = append(lines, JournalLine{AccountID: acc, Debit: decimal.Zero, Credit: v.Neg(), Description: "Pay deductions"})
		}
	}
	if adv.IsPositive() {
		lines = append(lines, JournalLine{AccountID: advance, Debit: decimal.Zero, Credit: adv, Description: "Advance repayment"})
	}
	if net.IsPositive() {
		lines = append(lines, JournalLine{AccountID: payable, Debit: decimal.Zero, Credit: net, Description: "Contractor pay payable"})
	}
	return lines
}
