// Package services คือ adapter ไปยัง identity (สิทธิ์ / ชื่อผู้ใช้) ผ่าน public API เท่านั้น
package services

import (
	"context"

	"github.com/google/uuid"

	"apexis/backend/internal/modules/audit/application/ports"
	domain "apexis/backend/internal/modules/audit/domain/errors"
	vo "apexis/backend/internal/modules/audit/domain/value_objects"
)

type IdentityAccess interface {
	Authorize(ctx context.Context, userID, companyID uuid.UUID, permission string) (bool, error)
	MemberNames(ctx context.Context, companyID uuid.UUID, userIDs []uuid.UUID) (map[uuid.UUID]string, error)
}

var (
	_ ports.Authorizer = (*Identity)(nil)
	_ ports.Members    = (*Identity)(nil)
)

type Identity struct{ identity IdentityAccess }

func NewIdentity(identity IdentityAccess) *Identity { return &Identity{identity: identity} }

func (a *Identity) Authorize(ctx context.Context, userID vo.UserID, companyID vo.CompanyID, perm vo.Permission) error {
	ok, err := a.identity.Authorize(ctx, uuid.UUID(userID), uuid.UUID(companyID), perm.String())
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrForbidden
	}
	return nil
}

func (a *Identity) Names(ctx context.Context, companyID vo.CompanyID, ids []vo.UserID) (map[vo.UserID]string, error) {
	in := make([]uuid.UUID, len(ids))
	for i, id := range ids {
		in[i] = uuid.UUID(id)
	}
	found, err := a.identity.MemberNames(ctx, uuid.UUID(companyID), in)
	out := make(map[vo.UserID]string, len(found))
	for id, n := range found {
		out[vo.UserID(id)] = n
	}
	return out, err
}
