package bundle

import (
	"math"
	"regexp"
	"time"

	"github.com/popcan-app/contracts/internal/check"
)

const (
	maxShort = 64

	maxLocaleKey = 64
)

var localeRe = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z][a-z]{3})?(-([A-Z]{2}|[0-9]{3}))?$`)

func localeOK(s string) bool { return localeRe.MatchString(s) }

func hexColorOK(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func optionalTimeOK(t time.Time) bool { return t.IsZero() || check.Time(t) }

func currencyOK(s string) bool {
	if len(s) != 3 {
		return false
	}
	for i := range 3 {
		if s[i] < 'A' || s[i] > 'Z' {
			return false
		}
	}
	return true
}

func luminance(hex string) float64 {
	channel := func(i int) float64 {
		v := float64(hexNibble(hex[i])<<4|hexNibble(hex[i+1])) / 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(1) + 0.7152*channel(3) + 0.0722*channel(5)
}

func hexNibble(c byte) int {
	if c >= 'a' {
		return int(c-'a') + 10
	}
	return int(c - '0')
}

func contrastAtLeast(a, b string, minRatio float64) bool {
	if !hexColorOK(a) || !hexColorOK(b) {
		return false
	}
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la+0.05)/(lb+0.05) >= minRatio
}
