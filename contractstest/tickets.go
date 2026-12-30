package contractstest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/ingest"
	"github.com/popcan-app/contracts/sign"
	"github.com/popcan-app/contracts/tickets"
)

type SealedLetter struct {
	ID       string
	Method   string
	Target   string
	Header   http.Header
	Body     []byte
	SignedAt time.Time
	Received time.Time
}

type letterKey struct {
	id   string
	body [sha256.Size]byte
}

func (e *Edge) Letters() []SealedLetter {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.letters)
}

func (e *Edge) DropLetters() int {
	return len(e.takeHeld())
}

func (e *Edge) SetBox(popID string, raw []byte) {
	key, err := id.Canonical(popID)
	if err != nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if raw == nil {
		delete(e.boxes, key)
		return
	}
	e.boxes[key] = raw
}

func (e *Edge) Box(popID string) []byte {
	key, err := id.Canonical(popID)
	if err != nil {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return bytes.Clone(e.boxes[key])
}

func (e *Edge) FailNextLetter(kind ingest.ErrorKind, retryAfter time.Duration, n int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.failLetter = failure{kind: kind, retryAfter: retryAfter, left: n}
}

func (e *Edge) FailNextBox(kind ingest.ErrorKind, retryAfter time.Duration, n int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.failBox = failure{kind: kind, retryAfter: retryAfter, left: n}
}

func (e *Edge) postLetter(w http.ResponseWriter, r *http.Request) {
	now := e.now()
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, tickets.MaxRequest))
	if err != nil {
		kind := ingest.KindShape
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			kind = ingest.KindTooLarge
		}
		e.refuse(w, now, kind, 0, "")
		return
	}
	signer, err := tickets.VerifyLetter(r, body, now, sign.Window)
	if err != nil {
		e.refuse(w, now, signatureKind(err), 0, "")
		return
	}
	if kind, retry, into, refused := e.gateTickets(signer, &e.failLetter); refused {
		e.refuse(w, now, kind, retry, into)
		return
	}
	if len(r.Header.Values("Content-Encoding")) > 0 || tickets.Check(body) != nil {
		e.refuse(w, now, ingest.KindShape, 0, "")
		return
	}
	signedAt, err := sign.SentAt(r.Header)
	if err != nil {
		e.refuse(w, now, ingest.KindClock, 0, "")
		return
	}
	if full := e.hold(SealedLetter{
		ID: signer, Method: r.Method, Target: sign.RequestTarget(r), Header: r.Header.Clone(),
		Body: body, SignedAt: signedAt, Received: now,
	}); full {
		e.refuse(w, now, ingest.KindUnavailable, time.Minute, "")
		return
	}
	writeJSON(w, http.StatusAccepted, ingest.Accepted{ServerTime: now, Accepted: true})
}

func (e *Edge) getBox(w http.ResponseWriter, r *http.Request) {
	now := e.now()
	w.Header().Set("Cache-Control", "no-store")
	signer, err := tickets.VerifyRead(r, now, sign.Window)
	if err != nil {
		e.refuse(w, now, signatureKind(err), 0, "")
		return
	}
	if kind, retry, into, refused := e.gateTickets(signer, &e.failBox); refused {
		e.refuse(w, now, kind, retry, into)
		return
	}
	raw := e.Box(signer)
	if raw == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(raw)
}

func (e *Edge) gateTickets(popID string, fail *failure) (ingest.ErrorKind, time.Duration, string, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if into, ok := e.merged[popID]; ok {
		return ingest.KindMerged, 0, into, true
	}
	if e.deleted[popID] {
		return ingest.KindDeleted, 0, "", true
	}
	if fail.kind != "" && fail.left > 0 {
		fail.left--
		return fail.kind, fail.retryAfter, "", true
	}
	return "", 0, "", false
}

func (e *Edge) hold(l SealedLetter) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	key := letterKey{id: l.ID, body: sha256.Sum256(l.Body)}
	if e.lettersSeen[key] {
		return false
	}
	if len(e.letters) >= e.maxBatches {
		return true
	}
	e.lettersSeen[key] = true
	e.letters = append(e.letters, l)
	e.held = append(e.held, l)
	return false
}

func (e *Edge) takeHeld() []SealedLetter {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := slices.DeleteFunc(e.held, func(l SealedLetter) bool {
		_, merged := e.merged[l.ID]
		return merged || e.deleted[l.ID]
	})
	e.held = nil
	return out
}

func Help(key bundle.TicketKey) *bundle.Help {
	return &bundle.Help{
		Mode:   bundle.HelpOpen,
		Limits: bundle.HelpLimits{Active: 2, Unanswered: 5, PerDay: 3},
		Key:    &key,
		Articles: []bundle.Article{
			{ID: "phone-stays-black", Topic: bundle.TopicPhone, Texts: map[string]bundle.ArticleText{
				"en": {Title: "The phone stays black", Body: "Restart it once.\nThen look at the free memory."},
			}},
			{ID: "no-free-disk", Topic: bundle.TopicOther, Texts: map[string]bundle.ArticleText{
				"en": {Title: "The disk is full", Body: "Remove old backups."},
			}},
		},
	}
}

func SealBox(popID string, to []byte, revision int64, c tickets.Contents, now time.Time) ([]byte, error) {
	cert, err := Cert(BundleKey(), bundle.PurposeBundle)
	if err != nil {
		return nil, err
	}
	return tickets.SealBox(BundleKey(), cert, popID, to, revision, c, now)
}

func LetterRequest(ctx context.Context, s sign.Signer, key bundle.TicketKey, l tickets.Letter, now time.Time) (*http.Request, error) {
	body, err := tickets.Seal(key, s.ID(), l)
	if err != nil {
		return nil, err
	}
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, tickets.Path(s.ID()), bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if err := tickets.SignLetter(r, s, body, now); err != nil {
		return nil, err
	}
	return r, nil
}

func BoxRequest(ctx context.Context, s sign.Signer, now time.Time) (*http.Request, error) {
	r := httptest.NewRequestWithContext(ctx, http.MethodGet, tickets.Path(s.ID()), nil)
	if err := tickets.SignRead(r, s, now); err != nil {
		return nil, err
	}
	return r, nil
}
