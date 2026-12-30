package tickets

import (
	"bytes"
	"crypto/hpke"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/internal/check"
	"github.com/popcan-app/contracts/internal/suite"
	"github.com/popcan-app/contracts/sign"
)

const (
	pathIDs       = "/v2/ids/"
	pathTickets   = "/tickets"
	PatternLetter = "POST " + pathIDs + "{id}" + pathTickets
	PatternBox    = "GET " + pathIDs + "{id}" + pathTickets

	letterInfo = "popcan-letter-v1"
	boxInfo    = "popcan-box-v1"
)

func Path(popID string) string { return pathIDs + popID + pathTickets }

type request struct {
	V      int    `json:"v"`
	Suite  string `json:"suite"`
	Key    string `json:"key"`
	Sealed []byte `json:"sealed"`
}

func Seal(key bundle.TicketKey, popID string, l Letter) ([]byte, error) {
	canonicalID, err := id.Canonical(popID)
	if err != nil {
		return nil, ErrWrongID
	}
	if key.Suite != Suite {
		return nil, ErrKey
	}
	plain, err := l.encode()
	if err != nil {
		return nil, err
	}
	keyID := KeyID(key.Public)
	sealed, err := sealTo(key.Public, info(letterInfo, canonicalID, keyID), plain, letterStep)
	if err != nil {
		return nil, err
	}
	return bundle.Marshal(request{V: Version, Suite: Suite, Key: keyID, Sealed: sealed})
}

func Check(body []byte) error {
	_, err := decodeRequest(body)
	return err
}

func Open(privs []hpke.PrivateKey, method, target string, h http.Header, body []byte, now time.Time) (popID string, sentAt time.Time, l Letter, err error) {
	popID, err = sign.VerifyStoredAs(method, target, h, sign.ContextTicketSend, body)
	if err != nil {
		return "", time.Time{}, Letter{}, err
	}
	if sentAt, err = own(method, http.MethodPost, target, popID, h); err != nil {
		return "", time.Time{}, Letter{}, err
	}
	if sentAt.After(now.Add(sign.Window)) {
		return "", time.Time{}, Letter{}, ErrAhead
	}
	r, err := decodeRequest(body)
	if err != nil {
		return "", time.Time{}, Letter{}, err
	}
	for _, priv := range privs {
		if !usable(priv) || KeyID(priv.PublicKey().Bytes()) != r.Key {
			continue
		}
		plain, err := suite.Open(priv, info(letterInfo, popID, r.Key), r.Sealed)
		if err != nil {
			return "", time.Time{}, Letter{}, ErrSealed
		}
		if l, err = decodeLetter(plain); err != nil {
			return "", time.Time{}, Letter{}, err
		}
		return popID, sentAt, l, nil
	}
	return "", time.Time{}, Letter{}, ErrKey
}

func SignLetter(r *http.Request, s sign.Signer, body []byte, now time.Time) error {
	if err := Check(body); err != nil {
		return err
	}
	return signOwn(r, s, http.MethodPost, sign.ContextTicketSend, body, now)
}

func VerifyLetter(r *http.Request, body []byte, now time.Time, window time.Duration) (string, error) {
	return verify(r, http.MethodPost, sign.ContextTicketSend, body, now, window)
}

func SignRead(r *http.Request, s sign.Signer, now time.Time) error {
	return signOwn(r, s, http.MethodGet, sign.ContextTicketRead, nil, now)
}

func signOwn(r *http.Request, s sign.Signer, method, context string, body []byte, now time.Time) error {
	signer, err := id.Canonical(s.ID())
	if err != nil {
		return ErrWrongID
	}
	if !names(r.Method, method, sign.RequestTarget(r), signer) {
		return ErrRequest
	}
	return sign.SignRequestAs(r, s, context, body, now)
}

func VerifyRead(r *http.Request, now time.Time, window time.Duration) (string, error) {
	return verify(r, http.MethodGet, sign.ContextTicketRead, nil, now, window)
}

func verify(r *http.Request, method, context string, body []byte, now time.Time, window time.Duration) (string, error) {
	signer, err := sign.VerifyRequestAs(r, context, body, now, window)
	if err != nil {
		return "", err
	}
	if _, err := own(r.Method, method, sign.RequestTarget(r), signer, r.Header); err != nil {
		return "", err
	}
	return signer, nil
}

func names(method, wantMethod, target, signer string) bool {
	rest, isID := strings.CutPrefix(target, pathIDs)
	named, isTickets := strings.CutSuffix(rest, pathTickets)
	want, err := id.Canonical(named)
	return method == wantMethod && isID && isTickets && err == nil && want == signer
}

func own(method, wantMethod, target, signer string, h http.Header) (time.Time, error) {
	if !names(method, wantMethod, target, signer) {
		return time.Time{}, sign.ErrSignature
	}
	at, err := sign.SentAt(h)
	if err != nil {
		return time.Time{}, err
	}
	if !check.Time(at) || sign.FormatSentAt(at) != h.Get(sign.HeaderSentAt) {
		return time.Time{}, sign.ErrClock
	}
	return at.UTC(), nil
}

func decodeRequest(body []byte) (request, error) {
	if len(body) > MaxRequest {
		return request{}, ErrTooLarge
	}
	var r request
	if err := json.Unmarshal(body, &r); err != nil {
		return request{}, ErrRequest
	}
	again, err := bundle.Marshal(r)
	if err != nil || !bytes.Equal(again, body) {
		return request{}, ErrRequest
	}
	size := len(r.Sealed) - suite.Overhead
	if r.V != Version || r.Suite != Suite || !keyIDOK(r.Key) || size < letterStep || size > MaxLetter || size%letterStep != 0 {
		return request{}, ErrRequest
	}
	return r, nil
}

func keyIDOK(s string) bool {
	if len(s) != keyIDLength {
		return false
	}
	for i := range len(s) {
		if (s[i] < '0' || s[i] > '9') && (s[i] < 'a' || s[i] > 'f') {
			return false
		}
	}
	return true
}

func info(parts ...string) []byte { return []byte(strings.Join(parts, "\n")) }

func revisionText(revision int64) string { return strconv.FormatInt(revision, 10) }
