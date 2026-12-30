package contractstest

import (
	"bytes"
	"context"
	"crypto/hpke"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/export"
	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/ingest"
	"github.com/popcan-app/contracts/sign"
)

const (
	KindMerge  = "merge"
	KindDelete = "delete"
	KindExport = "export"

	KindStatisticsDelete = "statistics-delete"
)

type Request struct {
	Kind      string
	ID        string
	Into      string
	Target    string
	Header    http.Header
	Body      []byte
	Recipient string
	Received  time.Time
}

type Click struct {
	Provider string
	Plan     string
	At       time.Time
}

type referralKey struct{ provider, plan string }

func (e *Edge) Requests() []Request {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]Request, len(e.requests))
	copy(out, e.requests)
	return out
}

func (e *Edge) Clicks() []Click {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]Click, len(e.clicks))
	copy(out, e.clicks)
	return out
}

func (e *Edge) SetExport(popID string, raw []byte) {
	key, err := id.Canonical(popID)
	if err != nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if raw == nil {
		delete(e.exports, key)
		return
	}
	e.exports[key] = raw
}

func (e *Edge) SetReferral(provider, plan, target string) {
	if u, err := url.Parse(target); err != nil || u.Scheme != "https" || u.Host == "" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.referrals[referralKey{provider, plan}] = target
}

func (e *Edge) FailNextRead(kind ingest.ErrorKind, retryAfter time.Duration, n int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.failRead = failure{kind: kind, retryAfter: retryAfter, left: n}
}

func (e *Edge) readBody(w http.ResponseWriter, r *http.Request, now time.Time) ([]byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, ingest.MaxBody))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			e.refuse(w, now, ingest.KindTooLarge, 0, "")
			return nil, false
		}
		e.refuse(w, now, ingest.KindShape, 0, "")
		return nil, false
	}
	return body, true
}

func signatureKind(err error) ingest.ErrorKind {
	if errors.Is(err, sign.ErrClock) {
		return ingest.KindClock
	}
	return ingest.KindSignature
}

func (e *Edge) postMerge(w http.ResponseWriter, r *http.Request) {
	now := e.now()
	body, ok := e.readBody(w, r, now)
	if !ok {
		return
	}
	m, err := sign.VerifyMerge(r, body, now, sign.Window)
	if err != nil {
		kind := signatureKind(err)
		if errors.Is(err, sign.ErrMerge) {
			kind = ingest.KindShape
		}
		e.refuse(w, now, kind, 0, "")
		return
	}
	from, _ := id.Canonical(m.From)
	intoID, _ := id.Canonical(m.Into)
	if kind, retry, into, refused := e.gate(from); refused {
		e.refuse(w, now, kind, retry, into)
		return
	}
	e.mu.Lock()
	repeat := e.merges[m.Nonce]
	e.mu.Unlock()
	if !repeat && e.record(Request{Kind: KindMerge, ID: from, Into: intoID, Target: sign.RequestTarget(r), Header: r.Header.Clone(), Body: body, Received: now}, m.Nonce) {
		e.refuse(w, now, ingest.KindUnavailable, time.Minute, "")
		return
	}
	writeJSON(w, http.StatusAccepted, ingest.Accepted{ServerTime: now, Accepted: true})
}

func (e *Edge) ownRequest(w http.ResponseWriter, r *http.Request, now time.Time) (string, []byte, bool) {
	body, ok := e.readBody(w, r, now)
	if !ok {
		return "", nil, false
	}
	signer, err := sign.VerifyRequest(r, body, now, sign.Window)
	if err != nil {
		e.refuse(w, now, signatureKind(err), 0, "")
		return "", nil, false
	}
	want, err := id.Canonical(r.PathValue("id"))
	if err != nil || want != signer {
		e.refuse(w, now, ingest.KindSignature, 0, "")
		return "", nil, false
	}
	if kind, retry, into, refused := e.gate(signer); refused {
		e.refuse(w, now, kind, retry, into)
		return "", nil, false
	}
	return signer, body, true
}

func (e *Edge) postDelete(w http.ResponseWriter, r *http.Request) {
	now := e.now()
	signer, body, ok := e.ownRequest(w, r, now)
	if !ok {
		return
	}
	if e.record(Request{Kind: KindDelete, ID: signer, Target: sign.RequestTarget(r), Header: r.Header.Clone(), Body: body, Received: now}, "") {
		e.refuse(w, now, ingest.KindUnavailable, time.Minute, "")
		return
	}
	writeJSON(w, http.StatusAccepted, ingest.Accepted{ServerTime: now, Accepted: true})
}

func (e *Edge) postStatisticsDelete(w http.ResponseWriter, r *http.Request) {
	now := e.now()
	body, ok := e.readBody(w, r, now)
	if !ok {
		return
	}
	erasure, err := ingest.VerifyErasure(r, body, now, sign.Window)
	if err != nil {
		kind := signatureKind(err)
		if errors.Is(err, ingest.ErrShape) {
			kind = ingest.KindShape
		}
		e.refuse(w, now, kind, 0, "")
		return
	}
	if kind, retry, into, refused := e.gate(erasure.ID); refused {
		e.refuse(w, now, kind, retry, into)
		return
	}
	if e.erase(erasure, Request{
		Kind: KindStatisticsDelete, ID: erasure.ID, Target: sign.RequestTarget(r), Header: r.Header.Clone(), Body: body, Received: now,
	}) {
		e.refuse(w, now, ingest.KindUnavailable, time.Minute, "")
		return
	}
	writeJSON(w, http.StatusAccepted, ingest.Accepted{ServerTime: now, Accepted: true})
}

func (e *Edge) erase(erasure ingest.Erasure, rec Request) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if at, ok := e.erased[erasure.ID]; ok && !erasure.At.After(at) {
		return false
	}
	if len(e.requests) >= e.maxBatches {
		return true
	}
	e.requests = append(e.requests, rec)
	e.erased[erasure.ID] = erasure.At
	e.batches = slices.DeleteFunc(e.batches, func(b Received) bool { return b.ID == erasure.ID && erasure.Covers(b.SignedAt) })
	return false
}

func StatisticsDeleteRequest(ctx context.Context, s sign.Signer, now time.Time) (*http.Request, error) {
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, ingest.PathStatisticsDelete(s.ID()), nil)
	if err := ingest.SignErasure(r, s, now); err != nil {
		return nil, err
	}
	return r, nil
}

func (e *Edge) postExport(w http.ResponseWriter, r *http.Request) {
	now := e.now()
	signer, body, ok := e.ownRequest(w, r, now)
	if !ok {
		return
	}
	pk, err := export.DecodeRequest(body)
	if err != nil {
		e.refuse(w, now, ingest.KindShape, 0, "")
		return
	}
	rec := Request{
		Kind: KindExport, ID: signer, Target: sign.RequestTarget(r), Header: r.Header.Clone(), Body: body,
		Recipient: export.RecipientHash(pk), Received: now,
	}
	if e.record(rec, "") {
		e.refuse(w, now, ingest.KindUnavailable, time.Minute, "")
		return
	}
	writeJSON(w, http.StatusAccepted, ingest.Accepted{ServerTime: now, Accepted: true})
}

func (e *Edge) getExport(w http.ResponseWriter, r *http.Request) {
	now := e.now()
	signer, err := export.VerifyRead(r, now, sign.Window)
	if err != nil {
		e.refuse(w, now, signatureKind(err), 0, "")
		return
	}
	replay := signer + "\n" + r.Header.Get(sign.HeaderSentAt) + "\n" + r.Header.Get(sign.HeaderSignature)
	e.mu.Lock()
	seen := e.reads[replay]
	if !seen && len(e.reads) < e.maxBatches {
		e.reads[replay] = true
	}
	e.mu.Unlock()
	if seen {
		e.refuse(w, now, ingest.KindSignature, 0, "")
		return
	}
	if kind, retry, into, refused := e.gateRead(signer); refused {
		e.refuse(w, now, kind, retry, into)
		return
	}
	e.mu.Lock()
	raw := e.exports[signer]
	e.mu.Unlock()
	if raw == nil {
		http.NotFound(w, r)
		return
	}
	if d, err := export.Verify(Public(RootKey()), raw, now); err != nil || d.ID != signer {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(raw)
}

func (e *Edge) redirect(w http.ResponseWriter, r *http.Request) {
	now := e.now()
	if kind, retry, _, refused := e.gateRead(""); refused {
		e.refuse(w, now, kind, retry, "")
		return
	}
	k := referralKey{r.PathValue("provider"), r.PathValue("plan")}
	e.mu.Lock()
	target, ok := e.referrals[k]
	if ok && r.Method == http.MethodGet && len(e.clicks) < e.maxBatches {
		e.clicks = append(e.clicks, Click{Provider: k.provider, Plan: k.plan, At: now})
	}
	e.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Location", target)
	w.WriteHeader(http.StatusFound)
}

func SealExport(popID string, recipient hpke.PublicKey, plaintext []byte, now time.Time) ([]byte, error) {
	c, err := Cert(BundleKey(), bundle.PurposeBundle)
	if err != nil {
		return nil, err
	}
	return export.Seal(BundleKey(), c, popID, recipient, plaintext, now)
}

func ExportRequest(ctx context.Context, s sign.Signer, recipient hpke.PublicKey, now time.Time) (*http.Request, error) {
	body, err := export.EncodeRequest(recipient)
	if err != nil {
		return nil, err
	}
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, export.Path(s.ID()), bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	sign.SignRequest(r, s, body, now)
	return r, nil
}

func ExportRead(ctx context.Context, s sign.Signer, now time.Time) (*http.Request, error) {
	r := httptest.NewRequestWithContext(ctx, http.MethodGet, export.Path(s.ID()), nil)
	if err := export.SignRead(r, s, now); err != nil {
		return nil, err
	}
	return r, nil
}

func (e *Edge) record(rec Request, nonce string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.requests) >= e.maxBatches {
		return true
	}
	if nonce != "" {
		e.merges[nonce] = true
	}
	e.requests = append(e.requests, rec)
	return false
}

func (e *Edge) gateRead(popID string) (ingest.ErrorKind, time.Duration, string, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if popID != "" {
		if into, ok := e.merged[popID]; ok {
			return ingest.KindMerged, 0, into, true
		}
		if e.deleted[popID] {
			return ingest.KindDeleted, 0, "", true
		}
	}
	if e.failRead.kind != "" && e.failRead.left > 0 {
		f := e.failRead
		e.failRead.left--
		return f.kind, f.retryAfter, "", true
	}
	return "", 0, "", false
}
