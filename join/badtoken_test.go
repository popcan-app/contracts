package join

import (
	"crypto/ed25519"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
)

type badToken struct {
	Name  string `json:"name"`
	Token string `json:"token"`
	Error string `json:"error"`
}

type rawToken struct {
	version byte
	main    []byte
	secret  []byte
	expires uint64
	count   int
	hints   []byte
	extra   []byte
	check   func([]byte) []byte
}

func goodRaw() rawToken {
	main := ed25519.NewKeyFromSeed(fill("bad token main", 32))
	return rawToken{
		version: TokenVersion,
		main:    pub(main),
		secret:  fill("bad token secret", SecretSize),
		expires: uint64(now.Unix() + 600),
	}
}

func (r rawToken) text() string {
	out := []byte{r.version}
	out = append(out, r.main...)
	out = append(out, r.secret...)
	out = binary.BigEndian.AppendUint64(out, r.expires)
	out = append(out, byte(r.count))
	out = append(out, r.hints...)
	out = append(out, r.extra...)
	check := tokenCheck(out)
	if r.check != nil {
		check = r.check(check)
	}
	out = append(out, check...)
	return TokenPrefix + strings.ToLower(tokenEncoding.EncodeToString(out))
}

func hintAddr4(a [4]byte, port uint16) []byte {
	return binary.BigEndian.AppendUint16(append([]byte{hintIPv4}, a[:]...), port)
}

func hintAddr6(a [16]byte, port uint16) []byte {
	return binary.BigEndian.AppendUint16(append([]byte{hintIPv6}, a[:]...), port)
}

func hintURL(s string) []byte { return append([]byte{hintRelay, byte(len(s))}, s...) }

func badTokens(t testing.TB) []badToken {
	t.Helper()
	with := func(f func(*rawToken)) string {
		r := goodRaw()
		f(&r)
		return r.text()
	}
	good := goodRaw().text()
	if _, err := ParseToken(good); err != nil {
		t.Fatalf("base of the bad tokens does not parse: %v", err)
	}
	loop6 := [16]byte{15: 1}
	mapped := [16]byte{10: 0xff, 11: 0xff, 12: 192, 13: 0, 14: 2, 15: 10}
	nonCanonical := make([]byte, 32)
	nonCanonical[0] = 0xee
	for i := 1; i < 31; i++ {
		nonCanonical[i] = 0xff
	}
	nonCanonical[31] = 0x7f
	one := func(h []byte) func(*rawToken) { return func(r *rawToken) { r.count, r.hints = 1, h } }
	cases := []struct{ name, text string }{
		{"bad check", with(func(r *rawToken) { r.check = func(c []byte) []byte { c[3] ^= 1; return c } })},
		{"uppercase", TokenPrefix + strings.ToUpper(strings.TrimPrefix(good, TokenPrefix))},
		{"uppercase prefix", strings.ToUpper(TokenPrefix) + strings.TrimPrefix(good, TokenPrefix)},
		{"trailing bytes", with(func(r *rawToken) { r.extra = []byte{0} })},
		{"trailing text", good + "a"},
		{"padding", good + "===="},
		{"truncated", good[:len(good)-2]},
		{"wrong version", with(func(r *rawToken) { r.version = 2 })},
		{"small-order key", with(func(r *rawToken) { r.main = append([]byte{1}, make([]byte, 31)...) })},
		{"zero key", with(func(r *rawToken) { r.main = make([]byte, 32) })},
		{"non-canonical key", with(func(r *rawToken) { r.main = nonCanonical })},
		{"zero expiry", with(func(r *rawToken) { r.expires = 0 })},
		{"expiry beyond year 9999", with(func(r *rawToken) { r.expires = MaxExpires + 1 })},
		{"five hints", with(func(r *rawToken) {
			r.count = 5
			for i := range 5 {
				r.hints = append(r.hints, hintAddr4([4]byte{192, 0, 2, byte(i + 1)}, 7842)...)
			}
		})},
		{"hint count above hints", with(func(r *rawToken) { r.count = 1 })},
		{"hint kind 0", with(one(append([]byte{0}, make([]byte, 6)...)))},
		{"hint kind 4", with(one(append([]byte{4}, make([]byte, 6)...)))},
		{"loopback IPv4 hint", with(one(hintAddr4([4]byte{127, 0, 0, 1}, 7842)))},
		{"loopback IPv6 hint", with(one(hintAddr6(loop6, 7842)))},
		{"IPv4-mapped IPv6 hint", with(one(hintAddr6(mapped, 7842)))},
		{"unspecified hint", with(one(hintAddr4([4]byte{}, 7842)))},
		{"broadcast hint", with(one(hintAddr4([4]byte{255, 255, 255, 255}, 7842)))},
		{"multicast hint", with(one(hintAddr4([4]byte{224, 0, 0, 1}, 7842)))},
		{"port 0 hint", with(one(hintAddr4([4]byte{192, 0, 2, 1}, 0)))},
		{"http relay hint", with(one(hintURL("http://relay.example.net")))},
		{"relay hint with query", with(one(hintURL("https://relay.example.net/?a=1")))},
		{"relay hint with dot segment", with(one(hintURL("https://relay.example.net/a/../b")))},
		{"relay hint length beyond data", with(one([]byte{hintRelay, 40, 'h'}))},
		{"over-long text", TokenPrefix + strings.Repeat("a", MaxTokenText-len(TokenPrefix)+1)},
		{"empty body", TokenPrefix},
		{"wrong prefix", "popcan-joim:" + strings.TrimPrefix(good, TokenPrefix)},
	}
	out := make([]badToken, 0, len(cases))
	for _, c := range cases {
		out = append(out, badToken{Name: c.name, Token: c.text, Error: "ErrToken"})
	}
	return out
}

func checkBadToken(t *testing.T, b badToken) {
	if b.Error != "ErrToken" {
		t.Fatalf("unknown error name %q", b.Error)
	}
	if _, err := ParseToken(b.Token); !errors.Is(err, ErrToken) {
		t.Fatalf("got %v, want ErrToken", err)
	}
}

func TestBadTokensFailForOneReason(t *testing.T) {
	for _, b := range badTokens(t) {
		t.Run(b.Name, func(t *testing.T) { checkBadToken(t, b) })
	}
}
