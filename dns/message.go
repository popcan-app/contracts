package dns

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/sign"
)

const (
	Version   = 1
	MaxBody   = 2 << 10
	MaxWindow = 10 * time.Minute

	ContextDNS = sign.ContextDNS

	kindClaim   = "claim"
	kindRecords = "records"
)

func signedBytes(kind string, payload []byte) []byte {
	msg := make([]byte, 0, len(kind)+1+len(payload))
	msg = append(msg, kind...)
	msg = append(msg, '\n')
	return id.Framed(ContextDNS, append(msg, payload...))
}

func signDoc(priv ed25519.PrivateKey, kind string, unsigned any) (string, error) {
	payload, err := bundle.Marshal(unsigned)
	if err != nil {
		return "", ErrInvalid
	}
	return b64.EncodeToString(ed25519.Sign(priv, signedBytes(kind, payload))), nil
}

func verifyDoc(pub ed25519.PublicKey, kind string, unsigned any, sig string) error {
	if id.WeakKey(pub) {
		return ErrKey
	}
	raw, err := decodeB64(sig, ed25519.SignatureSize)
	if err != nil {
		return ErrSignature
	}
	payload, err := bundle.Marshal(unsigned)
	if err != nil {
		return ErrMalformed
	}
	if !ed25519.Verify(pub, signedBytes(kind, payload), raw) {
		return ErrSignature
	}
	return nil
}

func decodeCanonical(raw []byte, limit int, v any) error {
	if len(raw) > limit {
		return ErrTooLarge
	}
	if len(raw) == 0 || raw[0] != '{' {
		return ErrMalformed
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return ErrMalformed
	}
	if _, err := dec.Token(); err != io.EOF {
		return ErrMalformed
	}
	return nil
}

func sameEncoding(raw []byte, v any) error {
	again, err := bundle.Marshal(v)
	if err != nil || !bytes.Equal(again, raw) {
		return ErrMalformed
	}
	return nil
}

func timeOK(t time.Time) bool {
	_, off := t.Zone()
	return off == 0 && t.Location() == time.UTC && t.Nanosecond() == 0 && t.Year() >= 2000 && t.Year() <= 9999
}

func CheckTime(t, now time.Time, window time.Duration) error {
	if window <= 0 || window > MaxWindow {
		return ErrInvalid
	}
	if d := now.Sub(t); d > window || d < -window {
		return ErrClock
	}
	return nil
}

func encode(v any) ([]byte, error) {
	out, err := bundle.Marshal(v)
	if err != nil {
		return nil, ErrInvalid
	}
	return out, nil
}
