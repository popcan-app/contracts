package contractstest

import (
	"cmp"
	"crypto/hpke"
	"crypto/sha256"
	"errors"
	"maps"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/internal/suite"
	"github.com/popcan-app/contracts/tickets"
)

const deskMemory = 40 * 24 * time.Hour

var (
	ErrDeskTicket = errors.New("contractstest: the desk has no such talk, or not in this state")
	ErrDeskValue  = errors.New("contractstest: the desk cannot send this value")
)

type Taken struct {
	ID       string
	SignedAt time.Time
	Letter   tickets.Letter
	Why      string
	Err      error
}

type Desk struct {
	edge *Edge

	mu        sync.Mutex
	key       hpke.PrivateKey
	keys      int
	people    people
	history   []people
	revisions map[string]int64
	refuseWhy string
	refuseN   int
}

type people map[string]*person

type person struct {
	public []byte
	got    []heard
	talks  []talk
}

type heard struct {
	tickets.Got
	at time.Time
}

type talk struct {
	ticket, topic, state, closedBy string

	ours     bool
	changed  time.Time
	left     time.Time
	lastText time.Time
	said     int
	messages []tickets.Message
}

func (ps people) clone() people {
	out := make(people, len(ps))
	for popID, p := range ps {
		c := &person{public: p.public, got: slices.Clone(p.got), talks: slices.Clone(p.talks)}
		for i := range c.talks {
			c.talks[i].messages = slices.Clone(c.talks[i].messages)
		}
		out[popID] = c
	}
	return out
}

func (ps people) of(popID string) *person {
	if ps[popID] == nil {
		ps[popID] = &person{}
	}
	return ps[popID]
}

func NewDesk(e *Edge) (*Desk, error) {
	d := &Desk{edge: e, people: people{}, revisions: map[string]int64{}}
	return d, d.ChangeKey()
}

func (d *Desk) Key() bundle.TicketKey {
	d.mu.Lock()
	defer d.mu.Unlock()
	return tickets.PublicKey(d.key)
}

func (d *Desk) ChangeKey() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	seed := sha256.Sum256([]byte("contractstest desk key, never use outside tests: " + strconv.Itoa(d.keys+1)))
	key, err := suite.KEM().NewPrivateKey(seed[:])
	if err != nil {
		return err
	}
	d.key = key
	d.keys++
	return nil
}

func (d *Desk) Take() ([]Taken, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	d.people.purge(now)
	touched := map[string]bool{}
	var out []Taken
	for _, sealed := range d.edge.takeHeld() {
		popID, signedAt, l, err := tickets.Open([]hpke.PrivateKey{d.key}, sealed.Method, sealed.Target, sealed.Header, sealed.Body, now)
		if err != nil {
			out = append(out, Taken{ID: sealed.ID, SignedAt: sealed.SignedAt, Err: err})
			continue
		}
		if len(d.history) >= d.edge.maxBatches {
			d.history = slices.Delete(d.history, 0, 1)
		}
		d.history = append(d.history, d.people.clone())
		why := d.apply(d.people.of(popID), l, signedAt, now)
		out = append(out, Taken{ID: popID, SignedAt: signedAt, Letter: l, Why: why})
		touched[popID] = true
	}
	return out, d.publish(slices.Sorted(maps.Keys(touched)), now)
}

func (d *Desk) apply(p *person, l tickets.Letter, signedAt, now time.Time) string {
	switch l.Kind {
	case tickets.KindHello:
		p.public = l.Public
		return ""
	case tickets.KindReceipt:
		for i := range p.talks {
			for j := range p.talks[i].messages {
				if m := &p.talks[i].messages[j]; slices.Contains(l.Got, m.ID) {
					m.New = false
				}
			}
		}
		return ""
	}
	h := heard{ID: l.ID, at: now}
	if i := slices.IndexFunc(p.got, func(g heard) bool { return g.ID == l.ID }); i >= 0 {
		h.Why = p.got[i].Why
		p.got = slices.Delete(p.got, i, i+1)
	} else {
		h.Why = d.write(p, l, signedAt, now)
	}
	p.got = slices.Insert(p.got, 0, h)
	return h.Why
}

func (d *Desk) write(p *person, l tickets.Letter, signedAt, now time.Time) string {
	t := p.talk(l.Ticket)
	switch {
	case l.Kind == tickets.KindDelete:
		if t == nil {
			p.talks = append(p.talks, talk{ticket: l.Ticket, topic: bundle.TopicOther})
			t = &p.talks[len(p.talks)-1]
		}
		if t.state != tickets.StateDeleted {
			t.end(tickets.StateDeleted, tickets.ByYou, now)
		}
		return ""
	case l.Kind != tickets.KindText && l.Kind != tickets.KindClose:
		return tickets.WhyKind
	case t != nil && t.state == tickets.StateDeleted:
		return tickets.WhyDeleted
	case l.At.After(signedAt) || l.At.Before(now.Add(-tickets.LetterLifetime)):
		return tickets.WhyDate
	case l.Kind == tickets.KindClose:
		if t != nil && !t.lastText.After(l.At) {
			t.left = later(t.left, l.At)
			if t.state != tickets.StateClosed {
				t.end(tickets.StateClosed, tickets.ByYou, now)
			}
		}
		return ""
	case d.refuseN > 0:
		d.refuseN--
		return d.refuseWhy
	case t != nil && t.final(now):
		return tickets.WhyClosed
	}
	if t == nil {
		p.talks = append(p.talks, talk{ticket: l.Ticket, topic: l.Topic})
		t = &p.talks[len(p.talks)-1]
	}
	t.lastText = later(t.lastText, l.At)
	if t.state != tickets.StateClosed || !l.At.Before(t.left) {
		t.state, t.closedBy, t.changed = tickets.StateWaitsUs, "", now
	}
	return ""
}

func (d *Desk) Answer(popID, ticket, text string) (string, error) {
	var message string
	err := d.act(popID, func(p *person, now time.Time) error {
		t := p.talk(ticket)
		if t == nil || t.state == tickets.StateDeleted {
			return ErrDeskTicket
		}
		var err error
		message, err = t.say(text, now)
		return err
	})
	return message, err
}

func (d *Desk) Notice(popID, topic, text string) (ticket, message string, err error) {
	ticket = tickets.NewID()
	err = d.act(popID, func(p *person, now time.Time) error {
		if !slices.Contains(bundle.Topics(), topic) {
			return ErrDeskValue
		}
		t := talk{ticket: ticket, topic: topic, ours: true}
		var err error
		message, err = t.say(text, now)
		p.talks = append(p.talks, t)
		return err
	})
	if err != nil {
		return "", "", err
	}
	return ticket, message, nil
}

func (d *Desk) Close(popID, ticket, by string) error {
	return d.act(popID, func(p *person, now time.Time) error {
		t := p.talk(ticket)
		if t == nil || t.state == tickets.StateDeleted || t.state == tickets.StateClosed {
			return ErrDeskTicket
		}
		if by == tickets.ByYou {
			t.left = later(t.left, now)
		}
		return t.endBy(tickets.StateClosed, by, now)
	})
}

func (d *Desk) Delete(popID, ticket, by string) error {
	return d.act(popID, func(p *person, now time.Time) error {
		t := p.talk(ticket)
		if t == nil || t.state == tickets.StateDeleted {
			return ErrDeskTicket
		}
		return t.endBy(tickets.StateDeleted, by, now)
	})
}

func (d *Desk) Refuse(why string, n int) error {
	if !slices.Contains(tickets.Whys(), why) {
		return ErrDeskValue
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.refuseWhy, d.refuseN = why, n
	return nil
}

func (d *Desk) Forget(n int) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	n = min(n, len(d.history))
	if n <= 0 {
		return nil
	}
	at := len(d.history) - n
	d.people = d.history[at]
	d.history = d.history[:at]
	return d.publish(slices.Sorted(maps.Keys(d.people)), d.now())
}

func (d *Desk) Waiting(popID string) bool {
	key, err := id.Canonical(popID)
	if err != nil {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	p := d.people[key]
	return p != nil && slices.ContainsFunc(p.talks, talk.unconfirmed)
}

func (d *Desk) act(popID string, do func(*person, time.Time) error) error {
	key, err := id.Canonical(popID)
	if err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	before := d.people.clone()
	err = do(d.people.of(key), now)
	if err == nil {
		err = d.publish([]string{key}, now)
	}
	if err != nil {
		d.people = before
	}
	return err
}

func (d *Desk) publish(popIDs []string, now time.Time) error {
	var failed error
	for _, popID := range popIDs {
		p := d.people[popID]
		if p.public == nil {
			continue
		}
		revision := max(d.revisions[popID]+1, now.UnixMilli())
		raw, err := SealBox(popID, p.public, revision, p.contents(now), now)
		if err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		d.revisions[popID] = revision
		d.edge.SetBox(popID, raw)
	}
	return failed
}

func (d *Desk) now() time.Time { return d.edge.now().UTC().Truncate(time.Second) }

func (ps people) purge(now time.Time) {
	since := now.Add(-deskMemory)
	for _, p := range ps {
		p.got = slices.DeleteFunc(p.got, func(g heard) bool { return g.at.Before(since) })
		p.talks = slices.DeleteFunc(p.talks, func(t talk) bool { return t.state == tickets.StateDeleted && t.changed.Before(since) })
	}
}

func (p *person) talk(ticket string) *talk {
	i := slices.IndexFunc(p.talks, func(t talk) bool { return t.ticket == ticket })
	if i < 0 {
		return nil
	}
	return &p.talks[i]
}

func (p *person) contents(now time.Time) tickets.Contents {
	c := tickets.Contents{V: tickets.Version, Got: []tickets.Got{}, Threads: []tickets.Thread{}}
	for _, g := range p.got[:min(len(p.got), tickets.MaxGot)] {
		c.Got = append(c.Got, g.Got)
	}
	talks := slices.DeleteFunc(slices.Clone(p.talks), func(t talk) bool {
		return !t.open() && !t.unconfirmed() && t.changed.Before(now.Add(-deskMemory))
	})
	slices.SortStableFunc(talks, func(a, b talk) int {
		return cmp.Or(cmp.Compare(a.rank(), b.rank()), b.changed.Compare(a.changed))
	})
	for _, t := range talks[:min(len(talks), tickets.MaxThreads)] {
		c.Threads = append(c.Threads, t.thread(now))
	}
	return c
}

func (t talk) open() bool {
	return t.state == tickets.StateWaitsUs || t.state == tickets.StateWaitsYou
}

func (t talk) final(now time.Time) bool {
	return t.state == tickets.StateClosed && now.After(t.changed.Add(bundle.ReopenFor))
}

func (t talk) unconfirmed() bool {
	return slices.ContainsFunc(t.messages, func(m tickets.Message) bool { return m.New })
}

func (t talk) rank() int {
	switch {
	case t.open():
		return 0
	case t.unconfirmed():
		return 1
	}
	return 2
}

func (t *talk) say(text string, now time.Time) (string, error) {
	if text == "" || tickets.Clean(text) != text || tickets.Size(text) > tickets.MaxText {
		return "", ErrDeskValue
	}
	m := tickets.Message{ID: tickets.NewID(), At: now, Text: text, New: true}
	if n := len(t.messages); n > 0 {
		m.At = later(now, t.messages[n-1].At)
	}
	t.messages = append(t.messages, m)
	t.said++
	t.state, t.closedBy, t.changed = tickets.StateWaitsYou, "", now
	return m.ID, nil
}

func (t *talk) endBy(state, by string, now time.Time) error {
	if !slices.Contains(tickets.Closers(), by) {
		return ErrDeskValue
	}
	t.end(state, by, now)
	return nil
}

func (t *talk) end(state, by string, now time.Time) {
	t.state, t.closedBy, t.changed = state, by, now
	if state == tickets.StateDeleted {
		t.messages = nil
	}
}

func (t talk) thread(now time.Time) tickets.Thread {
	out := tickets.Thread{
		Ticket: t.ticket, Ours: t.ours, Topic: t.topic, State: t.state, ClosedBy: t.closedBy, Said: t.said,
		Messages: t.shown(now),
	}
	if t.state == tickets.StateClosed {
		out.ReopenUntil = t.changed.Add(bundle.ReopenFor)
	}
	return out
}

func (t talk) shown(now time.Time) []tickets.Message {
	fresh := 0
	for _, m := range t.messages {
		if m.New {
			fresh++
		}
	}
	known := max(tickets.Recent-fresh, 0)
	if t.final(now) {
		known = 0
	}
	skip := len(t.messages) - fresh - known
	var out []tickets.Message
	for _, m := range t.messages {
		if !m.New && skip > 0 {
			skip--
			continue
		}
		if len(out) < tickets.Recent {
			out = append(out, m)
		}
	}
	return out
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
