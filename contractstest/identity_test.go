package contractstest

import (
	"bytes"
	"crypto/hpke"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/export"
	"github.com/popcan-app/contracts/ingest"
	"github.com/popcan-app/contracts/sign"
)

func recipientKey(t *testing.T) hpke.PrivateKey {
	t.Helper()
	ikm := sha256.Sum256([]byte("contractstest recipient"))
	k, err := export.KEM().DeriveKeyPair(ikm[:])
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func ownPost(t *testing.T, s sign.Signer, path string, body []byte, at time.Time) *http.Request {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, bytes.NewReader(body))
	sign.SignRequest(r, s, body, at)
	return r
}

func mergeRequest(t *testing.T, from, into sign.Signer, nonce string, at time.Time) *http.Request {
	t.Helper()
	body, err := json.Marshal(sign.Merge{V: sign.MergeVersion, From: from.ID(), Into: into.ID(), At: at, Nonce: nonce})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, ingest.PathMerges, bytes.NewReader(body))
	sign.SignMerge(r, from, into, body, at)
	return r
}

func TestIdentityRequests(t *testing.T) {
	alice, bob := ident(t, 1), ident(t, 2)
	key := recipientKey(t)
	exportReq := func() *http.Request {
		r, err := ExportRequest(t.Context(), alice, key.PublicKey(), Epoch())
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	tests := []struct {
		name   string
		req    func() *http.Request
		status int
		kind   string
	}{
		{"delete", func() *http.Request { return ownPost(t, alice, ingest.PathDelete(alice.ID()), nil, Epoch()) }, 202, KindDelete},
		{"delete for another id", func() *http.Request { return ownPost(t, bob, ingest.PathDelete(alice.ID()), nil, Epoch()) }, 401, ""},
		{"delete with a stale clock", func() *http.Request {
			return ownPost(t, alice, ingest.PathDelete(alice.ID()), nil, Epoch().Add(-time.Hour))
		}, 401, ""},
		{"export", exportReq, 202, KindExport},
		{"export without a recipient", func() *http.Request { return ownPost(t, alice, export.Path(alice.ID()), []byte(`{}`), Epoch()) }, 422, ""},
		{"export for another id", func() *http.Request {
			body, _ := export.EncodeRequest(key.PublicKey())
			return ownPost(t, bob, export.Path(alice.ID()), body, Epoch())
		}, 401, ""},
		{"merge", func() *http.Request { return mergeRequest(t, alice, bob, "nonce-0123456789ab", Epoch()) }, 202, KindMerge},
		{"merge replayed", func() *http.Request { return mergeRequest(t, alice, bob, "nonce-0123456789ab", Epoch()) }, 202, ""},
		{"merge with a forged into signature", func() *http.Request {
			r := mergeRequest(t, alice, bob, "nonce-forged-000000", Epoch())
			r.Header.Set(sign.HeaderSignatureInto, r.Header.Get(sign.HeaderSignatureFrom))
			return r
		}, 401, ""},
	}
	e := NewEdge(Config{})
	want := 0
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := serve(e, tt.req())
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d: %s", w.Code, tt.status, w.Body.String())
			}
			answer(t, w)
			if tt.kind == "" {
				if got := len(e.Requests()); got != want {
					t.Fatalf("recorded %d requests, want %d", got, want)
				}
				return
			}
			want++
			reqs := e.Requests()
			if len(reqs) != want || reqs[want-1].Kind != tt.kind || reqs[want-1].ID != alice.ID() {
				t.Fatalf("requests = %+v", reqs)
			}
			if tt.kind == KindExport && reqs[want-1].Recipient != export.RecipientHash(key.PublicKey()) {
				t.Fatal("recipient not recorded")
			}
			if tt.kind == KindMerge && reqs[want-1].Into != bob.ID() {
				t.Fatal("merge target not recorded")
			}
		})
	}
}

func TestTombstonesAndKnobs(t *testing.T) {
	alice, bob, carol := ident(t, 1), ident(t, 2), ident(t, 3)
	e := NewEdge(Config{})
	e.Merge(alice.ID(), bob.ID())
	e.Delete(carol.ID())
	raw, err := Seal(State(alice.ID(), 1))
	if err != nil {
		t.Fatal(err)
	}
	e.SetState(alice.ID(), raw)
	tests := []struct {
		name   string
		req    *http.Request
		status int
		kind   ingest.ErrorKind
	}{
		{"merged batch", mustBatch(t, alice, ingest.Batch{}, Epoch(), false), 409, ingest.KindMerged},
		{"merged state", SignedGet(t.Context(), alice, bundle.PathState(alice.ID()), Epoch()), 409, ingest.KindMerged},
		{"deleted state", SignedGet(t.Context(), carol, bundle.PathState(carol.ID()), Epoch()), 410, ingest.KindDeleted},
		{"deleted delete", ownPost(t, carol, ingest.PathDelete(carol.ID()), nil, Epoch()), 410, ingest.KindDeleted},
		{"merged export read", mustRead(t, alice, Epoch()), 409, ingest.KindMerged},
		{"merged merge source", mergeRequest(t, alice, carol, "nonce-merged-00000", Epoch()), 409, ingest.KindMerged},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := serve(e, tt.req)
			a := answer(t, w)
			if w.Code != tt.status || a.Error != tt.kind {
				t.Fatalf("status = %d, kind %s", w.Code, a.Error)
			}
			if tt.kind == ingest.KindMerged && a.Into != bob.ID() {
				t.Fatal("into missing")
			}
		})
	}

	fresh := NewEdge(Config{})
	fresh.FailNextRead(ingest.KindRateLimited, 30*time.Second, 2)
	for i, req := range []*http.Request{
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, bundle.PathBundle, nil),
		mustRead(t, bob, Epoch()),
	} {
		w := serve(fresh, req)
		a := answer(t, w)
		if w.Code != 429 || a.RetryAfter != 30*time.Second || w.Header().Get("Retry-After") != "30" {
			t.Fatalf("read %d: status %d, retry %s", i, w.Code, a.RetryAfter)
		}
	}
	if w := serve(fresh, httptest.NewRequestWithContext(t.Context(), http.MethodGet, bundle.PathBundle, nil)); w.Code != 404 {
		t.Fatalf("read knob outlived its count: %d", w.Code)
	}
	fresh.FailNext(ingest.KindUnavailable, 2*time.Minute, 1)
	w := serve(fresh, ownPost(t, bob, ingest.PathDelete(bob.ID()), nil, Epoch()))
	if a := answer(t, w); w.Code != 503 || a.RetryAfter != 2*time.Minute {
		t.Fatalf("write knob: %d %s", w.Code, a.RetryAfter)
	}
}

func mustRead(t *testing.T, s sign.Signer, at time.Time) *http.Request {
	t.Helper()
	r, err := ExportRead(t.Context(), s, at)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestExportRead(t *testing.T) {
	alice, bob := ident(t, 1), ident(t, 2)
	key := recipientKey(t)
	plain := []byte(`{"v":1}`)
	raw, err := SealExport(alice.ID(), key.PublicKey(), plain, Epoch())
	if err != nil {
		t.Fatal(err)
	}
	clock := Epoch()
	e := NewEdge(Config{Now: func() time.Time { return clock }})
	e.SetExport(alice.ID(), raw)

	if w := serve(e, mustRead(t, alice, clock)); w.Code != 200 {
		t.Fatalf("owner read: %d", w.Code)
	} else {
		d, err := export.Open(Public(RootKey()), w.Body.Bytes(), clock, alice.ID())
		if err != nil {
			t.Fatal(err)
		}
		got, err := export.Decrypt(d, key)
		if err != nil || !bytes.Equal(got, plain) {
			t.Fatalf("decrypt: %v", err)
		}
	}
	tests := []struct {
		name   string
		req    func() *http.Request
		status int
	}{
		{"replay", func() *http.Request { return mustRead(t, alice, clock) }, 401},
		{"next second", func() *http.Request { return mustRead(t, alice, clock.Add(time.Second)) }, 200},
		{"other id reads alice", func() *http.Request {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, export.Path(alice.ID()), nil)
			_ = export.SignRead(r, bob, clock)
			return r
		}, 401},
		{"ingest signature", func() *http.Request {
			return SignedGet(t.Context(), alice, export.Path(alice.ID()), clock.Add(2*time.Second))
		}, 401},
		{"stale signature", func() *http.Request { return mustRead(t, alice, clock.Add(-time.Hour)) }, 401},
		{"none for bob", func() *http.Request { return mustRead(t, bob, clock) }, 404},
		{"expired", func() *http.Request {
			clock = Epoch().Add(export.Lifetime)
			return mustRead(t, alice, clock)
		}, 404},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := serve(e, tt.req())
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d", w.Code, tt.status)
			}
			if w.Code == 200 && w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("cacheable export")
			}
		})
	}
}

func TestRedirect(t *testing.T) {
	e := NewEdge(Config{})
	e.SetReferral("example-cloud", "a2", "https://cloud.example.com/r/popcan")
	e.SetReferral("bad", "x", "javascript:alert(1)")
	get := func(method, path string) *httptest.ResponseRecorder {
		return serve(e, httptest.NewRequestWithContext(t.Context(), method, path, nil))
	}
	w := get(http.MethodGet, "/r/example-cloud/a2")
	if w.Code != 302 || w.Header().Get("Location") != "https://cloud.example.com/r/popcan" ||
		w.Header().Get("Referrer-Policy") != "no-referrer" || w.Header().Get("Set-Cookie") != "" {
		t.Fatalf("redirect: %d %v", w.Code, w.Header())
	}
	if w := get(http.MethodHead, "/r/example-cloud/a2"); w.Code != 302 {
		t.Fatalf("head: %d", w.Code)
	}
	for _, p := range []string{"/r/example-cloud/zz", "/r/bad/x"} {
		if w := get(http.MethodGet, p); w.Code != 404 {
			t.Fatalf("%s: %d", p, w.Code)
		}
	}
	clicks := e.Clicks()
	if len(clicks) != 1 || clicks[0].Provider != "example-cloud" || clicks[0].Plan != "a2" || !strings.EqualFold(clicks[0].At.Format(time.RFC3339), Epoch().Format(time.RFC3339)) {
		t.Fatalf("clicks = %+v", clicks)
	}
}

func TestStatisticsDelete(t *testing.T) {
	alice, bob := ident(t, 1), ident(t, 2)
	clock := Epoch()
	e := NewEdge(Config{Now: func() time.Time { return clock }})
	batch := func(s sign.Signer, seq int64, at time.Time) *http.Request {
		return mustBatch(t, s, Batch(seq, today), at, false)
	}
	erase := func(s sign.Signer, at time.Time) *http.Request {
		r, err := StatisticsDeleteRequest(t.Context(), s, at)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	replayed := func() *http.Request { return batch(alice, 1, Epoch()) }
	at := Epoch().Add(time.Minute)
	steps := []struct {
		name       string
		req        *http.Request
		status     int
		alice, bob int
		requests   int
		advance    time.Duration
	}{
		{"batch before", replayed(), 202, 1, 0, 0, 0},
		{"batch of another id", batch(bob, 1, Epoch()), 202, 1, 1, 0, time.Minute},
		{"another id asks", func() *http.Request {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, ingest.PathStatisticsDelete(alice.ID()), nil)
			_ = ingest.SignErasure(r, bob, at)
			return r
		}(), 401, 1, 1, 0, 0},
		{"batch signature", ownPost(t, alice, ingest.PathStatisticsDelete(alice.ID()), nil, at), 401, 1, 1, 0, 0},
		{"erasure", erase(alice, at), 202, 0, 1, 1, 0},
		{"batch from before again", replayed(), 202, 0, 1, 1, 0},
		{"queued batch from before", batch(alice, 2, at.Add(-time.Second)), 202, 0, 1, 1, 0},
		{"batch at the same second", batch(alice, 3, at), 202, 0, 1, 1, 0},
		{"batch after", batch(alice, 4, at.Add(time.Second)), 202, 1, 1, 1, 0},
		{"the same erasure replayed", erase(alice, at), 202, 1, 1, 1, 0},
		{"an earlier erasure arrives late", erase(alice, at.Add(-time.Second)), 202, 1, 1, 1, 0},
		{"a second erasure", erase(alice, at.Add(2*time.Second)), 202, 0, 1, 2, 0},
	}
	for _, s := range steps {
		w := serve(e, s.req)
		answer(t, w)
		stored := map[string]int{}
		for _, b := range e.Batches() {
			stored[b.ID]++
		}
		if w.Code != s.status || stored[alice.ID()] != s.alice || stored[bob.ID()] != s.bob || len(e.Requests()) != s.requests {
			t.Fatalf("%s: status %d, stored %v, %d requests", s.name, w.Code, stored, len(e.Requests()))
		}
		clock = clock.Add(s.advance)
	}
	got := e.Requests()[0]
	if got.Kind != KindStatisticsDelete || got.ID != alice.ID() {
		t.Fatalf("request = %+v", got)
	}
	if _, err := ingest.VerifyStoredErasure(http.MethodPost, got.Target, got.Header, got.Body); err != nil {
		t.Fatalf("stored erasure does not re-verify: %v", err)
	}
}

func TestStatisticsDeleteTombstonesAndKnobs(t *testing.T) {
	alice, bob, carol := ident(t, 1), ident(t, 2), ident(t, 3)
	e := NewEdge(Config{})
	e.Merge(alice.ID(), bob.ID())
	e.Delete(carol.ID())
	e.FailNext(ingest.KindUnavailable, time.Minute, 1)
	for _, tt := range []struct {
		signer sign.Signer
		kind   ingest.ErrorKind
	}{{alice, ingest.KindMerged}, {carol, ingest.KindDeleted}, {bob, ingest.KindUnavailable}, {bob, ""}} {
		r, err := StatisticsDeleteRequest(t.Context(), tt.signer, Epoch())
		if err != nil {
			t.Fatal(err)
		}
		if a := answer(t, serve(e, r)); a.Error != tt.kind {
			t.Fatalf("kind = %q, want %q", a.Error, tt.kind)
		}
	}
}
