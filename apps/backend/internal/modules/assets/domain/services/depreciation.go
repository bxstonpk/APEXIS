// Package services คือ domain service ของ assets — การคำนวณค่าเสื่อมราคาวิธีเส้นตรง
package services

import (
	"time"

	"github.com/shopspring/decimal"

	vo "apexis/backend/internal/modules/assets/domain/value_objects"
)

// JournalLine คือบรรทัดรายการบัญชีที่ assets ส่งให้ ledger
type JournalLine struct {
	AccountID    vo.AccountID
	Debit        vo.Money
	Credit       vo.Money
	Description  string
	DepartmentID *vo.DepartmentID
}

func daysIn(t time.Time) int64 { return int64(vo.MonthEnd(t.Year(), t.Month()).Day()) }

// Units คือจำนวน "เดือนค่าเสื่อม" ตั้งแต่ from ถึง to (รวมทั้งสองวัน)
// เดือนเต็มนับ 1 — เดือนแรก / เดือนสุดท้ายที่ไม่เต็มเดือนคิดตามสัดส่วนวันของเดือนนั้น (วันที่ใช้งาน / วันในเดือน)
func Units(from, to time.Time) decimal.Decimal {
	if to.Before(from) {
		return decimal.Zero
	}
	if from.Year() == to.Year() && from.Month() == to.Month() {
		return decimal.NewFromInt(int64(to.Day() - from.Day() + 1)).Div(decimal.NewFromInt(daysIn(from)))
	}
	first := decimal.NewFromInt(daysIn(from) - int64(from.Day()) + 1).Div(decimal.NewFromInt(daysIn(from)))
	full := (to.Year()-from.Year())*12 + int(to.Month()) - int(from.Month()) - 1
	last := decimal.NewFromInt(int64(to.Day())).Div(decimal.NewFromInt(daysIn(to)))
	return first.Add(decimal.NewFromInt(int64(full))).Add(last)
}

// Basis คือฐานการคิดค่าเสื่อมวิธีเส้นตรงของทรัพย์สินหนึ่งรายการ
//   - Start: วันเริ่มคิด (วันที่พร้อมใช้งาน หรือวันถัดจากวันที่ของยอดยกมา)
//   - Opening: ค่าเสื่อมสะสมก่อน Start (ทรัพย์สินยกมา)
//   - Base: ราคาทุน - ราคาซาก (0 = ไม่คิดค่าเสื่อม เช่นที่ดิน)
//   - Life: อายุคงเหลือ (เดือน) ณ Start
type Basis struct {
	Start   time.Time
	Opening vo.Money
	Base    vo.Money
	Life    decimal.Decimal
}

// AccumulatedAt คือค่าเสื่อมสะสมตามตาราง ณ สิ้นวัน t — คำนวณสะสมจากต้น (ปัดทศนิยมครั้งเดียว ไม่สะสมเศษ)
// เดือนสุดท้ายได้ยอดที่เหลือพอดี (ไม่เกิน Base)
func (b Basis) AccumulatedAt(t time.Time, decimals int32) vo.Money {
	remaining := b.Base.Sub(b.Opening)
	if t.Before(b.Start) || !remaining.IsPositive() {
		return b.Opening
	}
	if !b.Life.IsPositive() {
		return b.Base
	}
	u := Units(b.Start, t)
	if u.GreaterThanOrEqual(b.Life) {
		return b.Base
	}
	return decimal.Min(b.Base, b.Opening.Add(remaining.Mul(u).Div(b.Life).Round(decimals)))
}

// Monthly คือค่าเสื่อมต่อเดือนเต็ม (ปัดทศนิยม) — ใช้แสดงผล
func (b Basis) Monthly(decimals int32) vo.Money {
	remaining := b.Base.Sub(b.Opening)
	if !remaining.IsPositive() || !b.Life.IsPositive() {
		return decimal.Zero
	}
	return remaining.Div(b.Life).Round(decimals)
}

// FullyDepreciatedOn คือวันสิ้นเดือนแรกที่ค่าเสื่อมสะสมครบ (nil = ไม่คิดค่าเสื่อม)
func (b Basis) FullyDepreciatedOn(decimals int32) *time.Time {
	if !b.Base.Sub(b.Opening).IsPositive() {
		return nil
	}
	t := vo.MonthEnd(b.Start.Year(), b.Start.Month())
	for i := 0; i <= vo.MaxLifeMonths+1; i++ {
		if b.AccumulatedAt(t, decimals).GreaterThanOrEqual(b.Base) {
			return &t
		}
		t = vo.MonthEnd(t.Year(), t.Month()+1)
	}
	return nil
}
