// Package requests แปลง URL query ของ audit เป็น filter ของ use case
package requests

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"

	"apexis/backend/internal/modules/audit/application/dto"
	vo "apexis/backend/internal/modules/audit/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

// ErrValidation ถูก wrap พร้อมรายละเอียดที่ปลอดภัยต่อการแสดงให้ client (HTTP 400)
var ErrValidation = errors.New("validation failed")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrValidation}, args...)...)
}

var name = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,79}$`)

// GET /audit-events?module=&entity_type=&entity_id=&user_id=&action=&from=&to=&q=&page=&page_size=
func ParseEventFilter(v url.Values) (dto.EventFilter, error) {
	var f dto.EventFilter
	var err error
	for key, dst := range map[string]*string{"module": &f.Module, "entity_type": &f.EntityType} {
		if raw := v.Get(key); raw != "" {
			if !name.MatchString(raw) {
				return f, invalid("%s is invalid", key)
			}
			*dst = raw
		}
	}
	if f.EntityID, err = optionalID[vo.EntityID](v, "entity_id"); err != nil {
		return f, err
	}
	if f.UserID, err = optionalID[vo.UserID](v, "user_id"); err != nil {
		return f, err
	}
	if f.Action, err = listing.ParseOptional(v, "action", vo.ParseAction); err != nil {
		return f, err
	}
	if f.From, f.To, err = listing.ParseDateRange(v, "from", "to"); err != nil {
		return f, err
	}
	if f.Search, err = listing.ParseSearch(v); err != nil {
		return f, err
	}
	f.Page, err = listing.ParsePage(v)
	return f, err
}

func optionalID[T ~[16]byte](v url.Values, key string) (*T, error) {
	raw := v.Get(key)
	if raw == "" {
		return nil, nil
	}
	id, err := vo.ParseID[T](raw)
	if err != nil {
		return nil, invalid("%s must be a UUID", key)
	}
	return &id, nil
}
