package ingest

import (
	"net/http"
	"strings"
	"time"

	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/sign"
)

const (
	pathIDs           = "/v2/ids/"
	statisticsDelete  = "/statistics/delete"
	PatternStatistics = "POST " + pathIDs + "{id}" + statisticsDelete
)

type Erasure struct {
	ID string
	At time.Time
}

func PathStatisticsDelete(popID string) string { return pathIDs + popID + statisticsDelete }

func (e Erasure) Covers(signedAt time.Time) bool { return !signedAt.After(e.At) }

func SignErasure(r *http.Request, s sign.Signer, now time.Time) error {
	return sign.SignRequestAs(r, s, sign.ContextStatisticsDelete, nil, now)
}

func VerifyErasure(r *http.Request, body []byte, now time.Time, window time.Duration) (Erasure, error) {
	signer, err := sign.VerifyRequestAs(r, sign.ContextStatisticsDelete, body, now, window)
	if err != nil {
		return Erasure{}, err
	}
	return erasure(signer, r.Method, sign.RequestTarget(r), r.Header, body)
}

func VerifyStoredErasure(method, target string, h http.Header, body []byte) (Erasure, error) {
	signer, err := sign.VerifyStoredAs(method, target, h, sign.ContextStatisticsDelete, body)
	if err != nil {
		return Erasure{}, err
	}
	return erasure(signer, method, target, h, body)
}

func erasure(signer, method, target string, h http.Header, body []byte) (Erasure, error) {
	rest, isID := strings.CutPrefix(target, pathIDs)
	named, isDelete := strings.CutSuffix(rest, statisticsDelete)
	want, err := id.Canonical(named)
	if method != http.MethodPost || !isID || !isDelete || err != nil || want != signer {
		return Erasure{}, sign.ErrSignature
	}
	if len(body) != 0 {
		return Erasure{}, shape("body")
	}
	at, err := sign.SentAt(h)
	if err != nil {
		return Erasure{}, err
	}
	return Erasure{ID: signer, At: at}, nil
}
