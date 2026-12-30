package speech

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"unicode/utf8"
)

const (
	PathListen = "/api/v1/voice/listen"
	PathOffer  = "/api/v1/speech/place"
	PathFiles  = "/api/v1/speech/files/"
)

const (
	// Rate is the only sample rate: mono, signed 16-bit little-endian.
	Rate = 16000
	// FrameSamples is one frame of 20 ms, the unit in which phrases are cut.
	FrameSamples = Rate / 50
	// MaxPhrase is the longest phrase in samples.
	MaxPhrase = 30 * Rate
	// MaxSound bounds one binary message in bytes: a second of sound.
	MaxSound = 2 * Rate
	// MaxWaiting is how many phrases of one connection wait to be written down.
	MaxWaiting = 4

	MaxDeviceMessage = 256
	MaxServerMessage = 64 << 10
	MaxOffer         = 256 << 10
	// MaxText counts characters.
	MaxText = 4000

	MinEndMs = 100
	MaxEndMs = 5000
	// CaptionEndMs and CaptionMaxMs cut the phrases of captions, so that a line comes while somebody still talks.
	CaptionEndMs = 500
	CaptionMaxMs = 8000

	MaxModels    = 64
	MaxFiles     = 16
	MaxLanguages = 64
	MaxCodes     = 32
	maxCode      = 40
)

// Place is where speech is heard.
type Place string

const (
	OnDevice Place = "device"
	OnServer Place = "server"
)

func Places() []Place { return []Place{OnDevice, OnServer} }

// Use is what a phrase is written down for; it decides which permission counts.
type Use string

const (
	ForChat  Use = "chat"
	ForCall  Use = "call"
	ForPhone Use = "phone"
)

func Uses() []Use { return []Use{ForChat, ForCall, ForPhone} }

// Reason is why the server does not leave a use to the device.
type Reason string

const (
	ReasonConsent Reason = "consent"
	ReasonKey     Reason = "key"
	ReasonHere    Reason = "here"
	ReasonOther   Reason = "other"
)

func Reasons() []Reason { return []Reason{ReasonConsent, ReasonKey, ReasonHere, ReasonOther} }

var (
	ErrTooLarge  = errors.New("speech: message too large")
	ErrMalformed = errors.New("speech: malformed message")
	ErrType      = errors.New("speech: unknown message type")

	nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$`)
	fileRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*(/[A-Za-z0-9][A-Za-z0-9._-]*)?$`)
	shaRe  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	langRe = regexp.MustCompile(`^[a-z]{2,3}$`)
)

// maxInt is the largest whole number a browser keeps exactly.
const maxInt = 1<<53 - 1

func malformed(what string) error { return fmt.Errorf("%w: %s", ErrMalformed, what) }

func known[T comparable](list []T, v T) bool { return slices.Contains(list, v) }

func unique[T comparable](list []T) bool {
	for i, v := range list {
		if known(list[:i], v) {
			return false
		}
	}
	return true
}

func goodText(s string, limit int) bool {
	if s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > limit {
		return false
	}
	return !slices.ContainsFunc([]rune(s), func(r rune) bool {
		return r < 0x20 || r >= 0x7f && r <= 0x9f || r >= 0x2028 && r <= 0x202e || r >= 0x2066 && r <= 0x2069
	})
}
