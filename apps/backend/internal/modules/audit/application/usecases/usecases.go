// Package usecases คือ business operation ของ audit — อ่านประวัติการเปลี่ยนแปลง (การบันทึกทำโดย trigger ในทรานแซกชันของการเขียน)
package usecases

import (
	"context"

	"apexis/backend/internal/modules/audit/application/dto"
	"apexis/backend/internal/modules/audit/application/ports"
	"apexis/backend/internal/modules/audit/application/ports/repositories"
	ds "apexis/backend/internal/modules/audit/domain/services"
	vo "apexis/backend/internal/modules/audit/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

type Deps struct {
	Auth    ports.Authorizer
	Members ports.Members
	Logs    repositories.LogRepository
}

type UseCases struct {
	Events *EventUseCases
}

func New(d Deps) *UseCases { return &UseCases{Events: &EventUseCases{d: d}} }

type EventUseCases struct{ d Deps }

// List — หัวเหตุการณ์ 1 query (แบ่งหน้า) + แถวของเหตุการณ์ในหน้า 1 query + ชื่อผู้ใช้ 1 query
// (แยก query เพราะต้องแบ่งหน้าตามเหตุการณ์ ไม่ใช่ตามแถว — เหตุการณ์หนึ่งมีได้หลายแถว)
func (uc *EventUseCases) List(ctx context.Context, a dto.Actor, f dto.EventFilter) (listing.Result[dto.Event], error) {
	out := listing.Result[dto.Event]{Page: f.Page, Items: []dto.Event{}}
	if err := uc.d.Auth.Authorize(ctx, a.UserID, a.CompanyID, vo.PermLogRead); err != nil {
		return out, err
	}
	heads, total, err := uc.d.Logs.Events(ctx, a.CompanyID, f)
	if err != nil || len(heads) == 0 {
		out.Total = total
		return out, err
	}
	keys := make([]dto.EventKey, len(heads))
	for i, h := range heads {
		keys[i] = h.EventKey
	}
	rows, err := uc.d.Logs.Rows(ctx, a.CompanyID, keys)
	if err != nil {
		return out, err
	}
	byEvent := map[dto.EventKey][]ds.Row{}
	for _, r := range rows {
		byEvent[r.EventKey] = append(byEvent[r.EventKey], r.Row)
	}
	var users []vo.UserID
	seen := map[vo.UserID]bool{}
	for _, h := range heads {
		if h.UserID != nil && !seen[*h.UserID] {
			seen[*h.UserID] = true
			users = append(users, *h.UserID)
		}
	}
	names := map[vo.UserID]string{}
	if len(users) > 0 {
		if names, err = uc.d.Members.Names(ctx, a.CompanyID, users); err != nil {
			return out, err
		}
	}
	for _, h := range heads {
		m := ds.Merge(h.EntityType, byEvent[h.EventKey])
		ev := dto.Event{EventHead: h, Changes: m.Changes, Lines: m.Lines}
		ev.Action = m.Action
		if h.UserID != nil {
			ev.User = &dto.UserRef{ID: vo.IDString(*h.UserID), Name: names[*h.UserID]}
		}
		out.Items = append(out.Items, ev)
	}
	out.Total = total
	return out, nil
}
