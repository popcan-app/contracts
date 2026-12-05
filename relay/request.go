package relay

import (
	"crypto/ed25519"
	"time"
)

const (
	requestBody = 1 + 32 + timeSize
	requestSize = requestBody + sigSize
)

type Request struct {
	EndpointID EndpointID
	Time       time.Time
}

func SignRequest(key ed25519.PrivateKey, now time.Time) (string, error) {
	pub, err := checkPrivate(key)
	if err != nil {
		return "", err
	}
	t, ok := wholeSecond(now.Truncate(time.Second))
	if !ok {
		return "", ErrInvalid
	}
	body := make([]byte, 0, requestSize)
	body = append(body, Version)
	body = append(body, pub...)
	body = putTime(body, t)
	return seal(key, ContextRequest, body), nil
}

func VerifyRequest(req string, now time.Time, window time.Duration) (Request, error) {
	if window <= 0 || window > MaxSkew {
		return Request{}, ErrInvalid
	}
	raw, err := decodeText(req, requestSize)
	if err != nil {
		return Request{}, err
	}
	var r Request
	copy(r.EndpointID[:], raw[1:33])
	if err := verifySig(r.EndpointID[:], ContextRequest, raw); err != nil {
		return Request{}, err
	}
	t, ok := getTime(raw[33:requestBody])
	if !ok {
		return Request{}, ErrMalformed
	}
	if d := now.Sub(t); d > window || d < -window {
		return Request{}, ErrClock
	}
	r.Time = t
	return r, nil
}
