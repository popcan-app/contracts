package join

import (
	"bytes"
	"crypto/hmac"
	"sync"
	"time"
)

const (
	DefaultMaxAttempts = 5
	DefaultMaxTokens   = 4
)

type Config struct {
	MaxAttempts int
	MaxTokens   int
}

type Registry struct {
	mu     sync.Mutex
	cfg    Config
	tokens map[TokenID]*entry
}

type entry struct {
	token    Token
	attempts int
	used     bool
	revoked  bool
	pending  *MainSession
}

func (e *entry) live() bool { return !e.used && !e.revoked }

func NewRegistry(cfg Config) *Registry {
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = DefaultMaxAttempts
	}
	if cfg.MaxTokens <= 0 {
		cfg.MaxTokens = DefaultMaxTokens
	}
	return &Registry{cfg: cfg, tokens: make(map[TokenID]*entry, cfg.MaxTokens)}
}

func (r *Registry) Add(t Token, now time.Time) error {
	if _, err := EncodeToken(t); err != nil {
		return err
	}
	if now.Unix() >= t.Expires {
		return ErrExpired
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.prune(now)
	id := t.ID()
	if _, ok := r.tokens[id]; ok {
		return ErrToken
	}
	if r.countLive() >= r.cfg.MaxTokens {
		return ErrFull
	}
	t.Main = bytes.Clone(t.Main)
	t.Hints = append([]Hint(nil), t.Hints...)
	r.tokens[id] = &entry{token: t}
	return nil
}

func (r *Registry) Revoke(id TokenID) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.tokens[id]
	if !ok || e.revoked {
		return false
	}
	e.revoked, e.pending = true, nil
	return true
}

func (r *Registry) Live(now time.Time) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.prune(now)
	return r.countLive()
}

func (r *Registry) countLive() int {
	n := 0
	for _, e := range r.tokens {
		if e.live() {
			n++
		}
	}
	return n
}

func (r *Registry) prune(now time.Time) {
	for id, e := range r.tokens {
		if now.Unix() >= e.token.Expires {
			delete(r.tokens, id)
		}
	}
}

func (r *Registry) begin(s *MainSession, h hello, now time.Time) ([SecretSize]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.tokens[h.TokenID]
	if !ok || !bytes.Equal(e.token.Main, s.main) {
		return [SecretSize]byte{}, ErrUnknownToken
	}
	want := proofOf(e.token.Secret, s.main, s.joiner, h.Commit)
	if !hmac.Equal(want[:], h.Proof[:]) {
		return [SecretSize]byte{}, ErrProof
	}
	if _, err := r.check(h.TokenID, now); err != nil {
		return [SecretSize]byte{}, err
	}
	switch {
	case e.attempts >= r.cfg.MaxAttempts:
		return [SecretSize]byte{}, ErrAttempts
	case e.pending != nil:
		return [SecretSize]byte{}, ErrBusy
	}
	e.attempts++
	e.pending = s
	return e.token.Secret, nil
}

func (r *Registry) release(id TokenID, s *MainSession) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e, ok := r.tokens[id]; ok && e.pending == s {
		e.pending = nil
	}
}

func (r *Registry) live(id TokenID, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, err := r.check(id, now)
	return err
}

func (r *Registry) consume(id TokenID, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, err := r.check(id, now)
	if err != nil {
		return err
	}
	e.used = true
	return nil
}

func (r *Registry) check(id TokenID, now time.Time) (*entry, error) {
	e, ok := r.tokens[id]
	switch {
	case !ok, e.revoked:
		return nil, ErrUnknownToken
	case now.Unix() >= e.token.Expires:
		return nil, ErrExpired
	case e.used:
		return nil, ErrUsed
	}
	return e, nil
}
