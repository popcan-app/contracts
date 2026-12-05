package join

import (
	"bytes"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

func FuzzParseToken(f *testing.F) {
	fx := newFixture(f, Config{})
	text, _ := EncodeToken(fx.token)
	f.Add(text)
	f.Add(TokenPrefix)
	f.Add(TokenPrefix + "aaaaaaaa")
	f.Add("")
	f.Fuzz(func(t *testing.T, s string) {
		tok, err := ParseToken(s)
		if err != nil {
			return
		}
		again, err := EncodeToken(tok)
		if err != nil || again != s {
			t.Fatal("accepted token does not round-trip")
		}
	})
}

func FuzzDecodeFrame(f *testing.F) {
	fr, _ := EncodeFrame([]byte(`{"v":1}`))
	f.Add(fr)
	f.Add([]byte{0, 0, 0, 0})
	f.Add([]byte{0xff, 0xff, 0xff, 0xff, 1})
	f.Fuzz(func(t *testing.T, b []byte) {
		msg, rest, err := DecodeFrame(b)
		if err != nil {
			return
		}
		if len(msg) == 0 || len(msg) > MaxMessage || len(msg)+len(rest)+HeaderSize != len(b) {
			t.Fatal("frame bounds")
		}
		again, err := EncodeFrame(msg)
		if err != nil || !bytes.Equal(again, b[:len(b)-len(rest)]) {
			t.Fatal("frame does not round-trip")
		}
	})
}

func FuzzMainSession(f *testing.F) {
	fx := newFixture(f, Config{})
	r := fx.handshake(f)
	f.Add(r.hello, r.reveal)
	f.Add([]byte(`{"v":1}`), []byte(`{}`))
	f.Add(r.challenge, r.hello)
	f.Fuzz(func(t *testing.T, hello, reveal []byte) {
		fx := newFixture(t, Config{})
		m := fx.main(t, pub(fx.joinerKey))
		if _, err := m.Hello(hello, now); err != nil {
			if _, err := m.Reveal(reveal, now); !errors.Is(err, ErrOrder) {
				t.Fatal("failed session went on")
			}
			return
		}
		want, _ := decodeMessage(r.hello)
		wh, _ := want.hello()
		got, _ := decodeMessage(hello)
		gh, err := got.hello()
		if err != nil || gh.TokenID != wh.TokenID || gh.Commit != wh.Commit || gh.Proof != wh.Proof {
			t.Fatal("main accepted a hello without the token's proof")
		}
		if _, err := m.Reveal(reveal, now); err == nil && !bytes.Equal(reveal, r.reveal) {
			t.Fatal("main accepted a reveal that does not open the commit")
		}
	})
}

func FuzzJoinerSession(f *testing.F) {
	fx := newFixture(f, Config{})
	r := fx.handshake(f)
	acc, _ := r.m.Accept(3, "Main", now)
	rej, _ := EncodeReject(ReasonDeclined)
	f.Add(r.challenge, acc)
	f.Add(rej, rej)
	f.Add(r.challenge, rej)
	f.Add([]byte(`{"v":1}`), []byte(`[]`))
	f.Fuzz(func(t *testing.T, challenge, result []byte) {
		fx := newFixture(t, Config{})
		j, _ := fx.joiner(t)
		if _, err := j.Challenge(challenge); err != nil {
			if _, err := j.Result(result); !errors.Is(err, ErrOrder) {
				t.Fatal("failed session went on")
			}
			return
		}
		got, err := j.Result(result)
		if err == nil && (!bytes.Equal(challenge, r.challenge) || !bytes.Equal(result, acc) || got.Epoch != 3) {
			t.Fatal("joiner accepted a forged accept")
		}
	})
}

func FuzzMainReveal(f *testing.F) {
	fx := newFixture(f, Config{})
	r := fx.handshake(f)
	f.Add(r.reveal)
	f.Add(r.hello)
	f.Add([]byte(`{"nonce":"","type":"reveal","v":1}`))
	f.Fuzz(func(t *testing.T, reveal []byte) {
		fx := newFixture(t, Config{})
		m := fx.main(t, pub(fx.joinerKey))
		if _, err := m.Hello(r.hello, now); err != nil {
			t.Fatal(err)
		}
		sas, err := m.Reveal(reveal, now)
		if err != nil {
			if _, err := m.Accept(1, "Main", now); !errors.Is(err, ErrOrder) {
				t.Fatal("failed session went on")
			}
			return
		}
		if !bytes.Equal(reveal, r.reveal) || sas != r.mainSAS {
			t.Fatal("main accepted a reveal that does not open the commit")
		}
	})
}

func FuzzDecodeMessage(f *testing.F) {
	fx := newFixture(f, Config{})
	r := fx.handshake(f)
	acc, _ := r.m.Accept(3, "Main", now)
	rej, _ := EncodeReject(ReasonDeclined)
	for _, b := range [][]byte{r.hello, r.challenge, r.reveal, acc, rej, []byte(`{"v":1}`)} {
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		m, err := decodeMessage(b)
		if err != nil {
			return
		}
		var again []byte
		switch m.typ {
		case typeHello:
			h, err := m.hello()
			if err != nil {
				return
			}
			again, err = encodeHello(h)
			if err != nil {
				t.Fatal(err)
			}
		case typeChallenge, typeReveal:
			n, err := m.nonce()
			if err != nil {
				return
			}
			again, _ = encodeNonce(m.typ, n)
		case typeAccept:
			body, sig, err := m.accept()
			if err != nil {
				return
			}
			again, _ = encodeAccept(body, sig)
		case typeReject:
			var re *RejectError
			if !errors.As(m.reject(), &re) {
				return
			}
			again, _ = EncodeReject(re.Reason)
		default:
			return
		}
		if !bytes.Equal(again, b) {
			t.Fatalf("accepted message does not re-encode: %q -> %q", b, again)
		}
	})
}

func FuzzCheckName(f *testing.F) {
	for _, s := range hostileNames() {
		f.Add(s)
	}
	f.Add("Living room")
	f.Add("\U0001F3F4\U000E0067\U000E0062\U000E0073\U000E0063\U000E0074\U000E007F")
	f.Fuzz(func(t *testing.T, s string) {
		if CheckName(s) != nil {
			return
		}
		if !utf8.ValidString(s) || len(s) > MaxName || strings.TrimSpace(s) != s {
			t.Fatal("accepted a malformed name")
		}
		for _, r := range s {
			if unicode.IsControl(r) || (unicode.Is(unicode.Cf, r) && r != 0x200D && (r < 0xE0020 || r > 0xE007F)) {
				t.Fatalf("accepted %U", r)
			}
		}
	})
}

func FuzzEncodeToken(f *testing.F) {
	f.Add([]byte{1}, int64(1767226200), "https://relay.example.net", []byte{192, 0, 2, 10}, uint16(7842))
	f.Add([]byte{}, int64(1), "", make([]byte, 16), uint16(1))
	f.Fuzz(func(t *testing.T, secret []byte, expires int64, relay string, addr []byte, port uint16) {
		tok := Token{Main: pub(key("join test main")), Expires: expires}
		copy(tok.Secret[:], secret)
		if relay != "" {
			tok.Hints = append(tok.Hints, Hint{Relay: relay})
		}
		if a, ok := netip.AddrFromSlice(addr); ok {
			tok.Hints = append(tok.Hints, Hint{Addr: netip.AddrPortFrom(a, port)})
		}
		text, err := EncodeToken(tok)
		if err != nil {
			return
		}
		got, err := ParseToken(text)
		if err != nil {
			t.Fatalf("encoded token does not parse: %v", err)
		}
		if !bytes.Equal(got.Main, tok.Main) || got.Secret != tok.Secret || got.Expires != tok.Expires || !slices.Equal(got.Hints, tok.Hints) {
			t.Fatal("token fields do not round-trip")
		}
	})
}
