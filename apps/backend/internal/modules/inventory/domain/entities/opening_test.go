package entities

import (
	"errors"
	"strings"
	"testing"

	domain "apexis/backend/internal/modules/inventory/domain/errors"
	vo "apexis/backend/internal/modules/inventory/domain/value_objects"
)

func TestOpeningDocumentType(t *testing.T) {
	if typ, err := vo.ParseDocumentType("opening"); err != nil || typ != vo.DocOpening {
		t.Fatalf("parse opening = %v, %v", typ, err)
	}
	if vo.DocOpening.Prefix() != "OB" || vo.DocOpening.NumberingKey() != "inventory.opening" {
		t.Fatalf("prefix / key = %s / %s", vo.DocOpening.Prefix(), vo.DocOpening.NumberingKey())
	}
	q := vo.MustDecimal
	// ขาเข้าแบบ receipt: ต้องมีต้นทุน, จำนวนต้องเป็นบวก
	for name, line := range map[string]LineData{
		"without cost":  {ItemID: item, Quantity: q("1")},
		"negative qty":  {ItemID: item, Quantity: q("-1"), UnitCost: cost("1")},
		"negative cost": {ItemID: item, Quantity: q("1"), UnitCost: cost("-1")},
	} {
		if _, err := NewDocument(company, user, DocumentData{Type: vo.DocOpening, Date: day, WarehouseID: whA, Lines: []LineData{line}}, 2); !errors.Is(err, domain.ErrInvalidLine) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	d, err := NewDocument(company, user, DocumentData{Type: vo.DocOpening, Date: day, WarehouseID: whA,
		Lines: []LineData{{ItemID: item, Quantity: q("3"), UnitCost: cost("0")}}}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Data().Lines[0].Inbound(vo.DocOpening) {
		t.Fatal("opening line must be inbound")
	}
}

func TestNewOpeningDocuments(t *testing.T) {
	q := vo.MustDecimal
	whB := vo.NewID[vo.WarehouseID]()
	item2 := vo.NewID[vo.ItemID]()
	items := []OpeningItem{
		{ItemID: item, WarehouseID: whA, Quantity: q("10"), UnitCost: q("5")},
		{ItemID: item, WarehouseID: whB, Quantity: q("2"), UnitCost: q("7")},
		{ItemID: item2, WarehouseID: whA, Quantity: q("1.5"), UnitCost: q("0")},
	}
	docs, err := NewOpeningDocuments(company, user, day, "go-live", items, 2)
	if err != nil {
		t.Fatal(err)
	}
	// หนึ่งใบต่อคลัง เรียงตามคลังที่พบก่อน
	if len(docs) != 2 || docs[0].Data().WarehouseID != whA || docs[1].Data().WarehouseID != whB {
		t.Fatalf("docs = %d", len(docs))
	}
	a := docs[0].Data()
	if a.Type != vo.DocOpening || a.Description != "go-live" || len(a.Lines) != 2 || a.Lines[1].ItemID != item2 || docs[0].Status() != vo.DocDraft {
		t.Fatalf("doc A = %+v", a)
	}

	// รายการที่ผิดบอกลำดับ (เริ่ม 1)
	bad := append([]OpeningItem{}, items...)
	bad[1].Quantity = q("0")
	if _, err := NewOpeningDocuments(company, user, day, "", bad, 2); !errors.Is(err, domain.ErrInvalidLine) || !strings.HasPrefix(err.Error(), "item 2: ") {
		t.Fatalf("zero qty item 2: %v", err)
	}
	bad = append([]OpeningItem{}, items...)
	bad[2].Quantity = q("1.125")
	if _, err := NewOpeningDocuments(company, user, day, "", bad, 2); !strings.HasPrefix(fmtErr(err), "item 3: ") {
		t.Fatalf("decimals item 3: %v", err)
	}
	bad = append([]OpeningItem{}, items...)
	bad[0].UnitCost = q("-1")
	if _, err := NewOpeningDocuments(company, user, day, "", bad, 2); !strings.HasPrefix(fmtErr(err), "item 1: ") {
		t.Fatalf("negative cost item 1: %v", err)
	}

	// จำนวนรายการ 1..MaxOpeningImport
	if _, err := NewOpeningDocuments(company, user, day, "", nil, 2); !errors.Is(err, domain.ErrInvalidLine) {
		t.Fatalf("no items: %v", err)
	}
	many := make([]OpeningItem, MaxOpeningImport+1)
	for i := range many {
		many[i] = items[0]
	}
	if _, err := NewOpeningDocuments(company, user, day, "", many, 2); !errors.Is(err, domain.ErrInvalidLine) {
		t.Fatalf("too many items: %v", err)
	}
	if docs, err := NewOpeningDocuments(company, user, day, "", many[:MaxOpeningImport], 2); err != nil || len(docs[0].Data().Lines) != MaxOpeningImport {
		t.Fatalf("max items: %v", err)
	}
}

func fmtErr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
