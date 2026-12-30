package bundle

import "errors"

var (
	ErrTooLarge  = errors.New("bundle: document too large")
	ErrEnvelope  = errors.New("bundle: malformed envelope")
	ErrCanonical = errors.New("bundle: payload is not canonical JSON")
	ErrPayload   = errors.New("bundle: payload is not JSON with unique keys")
	ErrCert      = errors.New("bundle: certificate not signed by the root key")
	ErrPurpose   = errors.New("bundle: certificate has another purpose")
	ErrExpired   = errors.New("bundle: certificate is not valid at this time")
	ErrSignature = errors.New("bundle: bad signature")
	ErrKind      = errors.New("bundle: envelope holds another kind of document")
	ErrKey       = errors.New("bundle: signing key does not match the certificate")
	ErrWrongID   = errors.New("bundle: state belongs to another ID")
	ErrInvalid   = errors.New("bundle: document is invalid")
)

type FieldError struct {
	Field string
}

func (e *FieldError) Error() string        { return "bundle: invalid field " + e.Field }
func (e *FieldError) Is(target error) bool { return target == ErrInvalid }

func invalid(field string) error { return &FieldError{Field: field} }
