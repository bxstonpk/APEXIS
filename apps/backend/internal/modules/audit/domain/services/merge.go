// Package services: รวมแถว audit log ของเหตุการณ์เดียว (ทรานแซกชันเดียวกัน, รายการเดียวกัน) เป็นการเปลี่ยนแปลงสุทธิ
package services

import (
	"bytes"
	"sort"

	vo "apexis/backend/internal/modules/audit/domain/value_objects"
)

// Pair คือค่าก่อน / หลังของคอลัมน์หนึ่ง (JSON — null = ไม่มีค่า)
type Pair struct {
	Before []byte
	After  []byte
}

// Row คือแถว audit log หนึ่งแถว (ตาม id — ลำดับที่เกิด)
type Row struct {
	Table   string
	Key     string
	Action  vo.Action
	Changes map[string]Pair
}

type FieldChange struct {
	Field  string
	Before []byte
	After  []byte
}

// LineChange คือการเปลี่ยนแปลงสุทธิของแถวลูกหนึ่งแถว (ตาราง + คีย์)
type LineChange struct {
	Table   string
	Key     string
	Action  vo.Action
	Changes []FieldChange
}

type Event struct {
	Action  vo.Action
	Changes []FieldChange // ของแถวหลัก
	Lines   []LineChange
}

var null = []byte("null")

// Merge: แถวของ rootTable = ตัวรายการ, ตารางอื่น = แถวลูก (จัดกลุ่มตามตาราง + คีย์)
//   - ค่าก่อน = ของแถวแรกที่แตะคอลัมน์นั้น, ค่าหลัง = ของแถวสุดท้าย — ค่าที่กลับมาเท่าเดิมไม่แสดง
//   - แถวลูกที่ลบแล้วสร้างใหม่ในทรานแซกชันเดียว (แทนที่บรรทัดทั้งชุด) = แก้ไข; ไม่มีอะไรเปลี่ยน = ไม่แสดง
//   - ชนิดเหตุการณ์ = ชนิดของแถวหลักที่สำคัญที่สุด (ลบ > สร้าง > เปลี่ยนสถานะ > แก้ไข); ไม่มีแถวหลัก = แก้ไข
func Merge(rootTable string, rows []Row) Event {
	ev := Event{Action: vo.ActionUpdate}
	type group struct {
		table, key    string
		first, last   vo.Action
		before, after map[string][]byte
		order         []string
	}
	var groups []*group
	index := map[string]*group{}
	rootRank := 99
	for _, r := range rows {
		gk := r.Table + "\x00" + r.Key
		g, ok := index[gk]
		if !ok {
			g = &group{table: r.Table, key: r.Key, first: r.Action, before: map[string][]byte{}, after: map[string][]byte{}}
			index[gk] = g
			groups = append(groups, g)
		}
		g.last = r.Action
		fields := make([]string, 0, len(r.Changes))
		for f := range r.Changes {
			fields = append(fields, f)
		}
		sort.Strings(fields)
		for _, f := range fields {
			p := r.Changes[f]
			if _, seen := g.before[f]; !seen {
				g.before[f] = orNull(p.Before)
				g.order = append(g.order, f)
			}
			g.after[f] = orNull(p.After)
		}
		if r.Table == rootTable && r.Action.Rank() < rootRank {
			rootRank, ev.Action = r.Action.Rank(), r.Action
		}
	}
	for _, g := range groups {
		var changes []FieldChange
		for _, f := range g.order {
			b, a := g.before[f], g.after[f]
			if bytes.Equal(b, a) {
				continue
			}
			changes = append(changes, FieldChange{Field: f, Before: b, After: a})
		}
		action := g.first
		switch {
		case g.first == vo.ActionCreate && g.last == vo.ActionDelete:
			continue // สร้างแล้วลบในทรานแซกชันเดียว = ไม่เกิดผล
		case g.first == vo.ActionDelete && g.last != vo.ActionDelete:
			action = vo.ActionUpdate
		case g.first != vo.ActionCreate && g.last == vo.ActionDelete:
			action = vo.ActionDelete
		}
		if g.table == rootTable && g.key == "" {
			ev.Changes = changes
			continue
		}
		if len(changes) == 0 && action != vo.ActionDelete {
			continue
		}
		ev.Lines = append(ev.Lines, LineChange{Table: g.table, Key: g.key, Action: action, Changes: changes})
	}
	sort.SliceStable(ev.Lines, func(i, j int) bool {
		if ev.Lines[i].Table != ev.Lines[j].Table {
			return ev.Lines[i].Table < ev.Lines[j].Table
		}
		return lessKey(ev.Lines[i].Key, ev.Lines[j].Key)
	})
	return ev
}

func orNull(b []byte) []byte {
	if len(b) == 0 {
		return null
	}
	return b
}

// lessKey: คีย์ตัวเลข (line_no) เรียงตามค่า, อื่นๆ ตามตัวอักษร
func lessKey(a, b string) bool {
	if len(a) != len(b) && isDigits(a) && isDigits(b) {
		return len(a) < len(b)
	}
	return a < b
}

func isDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}
