package services

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"

	vo "apexis/backend/internal/modules/assets/domain/value_objects"
)

func d(s string) time.Time {
	t, _ := time.Parse(time.DateOnly, s)
	return t
}

func TestUnits(t *testing.T) {
	cases := []struct {
		from, to string
		want     string
	}{
		{"2026-01-01", "2026-01-31", "1"},
		{"2026-01-16", "2026-01-31", "0.5161290322580645"},
		{"2026-01-01", "2026-12-31", "12"},
		{"2026-03-01", "2026-02-28", "0"},
		{"2026-02-15", "2026-02-28", "0.5"},
	}
	for _, c := range cases {
		if got := Units(d(c.from), d(c.to)); !got.Equal(decimal.RequireFromString(c.want)) {
			t.Errorf("Units(%s, %s) = %s, want %s", c.from, c.to, got, c.want)
		}
	}
}

func TestAccumulatedAt(t *testing.T) {
	b := Basis{Start: d("2026-01-01"), Opening: decimal.Zero, Base: decimal.RequireFromString("12000"), Life: decimal.NewFromInt(12)}
	if got := b.AccumulatedAt(d("2026-01-31"), 2); !got.Equal(decimal.NewFromInt(1000)) {
		t.Fatalf("jan = %s", got)
	}
	if got := b.AccumulatedAt(d("2026-06-30"), 2); !got.Equal(decimal.NewFromInt(6000)) {
		t.Fatalf("jun = %s", got)
	}
	if got := b.AccumulatedAt(d("2027-05-31"), 2); !got.Equal(decimal.NewFromInt(12000)) {
		t.Fatalf("after life = %s", got)
	}
	if got := b.AccumulatedAt(d("2025-12-31"), 2); !got.IsZero() {
		t.Fatalf("before start = %s", got)
	}
	// ปัดเศษสะสม: 10000 / 3 เดือน
	c := Basis{Start: d("2026-01-01"), Base: decimal.NewFromInt(10000), Life: decimal.NewFromInt(3)}
	if got := c.AccumulatedAt(d("2026-01-31"), 2); !got.Equal(decimal.RequireFromString("3333.33")) {
		t.Fatalf("1/3 = %s", got)
	}
	if got := c.AccumulatedAt(d("2026-03-31"), 2); !got.Equal(decimal.NewFromInt(10000)) {
		t.Fatalf("3/3 = %s", got)
	}
	// ยกมา: ค่าเสื่อมที่เหลือกระจายตามอายุคงเหลือ
	o := Basis{Start: d("2026-01-01"), Opening: decimal.NewFromInt(4000), Base: decimal.NewFromInt(10000), Life: decimal.NewFromInt(6)}
	if got := o.AccumulatedAt(d("2026-01-31"), 2); !got.Equal(decimal.NewFromInt(5000)) {
		t.Fatalf("opening jan = %s", got)
	}
	if got := o.Monthly(2); !got.Equal(decimal.NewFromInt(1000)) {
		t.Fatalf("monthly = %s", got)
	}
	if got := o.FullyDepreciatedOn(2); got == nil || !got.Equal(vo.MonthEnd(2026, time.June)) {
		t.Fatalf("fully = %v", got)
	}
}
