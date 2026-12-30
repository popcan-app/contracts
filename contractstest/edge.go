package contractstest

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/ingest"
	"github.com/popcan-app/contracts/publicapi"
	"github.com/popcan-app/contracts/sign"
	"github.com/popcan-app/contracts/tickets"
)

const DefaultMaxBatches = 1024

type Config struct {
	Now        func() time.Time
	MaxBatches int
}

type Received struct {
	ID       string
	Method   string
	Target   string
	Header   http.Header
	Body     []byte
	Batch    ingest.Batch
	Dropped  []string
	SignedAt time.Time
	Received time.Time
}

type failure struct {
	kind       ingest.ErrorKind
	retryAfter time.Duration
	left       int
}

type replayKey struct {
	id, instance string
	seq          int64
}

type Edge struct {
	now        func() time.Time
	maxBatches int
	mux        *http.ServeMux

	mu            sync.Mutex
	batches       []Received
	seen          map[replayKey]bool
	bundleRaw     []byte
	bundleVersion int64
	states        map[string][]byte
	merged        map[string]string
	deleted       map[string]bool
	fail          failure
	failRead      failure
	requests      []Request
	merges        map[string]bool
	exports       map[string][]byte
	reads         map[string]bool
	erased        map[string]time.Time
	referrals     map[referralKey]string
	clicks        []Click
	letters       []SealedLetter
	held          []SealedLetter
	lettersSeen   map[letterKey]bool
	boxes         map[string][]byte
	failLetter    failure
	failBox       failure
}

func NewEdge(cfg Config) *Edge {
	e := &Edge{
		now:        cfg.Now,
		maxBatches: cfg.MaxBatches,
		seen:       map[replayKey]bool{},
		states:     map[string][]byte{},
		merged:     map[string]string{},
		deleted:    map[string]bool{},
		merges:     map[string]bool{},
		exports:    map[string][]byte{},
		reads:      map[string]bool{},
		erased:     map[string]time.Time{},
		referrals:  map[referralKey]string{},

		lettersSeen: map[letterKey]bool{},
		boxes:       map[string][]byte{},
	}
	if e.now == nil {
		e.now = Epoch
	}
	if e.maxBatches <= 0 {
		e.maxBatches = DefaultMaxBatches
	}
	e.mux = http.NewServeMux()
	e.mux.HandleFunc("POST "+ingest.PathBatches, e.postBatch)
	e.mux.HandleFunc("GET "+bundle.PathBundle, e.getBundle)
	e.mux.HandleFunc("GET "+publicapi.PathModels, e.getModels)
	e.mux.HandleFunc("OPTIONS "+publicapi.PathModels, e.optionsModels)
	e.mux.HandleFunc("GET /v2/ids/{id}/state", e.getState)
	e.mux.HandleFunc("POST "+ingest.PathMerges, e.postMerge)
	e.mux.HandleFunc("POST /v2/ids/{id}/delete", e.postDelete)
	e.mux.HandleFunc(ingest.PatternStatistics, e.postStatisticsDelete)
	e.mux.HandleFunc("POST /v2/ids/{id}/export", e.postExport)
	e.mux.HandleFunc("GET /v2/ids/{id}/export", e.getExport)
	e.mux.HandleFunc(tickets.PatternLetter, e.postLetter)
	e.mux.HandleFunc(tickets.PatternBox, e.getBox)
	e.mux.HandleFunc("GET /r/{provider}/{plan}", e.redirect)
	return e
}

func (e *Edge) ServeHTTP(w http.ResponseWriter, r *http.Request) { e.mux.ServeHTTP(w, r) }

func (e *Edge) Batches() []Received {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]Received, len(e.batches))
	copy(out, e.batches)
	return out
}

func (e *Edge) SetBundle(version int64, raw []byte) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.bundleVersion, e.bundleRaw = version, raw
}

func (e *Edge) SetState(popID string, raw []byte) {
	key, err := id.Canonical(popID)
	if err != nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.states[key] = raw
}

func (e *Edge) FailNext(kind ingest.ErrorKind, retryAfter time.Duration, n int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.fail = failure{kind: kind, retryAfter: retryAfter, left: n}
}

func (e *Edge) Merge(from, into string) {
	f, err1 := id.Canonical(from)
	i, err2 := id.Canonical(into)
	if err1 != nil || err2 != nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.merged[f] = i
}

func (e *Edge) Delete(popID string) {
	key, err := id.Canonical(popID)
	if err != nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.deleted[key] = true
}

func (e *Edge) postBatch(w http.ResponseWriter, r *http.Request) {
	now := e.now()
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, ingest.MaxBody))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			e.refuse(w, now, ingest.KindTooLarge, 0, "")
			return
		}
		e.refuse(w, now, ingest.KindShape, 0, "")
		return
	}
	plain, err := ingest.Inflate(body, r.Header.Get("Content-Encoding"))
	if err != nil {
		kind := ingest.KindShape
		if errors.Is(err, ingest.ErrTooLarge) {
			kind = ingest.KindTooLarge
		}
		e.refuse(w, now, kind, 0, "")
		return
	}
	popID, err := sign.VerifyRequest(r, body, now, sign.Window)
	if err != nil {
		kind := ingest.KindSignature
		if errors.Is(err, sign.ErrClock) {
			kind = ingest.KindClock
		}
		e.refuse(w, now, kind, 0, "")
		return
	}
	if kind, retry, into, refused := e.gate(popID); refused {
		e.refuse(w, now, kind, retry, into)
		return
	}
	b, dropped, err := ingest.Decode(plain)
	if err == nil {
		err = b.ValidateDates(now)
	}
	if err != nil {
		e.refuse(w, now, ingest.KindShape, 0, "")
		return
	}
	signedAt, err := sign.SentAt(r.Header)
	if err != nil {
		e.refuse(w, now, ingest.KindClock, 0, "")
		return
	}
	if full := e.store(Received{
		ID: popID, Method: r.Method, Target: sign.RequestTarget(r), Header: r.Header.Clone(),
		Body: body, Batch: b, Dropped: dropped, SignedAt: signedAt, Received: now,
	}); full {
		e.refuse(w, now, ingest.KindUnavailable, time.Minute, "")
		return
	}
	writeJSON(w, http.StatusAccepted, ingest.Accepted{ServerTime: now, Accepted: true, Dropped: dropped})
}

func (e *Edge) gate(popID string) (ingest.ErrorKind, time.Duration, string, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if into, ok := e.merged[popID]; ok {
		return ingest.KindMerged, 0, into, true
	}
	if e.deleted[popID] {
		return ingest.KindDeleted, 0, "", true
	}
	if e.fail.kind != "" && e.fail.left > 0 {
		f := e.fail
		e.fail.left--
		return f.kind, f.retryAfter, "", true
	}
	return "", 0, "", false
}

func (e *Edge) store(rec Received) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	key := replayKey{id: rec.ID, instance: rec.Batch.Instance, seq: rec.Batch.Seq}
	at, ok := e.erased[rec.ID]
	if e.seen[key] || (ok && (ingest.Erasure{At: at}).Covers(rec.SignedAt)) {
		return false
	}
	if len(e.batches) >= e.maxBatches {
		return true
	}
	e.seen[key] = true
	e.batches = append(e.batches, rec)
	return false
}

func (e *Edge) getBundle(w http.ResponseWriter, r *http.Request) {
	if kind, retry, _, refused := e.gateRead(""); refused {
		e.refuse(w, e.now(), kind, retry, "")
		return
	}
	since := int64(0)
	if v := r.URL.Query().Get("since"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			e.refuse(w, e.now(), ingest.KindShape, 0, "")
			return
		}
		since = n
	}
	e.mu.Lock()
	raw, version := e.bundleRaw, e.bundleVersion
	e.mu.Unlock()
	if raw != nil {
		w.Header().Set("ETag", bundle.ETag(raw))
	}
	switch {
	case raw == nil:
		http.NotFound(w, r)
	case version <= since, bundle.ETagMatches(r.Header.Get("If-None-Match"), bundle.ETag(raw)):
		w.WriteHeader(http.StatusNotModified)
	default:
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
	}
}

func (e *Edge) getState(w http.ResponseWriter, r *http.Request) {
	now := e.now()
	signer, err := sign.VerifyRequest(r, nil, now, sign.Window)
	if err != nil {
		kind := ingest.KindSignature
		if errors.Is(err, sign.ErrClock) {
			kind = ingest.KindClock
		}
		e.refuse(w, now, kind, 0, "")
		return
	}
	want, err := id.Canonical(r.PathValue("id"))
	if err != nil || want != signer {
		e.refuse(w, now, ingest.KindSignature, 0, "")
		return
	}
	if kind, retry, into, refused := e.gateRead(want); refused {
		e.refuse(w, now, kind, retry, into)
		return
	}
	e.mu.Lock()
	raw := e.states[want]
	e.mu.Unlock()
	if raw == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(raw)
}

func (e *Edge) refuse(w http.ResponseWriter, now time.Time, kind ingest.ErrorKind, retryAfter time.Duration, into string) {
	resp := ingest.ErrorResponse{ServerTime: now, Error: kind, Into: into}
	if retryAfter > 0 {
		resp.RetryAfter = int(retryAfter / time.Second)
		w.Header().Set("Retry-After", strconv.Itoa(resp.RetryAfter))
	}
	writeJSON(w, kind.Status(), resp)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
