package sign

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"time"

	"github.com/popcan-app/contracts/id"
)

const (
	MergeVersion = 1
	MaxMerge     = 1 << 10
	maxNonce     = 128
	minNonce     = 16
)

type Merge struct {
	V     int       `json:"v"`
	From  string    `json:"from"`
	Into  string    `json:"into"`
	At    time.Time `json:"at"`
	Nonce string    `json:"nonce"`
}

type mergeKeys struct {
	from, into ed25519.PublicKey
}

func DecodeMerge(body []byte) (Merge, error) {
	m, _, err := decodeMerge(body)
	return m, err
}

func decodeMerge(body []byte) (Merge, mergeKeys, error) {
	var m Merge
	if len(body) > MaxMerge {
		return Merge{}, mergeKeys{}, ErrMerge
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil || dec.More() {
		return Merge{}, mergeKeys{}, ErrMerge
	}
	if m.V != MergeVersion || m.At.IsZero() || len(m.Nonce) < minNonce || len(m.Nonce) > maxNonce || !nonceChars(m.Nonce) {
		return Merge{}, mergeKeys{}, ErrMerge
	}
	from, err := id.DecodeID(m.From)
	if err != nil {
		return Merge{}, mergeKeys{}, ErrMerge
	}
	into, err := id.DecodeID(m.Into)
	if err != nil || from.Equal(into) {
		return Merge{}, mergeKeys{}, ErrMerge
	}
	m.From, _ = id.EncodeID(from)
	m.Into, _ = id.EncodeID(into)
	return m, mergeKeys{from: from, into: into}, nil
}

func nonceChars(s string) bool {
	for i := range len(s) {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

func SignMerge(r *http.Request, from, into Signer, body []byte, now time.Time) {
	sentAt := FormatSentAt(now)
	msg := Message(r.Method, RequestTarget(r), sentAt, body)
	r.Header.Set(HeaderID, from.ID())
	r.Header.Set(HeaderSentAt, sentAt)
	r.Header.Set(HeaderSignatureFrom, EncodeSignature(from.Sign(ContextMerge, msg)))
	r.Header.Set(HeaderSignatureInto, EncodeSignature(into.Sign(ContextMerge, msg)))
}

func VerifyMerge(r *http.Request, body []byte, now time.Time, window time.Duration) (Merge, error) {
	if err := checkClock(r.Header, now, window); err != nil {
		return Merge{}, err
	}
	return VerifyStoredMerge(r.Method, RequestTarget(r), r.Header, body)
}

func VerifyStoredMerge(method, target string, h http.Header, body []byte) (Merge, error) {
	sentAt := h.Get(HeaderSentAt)
	if h.Get(HeaderID) == "" || sentAt == "" {
		return Merge{}, ErrUnsigned
	}
	if _, err := parseSentAt(sentAt); err != nil {
		return Merge{}, err
	}
	m, keys, err := decodeMerge(body)
	if err != nil {
		return Merge{}, err
	}
	sender, err := id.DecodeID(h.Get(HeaderID))
	if err != nil || !sender.Equal(keys.from) {
		return Merge{}, ErrSignature
	}
	msg := Message(method, target, sentAt, body)
	if err := verifyHeader(h, HeaderSignatureFrom, keys.from, ContextMerge, msg); err != nil {
		return Merge{}, err
	}
	if err := verifyHeader(h, HeaderSignatureInto, keys.into, ContextMerge, msg); err != nil {
		return Merge{}, err
	}
	return m, nil
}
