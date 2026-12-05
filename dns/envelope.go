package dns

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/id"
)

const (
	ContextRegistry   = "popcan-dns-registry-v1"
	KindStatus        = "dns-status"
	MaxStatusEnvelope = 8 << 10
	MaxStatusList     = 2
	MaxStatusAnswer   = MaxStatusList*MaxStatusEnvelope + 3
)

type Envelope struct {
	Cert      bundle.Certificate `json:"cert"`
	Kind      string             `json:"kind"`
	Payload   []byte             `json:"payload"`
	Signature []byte             `json:"signature"`
	V         int                `json:"v"`
}

type StatusDoc struct {
	V        int       `json:"v"`
	Key      string    `json:"key"`
	Name     string    `json:"name"`
	Revision uint64    `json:"revision"`
	IssuedAt time.Time `json:"issuedAt"`
	Released bool      `json:"released,omitempty"`
	Status   *Status   `json:"status,omitempty"`
}

func (d StatusDoc) Validate() error {
	switch {
	case d.V != Version:
		return ErrVersion
	case CheckName(d.Name) != nil:
		return ErrName
	case d.Revision < 1 || d.Revision > MaxSeq, !timeOK(d.IssuedAt), d.Released == (d.Status != nil):
		return ErrMalformed
	}
	if _, err := ParseKey(d.Key); err != nil {
		return err
	}
	if d.Status != nil && (d.Status.Name != d.Name || d.Status.Validate() != nil) {
		return ErrMalformed
	}
	return nil
}

func registrySigned(kind string, payload []byte) []byte {
	msg := make([]byte, 0, len(kind)+1+len(payload))
	msg = append(msg, kind...)
	msg = append(msg, '\n')
	return id.Framed(ContextRegistry, append(msg, payload...))
}

func SealStatus(key ed25519.PrivateKey, cert bundle.Certificate, d StatusDoc) ([]byte, error) {
	if len(key) != ed25519.PrivateKeySize {
		return nil, ErrKey
	}
	var rc bundle.RootCert
	if err := decodeCanonical(cert.Payload, MaxStatusEnvelope, &rc); err != nil {
		return nil, ErrKey
	}
	pub, _ := key.Public().(ed25519.PublicKey)
	if rc.Purpose != bundle.PurposeBundle || !pub.Equal(ed25519.PublicKey(rc.KeyPublic)) {
		return nil, ErrKey
	}
	if err := d.Validate(); err != nil {
		return nil, err
	}
	payload, err := encode(d)
	if err != nil {
		return nil, err
	}
	out, err := encode(Envelope{
		Cert: cert, Kind: KindStatus, Payload: payload,
		Signature: ed25519.Sign(key, registrySigned(KindStatus, payload)), V: Version,
	})
	if err != nil {
		return nil, err
	}
	if len(out) > MaxStatusEnvelope {
		return nil, ErrTooLarge
	}
	return out, nil
}

func OpenStatus(raw []byte, root ed25519.PublicKey, now time.Time) (StatusDoc, error) {
	if len(root) != ed25519.PublicKeySize {
		return StatusDoc{}, ErrKey
	}
	var env Envelope
	if err := decodeCanonical(raw, MaxStatusEnvelope, &env); err != nil {
		return StatusDoc{}, err
	}
	if env.V != Version {
		return StatusDoc{}, ErrVersion
	}
	if env.Kind != KindStatus || len(env.Payload) == 0 || len(env.Signature) != ed25519.SignatureSize {
		return StatusDoc{}, ErrMalformed
	}
	if err := sameEncoding(raw, env); err != nil {
		return StatusDoc{}, err
	}
	pub, err := bundle.VerifyCert(root, env.Cert, bundle.PurposeBundle, now)
	if err != nil {
		return StatusDoc{}, ErrSignature
	}
	if !ed25519.Verify(pub, registrySigned(env.Kind, env.Payload), env.Signature) {
		return StatusDoc{}, ErrSignature
	}
	var d StatusDoc
	if err := decodeCanonical(env.Payload, MaxStatusEnvelope, &d); err != nil {
		return StatusDoc{}, err
	}
	if err := d.Validate(); err != nil {
		return StatusDoc{}, err
	}
	if err := sameEncoding(env.Payload, d); err != nil {
		return StatusDoc{}, err
	}
	return d, nil
}

func SplitStatusList(raw []byte) ([][]byte, error) {
	if len(raw) > MaxStatusAnswer {
		return nil, ErrTooLarge
	}
	if len(raw) == 0 || raw[0] != '[' {
		return nil, ErrMalformed
	}
	var list []json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&list); err != nil || dec.More() {
		return nil, ErrMalformed
	}
	if len(list) > MaxStatusList {
		return nil, ErrMalformed
	}
	out := make([][]byte, 0, len(list))
	for _, item := range list {
		if len(item) == 0 || item[0] != '{' {
			return nil, ErrMalformed
		}
		out = append(out, bytes.Clone(item))
	}
	return out, nil
}
