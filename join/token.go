package join

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/popcan-app/contracts/id"
)

const (
	TokenPrefix  = "popcan-join:"
	TokenVersion = 1
	MaxTokenText = 512
	MaxHints     = 4
	MaxRelayURL  = 255
	SecretSize   = 16
	MinTTL       = time.Minute
	MaxTTL       = time.Hour
	MaxExpires   = 253402300799

	hintRelay = 1
	hintIPv4  = 2
	hintIPv6  = 3

	checkSize        = 4
	tokenCheckDomain = "popcan-join-token-v1"
)

var tokenEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

type Hint struct {
	Relay string
	Addr  netip.AddrPort
}

type Token struct {
	Main    ed25519.PublicKey
	Secret  [SecretSize]byte
	Expires int64
	Hints   []Hint
}

type TokenID [8]byte

func (t TokenID) String() string { return hex.EncodeToString(t[:]) }

func (t Token) ID() TokenID { return tokenID(t.Secret) }

func (t Token) ExpiresAt() time.Time { return time.Unix(t.Expires, 0).UTC() }

func (t Token) String() string { return "join-token:" + t.ID().String() }

func (t Token) GoString() string { return t.String() }

func (t Token) LogValue() slog.Value { return slog.StringValue(t.ID().String()) }

func (t Token) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, t.String()) }

func (Token) MarshalJSON() ([]byte, error) { return nil, ErrSecret }

func (Token) MarshalText() ([]byte, error) { return nil, ErrSecret }

func tokenID(secret [SecretSize]byte) TokenID {
	sum := sha256.Sum256(secret[:])
	var out TokenID
	copy(out[:], sum[:8])
	return out
}

func NewToken(main ed25519.PublicKey, rand io.Reader, now time.Time, ttl time.Duration, hints []Hint) (Token, error) {
	if ttl < MinTTL || ttl > MaxTTL || ttl%time.Second != 0 {
		return Token{}, ErrTTL
	}
	t := Token{Main: bytes.Clone(main), Expires: now.Unix() + int64(ttl/time.Second), Hints: append([]Hint(nil), hints...)}
	if err := readRandom(rand, t.Secret[:]); err != nil {
		return Token{}, err
	}
	if _, err := EncodeToken(t); err != nil {
		return Token{}, err
	}
	return t, nil
}

func EncodeToken(t Token) (string, error) {
	raw, err := t.binary()
	if err != nil {
		return "", err
	}
	text := TokenPrefix + strings.ToLower(tokenEncoding.EncodeToString(raw))
	if len(text) > MaxTokenText {
		return "", ErrToken
	}
	return text, nil
}

func ParseToken(text string) (Token, error) {
	if len(text) > MaxTokenText {
		return Token{}, ErrToken
	}
	body, ok := strings.CutPrefix(text, TokenPrefix)
	if !ok || body == "" {
		return Token{}, ErrToken
	}
	for i := range len(body) {
		c := body[i]
		if (c < 'a' || c > 'z') && (c < '2' || c > '7') {
			return Token{}, ErrToken
		}
	}
	upper := strings.ToUpper(body)
	raw, err := tokenEncoding.DecodeString(upper)
	if err != nil || tokenEncoding.EncodeToString(raw) != upper {
		return Token{}, ErrToken
	}
	return parseBinary(raw)
}

func (t Token) binary() ([]byte, error) {
	if id.WeakKey(t.Main) {
		return nil, ErrKey
	}
	if t.Expires < 1 || t.Expires > MaxExpires {
		return nil, ErrToken
	}
	if len(t.Hints) > MaxHints {
		return nil, ErrHint
	}
	out := make([]byte, 0, 128)
	out = append(out, TokenVersion)
	out = append(out, t.Main...)
	out = append(out, t.Secret[:]...)
	out = binary.BigEndian.AppendUint64(out, uint64(t.Expires))
	out = append(out, byte(len(t.Hints)))
	for _, h := range t.Hints {
		var err error
		if out, err = appendHint(out, h); err != nil {
			return nil, err
		}
	}
	return append(out, tokenCheck(out)...), nil
}

func tokenCheck(b []byte) []byte {
	h := sha256.New()
	h.Write([]byte(tokenCheckDomain))
	h.Write(b)
	return h.Sum(nil)[:checkSize]
}

func appendHint(out []byte, h Hint) ([]byte, error) {
	switch {
	case h.Relay != "" && !h.Addr.IsValid():
		if !validRelay(h.Relay) {
			return nil, ErrHint
		}
		out = append(out, hintRelay, byte(len(h.Relay)))
		return append(out, h.Relay...), nil
	case h.Relay == "" && validAddr(h.Addr):
		a := h.Addr.Addr()
		if a.Is4() {
			b := a.As4()
			out = append(append(out, hintIPv4), b[:]...)
		} else {
			b := a.As16()
			out = append(append(out, hintIPv6), b[:]...)
		}
		return binary.BigEndian.AppendUint16(out, h.Addr.Port()), nil
	}
	return nil, ErrHint
}

func parseBinary(raw []byte) (Token, error) {
	const fixed = 1 + ed25519.PublicKeySize + SecretSize + 8 + 1
	if len(raw) < fixed+checkSize {
		return Token{}, ErrToken
	}
	body, check := raw[:len(raw)-checkSize], raw[len(raw)-checkSize:]
	if !bytes.Equal(tokenCheck(body), check) || body[0] != TokenVersion {
		return Token{}, ErrToken
	}
	var t Token
	p := body[1:]
	t.Main = bytes.Clone(p[:ed25519.PublicKeySize])
	if id.WeakKey(t.Main) {
		return Token{}, ErrToken
	}
	p = p[ed25519.PublicKeySize:]
	copy(t.Secret[:], p[:SecretSize])
	p = p[SecretSize:]
	exp := binary.BigEndian.Uint64(p[:8])
	if exp < 1 || exp > MaxExpires {
		return Token{}, ErrToken
	}
	t.Expires = int64(exp)
	n := int(p[8])
	p = p[9:]
	if n > MaxHints {
		return Token{}, ErrToken
	}
	for range n {
		h, rest, err := parseHint(p)
		if err != nil {
			return Token{}, err
		}
		t.Hints = append(t.Hints, h)
		p = rest
	}
	if len(p) != 0 {
		return Token{}, ErrToken
	}
	return t, nil
}

func parseHint(p []byte) (Hint, []byte, error) {
	if len(p) < 1 {
		return Hint{}, nil, ErrToken
	}
	kind, p := p[0], p[1:]
	switch kind {
	case hintRelay:
		if len(p) < 1 || len(p) < 1+int(p[0]) {
			return Hint{}, nil, ErrToken
		}
		s := string(p[1 : 1+int(p[0])])
		if !validRelay(s) {
			return Hint{}, nil, ErrToken
		}
		return Hint{Relay: s}, p[1+int(p[0]):], nil
	case hintIPv4, hintIPv6:
		size := 4
		if kind == hintIPv6 {
			size = 16
		}
		if len(p) < size+2 {
			return Hint{}, nil, ErrToken
		}
		var a netip.Addr
		if kind == hintIPv4 {
			a = netip.AddrFrom4([4]byte(p[:4]))
		} else {
			a = netip.AddrFrom16([16]byte(p[:16]))
		}
		ap := netip.AddrPortFrom(a, binary.BigEndian.Uint16(p[size:size+2]))
		if !validAddr(ap) {
			return Hint{}, nil, ErrToken
		}
		return Hint{Addr: ap}, p[size+2:], nil
	}
	return Hint{}, nil, ErrToken
}

func validRelay(s string) bool {
	if len(s) == 0 || len(s) > MaxRelayURL {
		return false
	}
	for i := range len(s) {
		if s[i] < 0x21 || s[i] > 0x7e {
			return false
		}
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	return u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Opaque == "" &&
		u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && u.String() == s &&
		validPort(u.Port()) && cleanPath(u.Path)
}

func validPort(p string) bool {
	if p == "" {
		return true
	}
	n, err := strconv.Atoi(p)
	return err == nil && p[0] != '0' && n >= 1 && n <= 65535
}

func cleanPath(p string) bool {
	if p == "" {
		return true
	}
	segs := strings.Split(p[1:], "/")
	for i, seg := range segs {
		if seg == "." || seg == ".." || (seg == "" && i != len(segs)-1) {
			return false
		}
	}
	return true
}

var broadcast4 = netip.AddrFrom4([4]byte{255, 255, 255, 255})

func validAddr(ap netip.AddrPort) bool {
	a := ap.Addr()
	return ap.IsValid() && ap.Port() != 0 && a.Zone() == "" && !a.IsUnspecified() && !a.Is4In6() &&
		!a.IsLoopback() && !a.IsMulticast() && a != broadcast4
}

func readRandom(r io.Reader, dst []byte) error {
	if r == nil {
		return ErrRandom
	}
	if _, err := io.ReadFull(r, dst); err != nil {
		return ErrRandom
	}
	return nil
}
