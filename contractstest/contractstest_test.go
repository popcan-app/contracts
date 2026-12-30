package contractstest

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/ingest"
	"github.com/popcan-app/contracts/sign"
	"github.com/popcan-app/contracts/sign/signtest"
)

const today = "2026-12-05"

func ident(t *testing.T, n int) *id.Identity {
	t.Helper()
	i, err := Identity(n)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func serve(e *Edge, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	e.ServeHTTP(w, r)
	return w
}

func answer(t *testing.T, w *httptest.ResponseRecorder) ingest.Answer {
	t.Helper()
	a, err := ingest.DecodeAnswer(w.Code, w.Body.Bytes())
	if err != nil {
		t.Fatalf("answer %d %q: %v", w.Code, w.Body.String(), err)
	}
	return a
}

func TestFixturesAreFixed(t *testing.T) {
	a, b := ident(t, 1), ident(t, 1)
	if a.ID() != b.ID() || a.ID() == ident(t, 2).ID() {
		t.Fatal("fixture identities are not fixed and distinct")
	}
	keys := [][]byte{RootKey(), BundleKey(), CoreKey()}
	for i := range keys {
		for j := range keys {
			if i != j && bytes.Equal(keys[i], keys[j]) {
				t.Fatal("two fixture keys are equal")
			}
		}
	}
	if !bytes.Equal(RootKey(), RootKey()) {
		t.Fatal("fixture keys are not fixed")
	}
	if Public(RootKey()[:3]) != nil {
		t.Fatal("Public accepted a short key")
	}
}

func TestPostBatch(t *testing.T) {
	owner := ident(t, 1)
	merged, deleted := ident(t, 2), ident(t, 3)
	ctx := t.Context()
	tests := []struct {
		name   string
		setup  func(e *Edge)
		req    func() *http.Request
		status int
		kind   ingest.ErrorKind
		stored int
	}{
		{"accepted", nil, func() *http.Request { return mustBatch(t, owner, ingest.Batch{}, Epoch(), false) }, 202, "", 1},
		{"accepted gzip", nil, func() *http.Request { return mustBatch(t, owner, ingest.Batch{}, Epoch(), true) }, 202, "", 1},
		{"clock skew", nil, func() *http.Request { return mustBatch(t, owner, ingest.Batch{}, Epoch().Add(time.Hour), false) }, 401, ingest.KindClock, 0},
		{"forged", nil, func() *http.Request {
			r := mustBatch(t, owner, ingest.Batch{}, Epoch(), false)
			r.Header.Set(sign.HeaderID, merged.ID())
			return r
		}, 401, ingest.KindSignature, 0},
		{"unsigned", nil, func() *http.Request {
			r := mustBatch(t, owner, ingest.Batch{}, Epoch(), false)
			r.Header.Del(sign.HeaderSignature)
			return r
		}, 401, ingest.KindSignature, 0},
		{"too large", nil, func() *http.Request {
			r := httptest.NewRequestWithContext(ctx, http.MethodPost, ingest.PathBatches, bytes.NewReader(make([]byte, ingest.MaxBody+1)))
			return r
		}, 413, ingest.KindTooLarge, 0},
		{"compressed body over the cap, unsigned", nil, func() *http.Request {
			r := httptest.NewRequestWithContext(ctx, http.MethodPost, ingest.PathBatches, bytes.NewReader(make([]byte, ingest.MaxCompressed+1)))
			r.Header.Set("Content-Encoding", "gzip")
			return r
		}, 413, ingest.KindTooLarge, 0},
		{"bad shape", nil, func() *http.Request {
			b := Batch(1, today)
			b.Seq = 0
			return mustBatch(t, owner, b, Epoch(), false)
		}, 422, ingest.KindShape, 0},
		{"day too old", nil, func() *http.Request { return mustBatch(t, owner, Batch(1, "2026-01-01"), Epoch(), false) }, 422, ingest.KindShape, 0},
		{"merged", func(e *Edge) { e.Merge(merged.ID(), owner.ID()) }, func() *http.Request {
			return mustBatch(t, merged, ingest.Batch{}, Epoch(), false)
		}, 409, ingest.KindMerged, 0},
		{"deleted", func(e *Edge) { e.Delete(deleted.ID()) }, func() *http.Request {
			return mustBatch(t, deleted, ingest.Batch{}, Epoch(), false)
		}, 410, ingest.KindDeleted, 0},
		{"rate limited", func(e *Edge) { e.FailNext(ingest.KindRateLimited, time.Minute, 1) }, func() *http.Request {
			return mustBatch(t, owner, ingest.Batch{}, Epoch(), false)
		}, 429, ingest.KindRateLimited, 0},
		{"backpressure", func(e *Edge) { e.FailNext(ingest.KindUnavailable, 2*time.Minute, 3) }, func() *http.Request {
			return mustBatch(t, owner, ingest.Batch{}, Epoch(), false)
		}, 503, ingest.KindUnavailable, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := NewEdge(Config{})
			if tt.setup != nil {
				tt.setup(e)
			}
			w := serve(e, tt.req())
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d: %s", w.Code, tt.status, w.Body.String())
			}
			a := answer(t, w)
			if a.Error != tt.kind {
				t.Fatalf("kind = %s, want %s", a.Error, tt.kind)
			}
			if tt.kind == ingest.KindMerged && a.Into != owner.ID() {
				t.Fatalf("into = %s", a.Into)
			}
			if (tt.kind == ingest.KindRateLimited || tt.kind == ingest.KindUnavailable) && a.RetryAfter <= 0 {
				t.Fatal("no retryAfter")
			}
			if got := len(e.Batches()); got != tt.stored {
				t.Fatalf("stored %d batches, want %d", got, tt.stored)
			}
		})
	}
}

func mustBatch(t *testing.T, s sign.Signer, b ingest.Batch, at time.Time, compress bool) *http.Request {
	t.Helper()
	if b.V == 0 {
		b = Batch(1, today)
	}
	r, err := BatchRequest(t.Context(), s, b, at, compress)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestStoredBatchReverifies(t *testing.T) {
	owner := ident(t, 1)
	e := NewEdge(Config{})
	b := Batch(7, today)
	b.Days[0].Counters["chats.secret"] = 3
	w := serve(e, mustBatch(t, owner, b, Epoch(), true))
	if a := answer(t, w); !a.Accepted || len(a.Dropped) != 1 || a.Dropped[0] != "chats.secret" {
		t.Fatalf("answer = %+v", a)
	}
	got := e.Batches()
	if len(got) != 1 || got[0].ID != owner.ID() || got[0].Batch.Seq != 7 {
		t.Fatalf("stored = %+v", got)
	}
	popID, err := sign.VerifyStored(got[0].Method, got[0].Target, got[0].Header, got[0].Body)
	if err != nil || popID != owner.ID() {
		t.Fatalf("stored raw request does not re-verify: %s, %v", popID, err)
	}
}

func TestReplayAndCap(t *testing.T) {
	owner := ident(t, 1)
	e := NewEdge(Config{MaxBatches: 2})
	for range 3 {
		if w := serve(e, mustBatch(t, owner, Batch(1, today), Epoch(), false)); w.Code != http.StatusAccepted {
			t.Fatalf("replay status = %d", w.Code)
		}
	}
	if got := len(e.Batches()); got != 1 {
		t.Fatalf("replayed batch stored %d times", got)
	}
	serve(e, mustBatch(t, owner, Batch(2, today), Epoch(), false))
	w := serve(e, mustBatch(t, owner, Batch(3, today), Epoch(), false))
	if w.Code != http.StatusServiceUnavailable || len(e.Batches()) != 2 {
		t.Fatalf("cap not enforced: %d, %d stored", w.Code, len(e.Batches()))
	}
}

func TestFailNextCounts(t *testing.T) {
	owner := ident(t, 1)
	e := NewEdge(Config{})
	e.FailNext(ingest.KindUnavailable, time.Minute, 2)
	var codes []int
	for seq := range int64(3) {
		codes = append(codes, serve(e, mustBatch(t, owner, Batch(seq+1, today), Epoch(), false)).Code)
	}
	if codes[0] != 503 || codes[1] != 503 || codes[2] != 202 {
		t.Fatalf("codes = %v", codes)
	}
}

func TestBundle(t *testing.T) {
	e := NewEdge(Config{})
	ctx := t.Context()
	get := func(target string) *httptest.ResponseRecorder {
		return serve(e, httptest.NewRequestWithContext(ctx, http.MethodGet, target, nil))
	}
	if w := get(bundle.PathBundle); w.Code != http.StatusNotFound {
		t.Fatalf("no bundle: %d", w.Code)
	}
	raw, err := Seal(Bundle(5))
	if err != nil {
		t.Fatal(err)
	}
	e.SetBundle(5, raw)
	tests := []struct {
		target string
		status int
	}{
		{bundle.PathBundle, 200},
		{bundle.PathBundle + "?since=4", 200},
		{bundle.PathBundle + "?since=5", 304},
		{bundle.PathBundle + "?since=9", 304},
		{bundle.PathBundle + "?since=-1", 422},
		{bundle.PathBundle + "?since=x", 422},
	}
	for _, tt := range tests {
		w := get(tt.target)
		if w.Code != tt.status {
			t.Fatalf("%s: status %d, want %d", tt.target, w.Code, tt.status)
		}
		if w.Code != 200 {
			continue
		}
		env, err := bundle.DecodeEnvelope(w.Body.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		b, err := bundle.OpenBundle(Public(RootKey()), env, Epoch())
		if err != nil || b.Version != 5 {
			t.Fatalf("bundle = %+v, %v", b, err)
		}
	}
}

func TestHostingAndNewsFixtures(t *testing.T) {
	b := Bundle(7)
	b.Providers = []bundle.Provider{Provider()}
	for _, tag := range bundle.NewsTags() {
		b.News = append(b.News, News("news-"+tag, tag))
	}
	b.News = append(b.News, News("news-untagged", ""))
	if err := b.Validate(); err != nil {
		t.Fatal(err)
	}
	raw, err := Seal(b)
	if err != nil {
		t.Fatal(err)
	}
	env, err := bundle.DecodeEnvelope(raw)
	if err != nil {
		t.Fatal(err)
	}
	got, err := bundle.OpenBundle(Public(RootKey()), env, Epoch())
	if err != nil {
		t.Fatal(err)
	}
	if got.Providers[0].Texts["en"].Name != "Example Cloud" || got.Providers[0].Plans[0].Texts["en"].Name != "ARM 2" || got.News[0].Tag != bundle.TagRelease {
		t.Fatalf("fixtures lost fields: %+v", got)
	}
	b.News = []bundle.News{News("news-bad", "security")}
	if err := b.Validate(); err == nil {
		t.Fatal("unknown news tag accepted")
	}
}

func TestBundleETag(t *testing.T) {
	e := NewEdge(Config{})
	b := Bundle(5)
	b.Models, b.Advice = Models(1), Advice()
	raw, err := Seal(b)
	if err != nil {
		t.Fatal(err)
	}
	e.SetBundle(5, raw)
	get := func(tag string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, bundle.PathBundle, nil)
		r.Header.Set("If-None-Match", tag)
		return serve(e, r)
	}
	first := get("")
	tag := first.Header().Get("ETag")
	if first.Code != 200 || tag != bundle.ETag(first.Body.Bytes()) {
		t.Fatalf("status %d, tag %s", first.Code, tag)
	}
	if w := get(tag); w.Code != 304 || w.Body.Len() != 0 || w.Header().Get("ETag") != tag {
		t.Fatalf("held bundle: %d, %d bytes", w.Code, w.Body.Len())
	}
	if w := get(`"another"`); w.Code != 200 {
		t.Fatalf("another bundle: %d", w.Code)
	}
}

func TestState(t *testing.T) {
	owner, stranger := ident(t, 1), ident(t, 2)
	e := NewEdge(Config{})
	ctx := t.Context()
	raw, err := Seal(State(owner.ID(), 3))
	if err != nil {
		t.Fatal(err)
	}
	e.SetState(owner.ID(), raw)
	path := bundle.PathState(owner.ID())
	tests := []struct {
		name   string
		req    func() *http.Request
		status int
	}{
		{"owner", func() *http.Request { return SignedGet(ctx, owner, path, Epoch()) }, 200},
		{"stranger signs for the owner's path", func() *http.Request { return SignedGet(ctx, stranger, path, Epoch()) }, 401},
		{"unsigned", func() *http.Request { return httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil) }, 401},
		{"expired signature", func() *http.Request { return SignedGet(ctx, owner, path, Epoch().Add(-time.Hour)) }, 401},
		{"no state yet", func() *http.Request {
			return SignedGet(ctx, stranger, bundle.PathState(stranger.ID()), Epoch())
		}, 404},
		{"signature for another path", func() *http.Request {
			r := SignedGet(ctx, owner, bundle.PathState(stranger.ID()), Epoch())
			r.URL.Path = path
			return r
		}, 401},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := serve(e, tt.req())
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d: %s", w.Code, tt.status, w.Body.String())
			}
			if w.Code != 200 {
				return
			}
			env, err := bundle.DecodeEnvelope(w.Body.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			s, err := bundle.OpenState(Public(RootKey()), env, Epoch(), owner.ID())
			if err != nil || s.Revision != 3 {
				t.Fatalf("state = %+v, %v", s, err)
			}
		})
	}
}

func TestCoreCert(t *testing.T) {
	c, err := Cert(CoreKey(), bundle.PurposeCore)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := bundle.VerifyCert(Public(RootKey()), c, bundle.PurposeCore, Epoch())
	if err != nil || !pub.Equal(Public(CoreKey())) {
		t.Fatalf("core cert = %v", err)
	}
	if _, err := Seal(bundle.Bundle{}); !errors.Is(err, bundle.ErrInvalid) {
		t.Fatalf("sealed an invalid bundle: %v", err)
	}
}

func TestUnknownRoute(t *testing.T) {
	e := NewEdge(Config{})
	w := serve(e, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/catalog", nil))
	if w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "pop1") {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestIdentitySigner(t *testing.T) {
	signtest.Run(t, func(t *testing.T) sign.Signer { return ident(t, 7) })
}
