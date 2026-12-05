package paytoken

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/sign"
)

const (
	aud   = "pay.example.test"
	nonce = "Zm9vYmFyYmF6cXV4MTIz"
)

var now = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

func ident(t testing.TB, phrase string) *id.Identity {
	t.Helper()
	i, err := id.FromMnemonic(phrase)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func owner(t testing.TB) *id.Identity {
	return ident(t, "ozone drill grab fiber curtain grace pudding thank cruise elder eight picnic")
}

func issue(t testing.TB, scope []string, at time.Time, ttl time.Duration) string {
	t.Helper()
	tok, err := Issue(owner(t), aud, scope, at, ttl, nonce)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func forge(t *testing.T, signer *id.Identity, context string, claims any) string {
	t.Helper()
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(signer.Sign(context, payload))
}

func claims(t *testing.T) Token {
	return Token{V: 1, Aud: aud, ID: owner(t).ID(), Scope: []string{ScopeHistory}, Iat: now, Exp: now.Add(5 * time.Minute), Nonce: nonce}
}

func TestVector(t *testing.T) {
	tok := issue(t, []string{ScopeHistory, ScopeCancel}, now.Add(300*time.Millisecond), 10*time.Minute)
	head, _, _ := strings.Cut(tok, ".")
	payload, _ := base64.RawURLEncoding.DecodeString(head)
	want := `{"v":1,"aud":"pay.example.test","id":"` + owner(t).ID() + `","scope":["history","cancel"],"iat":"2026-12-05T10:00:00Z","exp":"2026-12-05T10:10:00Z","nonce":"` + nonce + `"}`
	if string(payload) != want {
		t.Fatalf("payload = %s", payload)
	}
	if issue(t, []string{ScopeHistory, ScopeCancel}, now, 10*time.Minute) != tok {
		t.Fatal("issuing is not deterministic")
	}
}

func TestVerify(t *testing.T) {
	stranger := ident(t, "zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo wrong")
	good := issue(t, []string{ScopeHistory, ScopeCheckout}, now, 10*time.Minute)
	pubOwner := owner(t).PublicKey()
	old, _ := id.EncodeBech32m("old", pubOwner)
	tests := []struct {
		name   string
		token  func() string
		aud    string
		at     time.Time
		maxTTL time.Duration
		err    error
	}{
		{"valid", func() string { return good }, aud, now.Add(time.Minute), MaxTTL, nil},
		{"valid at issue", func() string { return good }, aud, now, MaxTTL, nil},
		{"valid with skew", func() string { return good }, aud, now.Add(-Skew), MaxTTL, nil},
		{"expired", func() string { return good }, aud, now.Add(10 * time.Minute), MaxTTL, ErrExpired},
		{"issued in the future", func() string { return good }, aud, now.Add(-Skew - time.Second), MaxTTL, ErrNotYet},
		{"wrong audience", func() string { return good }, "pay.example.org", now, MaxTTL, ErrAudience},
		{"ttl above verifier's max", func() string { return good }, aud, now, 5 * time.Minute, ErrTTL},
		{"verifier max above 10m is capped", func() string {
			c := claims(t)
			c.Exp = now.Add(time.Hour)
			return forge(t, owner(t), sign.ContextPay, c)
		}, aud, now, 24 * time.Hour, ErrTTL},
		{"unknown scope", func() string {
			c := claims(t)
			c.Scope = []string{"refund"}
			return forge(t, owner(t), sign.ContextPay, c)
		}, aud, now, MaxTTL, ErrScope},
		{"duplicate scope", func() string {
			c := claims(t)
			c.Scope = []string{ScopeCancel, ScopeCancel}
			return forge(t, owner(t), sign.ContextPay, c)
		}, aud, now, MaxTTL, ErrScope},
		{"no scope", func() string {
			c := claims(t)
			c.Scope = nil
			return forge(t, owner(t), sign.ContextPay, c)
		}, aud, now, MaxTTL, ErrScope},
		{"short nonce", func() string {
			c := claims(t)
			c.Nonce = "abc"
			return forge(t, owner(t), sign.ContextPay, c)
		}, aud, now, MaxTTL, ErrNonce},
		{"exp before iat", func() string {
			c := claims(t)
			c.Exp = now.Add(-time.Minute)
			return forge(t, owner(t), sign.ContextPay, c)
		}, aud, now, MaxTTL, ErrTTL},
		{"signed by a stranger for the owner's id", func() string { return forge(t, stranger, sign.ContextPay, claims(t)) }, aud, now, MaxTTL, ErrSignature},
		{"batch signature replayed as token", func() string { return forge(t, owner(t), sign.ContextIngest, claims(t)) }, aud, now, MaxTTL, ErrSignature},
		{"merge signature replayed as token", func() string { return forge(t, owner(t), sign.ContextMerge, claims(t)) }, aud, now, MaxTTL, ErrSignature},
		{"signed request replayed as token", func() string {
			body, _ := json.Marshal(claims(t))
			r := httptest.NewRequest(http.MethodPost, "/v2/batches", nil)
			sign.SignRequest(r, owner(t), body, now)
			sig, _ := sign.DecodeSignature(r.Header.Get(sign.HeaderSignature))
			return base64.RawURLEncoding.EncodeToString(body) + "." + base64.RawURLEncoding.EncodeToString(sig)
		}, aud, now, MaxTTL, ErrSignature},
		{"tampered scope", func() string {
			head, tail, _ := strings.Cut(good, ".")
			payload, _ := base64.RawURLEncoding.DecodeString(head)
			payload = []byte(strings.Replace(string(payload), `"checkout"`, `"cancel"`, 1))
			return base64.RawURLEncoding.EncodeToString(payload) + "." + tail
		}, aud, now, MaxTTL, ErrSignature},
		{"unknown claim", func() string {
			return forge(t, owner(t), sign.ContextPay, map[string]any{
				"v": 1, "aud": aud, "id": owner(t).ID(), "scope": []string{ScopeHistory},
				"iat": now, "exp": now.Add(time.Minute), "nonce": nonce, "admin": true,
			})
		}, aud, now, MaxTTL, ErrMalformed},
		{"version 2", func() string {
			c := claims(t)
			c.V = 2
			return forge(t, owner(t), sign.ContextPay, c)
		}, aud, now, MaxTTL, ErrMalformed},
		{"bad id", func() string {
			c := claims(t)
			c.ID = "pop1nope"
			return forge(t, owner(t), sign.ContextPay, c)
		}, aud, now, MaxTTL, ErrSignature},
		{"small-order id with a forged signature", func() string {
			weak := make([]byte, 32)
			weak[0] = 1
			c := claims(t)
			c.ID, _ = id.EncodeBech32m(id.HRP, weak)
			payload, _ := json.Marshal(c)
			forged := append(bytes.Clone(weak), make([]byte, 32)...)
			return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(forged)
		}, aud, now, MaxTTL, ErrSignature},
		{"id with another prefix", func() string {
			c := claims(t)
			c.ID = old
			return forge(t, owner(t), sign.ContextPay, c)
		}, aud, now, MaxTTL, ErrSignature},
		{"oversized", func() string { return strings.Repeat("a", MaxToken+1) }, aud, now, MaxTTL, ErrTooLarge},
		{"no dot", func() string { return strings.ReplaceAll(good, ".", "") }, aud, now, MaxTTL, ErrMalformed},
		{"two dots", func() string { return good + ".x" }, aud, now, MaxTTL, ErrMalformed},
		{"padded base64", func() string {
			head, tail, _ := strings.Cut(good, ".")
			return head + "." + tail + "=="
		}, aud, now, MaxTTL, ErrMalformed},
		{"truncated signature", func() string { return good[:len(good)-10] }, aud, now, MaxTTL, ErrSignature},
		{"empty", func() string { return "" }, aud, now, MaxTTL, ErrMalformed},
		{"payload not json", func() string { return "bm90IGpzb24." + strings.Split(good, ".")[1] }, aud, now, MaxTTL, ErrMalformed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Verify(tt.token(), tt.aud, tt.at, tt.maxTTL)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if err == nil && got.ID != owner(t).ID() {
				t.Fatalf("id = %s", got.ID)
			}
		})
	}
}

func TestIssue(t *testing.T) {
	tests := []struct {
		name  string
		aud   string
		scope []string
		ttl   time.Duration
		nonce string
		err   error
	}{
		{"valid", aud, []string{ScopeCancel}, MaxTTL, nonce, nil},
		{"ttl too long", aud, []string{ScopeCancel}, MaxTTL + time.Second, nonce, ErrTTL},
		{"zero ttl", aud, []string{ScopeCancel}, 0, nonce, ErrTTL},
		{"sub-second ttl", aud, []string{ScopeCancel}, 500 * time.Millisecond, nonce, ErrTTL},
		{"no audience", "", []string{ScopeCancel}, MaxTTL, nonce, ErrAudience},
		{"audience with path", "pay.example.test/x", []string{ScopeCancel}, MaxTTL, nonce, ErrAudience},
		{"unknown scope", aud, []string{"admin"}, MaxTTL, nonce, ErrScope},
		{"nonce with spaces", aud, []string{ScopeCancel}, MaxTTL, "a nonce with spaces!", ErrNonce},
		{"nonce too long", aud, []string{ScopeCancel}, MaxTTL, strings.Repeat("n", 65), ErrNonce},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tok, err := Issue(owner(t), tt.aud, tt.scope, now, tt.ttl, tt.nonce)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if err == nil {
				got, err := Verify(tok, tt.aud, now, MaxTTL)
				if err != nil || !got.Has(tt.scope[0]) || got.Has(ScopeHistory) {
					t.Fatalf("round trip = %+v, %v", got, err)
				}
			}
		})
	}
}

func FuzzVerify(f *testing.F) {
	f.Add(issue(f, []string{ScopeHistory}, now, MaxTTL))
	f.Add(issue(f, []string{ScopeHistory, ScopeCancel, ScopeCheckout}, now, time.Minute))
	f.Add("")
	f.Add("e30.AA")
	f.Fuzz(func(t *testing.T, token string) {
		got, err := Verify(token, aud, now, MaxTTL)
		if err != nil {
			return
		}
		if got.Aud != aud || got.Exp.Sub(got.Iat) > MaxTTL || !now.Before(got.Exp) || len(got.Scope) == 0 {
			t.Fatalf("accepted %+v", got)
		}
	})
}
