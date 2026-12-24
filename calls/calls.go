package calls

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"
	"unicode/utf8"
)

const (
	Version = 1

	// MaxDeviceMessage and MaxServerMessage bound one message in bytes.
	MaxDeviceMessage = 64 << 10
	MaxServerMessage = 256 << 10
	MaxPush          = 1 << 10

	// MaxListed is how many calls one state lists, ended ones included.
	MaxListed = 32
	MaxWaits  = 16
	MaxSDP    = 32 << 10
	// MaxSay and MaxCaption count characters.
	MaxSay     = 1000
	MaxCaption = 2000
	MaxKeys    = 32

	// MaxCalls is how many calls the owner's lines carry at once.
	MaxCalls = 4
	// CallsPerDevice is how many calls one device has or hears at once in the first release.
	CallsPerDevice = 1
	// WaitCallsPerDay is how many calls waits answer on one line in a day.
	WaitCallsPerDay = 10
)

const (
	// HelloWait is how long a new connection may take to say hello.
	HelloWait = 5 * time.Second
	// SoundWait is how long new sound may take to go both ways.
	SoundWait = 8 * time.Second
	// ReturnWait is how long a call waits for its device after the sound is lost.
	ReturnWait = 20 * time.Second
	// EndedKeep is how long an ended call stays in the state.
	EndedKeep = 30 * time.Second
	// RingTime is how long a call rings before voicemail answers.
	RingTime = 25 * time.Second
	MaxCall  = 2 * time.Hour
	MaxWait  = 10 * time.Minute
	// MaxWaitCall is how long a call answered by a wait may last while no device has it.
	MaxWaitCall = 2 * time.Minute
	// WaitRing is how long a call rings before a wait that does not know where the code is answers it.
	WaitRing = 8 * time.Second
	// DialRepeat is how long a device may send the same dial again, DialMemory how long the server knows its key.
	DialRepeat = time.Minute
	DialMemory = time.Hour
)

// Close codes of the connection.
const (
	CloseInvalid   = 4000
	CloseVersion   = 4001
	CloseReplaced  = 4002
	CloseSignedOut = 4003
	CloseSlow      = 4004
	CloseFull      = 4005
)

// Returns says whether a device connects again by itself after its connection was closed with code.
func Returns(code int) bool {
	switch code {
	case CloseInvalid, CloseVersion, CloseReplaced, CloseSignedOut:
		return false
	}
	return true
}

var (
	ErrTooLarge  = errors.New("calls: message too large")
	ErrMalformed = errors.New("calls: malformed message")
	ErrVersion   = errors.New("calls: unknown version")
	ErrType      = errors.New("calls: unknown message type")

	idRe     = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	randomRe = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)
	toRe     = regexp.MustCompile(`^[0-9+*#(). -]{1,64}$`)
	dialRe   = regexp.MustCompile(`[0-9*#]`)
	keysRe   = regexp.MustCompile(`^[0-9*#A-D]{1,32}$`)
	sdpRe    = regexp.MustCompile(`^v=0\r?\n`)
	appRe    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)
)

// maxInt is the largest whole number a browser keeps exactly.
const maxInt = 1<<53 - 1

func malformed(what string) error { return fmt.Errorf("%w: %s", ErrMalformed, what) }

func goodText(s string, limit int) bool {
	return s != "" && optionalText(s, limit)
}

func optionalText(s string, limit int) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > limit {
		return false
	}
	return !slices.ContainsFunc([]rune(s), func(r rune) bool {
		return r < 0x20 || r >= 0x7f && r <= 0x9f || r >= 0x2028 && r <= 0x202e || r >= 0x2066 && r <= 0x2069
	})
}

func goodSDP(s string) bool { return len(s) <= MaxSDP && utf8.ValidString(s) && sdpRe.MatchString(s) }

func goodTime(ms int64) bool { return ms > 0 && ms <= maxInt }

func goodRequest(req int64) bool { return req > 0 && req <= maxInt }

func unique[T comparable](list []T) bool {
	seen := make(map[T]bool, len(list))
	for _, v := range list {
		if seen[v] {
			return false
		}
		seen[v] = true
	}
	return true
}
