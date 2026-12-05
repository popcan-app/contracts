package sign

import "errors"

var (
	ErrContext   = errors.New("sign: unknown signing context")
	ErrKey       = errors.New("sign: invalid key")
	ErrUnsigned  = errors.New("sign: request is not signed")
	ErrSignature = errors.New("sign: bad signature")
	ErrClock     = errors.New("sign: Popcan-Sent-At is outside the allowed window")
	ErrID        = errors.New("sign: invalid Popcan ID")
	ErrMerge     = errors.New("sign: invalid merge document")
)
