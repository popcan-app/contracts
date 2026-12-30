package check

import (
	"strings"
	"testing"
	"time"
)

func TestSettle(t *testing.T) {
	known := []string{"open", "closed"}
	for _, tt := range []struct {
		in, want string
		ok       bool
	}{
		{"open", "open", true},
		{"paused", "neutral", true},
		{"later-word.2", "neutral", true},
		{"", "", false},
		{"Open", "Open", false},
		{"a b", "a b", false},
		{"open\u202e", "open\u202e", false},
		{strings.Repeat("a", MaxSlug+1), strings.Repeat("a", MaxSlug+1), false},
	} {
		got := tt.in
		if ok := Settle(&got, known, "neutral"); ok != tt.ok || got != tt.want {
			t.Errorf("Settle(%q) = %q, %v", tt.in, got, ok)
		}
	}
}

func TestText(t *testing.T) {
	for _, tt := range []struct {
		in                 string
		line, lines, shown bool
	}{
		{"plain", true, true, true},
		{"", true, true, true},
		{"two\nlines", false, true, false},
		{" padded", true, true, false},
		{"\u200b", true, true, false},
		{"tab\t", false, false, false},
		{"bell\a", false, false, false},
		{"\u202eleft", false, false, false},
		{"\u2066a\u2069", false, false, false},
		{"a\u2028b", false, false, false},
		{"\xff", false, false, false},
		{strings.Repeat("я", 10), true, true, true},
		{strings.Repeat("я", 11), false, false, false},
	} {
		if Text(tt.in, 10, false) != tt.line || Text(tt.in, 10, true) != tt.lines || Shown(tt.in, 10, false) != tt.shown {
			t.Errorf("%q: %v %v %v", tt.in, Text(tt.in, 10, false), Text(tt.in, 10, true), Shown(tt.in, 10, false))
		}
	}
}

func TestTime(t *testing.T) {
	good := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	for name, tt := range map[string]struct {
		at time.Time
		ok bool
	}{
		"whole second":      {good, true},
		"fraction":          {good.Add(time.Millisecond), false},
		"another zone":      {good.In(time.FixedZone("x", 3600)), false},
		"zero":              {time.Time{}, false},
		"before the epoch":  {good.AddDate(-100, 0, 0), false},
		"five-digit year":   {good.AddDate(8000, 0, 0), false},
		"zone of no offset": {good.In(time.FixedZone("", 0)), true},
	} {
		if Time(tt.at) != tt.ok {
			t.Errorf("%s: %v", name, Time(tt.at))
		}
	}
}

func TestHTTPS(t *testing.T) {
	for in, want := range map[string]bool{
		"https://example.test/a?b=c": true, "http://example.test": false, "https://": false, "https://u:p@example.test": false,
		"https://example.test/#x": false, "javascript:alert(1)": false, "": false, "https://example.test/\u202e": false,
		"https://example.test/" + strings.Repeat("a", MaxURL): false,
	} {
		if HTTPS(in) != want {
			t.Errorf("HTTPS(%q) = %v", in, !want)
		}
	}
}
