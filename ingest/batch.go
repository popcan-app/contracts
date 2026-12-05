package ingest

import (
	"strings"
	"time"
)

const (
	Version       = 2
	MaxBody       = 64 << 10
	MaxCompressed = 16 << 10
	MaxDays       = 90
	Window        = 10 * time.Minute

	MaxFutureDays = 1
	maxInstance   = 32
	minInstance   = 8
	maxVersion    = 32
	maxChannel    = 16

	PathBatches = "/v2/batches"
	PathMerges  = "/v2/merges"
)

func PathDelete(id string) string { return "/v2/ids/" + id + "/delete" }
func PathExport(id string) string { return "/v2/ids/" + id + "/export" }

type Batch struct {
	V        int    `json:"v"`
	Instance string `json:"instance"`
	Seq      int64  `json:"seq"`
	Server   Server `json:"server"`
	Days     []Day  `json:"days"`
}

type Server struct {
	Version string `json:"version"`
	Bundle  int64  `json:"bundle"`
	Channel string `json:"channel"`
}

type Day struct {
	Date     string           `json:"date"`
	Online   bool             `json:"online"`
	Counters map[string]int64 `json:"counters,omitempty"`
	Gauges   map[string]int64 `json:"gauges,omitempty"`
}

func (b Batch) Validate() error {
	switch {
	case b.V != Version:
		return shape("v")
	case !validInstance(b.Instance):
		return shape("instance")
	case b.Seq < 1:
		return shape("seq")
	case !printable(b.Server.Version, maxVersion) || b.Server.Version == "":
		return shape("server.version")
	case b.Server.Bundle < 0:
		return shape("server.bundle")
	case !slug(b.Server.Channel, maxChannel):
		return shape("server.channel")
	case len(b.Days) == 0 || len(b.Days) > MaxDays:
		return shape("days")
	}
	seen := make(map[string]bool, len(b.Days))
	for _, d := range b.Days {
		if _, err := time.Parse(time.DateOnly, d.Date); err != nil || len(d.Date) != len(time.DateOnly) {
			return shape("days.date")
		}
		if seen[d.Date] {
			return shape("days.date")
		}
		seen[d.Date] = true
		for k, v := range d.Counters {
			if !KnownCounter(k) || v <= 0 {
				return shape("days.counters")
			}
		}
		for k, v := range d.Gauges {
			if !KnownGauge(k) || v < 0 {
				return shape("days.gauges")
			}
		}
	}
	return nil
}

func (b Batch) ValidateDates(now time.Time) error {
	today := now.UTC().Truncate(24 * time.Hour)
	oldest := today.AddDate(0, 0, -MaxDays)
	newest := today.AddDate(0, 0, MaxFutureDays)
	for _, d := range b.Days {
		t, err := time.Parse(time.DateOnly, d.Date)
		if err != nil || t.Before(oldest) || t.After(newest) {
			return ErrDate
		}
	}
	return nil
}

func validInstance(s string) bool {
	rest, ok := strings.CutPrefix(s, "in_")
	if !ok || len(rest) < minInstance || len(rest) > maxInstance {
		return false
	}
	for i := range len(rest) {
		c := rest[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

func printable(s string, limit int) bool {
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

func slug(s string, limit int) bool {
	if s == "" || len(s) > limit {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}
