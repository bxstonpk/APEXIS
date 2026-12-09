package entities

import (
	"testing"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/sales/domain/services"
	vo "apexis/backend/internal/modules/sales/domain/value_objects"
)

// ส่วนลดท้ายบิลกระจายตามสัดส่วนก่อนแยก VAT ต่อบรรทัด — ยอดรวมตรงกับส่วนลดพอดี
func TestPriceWithDiscount(t *testing.T) {
	d := vo.MustDecimal
	terms := Terms{Vat: services.VatTerms{Registered: true, Rate: d("7")}}
	lines := []LineData{{ItemID: vo.NewID[vo.ItemID](), Quantity: d("3"), UnitPrice: d("100")}, {ItemID: vo.NewID[vo.ItemID](), Quantity: d("1"), UnitPrice: d("100")}}
	p, err := price(lines, terms, services.Discount{Kind: services.DiscountPercent, Value: d("10")}, Decimals{Quantity: 2, Amount: 2})
	if err != nil {
		t.Fatal(err)
	}
	if !p.Subtotal.Equal(d("400")) || !p.DiscountTotal.Equal(d("40")) || !p.LineDiscounts[0].Equal(d("30")) || !p.LineDiscounts[1].Equal(d("10")) {
		t.Fatalf("priced = %+v", p)
	}
	if !p.Totals.Net.Equal(d("360")) || !p.Totals.Vat.Equal(d("25.2")) || !p.Totals.Gross.Equal(d("385.2")) {
		t.Fatalf("totals = %+v", p.Totals)
	}
	if _, err := price(lines, terms, services.Discount{Kind: services.DiscountAmount, Value: d("400.01")}, Decimals{Quantity: 2, Amount: 2}); err == nil {
		t.Fatal("discount above subtotal must fail")
	}
}

// รับคืนสินค้าที่มีส่วนลด: ส่วนลดคืนตามสัดส่วนจำนวน (สะสม) — คืนครบ = ยอดสุทธิของบรรทัดพอดี
func TestCreditAmountsWithDiscount(t *testing.T) {
	d := vo.MustDecimal
	vat := services.VatTerms{Registered: true, Rate: d("7")}
	lines := []InvoiceLine{{Quantity: d("3"), UnitPrice: d("100")}}
	if _, err := PriceInvoiceLines(lines, services.Discount{Kind: services.DiscountAmount, Value: d("10")}, vat, 2); err != nil {
		t.Fatal(err)
	}
	inv := RehydrateInvoice(InvoiceState{Vat: vat, Lines: lines})
	if !lines[0].Amounts.Net.Equal(d("290")) {
		t.Fatalf("line = %+v", lines[0])
	}
	done := Credited{Returned: decimal.Zero, Net: decimal.Zero}
	total := decimal.Zero
	for i := 0; i < 3; i++ {
		a, err := inv.CreditAmounts(vo.CreditReturn, 1, d("1"), d("100"), decimal.Zero, done, 2)
		if err != nil {
			t.Fatalf("return %d: %v", i+1, err)
		}
		total = total.Add(a.Net)
		done = Credited{Returned: done.Returned.Add(d("1")), Net: done.Net.Add(a.Net)}
	}
	if !total.Equal(d("290")) {
		t.Fatalf("returned net = %s, want 290", total)
	}
}
