package tickets

import (
	"bytes"
	"crypto/ecdh"
	"crypto/hpke"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/export"
	"github.com/popcan-app/contracts/internal/suite"
)

func futureContents(t testing.TB) []byte {
	return edited(t, contents(), func(m map[string]any) {
		later := map[string]any{"deep": []any{nil, 0.5}}
		got, threads := m["got"].([]any), m["threads"].([]any)
		thread := func(i int) map[string]any { return threads[i].(map[string]any) }
		m["salt"], m["Got"] = later, 1
		got[1].(map[string]any)["until"] = later
		got[1].(map[string]any)["why"] = "holiday"
		thread(0)["kind"] = "complaint"
		thread(0)["topic"] = "television"
		thread(0)["messages"].([]any)[0].(map[string]any)["buttons"] = later
		thread(1)["state"], thread(1)["closedBy"], thread(1)["reopenUntil"] = "paused", "robot", "2027-01-02T00:00:00Z"
		thread(2)["closedBy"] = "robot"
	})
}

func futureContentsRead() Contents {
	c := contents()
	c.Got[1].Why = WhyUnknown
	c.Threads[0].Topic = bundle.TopicOther
	c.Threads[1].State, c.Threads[1].ReopenUntil = "", time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	c.Threads[2].ClosedBy = ""
	return c
}

func openAlice(t testing.TB, raw []byte) (Box, Contents, error) {
	t.Helper()
	return OpenBox(pub(rootKey), raw, now, ident(t, aliceWords).ID(), serverKey(t, aliceWords))
}

func TestGoldenBox(t *testing.T) {
	cryptotest.SetGlobalRandom(t, 7)
	plain := edited(t, contents(), func(map[string]any) {})
	golden(t, "box.contents.golden.json", plain)
	raw := golden(t, "box.golden.json", append(sealedBox(t, contents()), '\n'))
	b, c, err := openAlice(t, raw)
	if err != nil || !reflect.DeepEqual(c, contents()) || b.Revision != 7 || !b.ExpiresAt.Equal(now.AddDate(0, 0, 7)) {
		t.Fatalf("%+v %+v %v", b, c, err)
	}

	future := golden(t, "box.future.contents.golden.json", futureContents(t))
	var payload []byte
	rawBox(t, future, func(b *Box) {
		payload = edited(t, *b, func(m map[string]any) { m["parts"], m["Revision"] = map[string]any{"of": 1.5}, 1 })
	})
	raw = golden(t, "box.future.golden.json", append(signedAs(t, bundle.KindBox, payload), '\n'))
	if _, err := VerifyBox(pub(rootKey), raw, now); err != nil {
		t.Fatal(err)
	}
	if _, c, err = openAlice(t, raw); err != nil || !reflect.DeepEqual(c, futureContentsRead()) {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestARefusalIsNeverReadAsTaken(t *testing.T) {
	c := contents()
	raw := rawBox(t, edited(t, c, func(m map[string]any) { m["got"].([]any)[1].(map[string]any)["why"] = "holiday" }), nil)
	_, got, err := openAlice(t, raw)
	if err != nil || got.Got[1].Why == "" {
		t.Fatalf("%+v, %v", got.Got, err)
	}
}

func TestBoxAttacks(t *testing.T) {
	alice, bob := ident(t, aliceWords), ident(t, bobWords)
	aliceKey, bobKey := serverKey(t, aliceWords), serverKey(t, bobWords)
	good := sealedBox(t, contents())
	plain, err := bundle.Marshal(contents())
	if err != nil {
		t.Fatal(err)
	}
	foreignKey, err := hpke.DHKEM(ecdh.X25519()).GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	exported, err := export.Seal(bundleKey, cert(t), alice.ID(), aliceKey.PublicKey(), []byte("{}"), now)
	if err != nil {
		t.Fatal(err)
	}
	env, err := bundle.Seal(bundleKey, cert(t), bundle.State{V: 1, ID: alice.ID(), Revision: 1, IssuedAt: now})
	if err != nil {
		t.Fatal(err)
	}
	state, err := env.Encode()
	if err != nil {
		t.Fatal(err)
	}
	var e bundle.Envelope
	if err := json.Unmarshal(good, &e); err != nil {
		t.Fatal(err)
	}
	bent := e
	bent.Payload = bytes.Replace(bytes.Clone(e.Payload), []byte(`"revision":7`), []byte(`"revision":8`), 1)
	resent, err := bent.Encode()
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		raw  []byte
		open func([]byte) error
		err  error
	}{
		{"valid", good, nil, nil},
		{"asked for another ID", good, func(raw []byte) error {
			_, _, err := OpenBox(pub(rootKey), raw, now, bob.ID(), aliceKey)
			return err
		}, ErrWrongID},
		{"another key", good, func(raw []byte) error {
			_, _, err := OpenBox(pub(rootKey), raw, now, alice.ID(), bobKey)
			return err
		}, ErrSealed},
		{"no key", good, func(raw []byte) error {
			_, _, err := OpenBox(pub(rootKey), raw, now, alice.ID(), nil)
			return err
		}, ErrKey},
		{"key of another suite", good, func(raw []byte) error {
			_, _, err := OpenBox(pub(rootKey), raw, now, alice.ID(), foreignKey)
			return err
		}, ErrKey},
		{"another root", good, func(raw []byte) error {
			_, _, err := OpenBox(pub(signingKey("stranger")), raw, now, alice.ID(), aliceKey)
			return err
		}, bundle.ErrCert},
		{"last second", good, func(raw []byte) error {
			_, _, err := OpenBox(pub(rootKey), raw, now.Add(BoxLifetime-time.Second), alice.ID(), aliceKey)
			return err
		}, nil},
		{"expired", good, func(raw []byte) error {
			_, _, err := OpenBox(pub(rootKey), raw, now.Add(BoxLifetime), alice.ID(), aliceKey)
			return err
		}, ErrExpired},
		{"another revision, signature kept", resent, nil, bundle.ErrSignature},
		{"another revision, signed again", rawBox(t, plain, func(b *Box) { b.Revision = 8 }), nil, ErrSealed},
		{"relabelled for another ID", rawBox(t, plain, func(b *Box) { b.ID = bob.ID() }), func(raw []byte) error {
			_, _, err := OpenBox(pub(rootKey), raw, now, bob.ID(), aliceKey)
			return err
		}, ErrSealed},
		{"longer life", rawBox(t, plain, func(b *Box) { b.ExpiresAt = b.ExpiresAt.Add(time.Hour) }), nil, ErrBox},
		{"time with a fraction", rawBox(t, plain, func(b *Box) {
			b.IssuedAt, b.ExpiresAt = b.IssuedAt.Add(time.Millisecond), b.ExpiresAt.Add(time.Millisecond)
		}), nil, ErrBox},
		{"later suite", rawBox(t, plain, func(b *Box) { b.Suite = "later-suite" }), nil, ErrBox},
		{"version 2", rawBox(t, plain, func(b *Box) { b.V = 2 }), nil, ErrBox},
		{"revision 0", rawBox(t, plain, func(b *Box) { b.Revision = 0 }), nil, ErrBox},
		{"nothing sealed", rawBox(t, plain, func(b *Box) { b.Sealed = nil }), nil, ErrBox},
		{"changed ciphertext", rawBox(t, plain, func(b *Box) { b.Sealed[len(b.Sealed)-1] ^= 1 }), nil, ErrSealed},
		{"sealed over the cap", rawBox(t, plain, func(b *Box) { b.Sealed = make([]byte, MaxContents+suite.Overhead+1) }), nil, ErrTooLarge},
		{"content after the padding", rawBox(t, append(append(bytes.Clone(plain), bytes.Repeat([]byte(" "), boxStep)...), "{}"...), nil), nil, ErrInvalid},
		{"state posing as a box", state, nil, ErrBox},
		{"export posing as a box", exported, nil, ErrBox},
		{"export signed as a box", signedAs(t, bundle.KindBox, exportPayload(t, exported)), nil, ErrBox},
		{"oversized", bytes.Repeat([]byte(" "), MaxBox+1), nil, ErrTooLarge},
		{"empty", nil, nil, ErrBox},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var err error
			if tt.open != nil {
				err = tt.open(tt.raw)
			} else {
				_, _, err = openAlice(t, tt.raw)
			}
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			silent(t, err)
		})
	}
	if _, err := bundle.OpenState(pub(rootKey), e, now, alice.ID()); !errors.Is(err, bundle.ErrKind) {
		t.Errorf("a box opened as a state: %v", err)
	}
	if _, err := export.Verify(pub(rootKey), good, now); err == nil {
		t.Error("a box opened as an export")
	}
}

func exportPayload(t *testing.T, raw []byte) []byte {
	t.Helper()
	var e bundle.Envelope
	if err := json.Unmarshal(raw, &e); err != nil {
		t.Fatal(err)
	}
	return e.Payload
}

func TestSealBoxRefuses(t *testing.T) {
	alice, to := ident(t, aliceWords).ID(), serverKey(t, aliceWords).PublicKey().Bytes()
	for _, tt := range []struct {
		name  string
		edit  func(*Contents)
		field string
	}{
		{"as it is", func(*Contents) {}, ""},
		{"empty", func(c *Contents) { c.Got, c.Threads = nil, nil }, ""},
		{"no version", func(c *Contents) { c.V = 0 }, "contents.v"},
		{"letter that is no id", func(c *Contents) { c.Got[0].ID = "7" }, "contents.got.id"},
		{"letter twice", func(c *Contents) { c.Got[1].ID = c.Got[0].ID }, "contents.got.id"},
		{"later reason", func(c *Contents) { c.Got[0].Why = "holiday" }, "contents.got.why"},
		{"what only a reader says", func(c *Contents) { c.Got[0].Why = WhyUnknown }, "contents.got.why"},
		{"too many letters", func(c *Contents) { c.Got = make([]Got, MaxGot+1) }, "contents.got"},
		{"too many talks", func(c *Contents) { c.Threads = make([]Thread, MaxThreads+1) }, "contents.threads"},
		{"talk twice", func(c *Contents) { c.Threads[1].Ticket = c.Threads[0].Ticket }, "contents.threads.ticket"},
		{"later topic", func(c *Contents) { c.Threads[0].Topic = "television" }, "contents.threads.topic"},
		{"no state", func(c *Contents) { c.Threads[0].State = "" }, "contents.threads.state"},
		{"closed by nobody", func(c *Contents) { c.Threads[2].ClosedBy = "" }, "contents.threads.closedBy"},
		{"deleted by nobody", func(c *Contents) { c.Threads[3].ClosedBy = "" }, "contents.threads.closedBy"},
		{"open and closed by somebody", func(c *Contents) { c.Threads[0].ClosedBy = ByUs }, "contents.threads.closedBy"},
		{"closed for good", func(c *Contents) { c.Threads[2].ReopenUntil = time.Time{} }, ""},
		{"deleted and to be opened again", func(c *Contents) { c.Threads[3].ReopenUntil = now }, "contents.threads.reopenUntil"},
		{"fraction of a second to open again", func(c *Contents) { c.Threads[2].ReopenUntil = now.Add(1) }, "contents.threads.reopenUntil"},
		{"said less than is there", func(c *Contents) { c.Threads[0].Said = 1 }, "contents.threads.said"},
		{"said without end", func(c *Contents) { c.Threads[0].Said = MaxSaid + 1 }, "contents.threads.said"},
		{"more than the recent ones", func(c *Contents) { c.Threads[0].Messages = make([]Message, Recent+1) }, "contents.threads.messages"},
		{"deleted with a text", func(c *Contents) { c.Threads[3].Messages = c.Threads[0].Messages[:1] }, "contents.threads.messages"},
		{"same message in two talks", func(c *Contents) { c.Threads[1].Messages = c.Threads[0].Messages[:1] }, "contents.threads.messages.id"},
		{"newest message first", func(c *Contents) { c.Threads[0].Messages[1].At = now.Add(-3 * time.Hour) }, "contents.threads.messages.at"},
		{"message with a fraction", func(c *Contents) { c.Threads[0].Messages[1].At = now.Add(1) }, "contents.threads.messages.at"},
		{"empty message", func(c *Contents) { c.Threads[0].Messages[0].Text = "" }, "contents.threads.messages.text"},
		{"message with a bidi control", func(c *Contents) { c.Threads[0].Messages[0].Text = "\u2066x" }, "contents.threads.messages.text"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := contents()
			tt.edit(&c)
			_, err := SealBox(bundleKey, cert(t), alice, to, 7, c, now)
			wantField(t, err, tt.field)
		})
	}
	for name, tt := range map[string]struct {
		popID    string
		to       []byte
		revision int64
		err      error
	}{
		"bad ID":      {"pop1x", to, 7, ErrWrongID},
		"no key":      {alice, nil, 7, ErrKey},
		"weak curve":  {alice, append(bytes.Clone(to[:len(to)-32]), make([]byte, 32)...), 7, ErrKey},
		"no revision": {alice, to, 0, ErrBox},
	} {
		if _, err := SealBox(bundleKey, cert(t), tt.popID, tt.to, tt.revision, contents(), now); !errors.Is(err, tt.err) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func fullContents(texts int) Contents {
	c := Contents{V: Version}
	for i := range MaxGot {
		c.Got = append(c.Got, Got{ID: fixedID(fmt.Sprint("got ", i)), Why: WhyUnanswered})
	}
	for i := range MaxThreads {
		c.Threads = append(c.Threads, Thread{Ticket: fixedID(fmt.Sprint("ticket ", i)), Topic: bundle.TopicSecurity, State: StateWaitsYou, Said: MaxSaid})
	}
	for i := range texts {
		t := &c.Threads[i%MaxThreads]
		t.Messages = append(t.Messages, Message{ID: fixedID(fmt.Sprint("message ", i)), At: now, Text: strings.Repeat("a", MaxText), New: true})
	}
	return c
}

func TestTheFullestBoxFits(t *testing.T) {
	c := fullContents(30)
	plain, err := bundle.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	room := MaxContents - len(plain) - 200
	if room < 1 || room > MaxText {
		t.Fatalf("%d bytes left", room)
	}
	c.Threads[40].Messages = []Message{{ID: fixedID("last"), At: now, Text: strings.Repeat("a", room)}}
	raw := sealedBox(t, c)
	if len(raw) > MaxBox {
		t.Fatalf("%d bytes", len(raw))
	}
	if _, got, err := openAlice(t, raw); err != nil || !reflect.DeepEqual(got, c) {
		t.Fatal(err)
	}
	if _, err := SealBox(bundleKey, cert(t), ident(t, aliceWords).ID(), serverKey(t, aliceWords).PublicKey().Bytes(), 7, fullContents(33), now); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("over the cap: %v", err)
	}
}

func TestBoxesDifferInStepsOnly(t *testing.T) {
	empty, full := sealedBox(t, Contents{V: Version}), sealedBox(t, contents())
	if len(empty) != len(full) {
		t.Fatalf("%d and %d bytes", len(empty), len(full))
	}
}

func TestReadersStayStrictAboutContents(t *testing.T) {
	thread := func(i int, key string, v any) func(map[string]any) {
		return func(m map[string]any) { m["threads"].([]any)[i].(map[string]any)[key] = v }
	}
	for _, tt := range []struct {
		name  string
		edit  func(map[string]any)
		field string
	}{
		{"version 2", func(m map[string]any) { m["v"] = 2 }, "contents.v"},
		{"no letters", func(m map[string]any) { delete(m, "got") }, "contents.got"},
		{"no talks", func(m map[string]any) { delete(m, "threads") }, "contents.threads"},
		{"reason that is no name", func(m map[string]any) { m["got"].([]any)[0].(map[string]any)["why"] = "No!" }, "contents.got.why"},
		{"state that is no name", thread(0, "state", "Open "), "contents.threads.state"},
		{"closed without saying by whom", func(m map[string]any) { delete(m["threads"].([]any)[2].(map[string]any), "closedBy") }, "contents.threads.closedBy"},
		{"topic missing", func(m map[string]any) { delete(m["threads"].([]any)[0].(map[string]any), "topic") }, "contents.threads.topic"},
		{"no count", func(m map[string]any) { delete(m["threads"].([]any)[0].(map[string]any), "said") }, "contents.threads.said"},
		{"time with a fraction", thread(2, "reopenUntil", "2027-01-02T00:00:00.5Z"), "contents.threads.reopenUntil"},
		{"messages of another type", thread(0, "messages", "x"), "contents"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := openAlice(t, rawBox(t, edited(t, contents(), tt.edit), nil))
			wantField(t, err, tt.field)
		})
	}
}
