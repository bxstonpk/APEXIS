package gormpersistence

import (
	"github.com/google/uuid"

	"apexis/backend/internal/modules/inventory/domain/entities"
	vo "apexis/backend/internal/modules/inventory/domain/value_objects"
	"apexis/backend/internal/modules/inventory/infrastructure/persistence/gorm/models"
)

func CountToModel(c *entities.Count) models.CountModel {
	s := c.State()
	m := models.CountModel{
		ID: uuid.UUID(s.ID), CompanyID: uuid.UUID(s.CompanyID), CountDate: s.Data.Date, WarehouseID: uuid.UUID(s.Data.WarehouseID),
		Description: s.Data.Description, Status: string(s.Status), CreatedBy: uuid.UUID(s.CreatedBy),
		Lines: make([]models.CountLineModel, len(s.Data.Lines)),
	}
	if cf := s.Confirmation; cf != nil {
		no, by, at := cf.CountNo, uuid.UUID(cf.By), cf.At
		m.CountNo, m.ConfirmedBy, m.ConfirmedAt = &no, &by, &at
		if cf.AdjustmentID != nil {
			id := uuid.UUID(*cf.AdjustmentID)
			m.AdjustmentID = &id
		}
	}
	if x := s.Cancellation; x != nil {
		by, at := uuid.UUID(x.By), x.At
		m.CancelledBy, m.CancelledAt = &by, &at
	}
	for i, l := range s.Data.Lines {
		m.Lines[i] = models.CountLineModel{
			CountID: m.ID, ItemID: uuid.UUID(l.ItemID), SystemQuantity: l.SystemQuantity,
			CountedQuantity: l.CountedQuantity, UnitCost: l.UnitCost, Note: l.Note,
		}
	}
	return m
}

func CountToEntity(m models.CountModel) *entities.Count {
	s := entities.CountState{
		ID: vo.CountID(m.ID), CompanyID: vo.CompanyID(m.CompanyID), Status: vo.CountStatus(m.Status), CreatedBy: vo.UserID(m.CreatedBy),
		Data: entities.CountData{
			WarehouseID: vo.WarehouseID(m.WarehouseID), Date: DateUTC(m.CountDate), Description: m.Description,
			Lines: make([]entities.CountLine, len(m.Lines)),
		},
	}
	if m.CountNo != nil && m.ConfirmedBy != nil && m.ConfirmedAt != nil {
		cf := &entities.CountConfirmation{CountNo: *m.CountNo, By: vo.UserID(*m.ConfirmedBy), At: *m.ConfirmedAt}
		if m.AdjustmentID != nil {
			id := vo.DocumentID(*m.AdjustmentID)
			cf.AdjustmentID = &id
		}
		s.Confirmation = cf
	}
	if m.CancelledBy != nil && m.CancelledAt != nil {
		s.Cancellation = &entities.Cancellation{By: vo.UserID(*m.CancelledBy), At: *m.CancelledAt}
	}
	for i, l := range m.Lines {
		s.Data.Lines[i] = entities.CountLine{
			ItemID: vo.ItemID(l.ItemID), SystemQuantity: l.SystemQuantity, CountedQuantity: l.CountedQuantity, UnitCost: l.UnitCost, Note: l.Note,
		}
	}
	return entities.RehydrateCount(s)
}
