package tickets

import (
	"crypto/ed25519"
	"crypto/hpke"
	"errors"
	"slices"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/internal/check"
	"github.com/popcan-app/contracts/internal/suite"
)

const (
	StateWaitsUs  = "waits-us"
	StateWaitsYou = "waits-you"
	StateClosed   = "closed"
	StateDeleted  = "deleted"

	ByYou  = "you"
	ByUs   = "us"
	ByTime = "time"

	WhyMode       = bundle.WhyMode
	WhyActive     = bundle.WhyActive
	WhyDay        = bundle.WhyDay
	WhyUnanswered = "unanswered"
	WhyBlocked    = "blocked"
	WhyClosed     = "closed"
	WhyDeleted    = "deleted"
	WhyDate       = "date"
	WhyKind       = "kind"
	WhyUnknown    = "unknown"
)

func States() []string {
	return []string{StateWaitsUs, StateWaitsYou, StateClosed, StateDeleted}
}

func Closers() []string { return []string{ByYou, ByUs, ByTime} }

func Whys() []string {
	return []string{WhyActive, WhyDay, WhyUnanswered, WhyMode, WhyBlocked, WhyClosed, WhyDeleted, WhyDate, WhyKind}
}

type Box struct {
	V         int       `json:"v"`
	ID        string    `json:"id"`
	Revision  int64     `json:"revision"`
	IssuedAt  time.Time `json:"issuedAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	Suite     string    `json:"suite"`
	Sealed    []byte    `json:"sealed"`
}

type Contents struct {
	V       int      `json:"v"`
	Got     []Got    `json:"got"`
	Threads []Thread `json:"threads"`
}

type Got struct {
	ID  string `json:"id"`
	Why string `json:"why,omitempty"`
}

type Thread struct {
	Ticket      string    `json:"ticket"`
	Ours        bool      `json:"ours,omitempty"`
	Topic       string    `json:"topic"`
	State       string    `json:"state"`
	ClosedBy    string    `json:"closedBy,omitempty"`
	ReopenUntil time.Time `json:"reopenUntil,omitzero"`
	Said        int       `json:"said"`
	Messages    []Message `json:"messages,omitempty"`
}

type Message struct {
	ID   string    `json:"id"`
	At   time.Time `json:"at"`
	Text string    `json:"text"`
	New  bool      `json:"new,omitempty"`
}

func (Box) Kind() bundle.Kind { return bundle.KindBox }

func (b Box) Validate() error {
	canonicalID, err := id.Canonical(b.ID)
	switch {
	case b.V != Version, err != nil, canonicalID != b.ID, b.Revision < 1, b.Suite != Suite:
		return ErrBox
	case !check.Time(b.IssuedAt), !check.Time(b.ExpiresAt), !b.ExpiresAt.Equal(b.IssuedAt.Add(BoxLifetime)):
		return ErrBox
	case len(b.Sealed) > MaxContents+suite.Overhead:
		return ErrTooLarge
	case len(b.Sealed) < suite.Overhead:
		return ErrBox
	}
	return nil
}

func SealBox(key ed25519.PrivateKey, cert bundle.Certificate, popID string, to []byte, revision int64, c Contents, now time.Time) ([]byte, error) {
	canonicalID, err := id.Canonical(popID)
	if err != nil {
		return nil, ErrWrongID
	}
	if err := c.validate(false); err != nil {
		return nil, err
	}
	plain, err := bundle.Marshal(c)
	if err != nil {
		return nil, invalid("contents")
	}
	if len(plain) > MaxContents {
		return nil, ErrTooLarge
	}
	issued := now.UTC().Truncate(time.Second)
	b := Box{V: Version, ID: canonicalID, Revision: revision, IssuedAt: issued, ExpiresAt: issued.Add(BoxLifetime), Suite: Suite}
	if b.Sealed, err = sealTo(to, b.info(), plain, boxStep); err != nil {
		return nil, err
	}
	env, err := bundle.Seal(key, cert, b)
	if err != nil {
		return nil, err
	}
	return env.Encode()
}

func (b Box) info() []byte { return info(boxInfo, b.ID, revisionText(b.Revision)) }

func VerifyBox(root ed25519.PublicKey, raw []byte, now time.Time) (Box, error) {
	if len(raw) > MaxBox {
		return Box{}, ErrTooLarge
	}
	env, err := bundle.DecodeEnvelope(raw)
	if err != nil || env.Kind != bundle.KindBox {
		return Box{}, ErrBox
	}
	var b Box
	if err := bundle.OpenInto(root, env, now, bundle.KindBox, &b); err != nil {
		if errors.Is(err, bundle.ErrPayload) || errors.Is(err, bundle.ErrInvalid) {
			return Box{}, ErrBox
		}
		return Box{}, err
	}
	if err := b.Validate(); err != nil {
		return Box{}, err
	}
	if !now.Before(b.ExpiresAt) {
		return Box{}, ErrExpired
	}
	return b, nil
}

func OpenBox(root ed25519.PublicKey, raw []byte, now time.Time, wantID string, priv hpke.PrivateKey) (Box, Contents, error) {
	b, err := VerifyBox(root, raw, now)
	if err != nil {
		return Box{}, Contents{}, err
	}
	want, err := id.Canonical(wantID)
	if err != nil || want != b.ID {
		return Box{}, Contents{}, ErrWrongID
	}
	if !usable(priv) {
		return Box{}, Contents{}, ErrKey
	}
	plain, err := suite.Open(priv, b.info(), b.Sealed)
	if err != nil {
		return Box{}, Contents{}, ErrSealed
	}
	c, err := decodeContents(plain)
	if err != nil {
		return Box{}, Contents{}, err
	}
	return b, c, nil
}

func decodeContents(plain []byte) (Contents, error) {
	var c Contents
	if err := read(plain, &c, "contents"); err != nil {
		return Contents{}, err
	}
	for i := range c.Got {
		if why := &c.Got[i].Why; *why != "" && !check.Settle(why, Whys(), WhyUnknown) {
			return Contents{}, invalid("contents.got.why")
		}
	}
	for i := range c.Threads {
		t := &c.Threads[i]
		if !check.Settle(&t.Topic, bundle.Topics(), bundle.TopicOther) {
			return Contents{}, invalid("contents.threads.topic")
		}
		if !check.Settle(&t.State, States(), "") {
			return Contents{}, invalid("contents.threads.state")
		}
		needed := t.State == StateClosed || t.State == StateDeleted
		if (needed || t.ClosedBy != "") && !check.Settle(&t.ClosedBy, Closers(), "") {
			return Contents{}, invalid("contents.threads.closedBy")
		}
	}
	if err := c.validate(true); err != nil {
		return Contents{}, err
	}
	return c, nil
}

func (c Contents) validate(read bool) error {
	switch {
	case c.V != Version:
		return invalid("contents.v")
	case len(c.Got) > MaxGot:
		return invalid("contents.got")
	case len(c.Threads) > MaxThreads:
		return invalid("contents.threads")
	}
	seen := map[string]bool{}
	for _, g := range c.Got {
		if !ValidID(g.ID) || seen[g.ID] {
			return invalid("contents.got.id")
		}
		seen[g.ID] = true
		if g.Why != "" && !slices.Contains(Whys(), g.Why) && (!read || g.Why != WhyUnknown) {
			return invalid("contents.got.why")
		}
	}
	tickets, messages := map[string]bool{}, map[string]bool{}
	for _, t := range c.Threads {
		if !ValidID(t.Ticket) || tickets[t.Ticket] {
			return invalid("contents.threads.ticket")
		}
		tickets[t.Ticket] = true
		if err := t.validate(read, messages); err != nil {
			return err
		}
	}
	return nil
}

func (t Thread) validate(read bool, seen map[string]bool) error {
	ended := t.State == StateClosed || t.State == StateDeleted
	later := read && t.State == ""
	switch {
	case !slices.Contains(bundle.Topics(), t.Topic):
		return invalid("contents.threads.topic")
	case !later && !slices.Contains(States(), t.State):
		return invalid("contents.threads.state")
	case ended && !slices.Contains(Closers(), t.ClosedBy) && (!read || t.ClosedBy != ""), !ended && !later && t.ClosedBy != "":
		return invalid("contents.threads.closedBy")
	case !t.ReopenUntil.IsZero() && (!check.Time(t.ReopenUntil) || (t.State != StateClosed && !later)):
		return invalid("contents.threads.reopenUntil")
	case t.Said < len(t.Messages) || t.Said > MaxSaid:
		return invalid("contents.threads.said")
	case len(t.Messages) > Recent || (t.State == StateDeleted && len(t.Messages) > 0):
		return invalid("contents.threads.messages")
	}
	for i, m := range t.Messages {
		switch {
		case !ValidID(m.ID) || seen[m.ID]:
			return invalid("contents.threads.messages.id")
		case !check.Time(m.At) || (i > 0 && m.At.Before(t.Messages[i-1].At)):
			return invalid("contents.threads.messages.at")
		case !textOK(m.Text):
			return invalid("contents.threads.messages.text")
		}
		seen[m.ID] = true
	}
	return nil
}
