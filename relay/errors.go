package relay

import "errors"

var (
	ErrInvalid       = errors.New("relay: invalid argument")
	ErrTooLarge      = errors.New("relay: input too large")
	ErrMalformed     = errors.New("relay: malformed input")
	ErrVersion       = errors.New("relay: unknown version")
	ErrKey           = errors.New("relay: invalid key")
	ErrSignature     = errors.New("relay: bad signature")
	ErrLifetime      = errors.New("relay: invalid lifetime")
	ErrExpired       = errors.New("relay: expired")
	ErrNotYetValid   = errors.New("relay: not yet valid")
	ErrUnknownIssuer = errors.New("relay: unknown issuer")
	ErrIssuer        = errors.New("relay: issuer not valid at this time")
	ErrDuplicate     = errors.New("relay: duplicate issuer")
	ErrClock         = errors.New("relay: request time outside the allowed window")
	ErrSubject       = errors.New("relay: ticket names another endpoint")
)
