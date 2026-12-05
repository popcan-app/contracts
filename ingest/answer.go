package ingest

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/popcan-app/contracts/id"
)

type ErrorKind string

const (
	KindSignature   ErrorKind = "signature"
	KindClock       ErrorKind = "clock"
	KindMerged      ErrorKind = "merged"
	KindDeleted     ErrorKind = "deleted"
	KindTooLarge    ErrorKind = "too_large"
	KindShape       ErrorKind = "shape"
	KindRateLimited ErrorKind = "rate_limited"
	KindUnavailable ErrorKind = "unavailable"

	MaxAnswer     = 8 << 10
	MaxRetryAfter = 7 * 24 * 60 * 60
)

func (k ErrorKind) Status() int {
	switch k {
	case KindSignature, KindClock:
		return http.StatusUnauthorized
	case KindMerged:
		return http.StatusConflict
	case KindDeleted:
		return http.StatusGone
	case KindTooLarge:
		return http.StatusRequestEntityTooLarge
	case KindShape:
		return http.StatusUnprocessableEntity
	case KindRateLimited:
		return http.StatusTooManyRequests
	case KindUnavailable:
		return http.StatusServiceUnavailable
	}
	return 0
}

type Accepted struct {
	ServerTime time.Time `json:"serverTime"`
	Accepted   bool      `json:"accepted"`
	Dropped    []string  `json:"dropped,omitempty"`
}

type ErrorResponse struct {
	ServerTime time.Time `json:"serverTime"`
	Error      ErrorKind `json:"error"`
	Into       string    `json:"into,omitempty"`
	RetryAfter int       `json:"retryAfter,omitempty"`
	Dropped    []string  `json:"dropped,omitempty"`
}

type Answer struct {
	Status     int
	ServerTime time.Time
	Accepted   bool
	Error      ErrorKind
	Into       string
	RetryAfter time.Duration
	Dropped    []string
}

func DecodeAnswer(status int, body []byte) (Answer, error) {
	if len(body) > MaxAnswer {
		return Answer{}, ErrAnswer
	}
	if status == http.StatusAccepted {
		var a Accepted
		if err := strict(body, &a); err != nil || !a.Accepted || len(a.Dropped) > maxDropped {
			return Answer{}, ErrAnswer
		}
		return Answer{Status: status, ServerTime: a.ServerTime, Accepted: true, Dropped: a.Dropped}, nil
	}
	var e ErrorResponse
	if err := strict(body, &e); err != nil || e.Error.Status() != status || len(e.Dropped) > maxDropped {
		return Answer{}, ErrAnswer
	}
	if e.RetryAfter < 0 || e.RetryAfter > MaxRetryAfter {
		return Answer{}, ErrAnswer
	}
	if (e.Error == KindMerged) != (e.Into != "") {
		return Answer{}, ErrAnswer
	}
	if e.Into != "" {
		into, err := id.Canonical(e.Into)
		if err != nil {
			return Answer{}, ErrAnswer
		}
		e.Into = into
	}
	return Answer{
		Status:     status,
		ServerTime: e.ServerTime,
		Error:      e.Error,
		Into:       e.Into,
		RetryAfter: time.Duration(e.RetryAfter) * time.Second,
		Dropped:    e.Dropped,
	}, nil
}

func strict(body []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return ErrAnswer
	}
	return nil
}
