package paytoken

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/sign"
)

const (
	Version  = 1
	MaxTTL   = 10 * time.Minute
	MaxToken = 2 << 10
	Skew     = time.Minute

	ScopeHistory  = "history"
	ScopeCancel   = "cancel"
	ScopeCheckout = "checkout"

	minNonce = 16
	maxNonce = 64
	maxAud   = 253
)

var (
	ErrTooLarge  = errors.New("paytoken: token too large")
	ErrMalformed = errors.New("paytoken: malformed token")
	ErrSignature = errors.New("paytoken: bad signature")
	ErrAudience  = errors.New("paytoken: token is for another audience")
	ErrScope     = errors.New("paytoken: unknown or missing scope")
	ErrExpired   = errors.New("paytoken: token expired")
	ErrNotYet    = errors.New("paytoken: token issued in the future")
	ErrTTL       = errors.New("paytoken: token lives too long")
	ErrNonce     = errors.New("paytoken: invalid nonce")
)

func Scopes() []string { return []string{ScopeHistory, ScopeCancel, ScopeCheckout} }

type Token struct {
	V     int       `json:"v"`
	Aud   string    `json:"aud"`
	ID    string    `json:"id"`
	Scope []string  `json:"scope"`
	Iat   time.Time `json:"iat"`
	Exp   time.Time `json:"exp"`
	Nonce string    `json:"nonce"`
}

func Issue(s sign.Signer, aud string, scope []string, now time.Time, ttl time.Duration, nonce string) (string, error) {
	if ttl < time.Second || ttl > MaxTTL || ttl%time.Second != 0 {
		return "", ErrTTL
	}
	iat := now.UTC().Truncate(time.Second)
	t := Token{V: Version, Aud: aud, ID: s.ID(), Scope: scope, Iat: iat, Exp: iat.Add(ttl), Nonce: nonce}
	if err := t.validate(); err != nil {
		return "", err
	}
	payload, err := json.Marshal(t)
	if err != nil {
		return "", ErrMalformed
	}
	sig := s.Sign(sign.ContextPay, payload)
	out := base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(sig)
	if len(out) > MaxToken {
		return "", ErrTooLarge
	}
	return out, nil
}

func Verify(token, wantAud string, now time.Time, maxTTL time.Duration) (Token, error) {
	if len(token) > MaxToken {
		return Token{}, ErrTooLarge
	}
	head, tail, ok := strings.Cut(token, ".")
	if !ok || strings.Contains(tail, ".") {
		return Token{}, ErrMalformed
	}
	payload, err := base64.RawURLEncoding.Strict().DecodeString(head)
	if err != nil {
		return Token{}, ErrMalformed
	}
	sig, err := base64.RawURLEncoding.Strict().DecodeString(tail)
	if err != nil {
		return Token{}, ErrMalformed
	}
	var t Token
	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&t); err != nil {
		return Token{}, ErrMalformed
	}
	if _, err := dec.Token(); err != io.EOF {
		return Token{}, ErrMalformed
	}
	if t.V != Version {
		return Token{}, ErrMalformed
	}
	if err := sign.VerifyID(t.ID, sign.ContextPay, payload, sig); err != nil {
		return Token{}, ErrSignature
	}
	if err := t.validate(); err != nil {
		return Token{}, err
	}
	if t.Aud != wantAud {
		return Token{}, ErrAudience
	}
	if maxTTL <= 0 || maxTTL > MaxTTL {
		maxTTL = MaxTTL
	}
	switch {
	case t.Exp.Sub(t.Iat) > maxTTL:
		return Token{}, ErrTTL
	case t.Iat.After(now.Add(Skew)):
		return Token{}, ErrNotYet
	case !now.Before(t.Exp):
		return Token{}, ErrExpired
	}
	t.ID, _ = id.Canonical(t.ID)
	return t, nil
}

func (t Token) Has(scope string) bool { return slices.Contains(t.Scope, scope) }

func (t Token) validate() error {
	switch {
	case t.V != Version:
		return ErrMalformed
	case t.Aud == "" || len(t.Aud) > maxAud || !hostChars(t.Aud):
		return ErrAudience
	case len(t.Scope) == 0 || len(t.Scope) > len(Scopes()):
		return ErrScope
	case len(t.Nonce) < minNonce || len(t.Nonce) > maxNonce || !nonceChars(t.Nonce):
		return ErrNonce
	case t.Iat.IsZero() || !t.Exp.After(t.Iat):
		return ErrTTL
	}
	if _, err := id.DecodeID(t.ID); err != nil {
		return ErrMalformed
	}
	for i, s := range t.Scope {
		if !slices.Contains(Scopes(), s) || slices.Contains(t.Scope[:i], s) {
			return ErrScope
		}
	}
	return nil
}

func hostChars(s string) bool {
	for i := range len(s) {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '.' && c != '-' && c != ':' {
			return false
		}
	}
	return true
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
