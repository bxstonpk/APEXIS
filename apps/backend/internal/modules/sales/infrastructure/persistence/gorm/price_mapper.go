package gormpersistence

import (
	"github.com/google/uuid"

	"apexis/backend/internal/modules/sales/domain/entities"
	vo "apexis/backend/internal/modules/sales/domain/value_objects"
	"apexis/backend/internal/modules/sales/infrastructure/persistence/gorm/models"
)

// ---------- กลุ่มราคา / ราคาขาย ----------

func PriceGroupToModel(g *entities.PriceGroup) models.PriceGroupModel {
	d := g.Data()
	return models.PriceGroupModel{ID: uuid.UUID(g.ID()), CompanyID: uuid.UUID(g.CompanyID()), Code: d.Code, Name: d.Name, Status: string(d.Status)}
}

func PriceGroupToEntity(m models.PriceGroupModel) *entities.PriceGroup {
	return entities.RehydratePriceGroup(vo.PriceGroupID(m.ID), vo.CompanyID(m.CompanyID),
		entities.PriceGroupData{Code: m.Code, Name: m.Name, Status: vo.Status(m.Status)})
}

func PriceToModel(p *entities.Price) models.PriceModel {
	d := p.Data()
	return models.PriceModel{
		ID: uuid.UUID(p.ID()), CompanyID: uuid.UUID(p.CompanyID()), ItemID: uuid.UUID(d.ItemID), GroupID: OptUUID(d.GroupID),
		CustomerID: OptUUID(d.CustomerID), UnitPrice: d.UnitPrice, PriceIncludesVat: d.PriceIncludesVat, ValidFrom: d.ValidFrom, ValidTo: d.ValidTo,
	}
}

func PriceToEntity(m models.PriceModel) *entities.Price {
	return entities.RehydratePrice(vo.PriceID(m.ID), vo.CompanyID(m.CompanyID), entities.PriceData{
		ItemID: vo.ItemID(m.ItemID), GroupID: OptID[vo.PriceGroupID](m.GroupID), CustomerID: OptID[vo.CustomerID](m.CustomerID),
		UnitPrice: m.UnitPrice, PriceIncludesVat: m.PriceIncludesVat, ValidFrom: DateUTC(m.ValidFrom), ValidTo: optDate(m.ValidTo),
	})
}
