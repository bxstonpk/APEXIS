// Package valueobjects คือค่าของ audit log (ประวัติการเปลี่ยนแปลงข้อมูล)
package valueobjects

import (
	"fmt"

	"github.com/google/uuid"

	domain "apexis/backend/internal/modules/audit/domain/errors"
)

type (
	CompanyID uuid.UUID
	UserID    uuid.UUID
	EntityID  uuid.UUID
)

type anyID interface{ ~[16]byte }

func ParseID[T anyID](s string) (T, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		var zero T
		return zero, fmt.Errorf("%w: %s", domain.ErrInvalidID, s)
	}
	return T(id), nil
}

func IDString[T anyID](id T) string { return uuid.UUID(id).String() }

// Action คือชนิดการเปลี่ยนแปลง — status = เปลี่ยนสถานะ (เช่น ร่าง -> ผ่านรายการ / ยกเลิก), delete รวมการลบแบบ soft delete
type Action string

const (
	ActionCreate Action = "create"
	ActionUpdate Action = "update"
	ActionStatus Action = "status"
	ActionDelete Action = "delete"
)

func ParseAction(s string) (Action, error) {
	switch a := Action(s); a {
	case ActionCreate, ActionUpdate, ActionStatus, ActionDelete:
		return a, nil
	}
	return "", fmt.Errorf("%w: action %s", domain.ErrInvalidQuery, s)
}

// Rank: เหตุการณ์หนึ่ง (ทรานแซกชันเดียวกัน, รายการเดียวกัน) มีหลายแถว — ชนิดของเหตุการณ์ = แถวหลักที่ rank ต่ำสุด
func (a Action) Rank() int {
	switch a {
	case ActionDelete:
		return 1
	case ActionCreate:
		return 2
	case ActionStatus:
		return 3
	}
	return 4
}

// Permission ของ audit
type Permission string

const PermLogRead Permission = "audit.log:read"

func (p Permission) String() string { return string(p) }

var AllPermissions = []Permission{PermLogRead}
