package contractstest

import (
	"crypto/hpke"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/ingest"
	"github.com/popcan-app/contracts/sign"
	"github.com/popcan-app/contracts/tickets"
)

type server struct {
	t    testing.TB
	who  *id.Identity
	priv hpke.PrivateKey
	edge *Edge
	desk *Desk
	now  *time.Time
}

func newServer(t testing.TB) *server {
	t.Helper()
	now := Epoch()
	s := &server{t: t, now: &now}
	s.edge = NewEdge(Config{Now: func() time.Time { return now }})
	var err error
	if s.desk, err = NewDesk(s.edge); err != nil {
		t.Fatal(err)
	}
	s.as(1)
	return s
}

func (s *server) as(n int) {
	s.t.Helper()
	var err error
	if s.who, err = Identity(n); err != nil {
		s.t.Fatal(err)
	}
	if s.priv, err = tickets.ServerKey(s.who.Mnemonic()); err != nil {
		s.t.Fatal(err)
	}
}

func (s *server) letter(kind, ticket string) tickets.Letter {
	l := tickets.Letter{V: tickets.Version, ID: tickets.NewID(), Kind: kind, At: *s.now}
	switch kind {
	case tickets.KindHello:
		l.Public = s.priv.PublicKey().Bytes()
	case tickets.KindText:
		l.Ticket, l.Topic, l.Text = ticket, bundle.TopicPhone, "The phone stays black."
	default:
		l.Ticket = ticket
	}
	return l
}

func (s *server) request(l tickets.Letter) *http.Request {
	s.t.Helper()
	r, err := LetterRequest(s.t.Context(), s.who, s.desk.Key(), l, *s.now)
	if err != nil {
		s.t.Fatal(err)
	}
	return r
}

func (s *server) send(letters ...tickets.Letter) {
	s.t.Helper()
	for _, l := range letters {
		if w := serve(s.edge, s.request(l)); w.Code != http.StatusAccepted {
			s.t.Fatalf("letter %s: %d %s", l.Kind, w.Code, w.Body)
		}
	}
}

func (s *server) take() []Taken {
	s.t.Helper()
	got, err := s.desk.Take()
	if err != nil {
		s.t.Fatal(err)
	}
	return got
}

func (s *server) raw() []byte {
	s.t.Helper()
	r, err := BoxRequest(s.t.Context(), s.who, *s.now)
	if err != nil {
		s.t.Fatal(err)
	}
	w := serve(s.edge, r)
	if w.Header().Get("Cache-Control") != "no-store" {
		s.t.Fatal("a box may be cached")
	}
	switch w.Code {
	case http.StatusOK:
		return w.Body.Bytes()
	case http.StatusNotFound:
		return nil
	}
	s.t.Fatalf("box: %d %s", w.Code, w.Body)
	return nil
}

func (s *server) box() (tickets.Box, tickets.Contents) {
	s.t.Helper()
	b, c, err := tickets.OpenBox(Public(RootKey()), s.raw(), *s.now, s.who.ID(), s.priv)
	if err != nil {
		s.t.Fatal(err)
	}
	return b, c
}

func (s *server) thread(ticket string) tickets.Thread {
	s.t.Helper()
	_, c := s.box()
	for _, t := range c.Threads {
		if t.Ticket == ticket {
			return t
		}
	}
	s.t.Fatal("the box has no such talk")
	return tickets.Thread{}
}

func (s *server) got(l tickets.Letter) (string, bool) {
	s.t.Helper()
	_, c := s.box()
	for _, g := range c.Got {
		if g.ID == l.ID {
			return g.Why, true
		}
	}
	return "", false
}

func (s *server) wait(d time.Duration) { *s.now = s.now.Add(d) }

func (s *server) answer(ticket, text string) string {
	s.t.Helper()
	message, err := s.desk.Answer(s.who.ID(), ticket, text)
	if err != nil {
		s.t.Fatal(err)
	}
	return message
}

func (s *server) must(err error) {
	s.t.Helper()
	if err != nil {
		s.t.Fatal(err)
	}
}

func TestALetterAndItsAnswer(t *testing.T) {
	s := newServer(t)
	ticket := tickets.NewID()
	text := s.letter(tickets.KindText, ticket)
	s.send(text)
	if s.take(); s.raw() != nil {
		t.Fatal("a box without a key to seal it to")
	}
	s.send(s.letter(tickets.KindHello, ""))
	s.take()
	if why, ok := s.got(text); !ok || why != "" {
		t.Fatalf("got = %q, %v", why, ok)
	}
	if th := s.thread(ticket); th.State != tickets.StateWaitsUs || th.Topic != bundle.TopicPhone || th.Ours {
		t.Fatalf("thread = %+v", th)
	}
	before, _ := s.box()
	message := s.answer(ticket, "Which version is it?")
	after, _ := s.box()
	th := s.thread(ticket)
	if after.Revision <= before.Revision || th.State != tickets.StateWaitsYou || th.Said != 1 || !th.Messages[0].New || th.Messages[0].ID != message {
		t.Fatalf("revision %d after %d, thread %+v", after.Revision, before.Revision, th)
	}
	if !s.desk.Waiting(s.who.ID()) || s.desk.Waiting(ident(t, 2).ID()) || s.desk.Waiting("nobody") {
		t.Fatal("waiting is wrong")
	}
	receipt := s.letter(tickets.KindReceipt, "")
	receipt.Ticket, receipt.Got = "", []string{message, tickets.NewID()}
	s.send(receipt)
	s.take()
	if th := s.thread(ticket); th.Messages[0].New || s.desk.Waiting(s.who.ID()) {
		t.Fatal("the receipt did not confirm")
	}
	if _, ok := s.got(receipt); ok {
		t.Fatal("a receipt is listed")
	}
}

func TestALostLetterIsMissingUntilItIsSentAgain(t *testing.T) {
	s := newServer(t)
	text := s.letter(tickets.KindText, tickets.NewID())
	s.send(s.letter(tickets.KindHello, ""))
	s.take()
	s.send(text)
	if n := s.edge.DropLetters(); n != 1 {
		t.Fatalf("dropped %d", n)
	}
	if got := s.take(); len(got) != 0 {
		t.Fatalf("took %+v", got)
	}
	if _, ok := s.got(text); ok {
		t.Fatal("a lost letter is listed")
	}
	s.wait(15 * time.Minute)
	s.send(text)
	s.take()
	s.send(text)
	s.take()
	_, c := s.box()
	if len(c.Got) != 1 || c.Got[0].ID != text.ID || len(c.Threads) != 1 {
		t.Fatalf("contents = %+v", c)
	}
	if n := len(s.edge.Letters()); n != 4 {
		t.Fatalf("the edge remembers %d letters", n)
	}
}

func TestForgetIsACoreFromABackup(t *testing.T) {
	s := newServer(t)
	first, second := s.letter(tickets.KindText, tickets.NewID()), s.letter(tickets.KindText, tickets.NewID())
	s.send(s.letter(tickets.KindHello, ""), first)
	s.take()
	s.answer(first.Ticket, "Kept.")
	s.send(second)
	s.take()
	s.answer(first.Ticket, "Lost.")
	before, _ := s.box()
	s.must(s.desk.Forget(1))
	after, c := s.box()
	if after.Revision <= before.Revision {
		t.Fatal("the revision went back")
	}
	if _, ok := s.got(second); ok || len(c.Threads) != 1 || len(c.Threads[0].Messages) != 1 || c.Threads[0].Messages[0].Text != "Kept." {
		t.Fatalf("contents = %+v", c)
	}
	s.send(second)
	s.take()
	if why, ok := s.got(second); !ok || why != "" {
		t.Fatal("the letter did not come back")
	}
	s.must(s.desk.Forget(0))
	s.must(s.desk.Forget(100))
	s.send(first)
	s.take()
	if kept, _ := s.box(); kept.Revision <= after.Revision {
		t.Fatal("the last box is gone")
	}
	if _, ok := s.got(second); !ok {
		t.Fatal("a core that has forgotten the server's key wrote a box")
	}
}

func TestAChangedKey(t *testing.T) {
	s := newServer(t)
	hello, text := s.letter(tickets.KindHello, ""), s.letter(tickets.KindText, tickets.NewID())
	old := s.desk.Key()
	s.send(hello, text)
	s.must(s.desk.ChangeKey())
	if tickets.KeyID(old.Public) == tickets.KeyID(s.desk.Key().Public) {
		t.Fatal("the key is the same")
	}
	got := s.take()
	if len(got) != 2 || !errors.Is(got[0].Err, tickets.ErrKey) || !errors.Is(got[1].Err, tickets.ErrKey) || got[1].ID != s.who.ID() || s.raw() != nil {
		t.Fatalf("took %+v", got)
	}
	s.send(hello, text)
	s.take()
	if _, ok := s.got(text); !ok {
		t.Fatal("the letter under the new key did not arrive")
	}
}

func TestRefusals(t *testing.T) {
	month := tickets.LetterLifetime
	tests := []struct {
		name string
		why  string
		run  func(s *server) tickets.Letter
	}{
		{"as told", tickets.WhyActive, func(s *server) tickets.Letter {
			s.must(s.desk.Refuse(tickets.WhyActive, 1))
			return s.letter(tickets.KindText, tickets.NewID())
		}},
		{"deleted talk", tickets.WhyDeleted, func(s *server) tickets.Letter {
			d := s.letter(tickets.KindDelete, tickets.NewID())
			s.send(d)
			return s.letter(tickets.KindText, d.Ticket)
		}},
		{"closed too long ago", tickets.WhyClosed, func(s *server) tickets.Letter {
			first := s.letter(tickets.KindText, tickets.NewID())
			s.send(first)
			s.take()
			s.must(s.desk.Close(s.who.ID(), first.Ticket, tickets.ByTime))
			s.wait(bundle.ReopenFor + time.Second)
			s.send(s.letter(tickets.KindHello, ""))
			return s.letter(tickets.KindText, first.Ticket)
		}},
		{"text too old", tickets.WhyDate, func(s *server) tickets.Letter {
			l := s.letter(tickets.KindText, tickets.NewID())
			l.At = l.At.Add(-month - time.Second)
			return l
		}},
		{"close from tomorrow", tickets.WhyDate, func(s *server) tickets.Letter {
			l := s.letter(tickets.KindClose, tickets.NewID())
			l.At = l.At.Add(time.Second)
			return l
		}},
		{"text of exactly 30 days", "", func(s *server) tickets.Letter {
			l := s.letter(tickets.KindText, tickets.NewID())
			l.At = l.At.Add(-month)
			return l
		}},
		{"old delete", "", func(s *server) tickets.Letter {
			l := s.letter(tickets.KindDelete, tickets.NewID())
			l.At = l.At.Add(-2 * month)
			return l
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t)
			s.send(s.letter(tickets.KindHello, ""))
			l := tt.run(s)
			s.send(l)
			taken := s.take()
			if last := taken[len(taken)-1]; last.Why != tt.why || last.Err != nil || last.Letter.ID != l.ID {
				t.Fatalf("taken = %+v", last)
			}
			if why, ok := s.got(l); !ok || why != tt.why {
				t.Fatalf("got = %q, %v, want %q", why, ok, tt.why)
			}
			s.send(l)
			s.take()
			if why, ok := s.got(l); !ok || why != tt.why {
				t.Fatalf("sent again: got = %q, %v, want %q", why, ok, tt.why)
			}
		})
	}
}

func TestStatesOfATalk(t *testing.T) {
	s := newServer(t)
	text := s.letter(tickets.KindText, tickets.NewID())
	ticket := text.Ticket
	s.send(s.letter(tickets.KindHello, ""), text)
	s.take()
	state := func(want, by string) {
		t.Helper()
		th := s.thread(ticket)
		if th.State != want || th.ClosedBy != by || th.ReopenUntil.IsZero() == (want == tickets.StateClosed) {
			t.Fatalf("thread = %+v, want %s by %q", th, want, by)
		}
	}
	before := s.letter(tickets.KindClose, ticket)
	before.At = text.At.Add(-time.Second)
	s.send(before)
	s.take()
	state(tickets.StateWaitsUs, "")

	s.wait(time.Minute)
	late := s.letter(tickets.KindText, ticket)
	s.wait(time.Minute)
	s.send(s.letter(tickets.KindClose, ticket))
	s.take()
	state(tickets.StateClosed, tickets.ByYou)
	s.send(late)
	s.take()
	state(tickets.StateClosed, tickets.ByYou)

	s.wait(time.Minute)
	s.send(s.letter(tickets.KindText, ticket))
	s.take()
	state(tickets.StateWaitsUs, "")
	s.must(s.desk.Close(s.who.ID(), ticket, tickets.ByUs))
	state(tickets.StateClosed, tickets.ByUs)
	s.answer(ticket, "One more thing.")
	state(tickets.StateWaitsYou, "")
	s.must(s.desk.Delete(s.who.ID(), ticket, tickets.ByYou))
	state(tickets.StateDeleted, tickets.ByYou)
	if th := s.thread(ticket); len(th.Messages) != 0 || s.desk.Waiting(s.who.ID()) {
		t.Fatalf("a deleted talk keeps %+v", th)
	}
	s.wait(41 * 24 * time.Hour)
	s.send(s.letter(tickets.KindHello, ""))
	s.take()
	if _, c := s.box(); len(c.Threads) != 0 || len(c.Got) != 0 {
		t.Fatalf("after 41 days: %+v", c)
	}
}

func TestANoticeBeforeTheServerHasAKey(t *testing.T) {
	s := newServer(t)
	ticket, message, err := s.desk.Notice(s.who.ID(), bundle.TopicSecurity, "Please look at this.")
	s.must(err)
	if s.raw() != nil || !s.desk.Waiting(s.who.ID()) {
		t.Fatal("a notice needs the state to be seen first")
	}
	s.send(s.letter(tickets.KindHello, ""))
	s.take()
	if th := s.thread(ticket); !th.Ours || th.Messages[0].ID != message || !th.Messages[0].New {
		t.Fatalf("thread = %+v", th)
	}
}

func TestMoreMessagesThanABoxShows(t *testing.T) {
	s := newServer(t)
	text := s.letter(tickets.KindText, tickets.NewID())
	s.send(s.letter(tickets.KindHello, ""), text)
	s.take()
	var ids []string
	for i := range 8 {
		ids = append(ids, s.answer(text.Ticket, fmt.Sprintf("Message %d.", i)))
	}
	shown := func() []string {
		th := s.thread(text.Ticket)
		if th.Said != 8 {
			t.Fatalf("said = %d", th.Said)
		}
		var out []string
		for _, m := range th.Messages {
			out = append(out, m.ID)
		}
		return out
	}
	confirm := func(got ...string) {
		s.send(tickets.Letter{V: tickets.Version, ID: tickets.NewID(), Kind: tickets.KindReceipt, At: *s.now, Got: got})
		s.take()
	}
	if got := shown(); !slices.Equal(got, ids[:5]) {
		t.Fatalf("shown %v", got)
	}
	confirm(ids[1:5]...)
	if got := shown(); !slices.Equal(got, []string{ids[0], ids[4], ids[5], ids[6], ids[7]}) {
		t.Fatalf("shown %v", got)
	}
	confirm(ids[0], ids[5], ids[6])
	if got := shown(); !slices.Equal(got, ids[3:]) {
		t.Fatalf("shown %v", got)
	}
	s.must(s.desk.Close(s.who.ID(), text.Ticket, tickets.ByUs))
	s.wait(bundle.ReopenFor + time.Second)
	s.send(s.letter(tickets.KindHello, ""))
	s.take()
	if got := shown(); !slices.Equal(got, ids[7:]) {
		t.Fatalf("closed for good, shown %v", got)
	}
}

func TestTheDeskRefusesWhatItCannotSend(t *testing.T) {
	s := newServer(t)
	text := s.letter(tickets.KindText, tickets.NewID())
	who, ticket := s.who.ID(), text.Ticket
	s.send(s.letter(tickets.KindHello, ""), text)
	s.take()
	before, _ := s.box()
	answer := func(who, ticket, text string) error {
		_, err := s.desk.Answer(who, ticket, text)
		return err
	}
	notice := func(topic, text string) error {
		_, _, err := s.desk.Notice(who, topic, text)
		return err
	}
	for name, tt := range map[string]struct{ err, want error }{
		"unknown talk":         {answer(who, tickets.NewID(), "Hello."), ErrDeskTicket},
		"talk of another ID":   {answer(ident(t, 2).ID(), ticket, "Hello."), ErrDeskTicket},
		"no ID":                {answer("pop1nobody", ticket, "Hello."), id.ErrInvalidID},
		"empty":                {answer(who, ticket, ""), ErrDeskValue},
		"bidi":                 {answer(who, ticket, "a\u202eb"), ErrDeskValue},
		"too long":             {answer(who, ticket, strings.Repeat("a", tickets.MaxText+1)), ErrDeskValue},
		"unknown topic":        {notice("weather", "Hello."), ErrDeskValue},
		"empty notice":         {notice(bundle.TopicOther, ""), ErrDeskValue},
		"closed by nobody":     {s.desk.Close(who, ticket, ""), ErrDeskValue},
		"close unknown talk":   {s.desk.Close(who, tickets.NewID(), tickets.ByUs), ErrDeskTicket},
		"deleted by nobody":    {s.desk.Delete(who, ticket, "robot"), ErrDeskValue},
		"delete unknown talk":  {s.desk.Delete(who, tickets.NewID(), tickets.ByUs), ErrDeskTicket},
		"refuse without a why": {s.desk.Refuse("", 1), ErrDeskValue},
	} {
		if !errors.Is(tt.err, tt.want) {
			t.Errorf("%s: err = %v, want %v", name, tt.err, tt.want)
		}
	}
	if after, c := s.box(); after.Revision != before.Revision || len(c.Threads) != 1 {
		t.Fatal("a refused action changed the box")
	}
}

func TestLettersOverHTTP(t *testing.T) {
	alice, bob := ident(t, 1), ident(t, 2)
	tests := []struct {
		name string
		req  func(s *server) *http.Request
		kind ingest.ErrorKind
	}{
		{"taken", func(s *server) *http.Request { return s.request(s.letter(tickets.KindText, tickets.NewID())) }, ""},
		{"stale clock", func(s *server) *http.Request {
			r := s.request(s.letter(tickets.KindText, tickets.NewID()))
			s.wait(time.Hour)
			return r
		}, ingest.KindClock},
		{"for another ID", func(s *server) *http.Request {
			r := s.request(s.letter(tickets.KindText, tickets.NewID()))
			r.URL.Path = tickets.Path(bob.ID())
			return r
		}, ingest.KindSignature},
		{"with a query", func(s *server) *http.Request {
			r := s.request(s.letter(tickets.KindText, tickets.NewID()))
			r.URL.RawQuery = "a=1"
			return r
		}, ingest.KindSignature},
		{"context of a batch", func(*server) *http.Request {
			return ownPost(t, alice, tickets.Path(alice.ID()), []byte(`{}`), Epoch())
		}, ingest.KindSignature},
		{"no letter", func(s *server) *http.Request { return s.signed([]byte(`{}`)) }, ingest.KindShape},
		{"content encoding", func(s *server) *http.Request {
			r := s.request(s.letter(tickets.KindText, tickets.NewID()))
			r.Header.Set("Content-Encoding", "gzip")
			return r
		}, ingest.KindShape},
		{"oversized", func(s *server) *http.Request { return s.signed(make([]byte, tickets.MaxRequest+1)) }, ingest.KindTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newServer(t)
			w := serve(s.edge, tt.req(s))
			a := answer(t, w)
			if tt.kind == "" {
				if w.Code != http.StatusAccepted || len(s.edge.Letters()) != 1 {
					t.Fatalf("status = %d", w.Code)
				}
				return
			}
			if a.Error != tt.kind || w.Code != tt.kind.Status() || len(s.edge.Letters()) != 0 {
				t.Fatalf("answer = %+v, want %s", a, tt.kind)
			}
		})
	}
}

func (s *server) signed(body []byte) *http.Request {
	s.t.Helper()
	r, err := http.NewRequestWithContext(s.t.Context(), http.MethodPost, tickets.Path(s.who.ID()), strings.NewReader(string(body)))
	s.must(err)
	s.must(sign.SignRequestAs(r, s.who, sign.ContextTicketSend, body, *s.now))
	return r
}

func TestTheSameRequestTwiceIsOneLetter(t *testing.T) {
	s := newServer(t)
	body, err := tickets.Seal(s.desk.Key(), s.who.ID(), s.letter(tickets.KindText, tickets.NewID()))
	s.must(err)
	for range 2 {
		if w := serve(s.edge, s.signed(body)); w.Code != http.StatusAccepted {
			t.Fatalf("status = %d", w.Code)
		}
		s.wait(time.Minute)
	}
	if n := len(s.edge.Letters()); n != 1 {
		t.Fatalf("%d letters", n)
	}
}

func TestBoxReads(t *testing.T) {
	s := newServer(t)
	s.send(s.letter(tickets.KindHello, ""))
	s.take()
	read := func() *http.Request {
		r, err := BoxRequest(t.Context(), s.who, *s.now)
		s.must(err)
		return r
	}
	foreign := read()
	foreign.URL.Path = tickets.Path(ident(t, 2).ID())
	query := read()
	query.URL.RawQuery = "since=1"
	for name, r := range map[string]*http.Request{
		"foreign": foreign, "query": query, "context of a batch": SignedGet(t.Context(), s.who, tickets.Path(s.who.ID()), *s.now),
	} {
		if w := serve(s.edge, r); answer(t, w).Error != ingest.KindSignature || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	old := s.raw()
	s.wait(time.Second)
	s.send(s.letter(tickets.KindText, tickets.NewID()))
	s.take()
	newest, _ := s.box()
	s.edge.SetBox(s.who.ID(), old)
	if b, _ := s.box(); b.Revision >= newest.Revision {
		t.Fatal("the edge does not serve what a bad edge would")
	}
	s.wait(tickets.BoxLifetime)
	if _, _, err := tickets.OpenBox(Public(RootKey()), s.raw(), *s.now, s.who.ID(), s.priv); !errors.Is(err, tickets.ErrExpired) {
		t.Fatalf("err = %v", err)
	}
	s.edge.SetBox("nobody", old)
	s.edge.SetBox(s.who.ID(), nil)
	if s.raw() != nil || s.edge.Box("nobody") != nil {
		t.Fatal("the box is still there")
	}
}

func TestTicketsHaveTheirOwnKnobsAndTombstones(t *testing.T) {
	s := newServer(t)
	text := s.letter(tickets.KindText, tickets.NewID())
	s.edge.FailNext(ingest.KindUnavailable, time.Minute, 1)
	s.edge.FailNextRead(ingest.KindUnavailable, time.Minute, 1)
	s.send(s.letter(tickets.KindHello, ""), text)
	s.take()
	s.box()

	kind := func(r *http.Request, err error) ingest.Answer {
		t.Helper()
		s.must(err)
		return answer(t, serve(s.edge, r))
	}
	s.edge.FailNextLetter(ingest.KindRateLimited, time.Minute, 1)
	s.edge.FailNextBox(ingest.KindUnavailable, time.Minute, 1)
	if a := kind(s.request(text), nil); a.Error != ingest.KindRateLimited || a.RetryAfter != time.Minute {
		t.Fatalf("letter: %+v", a)
	}
	if a := kind(BoxRequest(t.Context(), s.who, *s.now)); a.Error != ingest.KindUnavailable {
		t.Fatalf("box: %+v", a)
	}
	s.send(text)

	bob := ident(t, 2)
	s.edge.Merge(s.who.ID(), bob.ID())
	if a := kind(s.request(text), nil); a.Error != ingest.KindMerged || a.Into != bob.ID() {
		t.Fatalf("letter of a joined ID: %+v", a)
	}
	if a := kind(BoxRequest(t.Context(), s.who, *s.now)); a.Error != ingest.KindMerged {
		t.Fatalf("box of a joined ID: %+v", a)
	}
	if got := s.take(); len(got) != 0 {
		t.Fatalf("a letter of a joined ID was taken: %+v", got)
	}
	s.as(2)
	s.edge.Delete(bob.ID())
	if a := kind(s.request(text), nil); a.Error != ingest.KindDeleted {
		t.Fatalf("letter of a deleted ID: %+v", a)
	}
}

func TestIDsShareNothing(t *testing.T) {
	s := newServer(t)
	text := s.letter(tickets.KindText, tickets.NewID())
	s.send(s.letter(tickets.KindHello, ""), text)
	s.as(2)
	same := s.letter(tickets.KindText, text.Ticket)
	same.ID, same.Topic = text.ID, bundle.TopicAgents
	s.send(s.letter(tickets.KindHello, ""), same)
	s.take()
	s.answer(text.Ticket, "Only for the second.")
	if th := s.thread(text.Ticket); th.Topic != bundle.TopicAgents || th.Said != 1 {
		t.Fatalf("second: %+v", th)
	}
	s.as(1)
	if th := s.thread(text.Ticket); th.Topic != bundle.TopicPhone || th.Said != 0 {
		t.Fatalf("first: %+v", th)
	}
}

func TestTheEdgeIsFull(t *testing.T) {
	s := newServer(t)
	s.edge.maxBatches = 1
	s.send(s.letter(tickets.KindHello, ""))
	if a := answer(t, serve(s.edge, s.request(s.letter(tickets.KindText, tickets.NewID())))); a.Error != ingest.KindUnavailable {
		t.Fatalf("answer = %+v", a)
	}
}

func TestHelpFixtureGoesIntoABundle(t *testing.T) {
	s := newServer(t)
	b := Bundle(3)
	b.Help = Help(s.desk.Key())
	raw, err := Seal(b)
	s.must(err)
	env, err := bundle.DecodeEnvelope(raw)
	s.must(err)
	opened, err := bundle.OpenBundle(Public(RootKey()), env, Epoch())
	s.must(err)
	if opened.Help == nil || opened.Help.Key.Suite != tickets.Suite || len(opened.Help.Articles) != 2 {
		t.Fatalf("help = %+v", opened.Help)
	}
	if ok, why := opened.Help.MayOpen(Epoch(), bundle.TopicPhone, bundle.Standing{}); !ok {
		t.Fatalf("why = %s", why)
	}
}

func FuzzDesk(f *testing.F) {
	f.Add([]byte{0, 1, 5, 4, 2, 1})
	f.Add([]byte{1, 5, 5, 5, 5, 5, 5, 0, 4, 9, 1})
	f.Add([]byte{0, 1, 3, 1, 8, 6, 1, 7, 5, 11, 2, 1, 10})
	f.Fuzz(func(t *testing.T, steps []byte) {
		s := newServer(t)
		talks := []string{tickets.NewID(), tickets.NewID()}
		var last int64
		s.send(s.letter(tickets.KindHello, ""))
		s.take()
		for i, step := range steps[:min(len(steps), 40)] {
			ticket := talks[i%2]
			var err error
			switch step % 12 {
			case 0:
				s.send(s.letter(tickets.KindHello, ""))
			case 1:
				s.send(s.letter(tickets.KindText, ticket))
			case 2:
				s.send(s.letter(tickets.KindClose, ticket))
			case 3:
				s.send(s.letter(tickets.KindDelete, ticket))
			case 4:
				_, c, _ := tickets.OpenBox(Public(RootKey()), s.raw(), *s.now, s.who.ID(), s.priv)
				l := s.letter(tickets.KindReceipt, "")
				l.Ticket = ""
				for _, th := range c.Threads {
					for _, m := range th.Messages {
						l.Got = append(l.Got, m.ID)
					}
				}
				if len(l.Got) > 0 {
					s.send(l)
				}
			case 5:
				_, err = s.desk.Answer(s.who.ID(), ticket, "An answer.")
			case 6:
				err = s.desk.Close(s.who.ID(), ticket, tickets.ByUs)
			case 7:
				err = s.desk.Delete(s.who.ID(), ticket, tickets.ByUs)
			case 8:
				s.wait(time.Duration(step) * time.Hour)
				s.send(s.letter(tickets.KindHello, ""))
			case 9:
				s.wait(-time.Duration(step) * time.Second)
			case 10:
				s.must(s.desk.Forget(int(step) % 3))
			case 11:
				s.must(s.desk.Refuse(tickets.WhyDay, 1))
			}
			if err != nil && !errors.Is(err, ErrDeskTicket) {
				t.Fatal(err)
			}
			s.take()
			if s.raw() == nil {
				t.Fatal("the box is gone")
			}
			b, _, err := tickets.OpenBox(Public(RootKey()), s.raw(), *s.now, s.who.ID(), s.priv)
			if err != nil && !errors.Is(err, tickets.ErrExpired) {
				t.Fatal(err)
			}
			if err == nil && b.Revision < last {
				t.Fatal("the revision went back")
			}
			last = max(last, b.Revision)
		}
	})
}
