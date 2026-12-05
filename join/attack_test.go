package join

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base32"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/sign"
)

func TestAttackTokenBitFlips(t *testing.T) {
	f := newFixture(t, Config{})
	raw, err := f.token.binary()
	if err != nil {
		t.Fatal(err)
	}
	for i := range raw {
		for bit := range 8 {
			b := bytes.Clone(raw)
			b[i] ^= 1 << bit
			text := TokenPrefix + strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))
			if _, err := ParseToken(text); !errors.Is(err, ErrToken) {
				t.Fatalf("byte %d bit %d: err = %v", i, bit, err)
			}
		}
	}
}

func TestAttackTokenText(t *testing.T) {
	f := newFixture(t, Config{})
	text, _ := EncodeToken(f.token)
	body := strings.TrimPrefix(text, TokenPrefix)
	cases := map[string]string{
		"empty":        "",
		"prefix only":  TokenPrefix,
		"no prefix":    body,
		"upper":        TokenPrefix + strings.ToUpper(body),
		"padding":      text + "=",
		"bad char":     text[:len(text)-1] + "1",
		"truncated":    text[:len(text)-8],
		"trailing":     text + "aaaaaaaa",
		"space":        text + " ",
		"giant":        TokenPrefix + strings.Repeat("a", MaxTokenText),
		"other prefix": "popcan-joins:" + body,
	}
	for name, s := range cases {
		if _, err := ParseToken(s); !errors.Is(err, ErrToken) {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
	raw, _ := f.token.binary()
	for _, mutate := range []func([]byte) []byte{
		func(b []byte) []byte { b[0] = 2; return b },
		func(b []byte) []byte { b[1+32+16+8] = 5; return b },
		func(b []byte) []byte { b[1+32+16+8] = 3; return b },
		func(b []byte) []byte { return append(b, 0) },
		func(b []byte) []byte { b[1+32+16+8+1] = 9; return b },
		func(b []byte) []byte { b[1+32+16] = 0xff; return b },
	} {
		body := mutate(bytes.Clone(raw[:len(raw)-checkSize]))
		body = append(body, tokenCheck(body)...)
		s := TokenPrefix + strings.ToLower(tokenEncoding.EncodeToString(body))
		if _, err := ParseToken(s); !errors.Is(err, ErrToken) {
			t.Fatalf("re-checksummed tamper accepted: %v", err)
		}
	}
}

func TestAttackTamperedTokenFields(t *testing.T) {
	t.Run("main key", func(t *testing.T) {
		f := newFixture(t, Config{})
		forged := f.token
		forged.Main = pub(key("attacker"))
		if _, _, err := NewJoinerSession(forged, pub(f.mainKey), pub(f.joinerKey), "x", reader("n", NonceSize), now); !errors.Is(err, ErrPeer) {
			t.Fatalf("joiner: %v", err)
		}
		j, hello, err := NewJoinerSession(forged, forged.Main, pub(f.joinerKey), "x", reader("n", NonceSize), now)
		if err != nil || j == nil {
			t.Fatal(err)
		}
		if _, err := f.main(t, pub(f.joinerKey)).Hello(hello, now); !errors.Is(err, ErrProof) {
			t.Fatalf("main: %v", err)
		}
	})
	t.Run("secret", func(t *testing.T) {
		f := newFixture(t, Config{})
		forged := f.token
		forged.Secret[0] ^= 1
		_, hello, err := NewJoinerSession(forged, pub(f.mainKey), pub(f.joinerKey), "x", reader("n", NonceSize), now)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.main(t, pub(f.joinerKey)).Hello(hello, now); !errors.Is(err, ErrUnknownToken) {
			t.Fatalf("main: %v", err)
		}
	})
	t.Run("expiry", func(t *testing.T) {
		f := newFixture(t, Config{})
		forged := f.token
		forged.Expires += 3600
		late := f.token.ExpiresAt().Add(time.Second)
		_, hello, err := NewJoinerSession(forged, pub(f.mainKey), pub(f.joinerKey), "x", reader("n", NonceSize), late)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.main(t, pub(f.joinerKey)).Hello(hello, late); !errors.Is(err, ErrExpired) {
			t.Fatalf("main must use its own expiry: %v", err)
		}
	})
	t.Run("hints", func(t *testing.T) {
		f := newFixture(t, Config{})
		f.token.Hints = []Hint{{Addr: netip.MustParseAddrPort("198.51.100.7:1")}}
		r := f.handshake(t)
		if s, _ := r.j.SAS(); s != r.mainSAS {
			t.Fatal("hints must not change the SAS")
		}
	})
}

func TestAttackExpired(t *testing.T) {
	f := newFixture(t, Config{})
	exp := f.token.ExpiresAt()
	if _, _, err := NewJoinerSession(f.token, pub(f.mainKey), pub(f.joinerKey), "x", reader("n", NonceSize), exp); !errors.Is(err, ErrExpired) {
		t.Fatalf("joiner: %v", err)
	}
	_, hello := f.joiner(t)
	if _, err := f.main(t, pub(f.joinerKey)).Hello(hello, exp); !errors.Is(err, ErrExpired) {
		t.Fatalf("hello: %v", err)
	}

	f = newFixture(t, Config{})
	m := f.main(t, pub(f.joinerKey))
	j, hello := f.joiner(t)
	ch, err := m.Hello(hello, now)
	if err != nil {
		t.Fatal(err)
	}
	rv, err := j.Challenge(ch)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Reveal(rv, exp); !errors.Is(err, ErrExpired) {
		t.Fatalf("reveal: %v", err)
	}

	f = newFixture(t, Config{})
	r := f.handshake(t)
	if _, err := r.m.Accept(1, "Main", f.token.ExpiresAt()); !errors.Is(err, ErrExpired) {
		t.Fatalf("late approval: %v", err)
	}
}

func TestAttackWrongProofDoesNotLockOut(t *testing.T) {
	f := newFixture(t, Config{MaxAttempts: 2})
	var nonce [NonceSize]byte
	c := commitOf(nonce)
	bad, err := encodeHello(hello{TokenID: f.token.ID(), Commit: c, Proof: [32]byte{1}, Name: "x"})
	if err != nil {
		t.Fatal(err)
	}
	for range 10 {
		if _, err := f.main(t, pub(f.joinerKey)).Hello(bad, now); !errors.Is(err, ErrProof) {
			t.Fatalf("err = %v", err)
		}
	}
	_, good := f.joiner(t)
	if _, err := f.main(t, pub(f.joinerKey)).Hello(good, now); err != nil {
		t.Fatalf("junk proofs locked the token out: %v", err)
	}
}

func TestAttackDefaultAttempts(t *testing.T) {
	f := newFixture(t, Config{})
	for i := range DefaultMaxAttempts {
		r := f.handshake(t)
		if _, err := r.m.Reject(ReasonDeclined); err != nil {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	_, good := f.joiner(t)
	if _, err := f.main(t, pub(f.joinerKey)).Hello(good, now); !errors.Is(err, ErrAttempts) {
		t.Fatalf("err = %v", err)
	}
}

func TestAttackAttemptsCountFailedCommits(t *testing.T) {
	f := newFixture(t, Config{MaxAttempts: 2})
	var other [NonceSize]byte
	rv, _ := encodeNonce(typeReveal, other)
	for range 2 {
		m := f.main(t, pub(f.joinerKey))
		_, hello := f.joiner(t)
		if _, err := m.Hello(hello, now); err != nil {
			t.Fatal(err)
		}
		if _, err := m.Reveal(rv, now); !errors.Is(err, ErrCommit) {
			t.Fatalf("err = %v", err)
		}
	}
	_, good := f.joiner(t)
	if _, err := f.main(t, pub(f.joinerKey)).Hello(good, now); !errors.Is(err, ErrAttempts) {
		t.Fatalf("attempts must be capped: %v", err)
	}
}

func TestAttackParallelSessions(t *testing.T) {
	f := newFixture(t, Config{})
	a := f.handshake(t)
	thief := key("thief")
	_, hello, err := NewJoinerSession(f.token, pub(f.mainKey), pub(thief), "Basement box", reader("t", NonceSize), now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.main(t, pub(thief)).Hello(hello, now); !errors.Is(err, ErrBusy) {
		t.Fatalf("second session on one token: %v", err)
	}
	if _, err := a.m.Reject(ReasonDeclined); err != nil {
		t.Fatal(err)
	}
	b := f.main(t, pub(thief))
	if _, err := b.Hello(hello, now); err != nil {
		t.Fatalf("after reject: %v", err)
	}
	b.Close()
	if _, err := b.Reveal(nil, now); !errors.Is(err, ErrOrder) {
		t.Fatalf("closed session went on: %v", err)
	}
	c := f.handshake(t)
	if _, err := c.m.Accept(1, "Main", now); err != nil {
		t.Fatalf("after close: %v", err)
	}
}

func TestAttackZeroSession(t *testing.T) {
	var m MainSession
	f := newFixture(t, Config{})
	_, hello := f.joiner(t)
	if _, err := m.Hello(hello, now); !errors.Is(err, ErrOrder) {
		t.Fatalf("zero main session: %v", err)
	}
	m.Close()
	var j JoinerSession
	if _, err := j.Challenge(nil); !errors.Is(err, ErrOrder) {
		t.Fatalf("zero joiner session: %v", err)
	}
}

func TestAttackWeakKeys(t *testing.T) {
	f := newFixture(t, Config{})
	weak := []ed25519.PublicKey{
		make(ed25519.PublicKey, ed25519.PublicKeySize),
		append(ed25519.PublicKey{1}, make([]byte, 31)...),
		append(ed25519.PublicKey{0xed}, append(bytes.Repeat([]byte{0xff}, 30), 0x7f)...),
	}
	for i, w := range weak {
		tok := f.token
		tok.Main = w
		if _, err := EncodeToken(tok); !errors.Is(err, ErrKey) {
			t.Fatalf("%d: weak main key encoded: %v", i, err)
		}
		good, _ := f.token.binary()
		body := append([]byte{TokenVersion}, w...)
		body = append(body, good[1+32:len(good)-checkSize]...)
		body = append(body, tokenCheck(body)...)
		if _, err := ParseToken(TokenPrefix + strings.ToLower(tokenEncoding.EncodeToString(body))); !errors.Is(err, ErrToken) {
			t.Fatalf("%d: weak main key parsed: %v", i, err)
		}
		if _, err := NewMainSession(f.reg, f.mainKey, w, reader("n", NonceSize)); !errors.Is(err, ErrKey) {
			t.Fatalf("%d: main session with weak joiner: %v", i, err)
		}
		if _, _, err := NewJoinerSession(f.token, pub(f.mainKey), w, "x", reader("n", NonceSize), now); !errors.Is(err, ErrKey) {
			t.Fatalf("%d: joiner session with weak key: %v", i, err)
		}
	}
}

func TestAttackTokenTextCapOnEveryPath(t *testing.T) {
	f := newFixture(t, Config{})
	relay := "https://" + strings.Repeat("a", 230) + ".example"
	tok := f.token
	tok.Hints = []Hint{{Relay: relay}, {Relay: relay}}
	if _, err := EncodeToken(tok); !errors.Is(err, ErrToken) {
		t.Fatalf("encode: %v", err)
	}
	if err := NewRegistry(Config{}).Add(tok, now); !errors.Is(err, ErrToken) {
		t.Fatalf("add: %v", err)
	}
	if _, _, err := NewJoinerSession(tok, pub(f.mainKey), pub(f.joinerKey), "x", reader("n", NonceSize), now); !errors.Is(err, ErrToken) {
		t.Fatalf("joiner: %v", err)
	}
}

func TestAttackProofReplayedForAnotherJoiner(t *testing.T) {
	f := newFixture(t, Config{})
	_, hello := f.joiner(t)
	if _, err := f.main(t, pub(key("attacker"))).Hello(hello, now); !errors.Is(err, ErrProof) {
		t.Fatalf("err = %v", err)
	}
}

func TestAttackProofForAnotherMain(t *testing.T) {
	f := newFixture(t, Config{})
	other := key("other main")
	tok := f.token
	tok.Main = pub(other)
	reg := NewRegistry(Config{})
	if err := reg.Add(tok, now); err != nil {
		t.Fatal(err)
	}
	_, hello := f.joiner(t)
	m, err := NewMainSession(reg, other, pub(f.joinerKey), reader("m", NonceSize))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Hello(hello, now); !errors.Is(err, ErrProof) {
		t.Fatalf("err = %v", err)
	}
	m2, _ := NewMainSession(f.reg, other, pub(f.joinerKey), reader("m", NonceSize))
	if _, err := m2.Hello(hello, now); !errors.Is(err, ErrUnknownToken) {
		t.Fatalf("token issued by another main: %v", err)
	}
}

func TestAttackCommitMismatch(t *testing.T) {
	f := newFixture(t, Config{})
	m := f.main(t, pub(f.joinerKey))
	_, hello := f.joiner(t)
	if _, err := m.Hello(hello, now); err != nil {
		t.Fatal(err)
	}
	var other [NonceSize]byte
	other[0] = 1
	rv, _ := encodeNonce(typeReveal, other)
	if _, err := m.Reveal(rv, now); !errors.Is(err, ErrCommit) {
		t.Fatalf("err = %v", err)
	}
	if _, err := m.Accept(1, "Main", now); !errors.Is(err, ErrOrder) {
		t.Fatalf("a failed session must stay failed: %v", err)
	}
}

func TestAttackOutOfOrder(t *testing.T) {
	f := newFixture(t, Config{})
	r := f.handshake(t)

	m := f.main(t, pub(f.joinerKey))
	if _, err := m.Reveal(r.reveal, now); !errors.Is(err, ErrOrder) {
		t.Fatalf("reveal first: %v", err)
	}
	m = f.main(t, pub(f.joinerKey))
	if _, err := m.Hello(r.challenge, now); !errors.Is(err, ErrOrder) {
		t.Fatalf("challenge to main: %v", err)
	}
	m = f.main(t, pub(f.joinerKey))
	if _, err := m.Accept(1, "Main", now); !errors.Is(err, ErrOrder) {
		t.Fatalf("accept before hello: %v", err)
	}
	if _, err := m.Reject(ReasonDeclined); !errors.Is(err, ErrOrder) {
		t.Fatalf("reject before hello: %v", err)
	}

	if _, err := r.m.Hello(r.hello, now); !errors.Is(err, ErrOrder) {
		t.Fatalf("repeated hello: %v", err)
	}
	if _, err := r.m.Reveal(r.reveal, now); !errors.Is(err, ErrOrder) {
		t.Fatalf("late reveal: %v", err)
	}
	if _, err := r.j.Challenge(r.challenge); !errors.Is(err, ErrOrder) {
		t.Fatalf("repeated challenge: %v", err)
	}

	f = newFixture(t, Config{})
	r = f.handshake(t)
	acc, err := r.m.Accept(1, "Main", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.m.Accept(1, "Main", now); !errors.Is(err, ErrOrder) {
		t.Fatalf("second accept: %v", err)
	}
	if _, err := r.m.Reject(ReasonDeclined); !errors.Is(err, ErrOrder) {
		t.Fatalf("reject after accept: %v", err)
	}
	if _, err := r.j.Result(acc); err != nil {
		t.Fatal(err)
	}
	if _, err := r.j.Result(acc); !errors.Is(err, ErrOrder) {
		t.Fatalf("repeated accept: %v", err)
	}

	f = newFixture(t, Config{})
	j, _ := f.joiner(t)
	if _, err := j.Result(acc); !errors.Is(err, ErrOrder) {
		t.Fatalf("accept before challenge: %v", err)
	}
	j, _ = f.joiner(t)
	if _, err := j.Challenge(acc); !errors.Is(err, ErrOrder) {
		t.Fatalf("accept instead of challenge: %v", err)
	}
	j, _ = f.joiner(t)
	if _, err := j.Challenge(r.reveal); !errors.Is(err, ErrOrder) {
		t.Fatalf("reveal to joiner: %v", err)
	}
}

func TestAttackOversized(t *testing.T) {
	big := make([]byte, MaxMessage+1)
	if _, err := EncodeFrame(big); !errors.Is(err, ErrFrame) {
		t.Fatalf("encode big: %v", err)
	}
	if _, err := EncodeFrame(nil); !errors.Is(err, ErrFrame) {
		t.Fatalf("encode empty: %v", err)
	}
	for _, h := range [][]byte{{0, 1, 0, 1}, {0xff, 0xff, 0xff, 0xff}, {0, 0, 0, 0}, {0, 0, 1}} {
		if _, err := FrameSize(h); !errors.Is(err, ErrFrame) {
			t.Fatalf("header %x: %v", h, err)
		}
		if len(h) == HeaderSize {
			if _, _, err := DecodeFrame(append(h, big...)); !errors.Is(err, ErrFrame) {
				t.Fatalf("decode %x: %v", h, err)
			}
		}
	}
	if n, err := FrameSize([]byte{0, 1, 0, 0}); err != nil || n != MaxMessage {
		t.Fatal("exactly the cap is allowed")
	}

	f := newFixture(t, Config{})
	m := f.main(t, pub(f.joinerKey))
	if _, err := m.Hello(big, now); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("big message: %v", err)
	}
	long := strings.Repeat("A", 44)
	fields := []string{
		`{"commit":"` + long + `","name":"x","proof":"AA","token":"AA","type":"hello","v":1}`,
		`{"nonce":"` + strings.Repeat("A", 45) + `","type":"reveal","v":1}`,
		`{"nonce":"` + strings.Repeat("A", 42) + `","type":"reveal","v":1}`,
		`{"nonce":"` + strings.Repeat("A", 70000) + `","type":"reveal","v":1}`,
	}
	for _, s := range fields {
		m := f.main(t, pub(f.joinerKey))
		_, err := m.Hello([]byte(s), now)
		if err == nil {
			t.Fatalf("accepted oversized field")
		}
	}
	m = f.main(t, pub(f.joinerKey))
	_, hello := f.joiner(t)
	if _, err := m.Hello(hello, now); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Reveal([]byte(fields[1]), now); !errors.Is(err, ErrMessage) {
		t.Fatalf("long nonce: %v", err)
	}
}

func hostileNames() map[string]string {
	return map[string]string{
		"empty":          "",
		"rlo":            "evil\u202Egpj.exe",
		"lri":            "a\u2066b",
		"pdi":            "a\u2069",
		"lrm":            "a\u200Eb",
		"alm":            "a\u061Cb",
		"nul":            "a\x00b",
		"newline":        "a\nb",
		"escape":         "a\x1b[31mb",
		"c1":             "a\u0085b",
		"del":            "a\x7fb",
		"line separator": "a\u2028b",
		"bom":            "\uFEFFa",
		"leading space":  " a",
		"trailing space": "a ",
		"giant":          strings.Repeat("a", 1<<16),
		"just over":      strings.Repeat("é", 33),
		"invalid utf8":   "a\xffb",
		"zero width":     "\u200B",
		"word joiner":    "a\u2060b",
		"soft hyphen":    "\u00AD",
		"mongolian vs":   "a\u180Eb",
		"tags":           "a\U000E0041\U000E0042",
		"hangul filler":  "\u3164",
		"choseong fill":  "\u115F",
		"lone selector":  "\uFE0F",
		"leading mark":   "\u0301a",
		"braille blank":  "\u2800",
		"only zwj":       "\u200D",
		"open tag":       "\U0001F3F4\U000E0067\U000E0062",
	}
}

func TestAttackHostileNames(t *testing.T) {
	for name, s := range hostileNames() {
		if err := CheckName(s); !errors.Is(err, ErrName) {
			t.Fatalf("%s: CheckName = %v", name, err)
		}
	}
	for _, ok := range []string{"a", "Living room", "Büro ✓", "\u5BB6\u306E\u30B5\u30FC\u30D0\u30FC", "\U0001F469\u200D\U0001F4BB desk", "\U0001F3F4\U000E0067\U000E0062\U000E0073\U000E0063\U000E0074\U000E007F", "\u2764\uFE0F", strings.Repeat("a", MaxName)} {
		if err := CheckName(ok); err != nil {
			t.Fatalf("%q refused", ok)
		}
	}

	f := newFixture(t, Config{})
	for name, s := range hostileNames() {
		t.Run(name, func(t *testing.T) {
			if _, _, err := NewJoinerSession(f.token, pub(f.mainKey), pub(f.joinerKey), s, reader("n", NonceSize), now); !errors.Is(err, ErrName) {
				t.Fatalf("joiner: %v", err)
			}
			raw, err := encodeHello(hello{TokenID: f.token.ID(), Name: s})
			if err == nil {
				if _, err := f.main(t, pub(f.joinerKey)).Hello(raw, now); err == nil {
					t.Fatal("main accepted a hostile joiner name")
				}
			}
			r := newFixture(t, Config{}).handshake(t)
			if _, err := r.m.Accept(1, s, now); !errors.Is(err, ErrName) {
				t.Fatalf("accept: %v", err)
			}
			body := acceptBody{V: Version, Type: typeAccept, Epoch: 1, Name: s}
			if acc, err := encodeAccept(body, make([]byte, ed25519.SignatureSize)); err == nil {
				if _, err := r.j.Result(acc); err == nil {
					t.Fatal("joiner accepted a hostile main name")
				}
			}
		})
	}
	if f.reg.Live(now) != 1 {
		t.Fatal("hostile hellos must not use up the token")
	}
}

func TestAttackMalformedJSON(t *testing.T) {
	n := strings.Repeat("A", 43)
	cases := []struct {
		name, raw string
		want      error
	}{
		{"duplicate key", `{"nonce":"` + n + `","nonce":"` + n + `","type":"reveal","v":1}`, ErrMessage},
		{"duplicate type", `{"nonce":"` + n + `","type":"hello","type":"reveal","v":1}`, ErrMessage},
		{"unsorted", `{"type":"reveal","nonce":"` + n + `","v":1}`, ErrMessage},
		{"whitespace", `{"nonce":"` + n + `", "type":"reveal","v":1}`, ErrMessage},
		{"trailing", `{"nonce":"` + n + `","type":"reveal","v":1}{}`, ErrMessage},
		{"trailing newline", `{"nonce":"` + n + `","type":"reveal","v":1}` + "\n", ErrMessage},
		{"unknown field", `{"extra":1,"nonce":"` + n + `","type":"reveal","v":1}`, ErrMessage},
		{"missing field", `{"type":"reveal","v":1}`, ErrMessage},
		{"case folded key", `{"Nonce":"` + n + `","type":"reveal","v":1}`, ErrMessage},
		{"case folded type key", `{"Type":"reveal","nonce":"` + n + `","v":1}`, ErrMessage},
		{"escaped string", `{"nonce":"\u0041` + n[1:] + `","type":"reveal","v":1}`, ErrMessage},
		{"null nonce", `{"nonce":null,"type":"reveal","v":1}`, ErrMessage},
		{"number nonce", `{"nonce":1,"type":"reveal","v":1}`, ErrMessage},
		{"padded nonce", `{"nonce":"` + n + `=","type":"reveal","v":1}`, ErrMessage},
		{"std base64", `{"nonce":"` + n[:42] + `+","type":"reveal","v":1}`, ErrMessage},
		{"float version", `{"nonce":"` + n + `","type":"reveal","v":1.0}`, ErrMessage},
		{"string version", `{"nonce":"` + n + `","type":"reveal","v":"1"}`, ErrVersion},
		{"version 2", `{"nonce":"` + n + `","type":"reveal","v":2}`, ErrVersion},
		{"no version", `{"nonce":"` + n + `","type":"reveal"}`, ErrMessage},
		{"no type", `{"nonce":"` + n + `","v":1}`, ErrMessage},
		{"numeric type", `{"nonce":"` + n + `","type":1,"v":1}`, ErrMessage},
		{"unknown type", `{"nonce":"` + n + `","type":"welcome","v":1}`, ErrType},
		{"array", `[1]`, ErrMessage},
		{"empty", ``, ErrMessage},
		{"null", `null`, ErrMessage},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, Config{})
			m := f.main(t, pub(f.joinerKey))
			_, hello := f.joiner(t)
			if _, err := m.Hello(hello, now); err != nil {
				t.Fatal(err)
			}
			if _, err := m.Reveal([]byte(c.raw), now); !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
		})
	}
}

func TestAttackForgedAccept(t *testing.T) {
	forge := func(t *testing.T, f *fixture, signer ed25519.PrivateKey, sas SAS, epoch, signedEpoch int64) []byte {
		t.Helper()
		body := acceptBody{V: Version, Type: typeAccept, Epoch: signedEpoch, Name: "Main"}
		msg, err := acceptSigned(body, pub(f.mainKey), pub(f.joinerKey), sas)
		if err != nil {
			t.Fatal(err)
		}
		sig := ed25519.Sign(signer, id.Framed(sign.ContextJoinAccept, msg))
		body.Epoch = epoch
		out, err := encodeAccept(body, sig)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	cases := []struct {
		name string
		make func(t *testing.T, r run, f *fixture) []byte
	}{
		{"another key", func(t *testing.T, r run, f *fixture) []byte {
			return forge(t, f, key("attacker"), r.mainSAS, 1, 1)
		}},
		{"joiner's own key", func(t *testing.T, r run, f *fixture) []byte {
			return forge(t, f, f.joinerKey, r.mainSAS, 1, 1)
		}},
		{"another SAS", func(t *testing.T, r run, f *fixture) []byte {
			s := r.mainSAS
			s[7] ^= 1
			return forge(t, f, f.mainKey, s, 1, 1)
		}},
		{"another epoch", func(t *testing.T, r run, f *fixture) []byte {
			return forge(t, f, f.mainKey, r.mainSAS, 2, 1)
		}},
		{"another context", func(t *testing.T, r run, f *fixture) []byte {
			body := acceptBody{V: Version, Type: typeAccept, Epoch: 1, Name: "Main"}
			msg, _ := acceptSigned(body, pub(f.mainKey), pub(f.joinerKey), r.mainSAS)
			sig, err := sign.Sign(f.mainKey, sign.ContextBundle, msg)
			if err != nil {
				t.Fatal(err)
			}
			out, _ := encodeAccept(body, sig)
			return out
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, Config{})
			r := f.handshake(t)
			if _, err := r.j.Result(c.make(t, r, f)); !errors.Is(err, ErrSignature) {
				t.Fatalf("err = %v", err)
			}
		})
	}

	t.Run("accept for another joiner", func(t *testing.T) {
		f := newFixture(t, Config{})
		r := f.handshake(t)
		acc, err := r.m.Accept(1, "Main", now)
		if err != nil {
			t.Fatal(err)
		}
		g := newFixture(t, Config{})
		g.joinerKey = key("second joiner")
		r2 := g.handshake(t)
		if _, err := r2.j.Result(acc); !errors.Is(err, ErrSignature) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestAttackReusedToken(t *testing.T) {
	f := newFixture(t, Config{})
	a := f.handshake(t)
	if _, err := a.m.Accept(1, "Main", now); err != nil {
		t.Fatal(err)
	}
	if _, err := a.m.Accept(1, "Main", now); !errors.Is(err, ErrOrder) {
		t.Fatalf("second accept: %v", err)
	}
	_, hello := f.joiner(t)
	if _, err := f.main(t, pub(f.joinerKey)).Hello(hello, now); !errors.Is(err, ErrUsed) {
		t.Fatalf("hello after accept: %v", err)
	}
	if err := f.reg.Add(f.token, now); !errors.Is(err, ErrToken) {
		t.Fatalf("re-adding a used token: %v", err)
	}
}

func TestAttackRevokedToken(t *testing.T) {
	f := newFixture(t, Config{})
	r := f.handshake(t)
	f.reg.Revoke(f.token.ID())
	if _, err := r.m.Accept(1, "Main", now); !errors.Is(err, ErrUnknownToken) {
		t.Fatalf("accept after revoke: %v", err)
	}
	if err := f.reg.Add(f.token, now); !errors.Is(err, ErrToken) {
		t.Fatalf("re-adding a revoked token: %v", err)
	}
	_, hello := f.joiner(t)
	if _, err := f.main(t, pub(f.joinerKey)).Hello(hello, now); !errors.Is(err, ErrUnknownToken) {
		t.Fatalf("hello after revoke: %v", err)
	}

	g := newFixture(t, Config{})
	r = g.handshake(t)
	if _, err := r.m.Accept(1, "Main", now); err != nil {
		t.Fatal(err)
	}
	g.reg.Revoke(g.token.ID())
	if err := g.reg.Add(g.token, now); !errors.Is(err, ErrToken) {
		t.Fatalf("re-adding a used then revoked token: %v", err)
	}
	if err := g.reg.Add(g.token, g.token.ExpiresAt().Add(-time.Second)); !errors.Is(err, ErrToken) {
		t.Fatalf("re-adding before expiry: %v", err)
	}
}

func TestAttackKeys(t *testing.T) {
	f := newFixture(t, Config{})
	if _, err := NewMainSession(f.reg, f.mainKey, pub(f.mainKey), reader("n", NonceSize)); !errors.Is(err, ErrKey) {
		t.Fatalf("self join: %v", err)
	}
	if _, err := NewMainSession(f.reg, f.mainKey, pub(f.joinerKey)[:31], reader("n", NonceSize)); !errors.Is(err, ErrKey) {
		t.Fatalf("short joiner key: %v", err)
	}
	if _, err := NewMainSession(f.reg, f.mainKey, pub(f.joinerKey), nil); !errors.Is(err, ErrRandom) {
		t.Fatalf("nil random: %v", err)
	}
	if _, _, err := NewJoinerSession(f.token, pub(f.mainKey), pub(f.mainKey), "x", reader("n", NonceSize), now); !errors.Is(err, ErrKey) {
		t.Fatalf("joiner with main key: %v", err)
	}
	if _, _, err := NewJoinerSession(f.token, pub(f.mainKey), pub(f.joinerKey), "x", reader("n", 4), now); !errors.Is(err, ErrRandom) {
		t.Fatalf("short random: %v", err)
	}
	m, _ := NewMainSession(f.reg, f.mainKey, pub(f.joinerKey), reader("n", 4))
	_, hello := f.joiner(t)
	if _, err := m.Hello(hello, now); !errors.Is(err, ErrRandom) {
		t.Fatalf("main short random: %v", err)
	}
	r := newFixture(t, Config{}).handshake(t)
	if _, err := r.m.Accept(0, "Main", now); !errors.Is(err, ErrEpoch) {
		t.Fatalf("epoch 0: %v", err)
	}
	if _, err := r.m.Accept(MaxEpoch+1, "Main", now); !errors.Is(err, ErrEpoch) {
		t.Fatalf("epoch too big: %v", err)
	}
	if _, err := r.m.Reject("nope"); !errors.Is(err, ErrReason) {
		t.Fatalf("unknown reason: %v", err)
	}
	if _, err := r.m.Accept(1, "Main", now); err != nil {
		t.Fatalf("bad owner input must not end the session: %v", err)
	}
}

func TestAttackRejectReasons(t *testing.T) {
	f := newFixture(t, Config{})
	r := f.handshake(t)
	bad := `{"reason":"pwned","type":"reject","v":1}`
	if _, err := r.j.Result([]byte(bad)); !errors.Is(err, ErrReason) {
		t.Fatalf("err = %v", err)
	}
	for _, reason := range Reasons() {
		raw, err := EncodeReject(reason)
		if err != nil {
			t.Fatal(err)
		}
		j, _ := f.joiner(t)
		var re *RejectError
		if _, err := j.Challenge(raw); !errors.As(err, &re) || re.Reason != reason {
			t.Fatalf("%s: %v", reason, err)
		}
	}
}
