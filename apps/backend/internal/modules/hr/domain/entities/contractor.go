// Package entities คือ entity / กฎธุรกิจของ hr
package entities

import (
	"fmt"
	"time"

	"github.com/shopspring/decimal"

	domain "apexis/backend/internal/modules/hr/domain/errors"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
)

// DefaultWhtRate คืออัตราภาษีหัก ณ ที่จ่ายที่ใช้ประมาณการเมื่อไม่ระบุ (ค่าจ้างทำของ / รับเหมาแรงงาน 3%)
var DefaultWhtRate = decimal.NewFromInt(3)

// BankAccount คือบัญชีธนาคารสำหรับโอนค่าจ้าง (ไม่บังคับ)
type BankAccount struct {
	BankName    string
	AccountNo   string
	AccountName string
}

type ContractorData struct {
	Code     string
	Name     string
	TaxType  vo.TaxType
	TaxID    string // ว่างได้ — ไม่มี = การเงินหักภาษี ณ ที่จ่ายไม่ได้
	BranchNo string // นิติบุคคลเท่านั้น (ค่าเริ่มต้น 00000)
	Address  string
	Phone    string
	Bank     BankAccount
	WhtRate  vo.Money // อัตราภาษีหัก ณ ที่จ่าย (%) ที่ใช้ประมาณการในใบสรุปค่าแรง
	Note     string
	Status   vo.Status
}

type ContractorState struct {
	ID        vo.ContractorID
	CompanyID vo.CompanyID
	ContractorData
}

// Contractor คือผู้รับเหมารายคน (หรือนิติบุคคลที่รับเหมาแรงงาน)
type Contractor struct{ s ContractorState }

func NewContractor(companyID vo.CompanyID, d ContractorData) (*Contractor, error) {
	n, err := normalizeContractor(d)
	if err != nil {
		return nil, err
	}
	return &Contractor{s: ContractorState{ID: vo.NewID[vo.ContractorID](), CompanyID: companyID, ContractorData: n}}, nil
}

func RehydrateContractor(s ContractorState) *Contractor { return &Contractor{s: s} }

func (c *Contractor) ID() vo.ContractorID    { return c.s.ID }
func (c *Contractor) State() ContractorState { return c.s }

func (c *Contractor) Update(d ContractorData) error {
	n, err := normalizeContractor(d)
	if err != nil {
		return err
	}
	c.s.ContractorData = n
	return nil
}

func normalizeContractor(d ContractorData) (ContractorData, error) {
	var err error
	if d.Code, err = vo.NewCode(d.Code); err != nil {
		return d, err
	}
	if d.Name, err = vo.NewName(d.Name, 200); err != nil {
		return d, err
	}
	if _, err = vo.ParseTaxType(string(d.TaxType)); err != nil {
		return d, err
	}
	if d.TaxID, err = vo.OptionalTaxID(d.TaxID); err != nil {
		return d, err
	}
	if d.TaxType == vo.TaxJuristic {
		if d.BranchNo == "" {
			d.BranchNo = "00000"
		}
		if d.BranchNo, err = vo.BranchNo(d.BranchNo); err != nil {
			return d, err
		}
	} else {
		d.BranchNo = ""
	}
	texts := []struct {
		p   *string
		max int
	}{{&d.Address, 500}, {&d.Phone, 50}, {&d.Bank.BankName, 100}, {&d.Bank.AccountNo, 50}, {&d.Bank.AccountName, 200}, {&d.Note, 500}}
	for _, t := range texts {
		if *t.p, err = vo.OptionalText(*t.p, t.max); err != nil {
			return d, err
		}
	}
	if d.WhtRate.IsNegative() || d.WhtRate.GreaterThan(vo.Hundred) || !vo.FitsCompany(d.WhtRate, 2) {
		return d, domain.ErrInvalidWhtRate
	}
	if d.Status == "" {
		d.Status = vo.StatusActive
	}
	if _, err = vo.ParseStatus(string(d.Status)); err != nil {
		return d, err
	}
	return d, nil
}

// ---------- อัตราค่าจ้าง ----------

type RateData struct {
	ProjectSiteID *vo.ProjectSiteID // nil = อัตราทั่วไป
	EffectiveFrom time.Time
	DailyRate     vo.Money
	OtHourlyRate  vo.Money
	Note          string
}

type RateState struct {
	ID           vo.RateID
	CompanyID    vo.CompanyID
	ContractorID vo.ContractorID
	RateData
}

// Rate คืออัตราค่าจ้างที่เริ่มใช้ตั้งแต่วันที่ — อัตราของวันทำงานเลือกด้วย services.ResolveRate
type Rate struct{ s RateState }

func NewRate(companyID vo.CompanyID, contractorID vo.ContractorID, d RateData, amountDecimals int) (*Rate, error) {
	n, err := normalizeRate(d, amountDecimals)
	if err != nil {
		return nil, err
	}
	return &Rate{s: RateState{ID: vo.NewID[vo.RateID](), CompanyID: companyID, ContractorID: contractorID, RateData: n}}, nil
}

func RehydrateRate(s RateState) *Rate { return &Rate{s: s} }

func (r *Rate) ID() vo.RateID    { return r.s.ID }
func (r *Rate) State() RateState { return r.s }
func (r *Rate) Update(d RateData, amountDecimals int) error {
	n, err := normalizeRate(d, amountDecimals)
	if err != nil {
		return err
	}
	r.s.RateData = n
	return nil
}

func normalizeRate(d RateData, dec int) (RateData, error) {
	var err error
	if !vo.IsDateOnly(d.EffectiveFrom) {
		return d, domain.ErrInvalidDate
	}
	if !d.DailyRate.IsPositive() || !vo.FitsCompany(d.DailyRate, dec) {
		return d, fmt.Errorf("%w: daily_rate must be positive with at most %d decimal places", domain.ErrInvalidAmount, dec)
	}
	if d.OtHourlyRate.IsNegative() || !vo.FitsCompany(d.OtHourlyRate, dec) {
		return d, fmt.Errorf("%w: ot_hourly_rate must be zero or positive with at most %d decimal places", domain.ErrInvalidAmount, dec)
	}
	if d.Note, err = vo.OptionalText(d.Note, 300); err != nil {
		return d, err
	}
	return d, nil
}
