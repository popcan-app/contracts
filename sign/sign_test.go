package sign

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/popcan-app/contracts/id"
)

const (
	phraseA = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	phraseB = "legal winner thank year wave sausage worth useful legal winner thank yellow"
	nonce   = "n0nce-n0nce-n0nce"
)

var now = time.Date(2026, 12, 5, 10, 15, 0, 0, time.UTC)

func ident(t testing.TB, phrase string) *id.Identity {
	t.Helper()
	i, err := id.FromMnemonic(phrase)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func fixedKey(seed string) ed25519.PrivateKey {
	s := sha256.Sum256([]byte(seed))
	return ed25519.NewKeyFromSeed(s[:])
}

func TestContextsArePrefixFree(t *testing.T) {
	all := Contexts()
	for i, a := range all {
		if a == "" || strings.ContainsAny(a, "\n\r ") {
			t.Fatalf("context %q is empty or holds a separator", a)
		}
		for j, b := range all {
			if i != j && strings.HasPrefix(b, a) {
				t.Fatalf("context %q is a prefix of %q", a, b)
			}
		}
	}
}

func TestWithdrawnContextsStayUnknown(t *testing.T) {
	for _, c := range []string{"popcan-dns-v1", "popcan-dns-probe-v1", "popcan-dns-registry-v1"} {
		if _, err := Sign(fixedKey("sign test"), c, nil); !errors.Is(err, ErrContext) {
			t.Fatalf("%s: %v", c, err)
		}
	}
}

func TestCrossContextFails(t *testing.T) {
	key := fixedKey("sign test")
	pub, _ := key.Public().(ed25519.PublicKey)
	msg := []byte("the same bytes")
	for _, signed := range Contexts() {
		sig, err := Sign(key, signed, msg)
		if err != nil {
			t.Fatal(err)
		}
		for _, checked := range Contexts() {
			err := Verify(pub, checked, msg, sig)
			if signed == checked && err != nil {
				t.Fatalf("%s: %v", signed, err)
			}
			if signed != checked && !errors.Is(err, ErrSignature) {
				t.Fatalf("signed with %s, verified with %s: err = %v", signed, checked, err)
			}
		}
	}
}

func TestSignVerify(t *testing.T) {
	key := fixedKey("sign test")
	pub, _ := key.Public().(ed25519.PublicKey)
	other, _ := fixedKey("other").Public().(ed25519.PublicKey)
	sig, err := Sign(key, ContextPay, []byte("m"))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		pub     ed25519.PublicKey
		context string
		msg     []byte
		sig     []byte
		err     error
	}{
		{"valid", pub, ContextPay, []byte("m"), sig, nil},
		{"unknown context", pub, "popcan-pay", []byte("m"), sig, ErrContext},
		{"other key", other, ContextPay, []byte("m"), sig, ErrSignature},
		{"short key", pub[:5], ContextPay, []byte("m"), sig, ErrSignature},
		{"short signature", pub, ContextPay, []byte("m"), sig[:10], ErrSignature},
		{"other message", pub, ContextPay, []byte("n"), sig, ErrSignature},
		{"message moved into context", pub, ContextPay, []byte("\nm"), sig, ErrSignature},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := Verify(tt.pub, tt.context, tt.msg, tt.sig); !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
		})
	}
	if _, err := Sign(key, "nope", nil); !errors.Is(err, ErrContext) {
		t.Fatalf("unknown context signed: %v", err)
	}
	if _, err := Sign(key[:3], ContextPay, nil); !errors.Is(err, ErrKey) {
		t.Fatalf("short key signed: %v", err)
	}
}

func TestIdentityAndSignAgree(t *testing.T) {
	a := ident(t, phraseA)
	sig := a.Sign(ContextIngest, []byte("x"))
	if err := Verify(a.PublicKey(), ContextIngest, []byte("x"), sig); err != nil {
		t.Fatal(err)
	}
	if err := VerifyID(a.ID(), ContextIngest, []byte("x"), sig); err != nil {
		t.Fatal(err)
	}
	if err := VerifyID("pop1bad", ContextIngest, []byte("x"), sig); !errors.Is(err, ErrID) {
		t.Fatalf("err = %v", err)
	}
}

func TestStringToSign(t *testing.T) {
	tests := []struct {
		method, target, sentAt string
		body                   []byte
		want                   string
	}{
		{
			"post", "/v2/batches", "2026-12-05T10:15:00Z", []byte(`{"v":2}`),
			"popcan-ingest-v2\nPOST\n/v2/batches\n2026-12-05T10:15:00Z\n" + hexSHA(`{"v":2}`),
		},
		{
			"GET", "/v2/bundle?since=3", "2026-12-05T10:15:00Z", nil,
			"popcan-ingest-v2\nGET\n/v2/bundle?since=3\n2026-12-05T10:15:00Z\ne3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		},
	}
	for _, tt := range tests {
		if got := string(StringToSign(ContextIngest, tt.method, tt.target, tt.sentAt, tt.body)); got != tt.want {
			t.Errorf("got %q, want %q", got, tt.want)
		}
	}
}

func hexSHA(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestSignVector(t *testing.T) {
	body := []byte(`{"v":2}`)
	r := httptest.NewRequest(http.MethodPost, "https://edge.example.test/v2/batches", bytes.NewReader(body))
	SignRequest(r, ident(t, phraseA), body, now.Add(400*time.Millisecond))
	want := map[string]string{
		HeaderID:        "pop1l0pu5syp60vms2keyz0c6d2z2d8zhph8n7ed20qaf4anjkj28a9snqs6cv",
		HeaderSentAt:    "2026-12-05T10:15:00Z",
		HeaderSignature: signatureVector,
	}
	for k, v := range want {
		if got := r.Header.Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

const signatureVector = "ed25519=XY2ywZ6HwARBYVtgDXN4srHPLvpvB-GTnVBjIBJRqrhyE8kXepEcCDImqROb6CQCf0f_irAjyVJvsHg1Rk3LBQ"

func TestVerifyRequest(t *testing.T) {
	a, b := ident(t, phraseA), ident(t, phraseB)
	body := []byte(`{"v":2,"seq":1}`)
	signed := func() *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/v2/batches?x=1", nil)
		SignRequest(r, a, body, now)
		return r
	}
	pubA := a.PublicKey()
	oldA, _ := id.EncodeBech32m("old", pubA)
	tests := []struct {
		name   string
		mutate func(*http.Request) []byte
		at     time.Time
		err    error
	}{
		{"valid", nil, now, nil},
		{"valid at the window edge", nil, now.Add(Window), nil},
		{"expired", nil, now.Add(Window + time.Second), ErrClock},
		{"from the future", nil, now.Add(-Window - time.Second), ErrClock},
		{"tampered body", func(*http.Request) []byte { return []byte(`{"v":2,"seq":2}`) }, now, ErrSignature},
		{"truncated body", func(*http.Request) []byte { return body[:5] }, now, ErrSignature},
		{"other method", func(r *http.Request) []byte { r.Method = http.MethodPut; return body }, now, ErrSignature},
		{"other path", func(r *http.Request) []byte { r.URL.Path = "/v2/merges"; return body }, now, ErrSignature},
		{"other query", func(r *http.Request) []byte { r.URL.RawQuery = "x=2"; return body }, now, ErrSignature},
		{"other id", func(r *http.Request) []byte { r.Header.Set(HeaderID, b.ID()); return body }, now, ErrSignature},
		{"no id", func(r *http.Request) []byte { r.Header.Del(HeaderID); return body }, now, ErrUnsigned},
		{"bad id", func(r *http.Request) []byte { r.Header.Set(HeaderID, "pop1zzz"); return body }, now, ErrID},
		{"no signature", func(r *http.Request) []byte { r.Header.Del(HeaderSignature); return body }, now, ErrUnsigned},
		{"no sent-at", func(r *http.Request) []byte { r.Header.Del(HeaderSentAt); return body }, now, ErrUnsigned},
		{"garbage sent-at", func(r *http.Request) []byte { r.Header.Set(HeaderSentAt, "yesterday"); return body }, now, ErrClock},
		{"moved sent-at", func(r *http.Request) []byte {
			r.Header.Set(HeaderSentAt, FormatSentAt(now.Add(time.Second)))
			return body
		}, now, ErrSignature},
		{"wrong scheme", func(r *http.Request) []byte {
			r.Header.Set(HeaderSignature, strings.Replace(r.Header.Get(HeaderSignature), "ed25519=", "rsa=", 1))
			return body
		}, now, ErrSignature},
		{"not base64", func(r *http.Request) []byte { r.Header.Set(HeaderSignature, "ed25519=!!!"); return body }, now, ErrSignature},
		{"giant signature", func(r *http.Request) []byte {
			r.Header.Set(HeaderSignature, "ed25519="+strings.Repeat("A", 10000))
			return body
		}, now, ErrSignature},
		{"signed by b under a's id", func(r *http.Request) []byte {
			SignRequest(r, b, body, now)
			r.Header.Set(HeaderID, a.ID())
			return body
		}, now, ErrSignature},
		{"merge signature replayed", func(r *http.Request) []byte {
			r.Header.Set(HeaderSignature, EncodeSignature(a.Sign(ContextMerge, Message(r.Method, RequestTarget(r), r.Header.Get(HeaderSentAt), body))))
			return body
		}, now, ErrSignature},
		{"small-order id with a forged signature", func(r *http.Request) []byte {
			weak := make([]byte, ed25519.PublicKeySize)
			weak[0] = 1
			weakID, _ := id.EncodeBech32m(id.HRP, weak)
			forged := append(bytes.Clone(weak), make([]byte, 32)...)
			r.Header.Set(HeaderID, weakID)
			r.Header.Set(HeaderSignature, EncodeSignature(forged))
			return body
		}, now, ErrID},
		{"id with another prefix refused", func(r *http.Request) []byte { r.Header.Set(HeaderID, oldA); return body }, now, ErrID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := signed()
			b := body
			if tt.mutate != nil {
				b = tt.mutate(r)
			}
			got, err := VerifyRequest(r, b, tt.at, Window)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if err == nil && got != a.ID() {
				t.Fatalf("id = %s, want the canonical %s", got, a.ID())
			}
		})
	}
}

func TestVerifyRequestWindowCappedAtDefault(t *testing.T) {
	a := ident(t, phraseA)
	r := httptest.NewRequest(http.MethodGet, "/v2/bundle", nil)
	SignRequest(r, a, nil, now)
	if _, err := VerifyRequest(r, nil, now.Add(time.Hour), 24*time.Hour); !errors.Is(err, ErrClock) {
		t.Fatalf("a window above %s was honoured: %v", Window, err)
	}
	if _, err := VerifyRequest(r, nil, now.Add(2*time.Minute), time.Minute); !errors.Is(err, ErrClock) {
		t.Fatalf("a narrower window was ignored: %v", err)
	}
}

func TestVerifyStoredDaysLater(t *testing.T) {
	a := ident(t, phraseA)
	body := []byte(`{"v":2}`)
	r := httptest.NewRequest(http.MethodPost, "/v2/batches", nil)
	SignRequest(r, a, body, now)
	stored := r.Header.Clone()
	got, err := VerifyStored(http.MethodPost, "/v2/batches", stored, body)
	if err != nil || got != a.ID() {
		t.Fatalf("stored = %s, %v", got, err)
	}
	if _, err := VerifyStored(http.MethodPost, "/v2/batches", stored, []byte(`{"v":3}`)); !errors.Is(err, ErrSignature) {
		t.Fatalf("tampered stored body: %v", err)
	}
	if _, err := VerifyStored(http.MethodPost, "/v2/merges", stored, body); !errors.Is(err, ErrSignature) {
		t.Fatalf("stored with another target: %v", err)
	}
}

func mergeBody(t *testing.T, from, into string) []byte {
	t.Helper()
	return []byte(`{"v":1,"from":"` + from + `","into":"` + into + `","at":"2026-12-05T10:15:00Z","nonce":"` + nonce + `"}`)
}

func TestVerifyMerge(t *testing.T) {
	a, b := ident(t, phraseA), ident(t, phraseB)
	c := ident(t, "zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo wrong")
	good := mergeBody(t, a.ID(), b.ID())
	tests := []struct {
		name  string
		body  []byte
		build func(r *http.Request, body []byte)
		at    time.Time
		err   error
	}{
		{"valid", good, func(r *http.Request, body []byte) { SignMerge(r, a, b, body, now) }, now, nil},
		{"expired", good, func(r *http.Request, body []byte) { SignMerge(r, a, b, body, now) }, now.Add(time.Hour), ErrClock},
		{"into signed by stranger", good, func(r *http.Request, body []byte) { SignMerge(r, a, c, body, now) }, now, ErrSignature},
		{"from signed by stranger", good, func(r *http.Request, body []byte) {
			SignMerge(r, c, b, body, now)
			r.Header.Set(HeaderID, a.ID())
		}, now, ErrSignature},
		{"sender is not from", good, func(r *http.Request, body []byte) {
			SignMerge(r, a, b, body, now)
			r.Header.Set(HeaderID, b.ID())
		}, now, ErrSignature},
		{"ingest signatures replayed as merge", good, func(r *http.Request, body []byte) {
			SignRequest(r, a, body, now)
			r.Header.Set(HeaderSignatureFrom, r.Header.Get(HeaderSignature))
			msg := Message(r.Method, RequestTarget(r), r.Header.Get(HeaderSentAt), body)
			r.Header.Set(HeaderSignatureInto, EncodeSignature(b.Sign(ContextIngest, msg)))
		}, now, ErrSignature},
		{"missing into signature", good, func(r *http.Request, body []byte) {
			SignMerge(r, a, b, body, now)
			r.Header.Del(HeaderSignatureInto)
		}, now, ErrUnsigned},
		{"self merge", mergeBody(t, a.ID(), a.ID()), func(r *http.Request, body []byte) { SignMerge(r, a, a, body, now) }, now, ErrMerge},
		{
			"unknown field", []byte(`{"v":1,"from":"` + a.ID() + `","into":"` + b.ID() + `","at":"2026-12-05T10:15:00Z","nonce":"` + nonce + `","x":1}`),
			func(r *http.Request, body []byte) { SignMerge(r, a, b, body, now) }, now, ErrMerge,
		},
		{
			"short nonce", []byte(`{"v":1,"from":"` + a.ID() + `","into":"` + b.ID() + `","at":"2026-12-05T10:15:00Z","nonce":"x"}`),
			func(r *http.Request, body []byte) { SignMerge(r, a, b, body, now) }, now, ErrMerge,
		},
		{
			"version 2", []byte(`{"v":2,"from":"` + a.ID() + `","into":"` + b.ID() + `","at":"2026-12-05T10:15:00Z","nonce":"` + nonce + `"}`),
			func(r *http.Request, body []byte) { SignMerge(r, a, b, body, now) }, now, ErrMerge,
		},
		{
			"trailing data", append(append([]byte{}, good...), []byte(`{}`)...),
			func(r *http.Request, body []byte) { SignMerge(r, a, b, body, now) }, now, ErrMerge,
		},
		{
			"oversized", append(append([]byte{}, good...), bytes.Repeat([]byte(" "), MaxMerge)...),
			func(r *http.Request, body []byte) { SignMerge(r, a, b, body, now) }, now, ErrMerge,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/v2/merges", nil)
			tt.build(r, tt.body)
			m, err := VerifyMerge(r, tt.body, tt.at, Window)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if err == nil && (m.From != a.ID() || m.Into != b.ID()) {
				t.Fatalf("merge = %+v", m)
			}
			if err == nil {
				if _, err := VerifyStoredMerge(r.Method, RequestTarget(r), r.Header, tt.body); err != nil {
					t.Fatalf("stored: %v", err)
				}
			}
		})
	}
}

func TestCoreRequest(t *testing.T) {
	core := fixedKey("core")
	corePub, _ := core.Public().(ed25519.PublicKey)
	otherPub, _ := fixedKey("not core").Public().(ed25519.PublicKey)
	a := ident(t, phraseA)
	body := []byte(`{"max":10}`)
	tests := []struct {
		name  string
		build func(r *http.Request)
		pub   ed25519.PublicKey
		at    time.Time
		err   error
	}{
		{"valid", func(r *http.Request) { mustCore(t, r, core, body) }, corePub, now, nil},
		{"wrong pinned key", func(r *http.Request) { mustCore(t, r, core, body) }, otherPub, now, ErrSignature},
		{"expired", func(r *http.Request) { mustCore(t, r, core, body) }, corePub, now.Add(Window + time.Second), ErrClock},
		{"unsigned", func(*http.Request) {}, corePub, now, ErrUnsigned},
		{"id signature in core header", func(r *http.Request) {
			SignRequest(r, a, body, now)
			r.Header.Set(HeaderCoreSignature, r.Header.Get(HeaderSignature))
		}, a.PublicKey(), now, ErrSignature},
		{"ingest-context signature by the core key", func(r *http.Request) {
			sentAt := FormatSentAt(now)
			sig, _ := Sign(core, ContextIngest, Message(r.Method, RequestTarget(r), sentAt, body))
			r.Header.Set(HeaderSentAt, sentAt)
			r.Header.Set(HeaderCoreSignature, EncodeSignature(sig))
		}, corePub, now, ErrSignature},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/core/v1/lease", nil)
			tt.build(r)
			if err := VerifyCoreRequest(r, body, tt.pub, tt.at, Window); !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
		})
	}
	if err := SignCoreRequest(httptest.NewRequest(http.MethodGet, "/", nil), core[:4], nil, now); !errors.Is(err, ErrKey) {
		t.Fatalf("short key: %v", err)
	}
}

func mustCore(t *testing.T, r *http.Request, key ed25519.PrivateKey, body []byte) {
	t.Helper()
	if err := SignCoreRequest(r, key, body, now); err != nil {
		t.Fatal(err)
	}
}

func FuzzVerifyStored(f *testing.F) {
	a := ident(f, phraseA)
	body := []byte(`{"v":2}`)
	r := httptest.NewRequest(http.MethodPost, "/v2/batches", nil)
	SignRequest(r, a, body, now)
	f.Add(r.Header.Get(HeaderID), r.Header.Get(HeaderSentAt), r.Header.Get(HeaderSignature), body)
	f.Add("", "", "", []byte(nil))
	f.Add("pop1", "2026-13-01T00:00:00Z", "ed25519=", []byte("x"))
	f.Fuzz(func(t *testing.T, popID, sentAt, sig string, body []byte) {
		h := http.Header{}
		h.Set(HeaderID, popID)
		h.Set(HeaderSentAt, sentAt)
		h.Set(HeaderSignature, sig)
		got, err := VerifyStored(http.MethodPost, "/v2/batches", h, body)
		if err == nil && got != a.ID() {
			t.Fatalf("verified a request for %s", got)
		}
	})
}

func FuzzDecodeMerge(f *testing.F) {
	a, b := ident(f, phraseA), ident(f, phraseB)
	f.Add([]byte(`{"v":1,"from":"` + a.ID() + `","into":"` + b.ID() + `","at":"2026-12-05T10:15:00Z","nonce":"` + nonce + `"}`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`{"v":1,"from":1}`))
	f.Fuzz(func(t *testing.T, body []byte) {
		m, err := DecodeMerge(body)
		if err != nil {
			if !errors.Is(err, ErrMerge) {
				t.Fatalf("err = %v", err)
			}
			return
		}
		if m.From == m.Into || m.V != MergeVersion {
			t.Fatalf("accepted %+v", m)
		}
	})
}
