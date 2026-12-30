package check

import (
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	MaxSlug = 64
	MaxURL  = 512
)

func Slug(s string) bool {
	if s == "" || len(s) > MaxSlug {
		return false
	}
	for i := range len(s) {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		case (c == '.' || c == '_' || c == '-') && i > 0:
		default:
			return false
		}
	}
	return true
}

func Settle(v *string, known []string, neutral string) bool {
	if slices.Contains(known, *v) {
		return true
	}
	if !Slug(*v) {
		return false
	}
	*v = neutral
	return true
}

func Text(s string, maxRunes int, multiline bool) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > maxRunes {
		return false
	}
	for _, r := range s {
		if r == '\n' && multiline {
			continue
		}
		if unicode.IsControl(r) || BidiControl(r) || r == 0x2028 || r == 0x2029 {
			return false
		}
	}
	return true
}

func Shown(s string, maxRunes int, multiline bool) bool {
	if s == "" {
		return true
	}
	return Text(s, maxRunes, multiline) && strings.TrimFunc(s, Blank) == s && strings.IndexFunc(s, func(r rune) bool { return !Blank(r) }) >= 0
}

func Blank(r rune) bool {
	return unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) || (r >= 0xfe00 && r <= 0xfe0f)
}

func BidiControl(r rune) bool {
	return (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) || r == 0x200e || r == 0x200f || r == 0x061c
}

func Printable(s string, limit int) bool {
	if len(s) > limit {
		return false
	}
	for i := range len(s) {
		if s[i] < 0x21 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

func HTTPS(s string) bool {
	if s == "" || len(s) > MaxURL || !Printable(s, MaxURL) {
		return false
	}
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.Fragment == ""
}

func Date(s string) bool {
	if len(s) != len(time.DateOnly) {
		return false
	}
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

func Time(t time.Time) bool {
	_, offset := t.Zone()
	return !t.IsZero() && offset == 0 && t.Nanosecond() == 0 && t.Year() >= 2000 && t.Year() <= 9999
}
