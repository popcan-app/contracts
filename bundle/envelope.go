package bundle

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"time"

	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/sign"
)

type Kind string

const (
	KindBundle Kind = "bundle"
	KindState  Kind = "state"
	KindExport Kind = "export"

	PurposeBundle = "bundle"
	PurposeCore   = "core"
	CertVersion   = 1
	maxCert       = 1 << 10
)

type Document interface {
	Kind() Kind
	Validate() error
}

type RootCert struct {
	V         int       `json:"v"`
	KeyPublic []byte    `json:"keyPublic"`
	Purpose   string    `json:"purpose"`
	NotBefore time.Time `json:"notBefore"`
	NotAfter  time.Time `json:"notAfter"`
}

type Certificate struct {
	Payload   []byte `json:"payload"`
	Signature []byte `json:"signature"`
}

type Envelope struct {
	Kind      Kind        `json:"kind"`
	Payload   []byte      `json:"payload"`
	Signature []byte      `json:"signature"`
	Cert      Certificate `json:"cert"`
}

func IssueCert(root ed25519.PrivateKey, c RootCert) (Certificate, error) {
	if err := c.validate(); err != nil {
		return Certificate{}, err
	}
	payload, err := Marshal(c)
	if err != nil {
		return Certificate{}, err
	}
	sig, err := sign.Sign(root, sign.ContextRoot, payload)
	if err != nil {
		return Certificate{}, ErrKey
	}
	return Certificate{Payload: payload, Signature: sig}, nil
}

func (c RootCert) validate() error {
	switch {
	case c.V != CertVersion:
		return invalid("cert.v")
	case len(c.KeyPublic) != ed25519.PublicKeySize:
		return invalid("cert.keyPublic")
	case c.Purpose != PurposeBundle && c.Purpose != PurposeCore:
		return invalid("cert.purpose")
	case !timeOK(c.NotBefore) || !timeOK(c.NotAfter) || !c.NotAfter.After(c.NotBefore):
		return invalid("cert.validity")
	}
	return nil
}

func VerifyCert(root ed25519.PublicKey, c Certificate, purpose string, now time.Time) (ed25519.PublicKey, error) {
	if len(c.Payload) > maxCert {
		return nil, ErrCert
	}
	if err := sign.Verify(root, sign.ContextRoot, c.Payload, c.Signature); err != nil {
		return nil, ErrCert
	}
	var rc RootCert
	if err := decodeCanonical(c.Payload, &rc); err != nil {
		return nil, ErrCert
	}
	if err := rc.validate(); err != nil {
		return nil, ErrCert
	}
	if rc.Purpose != purpose {
		return nil, ErrPurpose
	}
	if now.Before(rc.NotBefore) || now.After(rc.NotAfter) {
		return nil, ErrExpired
	}
	return ed25519.PublicKey(rc.KeyPublic), nil
}

func Seal(key ed25519.PrivateKey, cert Certificate, doc Document) (Envelope, error) {
	if err := doc.Validate(); err != nil {
		return Envelope{}, err
	}
	var rc RootCert
	if err := decodeCanonical(cert.Payload, &rc); err != nil || rc.Purpose != PurposeBundle {
		return Envelope{}, ErrKey
	}
	if len(key) != ed25519.PrivateKeySize {
		return Envelope{}, ErrKey
	}
	if pub, ok := key.Public().(ed25519.PublicKey); !ok || !pub.Equal(ed25519.PublicKey(rc.KeyPublic)) {
		return Envelope{}, ErrKey
	}
	payload, err := Marshal(doc)
	if err != nil {
		return Envelope{}, err
	}
	if len(payload) > MaxEnvelope/2 {
		return Envelope{}, ErrTooLarge
	}
	sig, err := sign.Sign(key, sign.ContextBundle, signedBytes(doc.Kind(), payload))
	if err != nil {
		return Envelope{}, ErrKey
	}
	return Envelope{Kind: doc.Kind(), Payload: payload, Signature: sig, Cert: cert}, nil
}

func (k Kind) known() bool { return k == KindBundle || k == KindState || k == KindExport }

func signedBytes(kind Kind, payload []byte) []byte {
	out := make([]byte, 0, len(kind)+1+len(payload))
	out = append(out, kind...)
	out = append(out, '\n')
	return append(out, payload...)
}

func (e Envelope) Encode() ([]byte, error) { return Marshal(e) }

func DecodeEnvelope(raw []byte) (Envelope, error) {
	if len(raw) > MaxEnvelope {
		return Envelope{}, ErrTooLarge
	}
	var e Envelope
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&e); err != nil {
		return Envelope{}, ErrEnvelope
	}
	if _, err := dec.Token(); err != io.EOF {
		return Envelope{}, ErrEnvelope
	}
	if !e.Kind.known() {
		return Envelope{}, ErrEnvelope
	}
	return e, nil
}

func Open(root ed25519.PublicKey, e Envelope, now time.Time) (Kind, []byte, error) {
	key, err := VerifyCert(root, e.Cert, PurposeBundle, now)
	if err != nil {
		return "", nil, err
	}
	if !e.Kind.known() {
		return "", nil, ErrKind
	}
	if len(e.Payload) > MaxEnvelope {
		return "", nil, ErrTooLarge
	}
	if err := sign.Verify(key, sign.ContextBundle, signedBytes(e.Kind, e.Payload), e.Signature); err != nil {
		return "", nil, ErrSignature
	}
	canonical, err := Canonical(e.Payload)
	if err != nil || !bytes.Equal(canonical, e.Payload) {
		return "", nil, ErrCanonical
	}
	return e.Kind, e.Payload, nil
}

func OpenBundle(root ed25519.PublicKey, e Envelope, now time.Time) (Bundle, error) {
	var b Bundle
	payload, err := openInto(root, e, now, KindBundle, &b)
	if err != nil {
		return Bundle{}, err
	}
	if err := b.Validate(); err != nil {
		return Bundle{}, err
	}
	if len(b.Relays) == 0 {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(payload, &fields); err != nil {
			return Bundle{}, invalid("json")
		}
		if _, present := fields["relays"]; present {
			return Bundle{}, invalid("relays")
		}
	}
	if again, err := Marshal(b); err != nil || !bytes.Equal(again, payload) {
		return Bundle{}, invalid("encoding")
	}
	return b, nil
}

func OpenState(root ed25519.PublicKey, e Envelope, now time.Time, wantID string) (State, error) {
	var s State
	if _, err := openInto(root, e, now, KindState, &s); err != nil {
		return State{}, err
	}
	if err := s.Validate(); err != nil {
		return State{}, err
	}
	pubWant, err := id.DecodeID(wantID)
	if err != nil {
		return State{}, ErrWrongID
	}
	pubGot, _ := id.DecodeID(s.ID)
	if !pubWant.Equal(pubGot) {
		return State{}, ErrWrongID
	}
	return s, nil
}

func openInto(root ed25519.PublicKey, e Envelope, now time.Time, want Kind, v any) ([]byte, error) {
	kind, payload, err := Open(root, e, now)
	if err != nil {
		return nil, err
	}
	if kind != want {
		return nil, ErrKind
	}
	if err := strictDecode(payload, v); err != nil {
		return nil, invalid("json")
	}
	return payload, nil
}

func decodeCanonical(raw []byte, v any) error {
	canonical, err := Canonical(raw)
	if err != nil || !bytes.Equal(canonical, raw) {
		return ErrCanonical
	}
	return strictDecode(raw, v)
}

func strictDecode(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return ErrEnvelope
	}
	return nil
}
