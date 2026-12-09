package services

import (
	"testing"

	vo "apexis/backend/internal/modules/audit/domain/value_objects"
)

func pair(b, a string) Pair { return Pair{Before: []byte(b), After: []byte(a)} }

func TestMerge(t *testing.T) {
	rows := []Row{
		// แก้ร่าง: หัวเอกสาร + แทนที่บรรทัดทั้งชุด (ลบ 1, 2 แล้วสร้าง 1, 2 ใหม่ — บรรทัด 1 เหมือนเดิม)
		{Table: "doc", Action: vo.ActionUpdate, Changes: map[string]Pair{"description": pair(`"a"`, `"b"`)}},
		{Table: "doc_lines", Key: "1", Action: vo.ActionDelete, Changes: map[string]Pair{"qty": pair(`1`, `null`)}},
		{Table: "doc_lines", Key: "2", Action: vo.ActionDelete, Changes: map[string]Pair{"qty": pair(`2`, `null`)}},
		{Table: "doc_lines", Key: "1", Action: vo.ActionCreate, Changes: map[string]Pair{"qty": pair(`null`, `1`)}},
		{Table: "doc_lines", Key: "2", Action: vo.ActionCreate, Changes: map[string]Pair{"qty": pair(`null`, `5`)}},
		{Table: "doc_lines", Key: "10", Action: vo.ActionCreate, Changes: map[string]Pair{"qty": pair(`null`, `3`)}},
		// สร้างแล้วลบในทรานแซกชันเดียว = ไม่แสดง
		{Table: "doc_lines", Key: "9", Action: vo.ActionCreate, Changes: map[string]Pair{"qty": pair(`null`, `9`)}},
		{Table: "doc_lines", Key: "9", Action: vo.ActionDelete, Changes: map[string]Pair{"qty": pair(`9`, `null`)}},
		// ผ่านรายการในทรานแซกชันเดียวกัน
		{Table: "doc", Action: vo.ActionStatus, Changes: map[string]Pair{"status": pair(`"draft"`, `"posted"`), "description": pair(`"b"`, `"c"`)}},
	}
	ev := Merge("doc", rows)
	if ev.Action != vo.ActionStatus {
		t.Fatalf("action = %s", ev.Action)
	}
	if len(ev.Changes) != 2 || ev.Changes[0].Field != "description" || string(ev.Changes[0].Before) != `"a"` || string(ev.Changes[0].After) != `"c"` ||
		ev.Changes[1].Field != "status" {
		t.Fatalf("changes = %+v", ev.Changes)
	}
	if len(ev.Lines) != 2 || ev.Lines[0].Key != "2" || ev.Lines[0].Action != vo.ActionUpdate || string(ev.Lines[0].Changes[0].After) != "5" ||
		ev.Lines[1].Key != "10" || ev.Lines[1].Action != vo.ActionCreate {
		t.Fatalf("lines = %+v", ev.Lines)
	}
	if del := Merge("doc", []Row{{Table: "doc", Action: vo.ActionDelete, Changes: map[string]Pair{"deleted_at": pair(`null`, `"2026-01-01"`)}}}); del.Action != vo.ActionDelete {
		t.Fatalf("delete = %+v", del)
	}
	if child := Merge("doc", []Row{{Table: "doc_lines", Key: "1", Action: vo.ActionUpdate, Changes: map[string]Pair{"qty": pair(`1`, `2`)}}}); child.Action != vo.ActionUpdate || len(child.Lines) != 1 {
		t.Fatalf("child only = %+v", child)
	}
}
