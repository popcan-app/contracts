package export

import (
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/hpke"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/ingest"
	"github.com/popcan-app/contracts/sign"
)

const (
	Version      = 1
	Suite        = "mlkem768x25519-hkdfsha256-chacha20poly1305"
	Lifetime     = 24 * time.Hour
	MaxRequest   = 2 << 10
	MaxSealed    = 512 << 10
	MaxPlaintext = 16 << 20
	MaxDocument  = 1 << 20
	infoDomain   = "popcan-export-v1"
)

var (
	ErrRequest   = errors.New("export: malformed export request")
	ErrKey       = errors.New("export: invalid recipient key")
	ErrDocument  = errors.New("export: malformed export document")
	ErrTooLarge  = errors.New("export: export too large")
	ErrExpired   = errors.New("export: export expired")
	ErrWrongID   = errors.New("export: export belongs to another ID")
	ErrRecipient = errors.New("export: export sealed to another key")
	ErrDecrypt   = errors.New("export: export does not decrypt")
)

var b64 = base64.RawURLEncoding.Strict()

func KEM() hpke.KEM   { return hpke.MLKEM768X25519() }
func KDF() hpke.KDF   { return hpke.HKDFSHA256() }
func AEAD() hpke.AEAD { return hpke.ChaCha20Poly1305() }

func Path(popID string) string { return ingest.PathExport(popID) }

type Request struct {
	V         int    `json:"v"`
	Recipient string `json:"recipient"`
}

func EncodeRequest(recipient hpke.PublicKey) ([]byte, error) {
	if recipient == nil || recipient.KEM().ID() != KEM().ID() {
		return nil, ErrKey
	}
	raw := recipient.Bytes()
	return bundle.Marshal(Request{V: Version, Recipient: b64.EncodeToString(raw)})
}

func DecodeRequest(body []byte) (hpke.PublicKey, error) {
	if len(body) == 0 || len(body) > MaxRequest {
		return nil, ErrRequest
	}
	canonical, err := bundle.Canonical(body)
	if err != nil || !bytes.Equal(canonical, body) {
		return nil, ErrRequest
	}
	var r Request
	if err := strict(body, &r); err != nil || r.V != Version {
		return nil, ErrRequest
	}
	raw, err := b64.DecodeString(r.Recipient)
	if err != nil {
		return nil, ErrKey
	}
	pk, err := KEM().NewPublicKey(raw)
	if err != nil {
		return nil, ErrKey
	}
	return pk, nil
}

func RecipientHash(pk hpke.PublicKey) string {
	sum := sha256.Sum256(pk.Bytes())
	return hex.EncodeToString(sum[:])
}

type Document struct {
	V         int       `json:"v"`
	ID        string    `json:"id"`
	Recipient string    `json:"recipient"`
	IssuedAt  time.Time `json:"issuedAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	Suite     string    `json:"suite"`
	Sealed    []byte    `json:"sealed"`
}

func (Document) Kind() bundle.Kind { return bundle.KindExport }

func (d Document) Validate() error {
	c, err := id.Canonical(d.ID)
	switch {
	case d.V != Version, err != nil, c != d.ID, d.Suite != Suite:
		return ErrDocument
	case !hexHash(d.Recipient):
		return ErrDocument
	case !wholeUTC(d.IssuedAt) || !d.ExpiresAt.Equal(d.IssuedAt.Add(Lifetime)) || !wholeUTC(d.ExpiresAt):
		return ErrDocument
	case len(d.Sealed) > MaxSealed:
		return ErrTooLarge
	case len(d.Sealed) < minSealed():
		return ErrDocument
	}
	return nil
}

func minSealed() int { return encSize + 16 }

const encSize = 1120

func info(d Document) []byte {
	out := make([]byte, 0, 160)
	out = append(out, infoDomain...)
	out = append(out, '\n')
	out = append(out, d.ID...)
	out = append(out, '\n')
	out = append(out, d.Recipient...)
	out = append(out, '\n')
	return append(out, d.IssuedAt.UTC().Format(time.RFC3339)...)
}

func Seal(key ed25519.PrivateKey, cert bundle.Certificate, popID string, recipient hpke.PublicKey, plaintext []byte, now time.Time) ([]byte, error) {
	canonicalID, err := id.Canonical(popID)
	if err != nil {
		return nil, ErrWrongID
	}
	if recipient == nil || recipient.KEM().ID() != KEM().ID() {
		return nil, ErrKey
	}
	if len(plaintext) > MaxPlaintext {
		return nil, ErrTooLarge
	}
	issued := now.UTC().Truncate(time.Second)
	d := Document{
		V: Version, ID: canonicalID, Recipient: RecipientHash(recipient), IssuedAt: issued,
		ExpiresAt: issued.Add(Lifetime), Suite: Suite,
	}
	packed, err := compress(plaintext)
	if err != nil {
		return nil, err
	}
	if len(packed)+minSealed() > MaxSealed {
		return nil, ErrTooLarge
	}
	if d.Sealed, err = hpke.Seal(recipient, KDF(), AEAD(), info(d), packed); err != nil {
		return nil, ErrKey
	}
	env, err := bundle.Seal(key, cert, d)
	if err != nil {
		return nil, err
	}
	raw, err := env.Encode()
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxDocument {
		return nil, ErrTooLarge
	}
	return raw, nil
}

func Decode(raw []byte) (bundle.Envelope, error) {
	if len(raw) > MaxDocument {
		return bundle.Envelope{}, ErrTooLarge
	}
	env, err := bundle.DecodeEnvelope(raw)
	if err != nil || env.Kind != bundle.KindExport {
		return bundle.Envelope{}, ErrDocument
	}
	return env, nil
}

func Open(root ed25519.PublicKey, raw []byte, now time.Time, wantID string) (Document, error) {
	d, err := Verify(root, raw, now)
	if err != nil {
		return Document{}, err
	}
	want, err := id.DecodeID(wantID)
	if err != nil {
		return Document{}, ErrWrongID
	}
	got, _ := id.DecodeID(d.ID)
	if !want.Equal(got) {
		return Document{}, ErrWrongID
	}
	return d, nil
}

func Verify(root ed25519.PublicKey, raw []byte, now time.Time) (Document, error) {
	env, err := Decode(raw)
	if err != nil {
		return Document{}, err
	}
	kind, payload, err := bundle.Open(root, env, now)
	if err != nil {
		return Document{}, err
	}
	if kind != bundle.KindExport {
		return Document{}, ErrDocument
	}
	var d Document
	if err := strict(payload, &d); err != nil {
		return Document{}, ErrDocument
	}
	if err := d.Validate(); err != nil {
		return Document{}, err
	}
	if !now.Before(d.ExpiresAt) {
		return Document{}, ErrExpired
	}
	return d, nil
}

func Decrypt(d Document, priv hpke.PrivateKey) ([]byte, error) {
	if priv == nil || priv.KEM().ID() != KEM().ID() {
		return nil, ErrKey
	}
	pub := priv.PublicKey()
	if RecipientHash(pub) != d.Recipient {
		return nil, ErrRecipient
	}
	packed, err := hpke.Open(priv, KDF(), AEAD(), info(d), d.Sealed)
	if err != nil {
		return nil, ErrDecrypt
	}
	return inflate(packed)
}

func SignRead(r *http.Request, s sign.Signer, now time.Time) error {
	return sign.SignRequestAs(r, s, sign.ContextExportRead, nil, now)
}

func VerifyRead(r *http.Request, now time.Time, window time.Duration) (string, error) {
	signer, err := sign.VerifyRequestAs(r, sign.ContextExportRead, nil, now, window)
	if err != nil {
		return "", err
	}
	want, err := id.Canonical(r.PathValue("id"))
	if err != nil || want != signer {
		return "", sign.ErrSignature
	}
	return signer, nil
}

func compress(plain []byte) ([]byte, error) {
	var buf bytes.Buffer
	w, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, ErrDocument
	}
	if _, err := w.Write(plain); err != nil {
		return nil, ErrDocument
	}
	if err := w.Close(); err != nil {
		return nil, ErrDocument
	}
	return buf.Bytes(), nil
}

func inflate(packed []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, ErrDecrypt
	}
	r.Multistream(false)
	out, err := io.ReadAll(io.LimitReader(r, MaxPlaintext+1))
	if err != nil {
		return nil, ErrDecrypt
	}
	if len(out) > MaxPlaintext {
		return nil, ErrTooLarge
	}
	return out, nil
}

func strict(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return ErrDocument
	}
	return nil
}

func hexHash(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func wholeUTC(t time.Time) bool {
	_, offset := t.Zone()
	return !t.IsZero() && offset == 0 && t.Nanosecond() == 0 && t.Year() >= 2000 && t.Year() <= 9999
}
