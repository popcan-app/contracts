package relay

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"time"

	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/sign"
)

const (
	ContextTicket  = sign.ContextRelayTicket
	ContextIssuer  = sign.ContextRelayIssuer
	ContextRequest = sign.ContextRelayRequest

	Version = 1
	MaxText = 256

	DefaultSkew = 2 * time.Minute
	MaxSkew     = 10 * time.Minute

	keyIDSize = 8
	timeSize  = 8
	sigSize   = ed25519.SignatureSize
	maxUnix   = 253402300799
)

type EndpointID [32]byte

func (e EndpointID) String() string { return hex.EncodeToString(e[:]) }

func (e EndpointID) PublicKey() ed25519.PublicKey { return append(ed25519.PublicKey(nil), e[:]...) }

func (e EndpointID) MarshalText() ([]byte, error) { return []byte(e.String()), nil }

func (e *EndpointID) UnmarshalText(b []byte) error {
	v, err := ParseEndpointID(string(b))
	if err != nil {
		return err
	}
	*e = v
	return nil
}

func ParseEndpointID(s string) (EndpointID, error) {
	var e EndpointID
	if len(s) != 2*len(e) {
		return EndpointID{}, ErrMalformed
	}
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return EndpointID{}, ErrMalformed
		}
	}
	if _, err := hex.Decode(e[:], []byte(s)); err != nil {
		return EndpointID{}, ErrMalformed
	}
	return e, nil
}

type KeyID [keyIDSize]byte

func (k KeyID) String() string { return hex.EncodeToString(k[:]) }

func KeyIDOf(pub ed25519.PublicKey) KeyID {
	sum := sha256.Sum256(pub)
	return KeyID(sum[:keyIDSize])
}

func checkPrivate(priv ed25519.PrivateKey) (ed25519.PublicKey, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return nil, ErrKey
	}
	pub := ed25519.NewKeyFromSeed(priv.Seed()).Public().(ed25519.PublicKey)
	if !pub.Equal(priv.Public()) || id.WeakKey(pub) {
		return nil, ErrKey
	}
	return pub, nil
}

func checkSkew(skew time.Duration) error {
	if skew < 0 || skew > MaxSkew {
		return ErrInvalid
	}
	return nil
}

func seal(priv ed25519.PrivateKey, context string, body []byte) string {
	sig := ed25519.Sign(priv, id.Framed(context, body))
	return base64.RawURLEncoding.EncodeToString(append(body, sig...))
}

func decodeText(s string, size int) ([]byte, error) {
	if len(s) > MaxText {
		return nil, ErrTooLarge
	}
	for i := range len(s) {
		c := s[i]
		if (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' && c != '_' {
			return nil, ErrMalformed
		}
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(s)
	if err != nil || len(raw) == 0 {
		return nil, ErrMalformed
	}
	if raw[0] != Version {
		return nil, ErrVersion
	}
	if len(raw) != size {
		return nil, ErrMalformed
	}
	return raw, nil
}

func verifySig(pub ed25519.PublicKey, context string, raw []byte) error {
	body, sig := raw[:len(raw)-sigSize], raw[len(raw)-sigSize:]
	if len(pub) != ed25519.PublicKeySize || id.WeakKey(pub) {
		return ErrKey
	}
	if !ed25519.Verify(pub, id.Framed(context, body), sig) {
		return ErrSignature
	}
	return nil
}

func putTime(b []byte, t time.Time) []byte {
	return binary.BigEndian.AppendUint64(b, uint64(t.Unix()))
}

func getTime(b []byte) (time.Time, bool) {
	v := binary.BigEndian.Uint64(b)
	if v > maxUnix {
		return time.Time{}, false
	}
	return time.Unix(int64(v), 0).UTC(), true
}

func wholeSecond(t time.Time) (time.Time, bool) {
	if t.IsZero() || t.Nanosecond() != 0 || t.Unix() < 0 || t.Unix() > maxUnix {
		return time.Time{}, false
	}
	return t.UTC(), true
}
