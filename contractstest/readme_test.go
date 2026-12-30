package contractstest_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/contractstest"
	"github.com/popcan-app/contracts/ingest"
	"github.com/popcan-app/contracts/sign"
	"github.com/popcan-app/contracts/tickets"
)

func TestAProgramWrittenFromTheReadmes(t *testing.T) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	now := contractstest.Epoch()
	edge := contractstest.NewEdge(contractstest.Config{Now: func() time.Time { return now }})
	desk, err := contractstest.NewDesk(edge)
	must(err)
	site := httptest.NewServer(edge)
	defer site.Close()

	b := contractstest.Bundle(1)
	b.Help = contractstest.Help(desk.Key())
	raw, err := contractstest.Seal(b)
	must(err)
	edge.SetBundle(1, raw)

	root := contractstest.Public(contractstest.RootKey())
	who, err := contractstest.Identity(1)
	must(err)
	priv, err := tickets.ServerKey(who.Mnemonic())
	must(err)

	do := func(r *http.Request) (int, []byte) {
		t.Helper()
		answer, err := site.Client().Do(r)
		must(err)
		defer answer.Body.Close()
		body, err := io.ReadAll(io.LimitReader(answer.Body, bundle.MaxEnvelope+1))
		must(err)
		return answer.StatusCode, body
	}
	get := func(path string, signed func(*http.Request) error) (int, []byte) {
		t.Helper()
		r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, site.URL+path, nil)
		must(err)
		must(signed(r))
		return do(r)
	}

	status, raw := get(bundle.PathBundle, func(*http.Request) error { return nil })
	if status != http.StatusOK {
		t.Fatalf("bundle: %d", status)
	}
	env, err := bundle.DecodeEnvelope(raw)
	must(err)
	opened, err := bundle.OpenBundle(root, env, now)
	must(err)
	help := opened.Help
	if ok, why := help.MayOpen(now, bundle.TopicPhone, bundle.Standing{}); !ok || help.Key == nil || help.Key.Suite == "" {
		t.Fatalf("nobody may write: %s", why)
	}

	send := func(l tickets.Letter) {
		t.Helper()
		body, err := tickets.Seal(*help.Key, who.ID(), l)
		must(err)
		r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, site.URL+tickets.Path(who.ID()), bytes.NewReader(body))
		must(err)
		must(tickets.SignLetter(r, who, body, now))
		status, raw := do(r)
		if _, err := ingest.DecodeAnswer(status, raw); err != nil || status != http.StatusAccepted {
			t.Fatalf("%s: %d %s", l.Kind, status, raw)
		}
	}
	var revision int64
	read := func() tickets.Contents {
		t.Helper()
		status, raw := get(tickets.Path(who.ID()), func(r *http.Request) error { return tickets.SignRead(r, who, now) })
		if status != http.StatusOK {
			t.Fatalf("box: %d %s", status, raw)
		}
		box, contents, err := tickets.OpenBox(root, raw, now, who.ID(), priv)
		must(err)
		if box.Revision < revision {
			t.Fatal("an older box")
		}
		revision = box.Revision
		return contents
	}
	listed := func(c tickets.Contents, l tickets.Letter) bool {
		return slices.Contains(c.Got, tickets.Got{ID: l.ID})
	}
	letter := func(kind string) tickets.Letter {
		return tickets.Letter{V: tickets.Version, ID: tickets.NewID(), Kind: kind, At: now.UTC().Truncate(time.Second)}
	}

	status, _ = get(tickets.Path(who.ID()), func(r *http.Request) error { return tickets.SignRead(r, who, now) })
	if status != http.StatusNotFound {
		t.Fatalf("a box before the first letter: %d", status)
	}
	hello := letter(tickets.KindHello)
	hello.Public = priv.PublicKey().Bytes()
	send(hello)

	question := letter(tickets.KindText)
	question.Ticket, question.Topic = tickets.NewID(), bundle.TopicPhone
	question.Text = tickets.Clean("  The phone stays black.\r\nWhat now?\t")
	question.About = &tickets.About{Version: "1.0.0", Articles: []string{help.Articles[0].ID}}
	if tickets.Size(question.Text) > tickets.MaxText {
		t.Fatal("too long")
	}
	_, err = desk.Take()
	must(err)
	send(question)
	edge.DropLetters()
	_, err = desk.Take()
	must(err)
	if listed(read(), question) {
		t.Fatal("a lost letter is listed")
	}
	now = now.Add(15 * time.Minute)
	send(question)
	taken, err := desk.Take()
	must(err)
	if len(taken) != 1 || taken[0].Err != nil || taken[0].Why != "" || taken[0].Letter.Text != question.Text {
		t.Fatalf("support sees %+v", taken)
	}
	if !listed(read(), question) {
		t.Fatal("the question has not arrived")
	}

	message, err := desk.Answer(who.ID(), question.Ticket, "Which version is it?")
	must(err)
	st := contractstest.State(who.ID(), 1)
	st.Waiting = desk.Waiting(who.ID())
	raw, err = contractstest.Seal(st)
	must(err)
	edge.SetState(who.ID(), raw)
	status, raw = get(bundle.PathState(who.ID()), func(r *http.Request) error { sign.SignRequest(r, who, nil, now); return nil })
	if status != http.StatusOK {
		t.Fatalf("state: %d", status)
	}
	env, err = bundle.DecodeEnvelope(raw)
	must(err)
	state, err := bundle.OpenState(root, env, now, who.ID())
	must(err)
	if !state.Waiting {
		t.Fatal("the state does not say that an answer waits")
	}

	receipt := letter(tickets.KindReceipt)
	for _, talk := range read().Threads {
		for _, m := range talk.Messages {
			if m.New {
				receipt.Got = append(receipt.Got, m.ID)
			}
		}
	}
	if !slices.Equal(receipt.Got, []string{message}) {
		t.Fatalf("new messages: %v", receipt.Got)
	}
	send(receipt)
	_, err = desk.Take()
	must(err)
	talks := read().Threads
	if len(talks) != 1 || talks[0].State != tickets.StateWaitsYou || talks[0].Messages[0].New || talks[0].Messages[0].Text != "Which version is it?" || desk.Waiting(who.ID()) {
		t.Fatalf("after the receipt: %+v", talks)
	}
}
