package ingest

import "errors"

var (
	ErrTooLarge = errors.New("ingest: body too large")
	ErrEncoding = errors.New("ingest: unsupported or corrupt content encoding")
	ErrShape    = errors.New("ingest: batch does not match the v2 shape")
	ErrDate     = errors.New("ingest: a day is outside the accepted range")
	ErrAnswer   = errors.New("ingest: malformed edge answer")
)

type ShapeError struct {
	Field string
}

func (e *ShapeError) Error() string        { return "ingest: invalid field " + e.Field }
func (e *ShapeError) Is(target error) bool { return target == ErrShape }

func shape(field string) error { return &ShapeError{Field: field} }
