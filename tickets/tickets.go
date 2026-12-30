package tickets

import (
	"bytes"
	"crypto/hpke"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/internal/check"
	"github.com/popcan-app/contracts/internal/reader"
	"github.com/popcan-app/contracts/internal/suite"
)

const (
	Version = 1
	Suite   = suite.Name
	KeyInfo = "popcan-ticket-key/v1"

	MaxRequest  = 16 << 10
	MaxLetter   = 10 << 10
	MaxText     = 8000
	MaxAbout    = 1500
	MaxContents = 256 << 10
	MaxBox      = 512 << 10
	MaxThreads  = 50
	MaxGot      = 200
	MaxSaid     = 1_000_000
	Recent      = 5

	BoxLifetime    = 7 * 24 * time.Hour
	LetterLifetime = 30 * 24 * time.Hour

	letterStep = 1 << 10
	boxStep    = 4 << 10
	idBytes    = 16
	idLength   = 26
)

var (
	ErrRequest  = errors.New("tickets: malformed request")
	ErrTooLarge = errors.New("tickets: too large")
	ErrAhead    = errors.New("tickets: signed ahead of the clock")
	ErrKey      = errors.New("tickets: unknown or invalid key")
	ErrSealed   = errors.New("tickets: does not open with this key for this ID")
	ErrInvalid  = errors.New("tickets: letter or contents invalid")
	ErrBox      = errors.New("tickets: malformed box")
	ErrExpired  = errors.New("tickets: box expired")
	ErrWrongID  = errors.New("tickets: box belongs to another ID")
)

type FieldError struct {
	Field string
}

func (e *FieldError) Error() string        { return "tickets: invalid field " + e.Field }
func (e *FieldError) Is(target error) bool { return target == ErrInvalid }

func invalid(field string) error { return &FieldError{Field: field} }

var b32 = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

func NewID() string {
	raw := make([]byte, idBytes)
	_, _ = rand.Read(raw)
	return b32.EncodeToString(raw)
}

func ValidID(s string) bool {
	if len(s) != idLength {
		return false
	}
	raw, err := b32.DecodeString(s)
	return err == nil && b32.EncodeToString(raw) == s
}

func Number(ticket string) string {
	if !ValidID(ticket) {
		return ""
	}
	return "P-" + strings.ToUpper(ticket[:8])
}

var plainer = strings.NewReplacer(
	"\r\n", "\n", "\r", "\n", "\v", "\n", "\f", "\n", "\u0085", "\n", "\u2028", "\n", "\u2029", "\n", "\t", " ",
)

func Clean(text string) string {
	text = plainer.Replace(strings.ToValidUTF8(text, "\ufffd"))
	text = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r != '\n' && (unicode.IsControl(r) || check.BidiControl(r)) {
			return -1
		}
		return r
	}, text))
	if !visible(text) {
		return ""
	}
	return text
}

func Size(text string) int {
	raw, err := bundle.Marshal(text)
	if err != nil {
		return MaxText + 1
	}
	return len(raw) - 2
}

func visible(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return !check.Blank(r) }) >= 0
}

func textOK(s string) bool {
	return len(s) <= MaxText && check.Text(s, MaxText, true) && strings.TrimSpace(s) == s && visible(s) && Size(s) <= MaxText
}

func ServerKey(words string) (hpke.PrivateKey, error) {
	key, err := id.DeriveKey(words, KeyInfo)
	if err != nil {
		return nil, err
	}
	priv, err := suite.KEM().DeriveKeyPair(key.Seed())
	if err != nil {
		return nil, ErrKey
	}
	return priv, nil
}

func PublicKey(priv hpke.PrivateKey) bundle.TicketKey {
	if !usable(priv) {
		return bundle.TicketKey{}
	}
	return bundle.TicketKey{Suite: Suite, Public: priv.PublicKey().Bytes()}
}

func KeyID(public []byte) string {
	sum := sha256.Sum256(public)
	return hex.EncodeToString(sum[:keyIDLength/2])
}

const keyIDLength = 32

func usable(priv hpke.PrivateKey) bool { return priv != nil && priv.KEM().ID() == suite.KEM().ID() }

func sealTo(public, info, plain []byte, step int) ([]byte, error) {
	to, err := suite.KEM().NewPublicKey(public)
	if err != nil {
		return nil, ErrKey
	}
	if over := len(plain) % step; over != 0 {
		plain = append(plain, bytes.Repeat([]byte{' '}, step-over)...)
	}
	sealed, err := suite.Seal(to, info, plain)
	if err != nil {
		return nil, ErrKey
	}
	return sealed, nil
}

func read(plain []byte, v any, name string) error {
	err := reader.Unmarshal(plain, v)
	if err == nil {
		return nil
	}
	if missing, ok := errors.AsType[*reader.MissingError](err); ok {
		return invalid(name + "." + missing.Field)
	}
	return invalid(name)
}
