// Package errors คือ error ของ audit
package errors

import "errors"

var (
	ErrInvalidID    = errors.New("invalid id")
	ErrInvalidQuery = errors.New("invalid query parameter")
	ErrForbidden    = errors.New("forbidden")
)
