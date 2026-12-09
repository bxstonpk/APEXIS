package entities

import (
	"errors"
	"testing"

	"github.com/shopspring/decimal"

	domain "apexis/backend/internal/modules/purchasing/domain/errors"
	"apexis/backend/internal/modules/purchasing/domain/services"
	vo "apexis/backend/internal/modules/purchasing/domain/value_objects"
)

func newDeposit(t *testing.T, sup vo.SupplierID, base string) *Invoice {
	t.Helper()
	terms := services.VatTerms{Registered: true, Rate: d("7")}
	dep, err := NewInvoice(InvoiceState{Kind: vo.KindDeposit, SupplierID: sup, SupplierInvoiceNo: "DP-1", InvoiceDate: day, Date: day,
		Vat: terms, Totals: services.LineAmounts(d("1"), d(base), terms, 2)}, 0)
	if err != nil {
		t.Fatal(err)
	}
	return dep
}

func TestDepositJournalAndUndueVat(t *testing.T) {
	sup := vo.NewID[vo.SupplierID]()
	dep := newDeposit(t, sup, "300")
	if dep.State().TaxInvoiceReceived || dep.VatAccountKey() != "undue_input_vat_account_id" {
		t.Fatalf("deposit without tax invoice should be undue: %s", dep.VatAccountKey())
	}
	eq(t, "undue", dep.RemainingUndueVat(), "21")
	depAcc, vat, ap := vo.NewID[vo.AccountID](), vo.NewID[vo.AccountID](), vo.NewID[vo.AccountID]()
	got := map[vo.AccountID]decimal.Decimal{}
	for _, l := range dep.Journal(vo.AccountID{}, vat, ap, depAcc) {
		got[l.AccountID] = got[l.AccountID].Add(l.Debit).Sub(l.Credit)
	}
	eq(t, "deposit", got[depAcc], "300")
	eq(t, "vat", got[vat], "21")
	eq(t, "ap", got[ap], "-321")
	if _, err := NewInvoice(InvoiceState{Kind: vo.KindDeposit, SupplierInvoiceNo: "X", InvoiceDate: day, Date: day, Totals: services.ZeroAmounts()}, 0); !errors.Is(err, domain.ErrInvalidAmount) {
		t.Fatalf("zero deposit: %v", err)
	}
}

func TestDepositApplyRules(t *testing.T) {
	sup := vo.NewID[vo.SupplierID]()
	dep := newDeposit(t, sup, "300")
	if _, err := dep.ApplyDeposit(sup, d("100"), 2); !errors.Is(err, domain.ErrDepositNotPaid) {
		t.Fatalf("unpaid: %v", err)
	}
	if err := dep.Pay(sup, d("321")); err != nil {
		t.Fatal(err)
	}
	if _, err := dep.ApplyDeposit(vo.NewID[vo.SupplierID](), d("100"), 2); !errors.Is(err, domain.ErrDepositNotUsable) {
		t.Fatalf("other supplier: %v", err)
	}
	v1, err := dep.ApplyDeposit(sup, d("100"), 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dep.ApplyDeposit(sup, d("201"), 2); !errors.Is(err, domain.ErrDepositOverApplied) {
		t.Fatalf("over apply: %v", err)
	}
	v2, _ := dep.ApplyDeposit(sup, d("200"), 2)
	eq(t, "vat", v1.Add(v2), "21")
	eq(t, "remaining", dep.DepositRemaining(), "0")
	if err := dep.Cancel(user, day); !errors.Is(err, domain.ErrInvoicePaid) {
		t.Fatalf("cancel paid deposit: %v", err)
	}
	dep.Unpay(d("321"))
	if err := dep.Cancel(user, day); !errors.Is(err, domain.ErrDepositApplied) {
		t.Fatalf("cancel applied deposit: %v", err)
	}
}

// ซื้อบริการ 1,000 + VAT 70 หักมัดจำ 300 (VAT 21): Dr ค่าใช้จ่าย 1,000 + Dr ภาษีซื้อยังไม่ถึงกำหนด 49 / Cr มัดจำ 300 / Cr เจ้าหนี้ 749
func TestInvoiceWithDeposit(t *testing.T) {
	sup := vo.NewID[vo.SupplierID]()
	terms := services.VatTerms{Registered: true, Rate: d("7")}
	expense, vat, ap, depAcc := vo.NewID[vo.AccountID](), vo.NewID[vo.AccountID](), vo.NewID[vo.AccountID](), vo.NewID[vo.AccountID]()
	use := DepositUse{DepositID: vo.NewID[vo.InvoiceID](), Amount: d("300"), Vat: d("21")}
	inv, err := NewInvoice(InvoiceState{Kind: vo.KindService, SupplierID: sup, SupplierInvoiceNo: "S-1", InvoiceDate: day, Date: day, Vat: terms,
		Deposits: []DepositUse{use},
		Lines: []InvoiceLine{{OrderLineNo: 1, ItemID: item, Quantity: d("1"), UnitPrice: d("1000"),
			Amounts: services.LineAmounts(d("1"), d("1000"), terms, 2), Cleared: decimal.Zero, VarianceAccountID: &expense}}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "paid", inv.State().Paid, "321")
	eq(t, "outstanding", inv.Outstanding(), "749")
	eq(t, "undue vat", inv.RemainingUndueVat(), "49")
	eq(t, "undue base", inv.RemainingUndueBase(), "700")
	got := map[vo.AccountID]decimal.Decimal{}
	debit, credit := decimal.Zero, decimal.Zero
	for _, l := range inv.Journal(vo.AccountID{}, vat, ap, depAcc) {
		got[l.AccountID] = got[l.AccountID].Add(l.Debit).Sub(l.Credit)
		debit, credit = debit.Add(l.Debit), credit.Add(l.Credit)
	}
	eq(t, "balanced", debit.Sub(credit), "0")
	eq(t, "expense", got[expense], "1000")
	eq(t, "vat", got[vat], "49")
	eq(t, "deposit", got[depAcc], "-300")
	eq(t, "ap", got[ap], "-749")
	if err := inv.Pay(sup, d("749")); err != nil {
		t.Fatal(err)
	}
	if err := inv.Cancel(user, day); !errors.Is(err, domain.ErrInvoicePaid) {
		t.Fatalf("cancel paid: %v", err)
	}
	inv.Unpay(d("749"))
	if err := inv.Cancel(user, day); err != nil {
		t.Fatalf("cancel with only deposits deducted: %v", err)
	}
	if _, err := NewInvoice(InvoiceState{Kind: vo.KindService, SupplierInvoiceNo: "S-2", InvoiceDate: day, Date: day, Vat: terms,
		Deposits: []DepositUse{{Amount: d("2000"), Vat: d("140")}},
		Lines:    []InvoiceLine{{Amounts: services.LineAmounts(d("1"), d("1000"), terms, 2)}}}, 0); !errors.Is(err, domain.ErrDepositExceedsAmount) {
		t.Fatalf("deposit over amount: %v", err)
	}
}
