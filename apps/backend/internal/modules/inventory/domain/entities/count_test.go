package entities

import (
	"errors"
	"testing"

	domain "apexis/backend/internal/modules/inventory/domain/errors"
	vo "apexis/backend/internal/modules/inventory/domain/value_objects"
)

func qty(s string) *vo.Quantity {
	v := vo.MustDecimal(s)
	return &v
}

func TestCountRules(t *testing.T) {
	other := vo.NewID[vo.ItemID]()
	newCount := func(lines ...CountLine) (*Count, error) {
		return NewCount(company, user, CountData{WarehouseID: whA, Date: day, Lines: lines}, 2)
	}
	if _, err := newCount(CountLine{ItemID: item}, CountLine{ItemID: item}); !errors.Is(err, domain.ErrInvalidLine) {
		t.Fatalf("duplicate item: %v", err)
	}
	if _, err := newCount(CountLine{ItemID: item, CountedQuantity: qty("-1")}); !errors.Is(err, domain.ErrInvalidLine) {
		t.Fatalf("negative count: %v", err)
	}
	if _, err := newCount(CountLine{ItemID: item, CountedQuantity: qty("1.005")}); !errors.Is(err, domain.ErrInvalidLine) {
		t.Fatalf("too many decimals: %v", err)
	}

	c, err := newCount(CountLine{ItemID: item}, CountLine{ItemID: other})
	if err != nil {
		t.Fatal(err)
	}
	c.SetSystemQuantities(map[vo.ItemID]vo.Quantity{item: vo.MustDecimal("10")})
	if _, err := c.Adjustments(nil, nil); !errors.Is(err, domain.ErrNothingCounted) {
		t.Fatalf("nothing counted: %v", err)
	}
	if err := c.Update("", []CountLine{{ItemID: item, CountedQuantity: qty("10")}, {ItemID: other, CountedQuantity: qty("3")}}, 2); err != nil {
		t.Fatal(err)
	}
	c.SetSystemQuantities(map[vo.ItemID]vo.Quantity{item: vo.MustDecimal("10")})
	if _, err := c.Adjustments(nil, map[vo.ItemID]string{other: "B"}); !errors.Is(err, domain.ErrCountCostRequired) {
		t.Fatalf("surplus without cost: %v", err)
	}
	adj, err := c.Adjustments(map[vo.ItemID]vo.Money{other: vo.MustDecimal("4.5")}, nil)
	if err != nil || len(adj) != 1 || adj[0].ItemID != other || adj[0].Quantity.String() != "3" || adj[0].UnitCost.String() != "4.5" {
		t.Fatalf("adjustments = %+v, %v", adj, err)
	}
	if err := c.Cancel(user, day); !errors.Is(err, domain.ErrCountNotConfirmed) {
		t.Fatalf("cancel draft: %v", err)
	}
	if err := c.Confirm(CountConfirmation{CountNo: "SC1", By: user, At: day}); err != nil {
		t.Fatal(err)
	}
	if err := c.Update("", nil, 2); !errors.Is(err, domain.ErrCountNotDraft) {
		t.Fatalf("update confirmed: %v", err)
	}
}
