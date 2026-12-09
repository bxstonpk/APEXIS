// Package responses คือรูปแบบ JSON ของ audit
package responses

import (
	"encoding/json"
	"time"

	"apexis/backend/internal/modules/audit/application/dto"
	ds "apexis/backend/internal/modules/audit/domain/services"
	vo "apexis/backend/internal/modules/audit/domain/value_objects"
)

type UserRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// FieldChange: before / after เป็นค่า JSON ตามที่เก็บในฐานข้อมูล (ข้อความ / ตัวเลข / true-false / null)
type FieldChange struct {
	Field  string          `json:"field"`
	Before json.RawMessage `json:"before"`
	After  json.RawMessage `json:"after"`
}

type LineChange struct {
	Table   string        `json:"table"`
	Key     string        `json:"key"`
	Action  string        `json:"action"`
	Changes []FieldChange `json:"changes"`
}

type Event struct {
	At         time.Time     `json:"at"`
	User       *UserRef      `json:"user"`
	Module     string        `json:"module"`
	EntityType string        `json:"entity_type"`
	EntityID   string        `json:"entity_id"`
	Label      string        `json:"label"`
	Action     string        `json:"action"`
	Changes    []FieldChange `json:"changes"`
	Lines      []LineChange  `json:"lines"`
}

func fields(in []ds.FieldChange) []FieldChange {
	out := make([]FieldChange, len(in))
	for i, c := range in {
		out[i] = FieldChange{Field: c.Field, Before: c.Before, After: c.After}
	}
	return out
}

func FromEvent(e dto.Event) Event {
	out := Event{At: e.At, Module: e.Module, EntityType: e.EntityType, EntityID: vo.IDString(e.EntityID), Label: e.Label,
		Action: string(e.Action), Changes: fields(e.Changes), Lines: make([]LineChange, len(e.Lines))}
	if e.User != nil {
		out.User = &UserRef{ID: e.User.ID, Name: e.User.Name}
	}
	for i, l := range e.Lines {
		out.Lines[i] = LineChange{Table: l.Table, Key: l.Key, Action: string(l.Action), Changes: fields(l.Changes)}
	}
	return out
}
