package dns

import "errors"

var (
	ErrInvalid   = errors.New("dns: invalid argument")
	ErrTooLarge  = errors.New("dns: input too large")
	ErrMalformed = errors.New("dns: malformed input")
	ErrVersion   = errors.New("dns: unknown version")
	ErrKey       = errors.New("dns: invalid key")
	ErrSignature = errors.New("dns: bad signature")
	ErrName      = errors.New("dns: invalid name")
	ErrReserved  = errors.New("dns: reserved name")
	ErrMode      = errors.New("dns: records not allowed in this mode")
	ErrAddress   = errors.New("dns: address not public unicast")
	ErrTXT       = errors.New("dns: invalid TXT value")
	ErrClock     = errors.New("dns: time outside the allowed window")
	ErrReplay    = errors.New("dns: sequence number not newer")
)
