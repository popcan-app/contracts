package dns

import (
	"crypto/ed25519"
	"encoding/binary"
	"io"
	"net/netip"
	"net/url"
	"strconv"

	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/sign"
)

const (
	PathProbe       = "/.well-known/popcan/dns"
	ContextDNSProbe = sign.ContextDNSProbe

	NonceSize     = 32
	EdgeIDSize    = 32
	ProbePort     = 443
	MaxProbeReply = 4 << 10
	MaxProbeQuery = 512
	ProbeMsgSize  = 1 + MaxChosenLen + NonceSize + EdgeIDSize + 1 + 16 + 2

	familyV4 = 4
	familyV6 = 6
)

type Probe struct {
	Name  string
	Nonce [NonceSize]byte
	Edge  [EdgeIDSize]byte
	Addr  netip.Addr
	Port  uint16
}

type ProbeReply struct {
	Sig string `json:"sig"`
	V   int    `json:"v"`
}

func NewNonce(r io.Reader) ([NonceSize]byte, error) {
	var n [NonceSize]byte
	if r == nil {
		return n, ErrInvalid
	}
	if _, err := io.ReadFull(r, n[:]); err != nil {
		return [NonceSize]byte{}, ErrInvalid
	}
	return n, nil
}

func EncodeNonce(n [NonceSize]byte) string { return b64.EncodeToString(n[:]) }

func ParseNonce(s string) ([NonceSize]byte, error) {
	raw, err := decodeB64(s, NonceSize)
	if err != nil {
		return [NonceSize]byte{}, err
	}
	return [NonceSize]byte(raw), nil
}

func (p Probe) Family() int {
	if p.Addr.Is4() {
		return familyV4
	}
	return familyV6
}

func (p Probe) check() error {
	if err := CheckName(p.Name); err != nil {
		return err
	}
	if !Public(p.Addr) {
		return ErrAddress
	}
	if p.Port != ProbePort {
		return ErrInvalid
	}
	return nil
}

func ProbeMessage(p Probe) ([]byte, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	msg := make([]byte, 0, ProbeMsgSize)
	msg = append(msg, byte(len(p.Name)))
	msg = append(msg, p.Name...)
	msg = append(msg, make([]byte, MaxChosenLen-len(p.Name))...)
	msg = append(msg, p.Nonce[:]...)
	msg = append(msg, p.Edge[:]...)
	msg = append(msg, byte(p.Family()))
	a16 := p.Addr.As16()
	msg = append(msg, a16[:]...)
	return binary.BigEndian.AppendUint16(msg, p.Port), nil
}

func ParseProbeMessage(msg []byte) (Probe, error) {
	if len(msg) != ProbeMsgSize {
		return Probe{}, ErrMalformed
	}
	n := int(msg[0])
	if n > MaxChosenLen {
		return Probe{}, ErrMalformed
	}
	for _, c := range msg[1+n : 1+MaxChosenLen] {
		if c != 0 {
			return Probe{}, ErrMalformed
		}
	}
	var p Probe
	p.Name = string(msg[1 : 1+n])
	rest := msg[1+MaxChosenLen:]
	p.Nonce = [NonceSize]byte(rest[:NonceSize])
	rest = rest[NonceSize:]
	p.Edge = [EdgeIDSize]byte(rest[:EdgeIDSize])
	rest = rest[EdgeIDSize:]
	family := rest[0]
	addr := netip.AddrFrom16([16]byte(rest[1:17]))
	p.Port = binary.BigEndian.Uint16(rest[17:])
	switch {
	case family == familyV4 && addr.Is4In6():
		p.Addr = addr.Unmap()
	case family == familyV6 && !addr.Is4In6():
		p.Addr = addr
	default:
		return Probe{}, ErrMalformed
	}
	if err := p.check(); err != nil {
		return Probe{}, err
	}
	return p, nil
}

func SignProbe(priv ed25519.PrivateKey, p Probe) ([]byte, error) {
	if _, err := publicOf(priv); err != nil {
		return nil, err
	}
	msg, err := ProbeMessage(p)
	if err != nil {
		return nil, err
	}
	sig := ed25519.Sign(priv, id.Framed(ContextDNSProbe, msg))
	return encode(ProbeReply{Sig: b64.EncodeToString(sig), V: Version})
}

func DecodeProbeReply(raw []byte) ([]byte, error) {
	var r ProbeReply
	if err := decodeCanonical(raw, MaxProbeReply, &r); err != nil {
		return nil, err
	}
	if r.V != Version {
		return nil, ErrVersion
	}
	sig, err := decodeB64(r.Sig, ed25519.SignatureSize)
	if err != nil {
		return nil, err
	}
	if err := sameEncoding(raw, r); err != nil {
		return nil, err
	}
	return sig, nil
}

func VerifyProbe(reply []byte, pub ed25519.PublicKey, p Probe) error {
	if id.WeakKey(pub) {
		return ErrKey
	}
	msg, err := ProbeMessage(p)
	if err != nil {
		return err
	}
	sig, err := DecodeProbeReply(reply)
	if err != nil {
		return err
	}
	if !ed25519.Verify(pub, id.Framed(ContextDNSProbe, msg), sig) {
		return ErrSignature
	}
	return nil
}

func EncodeProbeQuery(p Probe) (string, error) {
	if err := p.check(); err != nil {
		return "", err
	}
	v := url.Values{}
	v.Set("addr", p.Addr.String())
	v.Set("edge", b64.EncodeToString(p.Edge[:]))
	v.Set("nonce", EncodeNonce(p.Nonce))
	v.Set("port", strconv.Itoa(int(p.Port)))
	return v.Encode(), nil
}

func ParseProbeQuery(name, rawQuery string) (Probe, error) {
	if len(rawQuery) > MaxProbeQuery {
		return Probe{}, ErrTooLarge
	}
	v, err := url.ParseQuery(rawQuery)
	if err != nil || len(v) != 4 {
		return Probe{}, ErrMalformed
	}
	for _, k := range []string{"addr", "edge", "nonce", "port"} {
		if len(v[k]) != 1 {
			return Probe{}, ErrMalformed
		}
	}
	p := Probe{Name: name}
	if p.Addr, err = netip.ParseAddr(v.Get("addr")); err != nil {
		return Probe{}, ErrMalformed
	}
	edge, err := decodeB64(v.Get("edge"), EdgeIDSize)
	if err != nil {
		return Probe{}, err
	}
	p.Edge = [EdgeIDSize]byte(edge)
	if p.Nonce, err = ParseNonce(v.Get("nonce")); err != nil {
		return Probe{}, err
	}
	port, err := strconv.ParseUint(v.Get("port"), 10, 16)
	if err != nil {
		return Probe{}, ErrMalformed
	}
	p.Port = uint16(port)
	again, err := EncodeProbeQuery(p)
	if err != nil {
		return Probe{}, err
	}
	if again != rawQuery {
		return Probe{}, ErrMalformed
	}
	return p, nil
}
