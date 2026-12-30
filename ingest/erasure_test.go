package ingest_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/popcan-app/contracts/contractstest"
	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/ingest"
	"github.com/popcan-app/contracts/sign"
)

func person(t testing.TB, n int) *id.Identity {
	t.Helper()
	i, err := contractstest.Identity(n)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func post(target string) *http.Request { return httptest.NewRequest(http.MethodPost, target, nil) }

func TestVerifyErasure(t *testing.T) {
	alice, bob := person(t, 1), person(t, 2)
	now := contractstest.Epoch()
	path := ingest.PathStatisticsDelete(alice.ID())
	signed := func(method, target string, s sign.Signer, at time.Time) *http.Request {
		r := httptest.NewRequest(method, target, nil)
		if err := ingest.SignErasure(r, s, at); err != nil {
			t.Fatal(err)
		}
		return r
	}
	under := func(context string) *http.Request {
		r := post(path)
		if err := sign.SignRequestAs(r, alice, context, nil, now); err != nil {
			t.Fatal(err)
		}
		return r
	}
	tests := []struct {
		name string
		req  *http.Request
		body []byte
		err  error
	}{
		{"own", signed(http.MethodPost, path, alice, now), nil, nil},
		{"batch signature", under(sign.ContextIngest), nil, sign.ErrSignature},
		{"export read signature", under(sign.ContextExportRead), nil, sign.ErrSignature},
		{"another id", signed(http.MethodPost, path, bob, now), nil, sign.ErrSignature},
		{"another id under the owner's name", func() *http.Request {
			r := signed(http.MethodPost, path, bob, now)
			r.Header.Set(sign.HeaderID, alice.ID())
			return r
		}(), nil, sign.ErrSignature},
		{"signed for deleting the id", func() *http.Request {
			r := signed(http.MethodPost, ingest.PathDelete(alice.ID()), alice, now)
			r.URL.Path = path
			return r
		}(), nil, sign.ErrSignature},
		{"own signature on the path of deleting the id", signed(http.MethodPost, ingest.PathDelete(alice.ID()), alice, now), nil, sign.ErrSignature},
		{"another method", signed(http.MethodGet, path, alice, now), nil, sign.ErrSignature},
		{"a query", signed(http.MethodPost, path+"?all=1", alice, now), nil, sign.ErrSignature},
		{"a body nobody signed", signed(http.MethodPost, path, alice, now), []byte("{}"), sign.ErrSignature},
		{"a signed body", func() *http.Request {
			r := post(path)
			_ = sign.SignRequestAs(r, alice, sign.ContextStatisticsDelete, []byte("{}"), now)
			return r
		}(), []byte("{}"), ingest.ErrShape},
		{"too old", signed(http.MethodPost, path, alice, now.Add(-time.Hour)), nil, sign.ErrClock},
		{"from the future", signed(http.MethodPost, path, alice, now.Add(time.Hour)), nil, sign.ErrClock},
		{"unsigned", post(path), nil, sign.ErrUnsigned},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ingest.VerifyErasure(tt.req, tt.body, now, sign.Window)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if err != nil {
				return
			}
			if want := (ingest.Erasure{ID: alice.ID(), At: now}); got != want {
				t.Fatalf("erasure = %+v, want %+v", got, want)
			}
			again, err := ingest.VerifyStoredErasure(tt.req.Method, sign.RequestTarget(tt.req), tt.req.Header, nil)
			if err != nil || again != got {
				t.Fatalf("stored = %+v, %v", again, err)
			}
		})
	}
}

func TestErasureSignatureIsNoOtherRequest(t *testing.T) {
	alice := person(t, 1)
	now := contractstest.Epoch()
	for _, target := range []string{ingest.PathStatisticsDelete(alice.ID()), ingest.PathDelete(alice.ID()), ingest.PathBatches} {
		r := post(target)
		if err := ingest.SignErasure(r, alice, now); err != nil {
			t.Fatal(err)
		}
		for _, context := range []string{sign.ContextIngest, sign.ContextExportRead} {
			if _, err := sign.VerifyRequestAs(r, context, nil, now, sign.Window); !errors.Is(err, sign.ErrSignature) {
				t.Fatalf("%s taken as %s: %v", target, context, err)
			}
		}
	}
}

func TestErasureCovers(t *testing.T) {
	e := ingest.Erasure{At: contractstest.Epoch()}
	for _, tt := range []struct {
		after time.Duration
		want  bool
	}{{-24 * time.Hour, true}, {-time.Second, true}, {0, true}, {time.Nanosecond, false}, {time.Second, false}} {
		if got := e.Covers(e.At.Add(tt.after)); got != tt.want {
			t.Errorf("signed %s after the erasure: covered = %v", tt.after, got)
		}
	}
}

func FuzzVerifyStoredErasure(f *testing.F) {
	alice := person(f, 1)
	path := ingest.PathStatisticsDelete(alice.ID())
	r := post(path)
	if err := ingest.SignErasure(r, alice, contractstest.Epoch()); err != nil {
		f.Fatal(err)
	}
	sentAt, signature := r.Header.Get(sign.HeaderSentAt), r.Header.Get(sign.HeaderSignature)
	f.Add("POST", path, alice.ID(), sentAt, signature, []byte(nil))
	f.Add("POST", ingest.PathDelete(alice.ID()), alice.ID(), sentAt, signature, []byte("x"))
	f.Add("post", "/v2/ids//statistics/delete", "", "", "", []byte(nil))
	f.Fuzz(func(t *testing.T, method, target, popID, sentAt, signature string, body []byte) {
		h := http.Header{}
		h.Set(sign.HeaderID, popID)
		h.Set(sign.HeaderSentAt, sentAt)
		h.Set(sign.HeaderSignature, signature)
		e, err := ingest.VerifyStoredErasure(method, target, h, body)
		if err == nil && (e.ID != alice.ID() || target != path || len(body) != 0 || e.At.IsZero()) {
			t.Fatalf("took %q as %+v", target, e)
		}
	})
}
