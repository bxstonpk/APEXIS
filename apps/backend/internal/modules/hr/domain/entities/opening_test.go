package entities

import (
	"testing"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/hr/domain/services"
)

func TestYTDOpening(t *testing.T) {
	d := decimal.RequireFromString
	o := YTDOpening{Month: 10, Income: d("300000"), Tax: d("5000"), SSO: d("8750"), PF: d("0")}
	ytd := services.YTD{Taxable: d("30000"), Tax: d("500"), SSO: d("875"), PF: d("0")}
	if got := o.AddTo(ytd, 10); !got.Taxable.Equal(d("30000")) {
		t.Fatalf("month inside opening must not add: %v", got)
	}
	if got := o.AddTo(ytd, 11); !got.Taxable.Equal(d("330000")) || !got.Tax.Equal(d("5500")) || !got.SSO.Equal(d("9625")) {
		t.Fatalf("month after opening = %v", got)
	}
	if got := (YTDOpening{}).AddTo(ytd, 12); !got.Taxable.Equal(d("30000")) {
		t.Fatalf("no opening = %v", got)
	}
	bad := TaxAllowance{Year: 2026, Opening: YTDOpening{Month: 0, Income: d("1"), Tax: d("0"), SSO: d("0"), PF: d("0")}}
	if bad.Validate() == nil {
		t.Fatal("opening amount without month must fail")
	}
	bad.Opening.Month = 12
	if bad.Validate() == nil {
		t.Fatal("opening month 12 must fail")
	}
}
