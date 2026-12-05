package join

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"slices"

	"github.com/popcan-app/contracts/bundle"
)

const (
	Version  = 1
	MaxEpoch = 1<<53 - 1

	typeHello     = "hello"
	typeChallenge = "challenge"
	typeReveal    = "reveal"
	typeAccept    = "accept"
	typeReject    = "reject"
)

type Reason string

const (
	ReasonDeclined Reason = "declined"
	ReasonExpired  Reason = "expired"
	ReasonInvalid  Reason = "invalid"
	ReasonBusy     Reason = "busy"
	ReasonTimeout  Reason = "timeout"
)

func Reasons() []Reason {
	return []Reason{ReasonDeclined, ReasonExpired, ReasonInvalid, ReasonBusy, ReasonTimeout}
}

func messageFields(typ string) []string {
	switch typ {
	case typeHello:
		return []string{"commit", "name", "proof", "token"}
	case typeChallenge, typeReveal:
		return []string{"nonce"}
	case typeAccept:
		return []string{"epoch", "name", "sig"}
	case typeReject:
		return []string{"reason"}
	}
	return nil
}

var b64 = base64.RawURLEncoding.Strict()

type hello struct {
	TokenID TokenID
	Commit  [32]byte
	Proof   [32]byte
	Name    string
}

type acceptBody struct {
	V     int    `json:"v"`
	Type  string `json:"type"`
	Epoch int64  `json:"epoch"`
	Name  string `json:"name"`
}

type message struct {
	typ    string
	fields map[string]json.RawMessage
}

func decodeMessage(raw []byte) (message, error) {
	if len(raw) > MaxMessage {
		return message{}, ErrTooLarge
	}
	if len(raw) == 0 || raw[0] != '{' {
		return message{}, ErrMessage
	}
	canon, err := bundle.Canonical(raw)
	if err != nil || !bytes.Equal(canon, raw) {
		return message{}, ErrMessage
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return message{}, ErrMessage
	}
	v, ok := m["v"]
	if !ok {
		return message{}, ErrMessage
	}
	if string(v) != "1" {
		return message{}, ErrVersion
	}
	msg := message{fields: m}
	if msg.typ, err = msg.str("type"); err != nil {
		return message{}, err
	}
	want := messageFields(msg.typ)
	if want == nil {
		return message{}, ErrType
	}
	if len(m) != len(want)+2 {
		return message{}, ErrMessage
	}
	for _, k := range want {
		if _, ok := m[k]; !ok {
			return message{}, ErrMessage
		}
	}
	return msg, nil
}

func (m message) str(k string) (string, error) {
	raw := m.fields[k]
	if len(raw) == 0 || raw[0] != '"' {
		return "", ErrMessage
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", ErrMessage
	}
	return s, nil
}

func (m message) bin(k string, dst []byte) error {
	s, err := m.str(k)
	if err != nil || len(s) != b64.EncodedLen(len(dst)) {
		return ErrMessage
	}
	b, err := b64.DecodeString(s)
	if err != nil || len(b) != len(dst) {
		return ErrMessage
	}
	copy(dst, b)
	return nil
}

func (m message) int(k string) (int64, error) {
	raw := m.fields[k]
	if len(raw) == 0 || (raw[0] != '-' && (raw[0] < '0' || raw[0] > '9')) {
		return 0, ErrMessage
	}
	var n int64
	if err := json.Unmarshal(raw, &n); err != nil {
		return 0, ErrMessage
	}
	return n, nil
}

func (m message) hello() (hello, error) {
	var h hello
	if err := m.bin("token", h.TokenID[:]); err != nil {
		return hello{}, err
	}
	if err := m.bin("commit", h.Commit[:]); err != nil {
		return hello{}, err
	}
	if err := m.bin("proof", h.Proof[:]); err != nil {
		return hello{}, err
	}
	name, err := m.str("name")
	if err != nil {
		return hello{}, err
	}
	if err := CheckName(name); err != nil {
		return hello{}, err
	}
	h.Name = name
	return h, nil
}

func (m message) nonce() ([NonceSize]byte, error) {
	var n [NonceSize]byte
	err := m.bin("nonce", n[:])
	return n, err
}

func (m message) reject() error {
	s, err := m.str("reason")
	if err != nil {
		return err
	}
	if !slices.Contains(Reasons(), Reason(s)) {
		return ErrReason
	}
	return &RejectError{Reason: Reason(s)}
}

func (m message) accept() (acceptBody, []byte, error) {
	epoch, err := m.int("epoch")
	if err != nil {
		return acceptBody{}, nil, err
	}
	if epoch < 1 || epoch > MaxEpoch {
		return acceptBody{}, nil, ErrEpoch
	}
	name, err := m.str("name")
	if err != nil {
		return acceptBody{}, nil, err
	}
	if err := CheckName(name); err != nil {
		return acceptBody{}, nil, err
	}
	sig := make([]byte, ed25519.SignatureSize)
	if err := m.bin("sig", sig); err != nil {
		return acceptBody{}, nil, err
	}
	return acceptBody{V: Version, Type: typeAccept, Epoch: epoch, Name: name}, sig, nil
}

func encodeHello(h hello) ([]byte, error) {
	return marshal(map[string]any{
		"v": Version, "type": typeHello, "token": b64.EncodeToString(h.TokenID[:]),
		"commit": b64.EncodeToString(h.Commit[:]), "proof": b64.EncodeToString(h.Proof[:]), "name": h.Name,
	})
}

func encodeNonce(typ string, n [NonceSize]byte) ([]byte, error) {
	return marshal(map[string]any{"v": Version, "type": typ, "nonce": b64.EncodeToString(n[:])})
}

func EncodeReject(reason Reason) ([]byte, error) {
	if !slices.Contains(Reasons(), reason) {
		return nil, ErrReason
	}
	return marshal(map[string]any{"v": Version, "type": typeReject, "reason": string(reason)})
}

func encodeAccept(body acceptBody, sig []byte) ([]byte, error) {
	return marshal(map[string]any{
		"v": Version, "type": typeAccept, "epoch": body.Epoch, "name": body.Name, "sig": b64.EncodeToString(sig),
	})
}

func acceptSigned(body acceptBody, main, joiner ed25519.PublicKey, sas SAS) ([]byte, error) {
	b, err := marshal(body)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(b)+2*ed25519.PublicKeySize+len(sas))
	out = append(out, b...)
	out = append(out, main...)
	out = append(out, joiner...)
	return append(out, sas[:]...), nil
}

func marshal(v any) ([]byte, error) {
	b, err := bundle.Marshal(v)
	if err != nil || len(b) > MaxMessage {
		return nil, ErrMessage
	}
	return b, nil
}
