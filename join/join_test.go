package join

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

var update = flag.Bool("update", false, "rewrite golden files")

var now = time.Unix(1767225600, 0).UTC()

func key(seed string) ed25519.PrivateKey {
	s := sha256.Sum256([]byte(seed))
	return ed25519.NewKeyFromSeed(s[:])
}

func pub(k ed25519.PrivateKey) ed25519.PublicKey {
	p, _ := k.Public().(ed25519.PublicKey)
	return p
}

func fill(seed string, n int) []byte {
	var out []byte
	for i := 0; len(out) < n; i++ {
		s := sha256.Sum256(fmt.Appendf(nil, "%s/%d", seed, i))
		out = append(out, s[:]...)
	}
	return out[:n]
}

func reader(seed string, n int) io.Reader { return bytes.NewReader(fill(seed, n)) }

type fixture struct {
	mainKey, joinerKey ed25519.PrivateKey
	token              Token
	reg                *Registry
}

func newFixture(t testing.TB, cfg Config) *fixture {
	t.Helper()
	f := &fixture{mainKey: key("join test main"), joinerKey: key("join test joiner"), reg: NewRegistry(cfg)}
	tok, err := NewToken(pub(f.mainKey), reader("join test secret", SecretSize), now, 10*time.Minute, []Hint{
		{Relay: "https://relay.example.net"},
		{Addr: netip.MustParseAddrPort("192.0.2.10:7842")},
	})
	if err != nil {
		t.Fatal(err)
	}
	f.token = tok
	if err := f.reg.Add(tok, now); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) main(t testing.TB, joiner ed25519.PublicKey) *MainSession {
	t.Helper()
	s, err := NewMainSession(f.reg, f.mainKey, joiner, reader("main nonce", NonceSize))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (f *fixture) joiner(t testing.TB) (*JoinerSession, []byte) {
	t.Helper()
	j, h, err := NewJoinerSession(f.token, pub(f.mainKey), pub(f.joinerKey), "Basement box", reader("joiner nonce", NonceSize), now)
	if err != nil {
		t.Fatal(err)
	}
	return j, h
}

type run struct {
	m                        *MainSession
	j                        *JoinerSession
	hello, challenge, reveal []byte
	mainSAS                  SAS
}

func (f *fixture) handshake(t testing.TB) run {
	t.Helper()
	r := run{m: f.main(t, pub(f.joinerKey))}
	var err error
	r.j, r.hello = f.joiner(t)
	if r.challenge, err = r.m.Hello(r.hello, now); err != nil {
		t.Fatal(err)
	}
	if r.reveal, err = r.j.Challenge(r.challenge); err != nil {
		t.Fatal(err)
	}
	if r.mainSAS, err = r.m.Reveal(r.reveal, now); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestHandshake(t *testing.T) {
	f := newFixture(t, Config{})
	r := f.handshake(t)
	joinerSAS, ok := r.j.SAS()
	if !ok || joinerSAS != r.mainSAS {
		t.Fatal("both sides must show the same SAS")
	}
	if r.m.JoinerName() != "Basement box" || r.m.TokenID() != f.token.ID() {
		t.Fatal("main session lost the hello")
	}
	acc, err := r.m.Accept(7, "Living room", now)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.j.Result(acc)
	if err != nil {
		t.Fatal(err)
	}
	if got != (Accepted{Epoch: 7, MainName: "Living room"}) {
		t.Fatalf("accepted %+v", got)
	}
	if f.reg.Live(now) != 0 {
		t.Fatal("accepted token must be used up")
	}
}

func TestReject(t *testing.T) {
	f := newFixture(t, Config{})
	r := f.handshake(t)
	rej, err := r.m.Reject(ReasonDeclined)
	if err != nil {
		t.Fatal(err)
	}
	_, err = r.j.Result(rej)
	var re *RejectError
	if !errors.As(err, &re) || re.Reason != ReasonDeclined || !errors.Is(err, ErrRejected) {
		t.Fatalf("err = %v", err)
	}
	if _, err := r.m.Accept(1, "Living room", now); !errors.Is(err, ErrOrder) {
		t.Fatalf("accept after reject: %v", err)
	}
	if f.reg.Live(now) != 1 {
		t.Fatal("a rejected join must not use up the token")
	}
}

func TestRejectInsteadOfChallenge(t *testing.T) {
	f := newFixture(t, Config{})
	j, _ := f.joiner(t)
	rej, err := EncodeReject(ReasonBusy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := j.Challenge(rej); !errors.Is(err, ErrRejected) {
		t.Fatalf("err = %v", err)
	}
	if _, ok := j.SAS(); ok {
		t.Fatal("no SAS without a challenge")
	}
	if _, err := EncodeReject("nope"); !errors.Is(err, ErrReason) {
		t.Fatalf("unknown reason: %v", err)
	}
}

func TestTokenRoundTrip(t *testing.T) {
	f := newFixture(t, Config{})
	text, err := EncodeToken(f.token)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(text, TokenPrefix) || strings.ToLower(text) != text || len(text) > MaxTokenText {
		t.Fatalf("token text shape: %d chars", len(text))
	}
	got, err := ParseToken(text)
	if err != nil {
		t.Fatal(err)
	}
	again, err := EncodeToken(got)
	if err != nil || again != text {
		t.Fatal("parse then encode must give the same text")
	}
}

func TestTokenLimits(t *testing.T) {
	main := pub(key("join test main"))
	long := "https://" + strings.Repeat("a", MaxRelayURL-len("https://")-len(".example")) + ".example"
	cases := []struct {
		name  string
		ttl   time.Duration
		hints []Hint
		want  error
	}{
		{"ttl short", MinTTL - time.Second, nil, ErrTTL},
		{"ttl long", MaxTTL + time.Second, nil, ErrTTL},
		{"ttl fractional", MinTTL + time.Millisecond, nil, ErrTTL},
		{"five hints", time.Minute, make([]Hint, 5), ErrHint},
		{"empty hint", time.Minute, []Hint{{}}, ErrHint},
		{"both set", time.Minute, []Hint{{Relay: "https://r.example", Addr: netip.MustParseAddrPort("192.0.2.1:1")}}, ErrHint},
		{"http relay", time.Minute, []Hint{{Relay: "http://r.example"}}, ErrHint},
		{"relay userinfo", time.Minute, []Hint{{Relay: "https://u@r.example"}}, ErrHint},
		{"relay query", time.Minute, []Hint{{Relay: "https://r.example/?a=b"}}, ErrHint},
		{"relay fragment", time.Minute, []Hint{{Relay: "https://r.example/#x"}}, ErrHint},
		{"relay space", time.Minute, []Hint{{Relay: "https://r.example/a b"}}, ErrHint},
		{"relay no host", time.Minute, []Hint{{Relay: "https:///path"}}, ErrHint},
		{"relay too long", time.Minute, []Hint{{Relay: long + "a"}}, ErrHint},
		{"port zero", time.Minute, []Hint{{Addr: netip.MustParseAddrPort("192.0.2.1:0")}}, ErrHint},
		{"unspecified", time.Minute, []Hint{{Addr: netip.MustParseAddrPort("0.0.0.0:7")}}, ErrHint},
		{"mapped", time.Minute, []Hint{{Addr: netip.MustParseAddrPort("[::ffff:192.0.2.1]:7")}}, ErrHint},
		{"zone", time.Minute, []Hint{{Addr: netip.MustParseAddrPort("[fe80::1%eth0]:7")}}, ErrHint},
		{"relay port range", time.Minute, []Hint{{Relay: "https://a.example:99999"}}, ErrHint},
		{"relay port zero", time.Minute, []Hint{{Relay: "https://a.example:0"}}, ErrHint},
		{"relay dot segment", time.Minute, []Hint{{Relay: "https://a.example/../x"}}, ErrHint},
		{"relay dot", time.Minute, []Hint{{Relay: "https://a.example/a/."}}, ErrHint},
		{"relay empty segment", time.Minute, []Hint{{Relay: "https://a.example//x"}}, ErrHint},
		{"multicast", time.Minute, []Hint{{Addr: netip.MustParseAddrPort("224.0.0.1:7")}}, ErrHint},
		{"broadcast", time.Minute, []Hint{{Addr: netip.MustParseAddrPort("255.255.255.255:7")}}, ErrHint},
		{"loopback", time.Minute, []Hint{{Addr: netip.MustParseAddrPort("127.0.0.1:7")}}, ErrHint},
		{"loopback v6", time.Minute, []Hint{{Addr: netip.MustParseAddrPort("[::1]:7")}}, ErrHint},
		{"multicast v6", time.Minute, []Hint{{Addr: netip.MustParseAddrPort("[ff02::1]:7")}}, ErrHint},
		{"valid relay port", time.Minute, []Hint{{Relay: "https://a.example:8443/relay/"}}, nil},
		{"valid private", time.Minute, []Hint{{Addr: netip.MustParseAddrPort("192.168.1.20:7842")}}, nil},
		{"text too long", time.Minute, []Hint{{Relay: long}, {Relay: long}}, ErrToken},
		{"valid long relay", time.Minute, []Hint{{Relay: long[:200]}}, nil},
		{"valid v6", time.Minute, []Hint{{Addr: netip.MustParseAddrPort("[2001:db8::1]:7842")}}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := NewToken(main, reader("s", SecretSize), now, c.ttl, c.hints)
			if !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
		})
	}
	if _, err := NewToken(main[:31], reader("s", SecretSize), now, time.Minute, nil); !errors.Is(err, ErrKey) {
		t.Fatalf("short key: %v", err)
	}
	if _, err := NewToken(main, reader("s", 3), now, time.Minute, nil); !errors.Is(err, ErrRandom) {
		t.Fatalf("short random: %v", err)
	}
	if _, err := NewToken(main, nil, now, time.Minute, nil); !errors.Is(err, ErrRandom) {
		t.Fatalf("nil random: %v", err)
	}
}

func TestSecretNeverPrinted(t *testing.T) {
	f := newFixture(t, Config{})
	r := f.handshake(t)
	var buf bytes.Buffer
	slog.New(slog.NewTextHandler(&buf, nil)).Info("join", "token", f.token)
	text, _ := EncodeToken(f.token)
	secretHex := hex.EncodeToString(f.token.Secret[:])
	outs := []string{
		fmt.Sprint(f.token), fmt.Sprintf("%+v", f.token), fmt.Sprintf("%#v", f.token),
		fmt.Sprintf("%v %+v %#v", r.m, r.m, r.m), fmt.Sprintf("%v %+v %#v", r.j, r.j, r.j), buf.String(),
	}
	for _, o := range outs {
		if strings.Contains(o, secretHex) || strings.Contains(o, text) || strings.Contains(o, fmt.Sprint(f.token.Secret)) {
			t.Fatalf("secret printed: %q", o)
		}
		if !strings.Contains(o, f.token.ID().String()) {
			t.Fatalf("token id missing from %q", o)
		}
	}
	if strings.Contains(fmt.Sprintf("%x %X", f.token, f.token), secretHex) {
		t.Fatal("secret printed in hex")
	}
	buf.Reset()
	slog.New(slog.NewTextHandler(&buf, nil)).Info("join", "main", *r.m, "joiner", *r.j, "pm", r.m, "pj", r.j)
	parts := make([]string, 0, SecretSize)
	for _, b := range f.token.Secret {
		parts = append(parts, strconv.Itoa(int(b)))
	}
	secretDec := strings.Join(parts, " ")
	for _, o := range []string{
		fmt.Sprintf("%v %+v %#v %d %s", *r.m, *r.m, *r.m, *r.m, *r.m),
		fmt.Sprintf("%v %+v %#v %d %s", *r.j, *r.j, *r.j, *r.j, *r.j),
		fmt.Sprintf("%d %x %o", f.token, *r.m, *r.j),
		fmt.Sprintf("%d %x", r.m, r.j),
		buf.String(),
	} {
		if strings.Contains(o, secretHex) || strings.Contains(o, secretDec) || strings.Contains(o, strings.ReplaceAll(secretDec, " ", ",")) {
			t.Fatalf("secret printed: %q", o)
		}
	}
	if _, err := json.Marshal(f.token); !errors.Is(err, ErrSecret) {
		t.Fatalf("json.Marshal(token): %v", err)
	}
	if _, err := json.Marshal(struct{ T Token }{f.token}); !errors.Is(err, ErrSecret) {
		t.Fatalf("json.Marshal(nested token): %v", err)
	}
	if _, err := f.token.MarshalText(); !errors.Is(err, ErrSecret) {
		t.Fatalf("MarshalText: %v", err)
	}
}

func TestEmojiTable(t *testing.T) {
	table := EmojiTable()
	chars, names := map[string]bool{}, map[string]bool{}
	for i, e := range table {
		r, size := utf8.DecodeRuneInString(e.Char)
		if size != len(e.Char) || r < 0x2000 || r == 0x200D || (r >= 0x1F1E6 && r <= 0x1F1FF) || (r >= 0x1F3FB && r <= 0x1F3FF) {
			t.Fatalf("emoji %d is not one plain code point", i)
		}
		if e.Name == "" || e.Name != strings.ToLower(e.Name) || chars[e.Char] || names[e.Name] {
			t.Fatalf("emoji %d: duplicate or bad name", i)
		}
		chars[e.Char], names[e.Name] = true, true
		if r < 0x10000 && !emojiPresentationBMP[r] {
			t.Fatalf("emoji %d needs U+FE0F to render as emoji", i)
		}
	}
}

var emojiPresentationBMP = map[rune]bool{0x23F0: true, 0x2615: true, 0x26BD: true, 0x26F5: true, 0x2B50: true}

func TestSASLayout(t *testing.T) {
	s := SAS{0b00000100, 0b00100000, 0b11000101, 0, 0, 0, 0, 0x1f}
	if s.Indices() != [4]int{1, 2, 3, 5} {
		t.Fatalf("indices %v", s.Indices())
	}
	if got := s.Fingerprint(); got != "0000-000Z" {
		t.Fatalf("fingerprint %s", got)
	}
	all := SAS{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
	if all.Indices() != [4]int{63, 63, 63, 63} || all.Fingerprint() != "ZZZZ-ZZZZ" {
		t.Fatal("all ones")
	}
	if all.Emoji()[0] != EmojiTable()[63] {
		t.Fatal("emoji lookup")
	}
}

func TestFrames(t *testing.T) {
	msg := []byte(`{"a":1}`)
	fr, err := EncodeFrame(msg)
	if err != nil {
		t.Fatal(err)
	}
	two := append(append([]byte(nil), fr...), fr...)
	got, rest, err := DecodeFrame(two)
	if err != nil || !bytes.Equal(got, msg) || !bytes.Equal(rest, fr) {
		t.Fatal("decode first frame")
	}
	if _, _, err := DecodeFrame(fr[:len(fr)-1]); !errors.Is(err, ErrIncomplete) {
		t.Fatalf("short: %v", err)
	}
	if _, _, err := DecodeFrame(fr[:2]); !errors.Is(err, ErrIncomplete) {
		t.Fatalf("short header: %v", err)
	}
}

func TestRegistry(t *testing.T) {
	reg := NewRegistry(Config{MaxTokens: 2})
	main := pub(key("join test main"))
	tok := func(seed string, ttl time.Duration) Token {
		t.Helper()
		tk, err := NewToken(main, reader(seed, SecretSize), now, ttl, nil)
		if err != nil {
			t.Fatal(err)
		}
		return tk
	}
	a, b, c := tok("a", time.Minute), tok("b", 2*time.Minute), tok("c", time.Minute)
	if err := reg.Add(a, now); err != nil {
		t.Fatal(err)
	}
	if err := reg.Add(a, now); !errors.Is(err, ErrToken) {
		t.Fatalf("duplicate: %v", err)
	}
	if err := reg.Add(b, now); err != nil {
		t.Fatal(err)
	}
	if err := reg.Add(c, now); !errors.Is(err, ErrFull) {
		t.Fatalf("full: %v", err)
	}
	if err := reg.Add(c, now.Add(time.Minute)); err == nil || !errors.Is(err, ErrExpired) {
		t.Fatalf("expired add: %v", err)
	}
	later := now.Add(61 * time.Second)
	if reg.Live(later) != 1 {
		t.Fatal("expired token must be pruned")
	}
	if !reg.Revoke(b.ID()) || reg.Revoke(b.ID()) || reg.Live(now) != 0 {
		t.Fatal("revoke")
	}
}

func TestRegistryConcurrent(t *testing.T) {
	f := newFixture(t, Config{MaxAttempts: 1000})
	var wg sync.WaitGroup
	var mu sync.Mutex
	inFlight, maxInFlight, accepted := 0, 0, 0
	for i := range 32 {
		wg.Go(func() {
			k := key(fmt.Sprint("joiner ", i))
			m, err := NewMainSession(f.reg, f.mainKey, pub(k), reader(fmt.Sprint("m", i), NonceSize))
			if err != nil {
				t.Error(err)
				return
			}
			j, hello, err := NewJoinerSession(f.token, pub(f.mainKey), pub(k), "x", reader(fmt.Sprint("j", i), NonceSize), now)
			if err != nil {
				t.Error(err)
				return
			}
			ch, err := m.Hello(hello, now)
			if err != nil {
				if !errors.Is(err, ErrBusy) && !errors.Is(err, ErrUsed) {
					t.Errorf("hello: %v", err)
				}
				return
			}
			mu.Lock()
			inFlight++
			maxInFlight = max(maxInFlight, inFlight)
			mu.Unlock()
			rv, _ := j.Challenge(ch)
			if _, err := m.Reveal(rv, now); err != nil {
				t.Errorf("reveal: %v", err)
			}
			mu.Lock()
			inFlight--
			mu.Unlock()
			if i%4 == 0 {
				if _, err := m.Accept(1, "Main", now); err == nil {
					mu.Lock()
					accepted++
					mu.Unlock()
				}
				return
			}
			_, _ = m.Reject(ReasonDeclined)
		})
	}
	wg.Go(func() { f.reg.Live(now) })
	wg.Wait()
	if maxInFlight > 1 || accepted > 1 {
		t.Fatalf("%d sessions in flight, %d accepted on one token", maxInFlight, accepted)
	}
	if !f.reg.Revoke(f.token.ID()) || f.reg.Live(now) != 0 {
		t.Fatal("revoke after use")
	}
}
