package services_test

import (
	"errors"
	"testing"

	"github.com/shopspring/decimal"

	domain "apexis/backend/internal/modules/sales/domain/errors"
	"apexis/backend/internal/modules/sales/domain/services"
	vo "apexis/backend/internal/modules/sales/domain/value_objects"
)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func sum(xs []vo.Money) decimal.Decimal {
	t := decimal.Zero
	for _, x := range xs {
		t = t.Add(x)
	}
	return t
}

func TestAllocateDiscount(t *testing.T) {
	bases := []vo.Money{d("100"), d("100"), d("100")}
	got, total, err := services.AllocateDiscount(bases, services.Discount{Kind: services.DiscountAmount, Value: d("10")}, 2)
	if err != nil {
		t.Fatal(err)
	}
	// 10 / 3 = 3.33 ต่อบรรทัด + เศษ 0.01 ไปบรรทัดแรก (เศษเท่ากัน — ลำดับเดิม)
	if !total.Equal(d("10")) || !sum(got).Equal(d("10")) || !got[0].Equal(d("3.34")) || !got[1].Equal(d("3.33")) {
		t.Fatalf("got %v total %s", got, total)
	}

	got, total, err = services.AllocateDiscount([]vo.Money{d("333.33"), d("66.67")}, services.Discount{Kind: services.DiscountPercent, Value: d("7.5")}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !total.Equal(d("30")) || !sum(got).Equal(total) || !got[0].Equal(d("25")) || !got[1].Equal(d("5")) {
		t.Fatalf("percent: got %v total %s", got, total)
	}

	if _, _, err := services.AllocateDiscount(bases, services.Discount{Kind: services.DiscountAmount, Value: d("300.01")}, 2); !errors.Is(err, domain.ErrDiscountExceeds) {
		t.Fatalf("over discount: %v", err)
	}
	got, total, _ = services.AllocateDiscount(bases, services.NoDiscount(), 2)
	if !total.IsZero() || !sum(got).IsZero() {
		t.Fatalf("no discount: %v", got)
	}
}

func TestDiscountValidate(t *testing.T) {
	bad := []services.Discount{
		{Kind: services.DiscountPercent, Value: d("0")},
		{Kind: services.DiscountPercent, Value: d("100.01")},
		{Kind: services.DiscountPercent, Value: d("5.555")},
		{Kind: services.DiscountAmount, Value: d("1.234")},
		{Kind: services.DiscountNone, Value: d("1")},
		{Kind: "free", Value: d("1")},
	}
	for _, x := range bad {
		if _, err := x.Validate(2); !errors.Is(err, domain.ErrInvalidDiscount) {
			t.Errorf("%v: %v", x, err)
		}
	}
	if n, err := (services.Discount{}).Validate(2); err != nil || n.Kind != services.DiscountNone {
		t.Fatalf("empty = none: %v %v", n, err)
	}
}

func TestBaseAmountsAfterDiscount(t *testing.T) {
	vat := services.VatTerms{Registered: true, Rate: d("7")}
	a := services.BaseAmounts(d("90"), vat, 2)
	if !a.Net.Equal(d("90")) || !a.Vat.Equal(d("6.3")) || !a.Gross.Equal(d("96.3")) {
		t.Fatalf("exclusive: %+v", a)
	}
	vat.Inclusive = true
	a = services.BaseAmounts(d("107"), vat, 2)
	if !a.Net.Equal(d("100")) || !a.Vat.Equal(d("7")) {
		t.Fatalf("inclusive: %+v", a)
	}
}
