package join

import "errors"

var (
	ErrToken        = errors.New("join: malformed sync token")
	ErrHint         = errors.New("join: invalid address hint")
	ErrTTL          = errors.New("join: token lifetime out of range")
	ErrExpired      = errors.New("join: token expired")
	ErrUnknownToken = errors.New("join: token is not live")
	ErrAttempts     = errors.New("join: too many attempts for this token")
	ErrUsed         = errors.New("join: token already used")
	ErrBusy         = errors.New("join: another join is in progress for this token")
	ErrSecret       = errors.New("join: a token is written only by EncodeToken")
	ErrFull         = errors.New("join: too many live tokens")
	ErrFrame        = errors.New("join: invalid frame length")
	ErrIncomplete   = errors.New("join: frame incomplete")
	ErrTooLarge     = errors.New("join: message too large")
	ErrMessage      = errors.New("join: malformed message")
	ErrVersion      = errors.New("join: unknown message version")
	ErrType         = errors.New("join: unknown message type")
	ErrOrder        = errors.New("join: message out of order")
	ErrName         = errors.New("join: invalid display name")
	ErrEpoch        = errors.New("join: invalid roster epoch")
	ErrReason       = errors.New("join: unknown reject reason")
	ErrProof        = errors.New("join: bad token proof")
	ErrCommit       = errors.New("join: nonce does not match its commitment")
	ErrSignature    = errors.New("join: bad accept signature")
	ErrKey          = errors.New("join: invalid endpoint key")
	ErrPeer         = errors.New("join: authenticated peer is not the token's server")
	ErrRandom       = errors.New("join: randomness unavailable")
	ErrRejected     = errors.New("join: rejected")
)

type RejectError struct {
	Reason Reason
}

func (e *RejectError) Error() string { return "join: rejected: " + string(e.Reason) }

func (e *RejectError) Is(target error) bool { return target == ErrRejected }
