package tickets

import (
	"bytes"
	"crypto/hpke"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/internal/suite"
	"github.com/popcan-app/contracts/sign"
)

type sent struct {
	Name      string          `json:"name"`
	Target    string          `json:"target"`
	SentAt    string          `json:"sentAt"`
	Signature string          `json:"signature"`
	Body      string          `json:"body"`
	Letter    json.RawMessage `json:"letter"`
}

func futureLetters(t testing.TB) [][]byte {
	later := map[string]any{"deep": []any{nil, 0.5, map[string]any{"x": "y"}}}
	return [][]byte{
		edited(t, textLetter(), func(m map[string]any) {
			m["mood"], m["TEXT"], m["topic"], m["got"] = later, 1, "television", []any{}
			about := m["about"].(map[string]any)
			about["screen"] = later
			check := about["checks"].([]any)[0].(map[string]any)
			check["since"], check["result"] = later, "flaky"
		}),
		edited(t, letters(t)[1], func(m map[string]any) {
			m["kind"], m["text"], m["ticket"] = "appeal", map[string]any{"en": "x"}, 7
		}),
	}
}

func futureLettersRead(t testing.TB) []Letter {
	text := textLetter()
	text.Topic, text.About.Checks[0].Result = bundle.TopicOther, ""
	appeal := letters(t)[1]
	appeal.Kind, appeal.Ticket = "", ""
	return []Letter{text, appeal}
}

func TestGoldenLetters(t *testing.T) {
	cryptotest.SetGlobalRandom(t, 7)
	alice := ident(t, aliceWords)
	var list []sent
	add := func(name string, body, plain []byte) {
		r := post(t, alice, body, now)
		list = append(list, sent{
			Name: name, Target: sign.RequestTarget(r), SentAt: r.Header.Get(sign.HeaderSentAt),
			Signature: r.Header.Get(sign.HeaderSignature), Body: string(body), Letter: plain,
		})
	}
	want := letters(t)
	for _, l := range want {
		plain, err := l.encode()
		if err != nil {
			t.Fatal(err)
		}
		add(l.Kind, sealedLetter(t, l), plain)
	}
	for i, plain := range futureLetters(t) {
		add(fmt.Sprintf("future %d", i+1), rawLetter(t, plain), plain)
	}
	want = append(want, futureLettersRead(t)...)
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	var stored []sent
	if err := json.Unmarshal(golden(t, "letters.golden.json", append(raw, '\n')), &stored); err != nil {
		t.Fatal(err)
	}
	keys := []hpke.PrivateKey{coreKey(t, "new"), coreKey(t, "now")}
	for i, s := range stored {
		h := http.Header{}
		h.Set(sign.HeaderID, alice.ID())
		h.Set(sign.HeaderSentAt, s.SentAt)
		h.Set(sign.HeaderSignature, s.Signature)
		if err := Check([]byte(s.Body)); err != nil {
			t.Fatalf("%s: %v", s.Name, err)
		}
		popID, at, l, err := Open(keys, http.MethodPost, s.Target, h, []byte(s.Body), now.AddDate(0, 0, 20))
		if err != nil || popID != alice.ID() || !at.Equal(now) || !reflect.DeepEqual(l, want[i]) {
			t.Fatalf("%s: %s %s %+v %v", s.Name, popID, at, l, err)
		}
		if l.At.After(at) {
			t.Fatalf("%s was written later than it was signed", s.Name)
		}
	}
}

func TestASentTimeIsCutLikeTheWrittenOne(t *testing.T) {
	alice := ident(t, aliceWords)
	at := now.Add(900 * time.Millisecond)
	l := textLetter()
	l.At = at.Truncate(time.Second)
	body := sealedLetter(t, l)
	r := post(t, alice, body, at)
	_, signed, got, err := Open([]hpke.PrivateKey{coreKey(t, "now")}, r.Method, sign.RequestTarget(r), r.Header, body, now)
	if err != nil || got.At.After(signed) {
		t.Fatalf("%s after %s, %v", got.At, signed, err)
	}
}

func TestOpenAttacks(t *testing.T) {
	alice, bob := ident(t, aliceWords), ident(t, bobWords)
	good := sealedLetter(t, textLetter())
	var req request
	if err := json.Unmarshal(good, &req); err != nil {
		t.Fatal(err)
	}
	remade := func(edit func(*request)) []byte {
		r := req
		r.Sealed = bytes.Clone(req.Sealed)
		edit(&r)
		raw, err := bundle.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	as := func(who *id.Identity, method, target, context string, body []byte, at time.Time) *http.Request {
		r := httptest.NewRequest(method, target, nil)
		if err := sign.SignRequestAs(r, who, context, body, at); err != nil {
			t.Fatal(err)
		}
		return r
	}
	path := Path(alice.ID())
	for _, tt := range []struct {
		name string
		body []byte
		r    func([]byte) *http.Request
		err  error
	}{
		{"valid", good, nil, nil},
		{"copied and signed by another ID", good, func(b []byte) *http.Request { return post(t, bob, b, now) }, ErrSealed},
		{"another ID on the path", good, func(b []byte) *http.Request {
			return as(bob, http.MethodPost, path, sign.ContextTicketSend, b, now)
		}, sign.ErrSignature},
		{"signed as a batch", good, func(b []byte) *http.Request {
			return as(alice, http.MethodPost, path, sign.ContextIngest, b, now)
		}, sign.ErrSignature},
		{"signed as a read", good, func(b []byte) *http.Request {
			return as(alice, http.MethodPost, path, sign.ContextTicketRead, b, now)
		}, sign.ErrSignature},
		{"another path of the same ID", good, func(b []byte) *http.Request {
			return as(alice, http.MethodPost, "/v2/ids/"+alice.ID()+"/export", sign.ContextTicketSend, b, now)
		}, sign.ErrSignature},
		{"a path below", good, func(b []byte) *http.Request {
			return as(alice, http.MethodPost, path+"/tickets", sign.ContextTicketSend, b, now)
		}, sign.ErrSignature},
		{"with a query", good, func(b []byte) *http.Request {
			return as(alice, http.MethodPost, path+"?x=1", sign.ContextTicketSend, b, now)
		}, sign.ErrSignature},
		{"put", good, func(b []byte) *http.Request {
			return as(alice, http.MethodPut, path, sign.ContextTicketSend, b, now)
		}, sign.ErrSignature},
		{"body exchanged after signing", good, func([]byte) *http.Request {
			return post(t, alice, sealedLetter(t, textLetter()), now)
		}, sign.ErrSignature},
		{"signed at the edge of the window", good, func(b []byte) *http.Request { return post(t, alice, b, now.Add(sign.Window)) }, nil},
		{"signed ahead", good, func(b []byte) *http.Request { return post(t, alice, b, now.Add(sign.Window+time.Second)) }, ErrAhead},
		{"signed weeks ago", good, func(b []byte) *http.Request { return post(t, alice, b, now.AddDate(0, 0, -20)) }, nil},
		{"key the core does not have", remade(func(r *request) { r.Key = KeyID([]byte("x")) }), nil, ErrKey},
		{"named after another key of the core", remade(func(r *request) { r.Key = KeyID(coreKey(t, "old").PublicKey().Bytes()) }), nil, ErrSealed},
		{"changed encapsulated key", remade(func(r *request) { r.Sealed[3] ^= 1 }), nil, ErrSealed},
		{"changed ciphertext", remade(func(r *request) { r.Sealed[len(r.Sealed)-20] ^= 1 }), nil, ErrSealed},
		{"garbage of the right size", remade(func(r *request) { clear(r.Sealed) }), nil, ErrSealed},
		{"oversized", bytes.Repeat([]byte(" "), MaxRequest+1), nil, ErrTooLarge},
		{"content after the padding", rawLetter(t, append(padded(t, textLetter()), "{}"...)), nil, ErrInvalid},
		{"content after the padding of the same step", rawLetter(t, append(encoded(t, textLetter()), "   true"...)), nil, ErrInvalid},
		{"empty inside", rawLetter(t, bytes.Repeat([]byte(" "), letterStep)), nil, ErrInvalid},
		{"field twice inside", rawLetter(t, bytes.Replace(encoded(t, textLetter()), []byte(`{`), []byte(`{"kind":"delete",`), 1)), nil, ErrInvalid},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := post(t, alice, tt.body, now)
			if tt.r != nil {
				r = tt.r(tt.body)
			}
			popID, at, l, err := Open([]hpke.PrivateKey{nil, coreKey(t, "old"), coreKey(t, "now")}, r.Method, sign.RequestTarget(r), r.Header, tt.body, now)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if err != nil && (popID != "" || !at.IsZero() || !reflect.DeepEqual(l, Letter{})) {
				t.Fatal("something came back beside the error")
			}
			if err == nil && !reflect.DeepEqual(l, textLetter()) {
				t.Fatalf("reads as %+v", l)
			}
			silent(t, err)
		})
	}
}

func encoded(t testing.TB, l Letter) []byte {
	t.Helper()
	raw, err := l.encode()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func padded(t testing.TB, l Letter) []byte {
	raw := encoded(t, l)
	return append(raw, bytes.Repeat([]byte(" "), letterStep-len(raw)%letterStep)...)
}

func TestSignedTimeInAnotherForm(t *testing.T) {
	alice := ident(t, aliceWords)
	body := sealedLetter(t, textLetter())
	path := Path(alice.ID())
	for _, sentAt := range []string{"2026-12-30T12:00:00.5Z", "2026-12-30T13:00:00+01:00", "2026-12-30T12:00:00+00:00", "2026-12-30T12:00:00.000Z"} {
		r := httptest.NewRequest(http.MethodPost, path, nil)
		r.Header.Set(sign.HeaderID, alice.ID())
		r.Header.Set(sign.HeaderSentAt, sentAt)
		r.Header.Set(sign.HeaderSignature, sign.EncodeSignature(alice.Sign(sign.ContextTicketSend, sign.Message(r.Method, path, sentAt, body))))
		if _, err := open(t, r, body); !errors.Is(err, sign.ErrClock) {
			t.Errorf("%s at the core: %v", sentAt, err)
		}
		if _, err := VerifyLetter(r, body, now, sign.Window); !errors.Is(err, sign.ErrClock) {
			t.Errorf("%s at an edge: %v", sentAt, err)
		}
	}
}

func TestCheck(t *testing.T) {
	good := sealedLetter(t, textLetter())
	var req request
	if err := json.Unmarshal(good, &req); err != nil {
		t.Fatal(err)
	}
	with := func(edit func(*request)) []byte {
		r := req
		edit(&r)
		raw, _ := bundle.Marshal(r)
		return raw
	}
	short := base64.StdEncoding.EncodeToString(req.Sealed)
	for _, tt := range []struct {
		name string
		body []byte
		err  error
	}{
		{"valid", good, nil},
		{"empty", nil, ErrRequest},
		{"not an object", []byte(`[]`), ErrRequest},
		{"whitespace", append(bytes.Clone(good), '\n'), ErrRequest},
		{"unknown field", bytes.Replace(good, []byte(`{`), []byte(`{"a":1,`), 1), ErrRequest},
		{"field twice", bytes.Replace(good, []byte(`{`), []byte(`{"key":"x",`), 1), ErrRequest},
		{"field in another case", bytes.Replace(good, []byte(`"suite"`), []byte(`"Suite"`), 1), ErrRequest},
		{"version 2", with(func(r *request) { r.V = 2 }), ErrRequest},
		{"later suite", with(func(r *request) { r.Suite = "later-suite" }), ErrRequest},
		{"key in capitals", with(func(r *request) { r.Key = strings.ToUpper(r.Key) }), ErrRequest},
		{"key too long", with(func(r *request) { r.Key += "00" }), ErrRequest},
		{"nothing sealed", with(func(r *request) { r.Sealed = nil }), ErrRequest},
		{"no padding", with(func(r *request) { r.Sealed = r.Sealed[1:] }), ErrRequest},
		{"empty plaintext", with(func(r *request) { r.Sealed = make([]byte, suite.Overhead) }), ErrRequest},
		{"longest", with(func(r *request) { r.Sealed = make([]byte, suite.Overhead+MaxLetter) }), nil},
		{"a step over the longest", with(func(r *request) { r.Sealed = make([]byte, suite.Overhead+MaxLetter+letterStep) }), ErrTooLarge},
		{"line break inside the base64", bytes.Replace(good, []byte(short), []byte(short[:8]+`\n`+short[8:]), 1), ErrRequest},
		{"over the cap", append(bytes.Clone(good), bytes.Repeat([]byte(" "), MaxRequest)...), ErrTooLarge},
	} {
		if err := Check(tt.body); !errors.Is(err, tt.err) {
			t.Errorf("%s: err = %v, want %v", tt.name, err, tt.err)
		}
	}
}

func TestSealRefuses(t *testing.T) {
	key, alice := PublicKey(coreKey(t, "now")), ident(t, aliceWords).ID()
	for _, tt := range []struct {
		name  string
		kind  int
		edit  func(*Letter)
		field string
	}{
		{"as it is", 0, func(*Letter) {}, ""},
		{"no version", 0, func(l *Letter) { l.V = 0 }, "letter.v"},
		{"no id", 0, func(l *Letter) { l.ID = "" }, "letter.id"},
		{"id in capitals", 0, func(l *Letter) { l.ID = strings.ToUpper(l.ID) }, "letter.id"},
		{"no kind", 0, func(l *Letter) { l.Kind = "" }, "letter.kind"},
		{"later kind", 0, func(l *Letter) { l.Kind = "appeal" }, "letter.kind"},
		{"fraction of a second", 0, func(l *Letter) { l.At = l.At.Add(time.Millisecond) }, "letter.at"},
		{"another zone", 0, func(l *Letter) { l.At = l.At.In(time.FixedZone("x", 3600)) }, "letter.at"},
		{"no ticket", 0, func(l *Letter) { l.Ticket = "" }, "letter.ticket"},
		{"no topic", 0, func(l *Letter) { l.Topic = "" }, "letter.topic"},
		{"no text", 0, func(l *Letter) { l.Text = "" }, "letter.text"},
		{"invisible text", 0, func(l *Letter) { l.Text = "\u200b\u200d" }, "letter.text"},
		{"text not cleaned", 0, func(l *Letter) { l.Text = " x" }, "letter.text"},
		{"bidi control", 0, func(l *Letter) { l.Text = "a\u202eb" }, "letter.text"},
		{"escape character", 0, func(l *Letter) { l.Text = "a\x1b[31mb" }, "letter.text"},
		{"invalid UTF-8", 0, func(l *Letter) { l.Text = "a\xff" }, "letter.text"},
		{"text too long by its quotes", 0, func(l *Letter) { l.Text = strings.Repeat(`"`, MaxText/2+1) }, "letter.text"},
		{"no about", 0, func(l *Letter) { l.About = nil }, ""},
		{"about of many articles", 0, func(l *Letter) { l.About.Articles = make([]string, maxArticles+1) }, "letter.about"},
		{"about of many checks", 0, func(l *Letter) { l.About.Checks = make([]CheckResult, maxCheckResults+1) }, "letter.about"},
		{"about with a later result", 0, func(l *Letter) { l.About.Checks[0].Result = "flaky" }, "letter.about"},
		{"about with a text as check", 0, func(l *Letter) { l.About.Checks[0].ID = "My name" }, "letter.about"},
		{"about over its size", 0, func(l *Letter) {
			l.About.Checks = nil
			for i := range maxCheckResults {
				l.About.Checks = append(l.About.Checks, CheckResult{ID: strings.Repeat("a", 60) + strconv.Itoa(i), Result: ResultOK})
			}
		}, "letter.about"},
		{"text with a receipt", 0, func(l *Letter) { l.Got = []string{fixedID("x")} }, "letter.kind"},
		{"close with a text", 1, func(l *Letter) { l.Text = "bye" }, "letter.kind"},
		{"close without a ticket", 1, func(l *Letter) { l.Ticket = "" }, "letter.ticket"},
		{"delete with a topic", 2, func(l *Letter) { l.Topic = bundle.TopicApps }, "letter.kind"},
		{"hello with a ticket", 3, func(l *Letter) { l.Ticket = fixedID("x") }, "letter.kind"},
		{"hello without a key", 3, func(l *Letter) { l.Public = nil }, "letter.public"},
		{"hello with half a key", 3, func(l *Letter) { l.Public = l.Public[:32] }, "letter.public"},
		{"empty receipt", 4, func(l *Letter) { l.Got = nil }, "letter.got"},
		{"receipt over the cap", 4, func(l *Letter) { l.Got = ids(MaxGot + 1) }, "letter.got"},
		{"longest receipt", 4, func(l *Letter) { l.Got = ids(MaxGot) }, ""},
		{"receipt of a number", 4, func(l *Letter) { l.Got[0] = "1" }, "letter.got"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := letters(t)[tt.kind]
			tt.edit(&l)
			_, err := Seal(key, alice, l)
			wantField(t, err, tt.field)
			silent(t, err)
		})
	}
	if _, err := Seal(key, "pop1x", textLetter()); !errors.Is(err, ErrWrongID) {
		t.Errorf("bad ID: %v", err)
	}
	for name, k := range map[string]bundle.TicketKey{
		"key of a later suite as a reader sees it": {},
		"another suite": {Suite: "later-suite", Public: key.Public},
		"half a key":    {Suite: Suite, Public: key.Public[1:]},
		"weak curve":    {Suite: Suite, Public: append(bytes.Clone(key.Public[:len(key.Public)-32]), make([]byte, 32)...)},
	} {
		if _, err := Seal(k, alice, textLetter()); !errors.Is(err, ErrKey) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func ids(n int) []string {
	list := make([]string, n)
	for i := range list {
		list[i] = fixedID(fmt.Sprint("id ", i))
	}
	return list
}

func TestReadersStayStrictAboutLetters(t *testing.T) {
	set := func(key string, v any) func(map[string]any) { return func(m map[string]any) { m[key] = v } }
	drop := func(key string) func(map[string]any) { return func(m map[string]any) { delete(m, key) } }
	for _, tt := range []struct {
		name  string
		edit  func(map[string]any)
		field string
	}{
		{"version 2", set("v", 2), "letter.v"},
		{"no version", drop("v"), "letter.v"},
		{"no id", drop("id"), "letter.id"},
		{"no time", drop("at"), "letter.at"},
		{"time with a fraction", set("at", "2026-12-30T11:00:00.25Z"), "letter.at"},
		{"no kind", drop("kind"), "letter.kind"},
		{"kind that is no name", set("kind", "Text!"), "letter.kind"},
		{"later kind without an id", func(m map[string]any) { m["kind"] = "appeal"; m["id"] = "x" }, "letter.id"},
		{"no topic", drop("topic"), "letter.topic"},
		{"topic that is no name", set("topic", "<b>"), "letter.topic"},
		{"no text", drop("text"), "letter.text"},
		{"text of another type", set("text", 5), "letter"},
		{"bidi control", set("text", "a\u202eb"), "letter.text"},
		{"check without a result", set("about", map[string]any{"checks": []any{map[string]any{"id": "x"}}}), "letter.about.checks.result"},
		{"result that is no name", set("about", map[string]any{"checks": []any{map[string]any{"id": "x", "result": "!"}}}), "letter.about"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body := rawLetter(t, edited(t, textLetter(), tt.edit))
			_, err := open(t, post(t, ident(t, aliceWords), body, now), body)
			wantField(t, err, tt.field)
		})
	}
}

func TestAFieldOfAnotherKindIsLeftOut(t *testing.T) {
	body := rawLetter(t, edited(t, letters(t)[1], func(m map[string]any) { m["text"], m["topic"] = "bye", "phone" }))
	got, err := open(t, post(t, ident(t, aliceWords), body, now), body)
	if err != nil || !reflect.DeepEqual(got, letters(t)[1]) {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestTheLongestLetterFits(t *testing.T) {
	l := textLetter()
	l.Text = strings.Repeat("ю", MaxText/2)
	l.About.Articles, l.About.Checks = nil, nil
	for i := range 19 {
		l.About.Checks = append(l.About.Checks, CheckResult{ID: strings.Repeat("a", 49) + strconv.Itoa(i+10), Result: ResultFail})
	}
	raw, err := bundle.Marshal(l.About)
	if err != nil || len(raw) > MaxAbout || len(raw) < MaxAbout-80 {
		t.Fatalf("about of %d bytes, %v", len(raw), err)
	}
	body := sealedLetter(t, l)
	if len(body) > MaxRequest {
		t.Fatalf("%d bytes", len(body))
	}
	if got, err := open(t, post(t, ident(t, aliceWords), body, now), body); err != nil || !reflect.DeepEqual(got, l) {
		t.Fatal(err)
	}
}

func TestAnEdgeSeesOnlySteps(t *testing.T) {
	sizes := map[int]bool{}
	for _, l := range letters(t) {
		if l.Kind != KindHello {
			sizes[len(sealedLetter(t, l))] = true
		}
	}
	short := textLetter()
	short.Text, short.About = "x", nil
	sizes[len(sealedLetter(t, short))] = true
	if len(sizes) != 1 {
		t.Fatalf("short letters differ in size: %v", sizes)
	}
	body := sealedLetter(t, textLetter())
	for _, word := range []string{fixedID("ticket one"), fixedID("letter text"), "phone", KindText + `"`, "black"} {
		if bytes.Contains(body, []byte(word)) {
			t.Errorf("the request shows %q", word)
		}
	}
	if bytes.Equal(body, sealedLetter(t, textLetter())) {
		t.Error("a repeat can be told by its bytes")
	}
}

func TestVerifyLetterAndRead(t *testing.T) {
	alice, bob := ident(t, aliceWords), ident(t, bobWords)
	body := sealedLetter(t, textLetter())
	path := Path(alice.ID())
	read := func(who *id.Identity, target, context string, at time.Time) *http.Request {
		r := httptest.NewRequest(http.MethodGet, target, nil)
		if err := sign.SignRequestAs(r, who, context, nil, at); err != nil {
			t.Fatal(err)
		}
		return r
	}
	own := httptest.NewRequest(http.MethodGet, path, nil)
	if err := SignRead(own, alice, now); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		r    *http.Request
		err  error
	}{
		{"valid", own, nil},
		{"ID in capitals", read(alice, Path(strings.ToUpper(alice.ID())), sign.ContextTicketRead, now), nil},
		{"with a query", read(alice, path+"?after=1", sign.ContextTicketRead, now), sign.ErrSignature},
		{"box of another ID", read(bob, path, sign.ContextTicketRead, now), sign.ErrSignature},
		{"signed as an export read", read(alice, path, sign.ContextExportRead, now), sign.ErrSignature},
		{"signed as a letter", read(alice, path, sign.ContextTicketSend, now), sign.ErrSignature},
		{"stale", read(alice, path, sign.ContextTicketRead, now.Add(-sign.Window-time.Second)), sign.ErrClock},
		{"posted", post(t, alice, nil, now), sign.ErrSignature},
		{"unsigned", httptest.NewRequest(http.MethodGet, path, nil), sign.ErrUnsigned},
	} {
		got, err := VerifyRead(tt.r, now, sign.Window)
		if !errors.Is(err, tt.err) || (err == nil && got != alice.ID()) {
			t.Errorf("read, %s: %q, %v", tt.name, got, err)
		}
	}
	for _, tt := range []struct {
		name string
		r    *http.Request
		err  error
	}{
		{"valid", post(t, alice, body, now), nil},
		{"stale", post(t, alice, body, now.Add(-sign.Window-time.Second)), sign.ErrClock},
		{"ahead", post(t, alice, body, now.Add(sign.Window+time.Second)), sign.ErrClock},
		{"another body", post(t, alice, []byte("{}"), now), sign.ErrSignature},
		{"a read", own, sign.ErrSignature},
	} {
		got, err := VerifyLetter(tt.r, body, now, sign.Window)
		if !errors.Is(err, tt.err) || (err == nil && got != alice.ID()) {
			t.Errorf("letter, %s: %q, %v", tt.name, got, err)
		}
	}
}

func TestIDs(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		s := NewID()
		if !ValidID(s) || seen[s] {
			t.Fatalf("%q", s)
		}
		seen[s] = true
	}
	good := fixedID("x")
	for _, bad := range []string{"", good[1:], good + "a", strings.ToUpper(good), good[:25] + "1", good[:25] + "b", good[:25] + "\n", good[:20] + "\r\n" + good[22:]} {
		if ValidID(bad) || Number(bad) != "" {
			t.Errorf("%q is taken as an id", bad)
		}
	}
	if got := Number("abcdefghijklmnopqrstuvwxya"); got != "P-ABCDEFGH" {
		t.Errorf("number %q", got)
	}
}

func TestCleanAndSize(t *testing.T) {
	for in, want := range map[string]string{
		"plain":                           "plain",
		"\u00a0a\r\nb\rc\u2028d\u0085e\n": "a\nb\nc\nd\ne",
		"a\tb":                            "a b",
		"a\x00b\x1b[31mc":                 "ab[31mc",
		"\u202eevil\u2066x\u2069":         "evilx",
		"a\xffb":                          "a\ufffdb",
		"\n\n":                            "",
		"\u200b":                          "",
		"\u2764\ufe0f":                    "\u2764\ufe0f",
		"\U0001F469\u200d\U0001F4BB":      "\U0001F469\u200d\U0001F4BB",
		"":                                "",
	} {
		if got := Clean(in); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]int{"abc": 3, "яя": 4, "中": 3, "a\nb": 4, `"\`: 4, "<&>": 3, "": 0} {
		if got := Size(in); got != want {
			t.Errorf("Size(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestServerKey(t *testing.T) {
	const pinned = "517be70da5a6538001b5674e9a681f04"
	alice, err := ServerKey(aliceWords)
	if err != nil {
		t.Fatal(err)
	}
	if got := KeyID(alice.PublicKey().Bytes()); got != pinned {
		t.Errorf("the key of a phrase changed: %s", got)
	}
	if again, err := ServerKey(strings.ToUpper(aliceWords)); err != nil || !bytes.Equal(again.PublicKey().Bytes(), alice.PublicKey().Bytes()) {
		t.Error("the same words give another key")
	}
	if bytes.Equal(serverKey(t, bobWords).PublicKey().Bytes(), alice.PublicKey().Bytes()) {
		t.Error("other words give the same key")
	}
	if _, err := ServerKey("not a phrase"); err == nil {
		t.Error("a key from no phrase")
	}
}
