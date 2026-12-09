package gormpersistence

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/assets/domain/entities"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
	"apexis/backend/internal/modules/assets/infrastructure/persistence/gorm/models"
)

// DateUTC: column DATE อ่านกลับมาเป็นเที่ยงคืน UTC
func DateUTC(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func OptDate(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	d := DateUTC(*t)
	return &d
}

func toUUID[T ~[16]byte](id *T) *uuid.UUID {
	if id == nil {
		return nil
	}
	u := uuid.UUID(*id)
	return &u
}

func fromUUID[T ~[16]byte](id *uuid.UUID) *T {
	if id == nil {
		return nil
	}
	v := T(*id)
	return &v
}

func SettingsToModel(companyID vo.CompanyID, s entities.Settings) models.SettingsModel {
	return models.SettingsModel{CompanyID: uuid.UUID(companyID), JournalID: toUUID(s.JournalID), DisposalAccountID: toUUID(s.DisposalAccountID)}
}

func SettingsToEntity(m models.SettingsModel) entities.Settings {
	return entities.Settings{JournalID: fromUUID[vo.JournalID](m.JournalID), DisposalAccountID: fromUUID[vo.AccountID](m.DisposalAccountID)}
}

func CategoryToModel(c *entities.Category) models.CategoryModel {
	return models.CategoryModel{ID: uuid.UUID(c.ID), CompanyID: uuid.UUID(c.CompanyID), Code: c.Data.Code, Name: c.Data.Name,
		CostAccountID: uuid.UUID(c.Data.CostAccountID), Depreciable: c.Data.Depreciable, AccumAccountID: toUUID(c.Data.AccumAccountID),
		ExpenseAccountID: toUUID(c.Data.ExpenseAccountID), LifeMonths: c.Data.LifeMonths, Status: string(c.Data.Status)}
}

func CategoryToEntity(m models.CategoryModel) *entities.Category {
	return &entities.Category{ID: vo.CategoryID(m.ID), CompanyID: vo.CompanyID(m.CompanyID), Data: entities.CategoryData{
		Code: m.Code, Name: m.Name, CostAccountID: vo.AccountID(m.CostAccountID), Depreciable: m.Depreciable,
		AccumAccountID: fromUUID[vo.AccountID](m.AccumAccountID), ExpenseAccountID: fromUUID[vo.AccountID](m.ExpenseAccountID),
		LifeMonths: m.LifeMonths, Status: vo.Status(m.Status)}}
}

func AssetToModel(a *entities.Asset) models.AssetModel {
	m := models.AssetModel{ID: uuid.UUID(a.ID), CompanyID: uuid.UUID(a.CompanyID), AssetNo: a.AssetNo, Name: a.Data.Name,
		CategoryID: uuid.UUID(a.Data.CategoryID), AcquiredOn: a.Data.AcquiredOn, InServiceOn: a.Data.InServiceOn, Cost: a.Data.Cost,
		Salvage: a.Data.Salvage, LifeMonths: a.Data.LifeMonths, Depreciable: a.Depreciable, CostAccountID: uuid.UUID(a.Accounts.Cost),
		AccumAccountID: toUUID(a.Accounts.Accum), ExpenseAccountID: toUUID(a.Accounts.Expense), DepartmentID: toUUID(a.Data.DepartmentID),
		Location: a.Data.Location, Note: a.Data.Note, SourceKind: string(a.Source.Kind), SourceEntryID: toUUID(a.Source.EntryID),
		SourceLineNo: a.Source.LineNo, SourceEntryNo: a.Source.EntryNo, OpeningAsOf: a.Source.OpeningAsOf,
		OpeningAccumulated: a.Source.OpeningAccumulated, Accumulated: a.Accumulated, Status: string(a.Status), CreatedBy: uuid.UUID(a.CreatedBy),
		DisposalDepreciation: decimal.Zero, DisposalBookValue: decimal.Zero}
	if d := a.Disposal; d != nil {
		date, entry := d.Date, uuid.UUID(d.EntryID)
		m.DisposalKind, m.DisposalDate, m.DisposalReference, m.DisposalNote = string(d.Kind), &date, d.Reference, d.Note
		m.DisposalDepreciation, m.DisposalBookValue, m.DisposalEntryID, m.DisposalEntryNo = d.Depreciation, d.BookValue, &entry, d.EntryNo
	}
	return m
}

func AssetToEntity(m models.AssetModel) *entities.Asset {
	a := &entities.Asset{ID: vo.AssetID(m.ID), CompanyID: vo.CompanyID(m.CompanyID), AssetNo: m.AssetNo,
		Data: entities.AssetData{Name: m.Name, CategoryID: vo.CategoryID(m.CategoryID), AcquiredOn: DateUTC(m.AcquiredOn),
			InServiceOn: DateUTC(m.InServiceOn), Cost: m.Cost, Salvage: m.Salvage, LifeMonths: m.LifeMonths,
			DepartmentID: fromUUID[vo.DepartmentID](m.DepartmentID), Location: m.Location, Note: m.Note},
		Source: entities.Source{Kind: vo.SourceKind(m.SourceKind), EntryID: fromUUID[vo.EntryID](m.SourceEntryID), LineNo: m.SourceLineNo,
			EntryNo: m.SourceEntryNo, OpeningAsOf: OptDate(m.OpeningAsOf), OpeningAccumulated: m.OpeningAccumulated},
		Accounts: entities.Accounts{Cost: vo.AccountID(m.CostAccountID), Accum: fromUUID[vo.AccountID](m.AccumAccountID),
			Expense: fromUUID[vo.AccountID](m.ExpenseAccountID)},
		Depreciable: m.Depreciable, Accumulated: m.Accumulated, Status: vo.AssetStatus(m.Status), CreatedBy: vo.UserID(m.CreatedBy)}
	if m.DisposalDate != nil && m.DisposalEntryID != nil {
		a.Disposal = &entities.Disposal{Kind: vo.DisposalKind(m.DisposalKind), Date: DateUTC(*m.DisposalDate), Reference: m.DisposalReference,
			Note: m.DisposalNote, Depreciation: m.DisposalDepreciation, BookValue: m.DisposalBookValue,
			EntryID: vo.EntryID(*m.DisposalEntryID), EntryNo: m.DisposalEntryNo}
	}
	return a
}

func TransferToModel(companyID vo.CompanyID, t entities.Transfer) models.TransferModel {
	return models.TransferModel{ID: uuid.Must(uuid.NewV7()), CompanyID: uuid.UUID(companyID), AssetID: uuid.UUID(t.AssetID),
		TransferDate: t.Date, FromDepartmentID: toUUID(t.FromDepartmentID), ToDepartmentID: toUUID(t.ToDepartmentID),
		FromLocation: t.FromLocation, ToLocation: t.ToLocation, Note: t.Note, CreatedBy: uuid.UUID(t.CreatedBy)}
}

func RunToModel(r *entities.Run) models.RunModel {
	m := models.RunModel{ID: uuid.UUID(r.ID), CompanyID: uuid.UUID(r.CompanyID), DocumentNo: r.DocumentNo, Year: r.Year, Month: r.Month,
		RunDate: r.Date, Total: r.Total, Status: string(r.Status), EntryID: uuid.UUID(r.EntryID), EntryNo: r.EntryNo,
		CreatedBy: uuid.UUID(r.CreatedBy), CancelledAt: r.CancelledAt}
	m.Lines = make([]models.RunLineModel, len(r.Lines))
	for i, l := range r.Lines {
		m.Lines[i] = models.RunLineModel{RunID: m.ID, AssetID: uuid.UUID(l.AssetID), Amount: l.Amount, ExpenseAccountID: uuid.UUID(l.ExpenseAccountID),
			AccumAccountID: uuid.UUID(l.AccumAccountID), DepartmentID: toUUID(l.DepartmentID)}
	}
	return m
}

func RunToEntity(m models.RunModel) *entities.Run {
	r := &entities.Run{ID: vo.RunID(m.ID), CompanyID: vo.CompanyID(m.CompanyID), DocumentNo: m.DocumentNo, Year: m.Year, Month: m.Month,
		Date: DateUTC(m.RunDate), Total: m.Total, Status: vo.RunStatus(m.Status), EntryID: vo.EntryID(m.EntryID), EntryNo: m.EntryNo,
		CreatedBy: vo.UserID(m.CreatedBy), CancelledAt: m.CancelledAt}
	r.Lines = make([]entities.RunLine, len(m.Lines))
	for i, l := range m.Lines {
		r.Lines[i] = entities.RunLine{AssetID: vo.AssetID(l.AssetID), Amount: l.Amount, ExpenseAccountID: vo.AccountID(l.ExpenseAccountID),
			AccumAccountID: vo.AccountID(l.AccumAccountID), DepartmentID: fromUUID[vo.DepartmentID](l.DepartmentID)}
	}
	return r
}
