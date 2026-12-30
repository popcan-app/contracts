package ingest

import (
	"slices"
	"strings"
	"time"
)

const (
	Version       = 2
	MaxBody       = 64 << 10
	MaxCompressed = 16 << 10
	MaxDays       = 20
	MaxPastDays   = 90
	MaxModels     = 8
	MaxApps       = 13
	Window        = 10 * time.Minute

	MaxFutureDays = 1
	maxInstance   = 32
	minInstance   = 8
	maxVersion    = 32
	maxApp        = 32
	maxModel      = 80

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
	Version string   `json:"version"`
	Arch    string   `json:"arch"`
	Kind    string   `json:"kind"`
	Apps    []string `json:"apps,omitempty"`
}

const (
	ArchAMD64 = "amd64"
	ArchARM64 = "arm64"

	MachineMac     = "mac"
	MachinePC      = "pc"
	MachineServer  = "server"
	MachineUnknown = "unknown"
)

func Archs() []string { return []string{ArchAMD64, ArchARM64} }

func Machines() []string {
	return []string{MachineMac, MachinePC, MachineServer, MachineUnknown}
}

type Day struct {
	Date     string           `json:"date"`
	Counters map[string]int64 `json:"counters,omitempty"`
	Models   map[string]int64 `json:"models,omitempty"`
	Gauges   map[string]int64 `json:"gauges,omitempty"`
}

func (b Batch) Validate() error { return b.validate(newIndex()) }

func (b Batch) validate(keys index) error {
	switch {
	case b.V != Version:
		return shape("v")
	case !validInstance(b.Instance):
		return shape("instance")
	case b.Seq < 1:
		return shape("seq")
	case len(b.Days) == 0 || len(b.Days) > MaxDays:
		return shape("days")
	}
	if err := b.Server.validate(); err != nil {
		return err
	}
	seen := make(map[string]bool, len(b.Days))
	for _, d := range b.Days {
		if _, err := time.Parse(time.DateOnly, d.Date); err != nil || len(d.Date) != len(time.DateOnly) || seen[d.Date] {
			return shape("days.date")
		}
		seen[d.Date] = true
		if err := d.validate(keys); err != nil {
			return err
		}
	}
	return nil
}

func (s Server) validate() error {
	switch {
	case !printable(s.Version, maxVersion) || s.Version == "":
		return shape("server.version")
	case !slices.Contains(Archs(), s.Arch):
		return shape("server.arch")
	case !slices.Contains(Machines(), s.Kind):
		return shape("server.kind")
	case len(s.Apps) > MaxApps:
		return shape("server.apps")
	}
	for i, app := range s.Apps {
		if !slug(app, maxApp) || (i > 0 && app <= s.Apps[i-1]) {
			return shape("server.apps")
		}
	}
	return nil
}

func (d Day) validate(keys index) error {
	for name, v := range d.Counters {
		if k, ok := keys.counter(name); !ok || v <= 0 || v%k.Step != 0 {
			return shape("days.counters")
		}
	}
	if len(d.Models) > MaxModels {
		return shape("days.models")
	}
	for model, v := range d.Models {
		if !ValidModel(model) || v <= 0 || v%TokensStep != 0 {
			return shape("days.models")
		}
	}
	for name, v := range d.Gauges {
		if k, ok := keys.gauge(name); !ok || v < 0 || v%k.Step != 0 {
			return shape("days.gauges")
		}
	}
	return nil
}

func RoundTokens(total int64) int64 { return round(total, MaxTokens, TokensStep, false) }

func ValidModel(s string) bool {
	if s == "" || len(s) > maxModel {
		return false
	}
	for i := range len(s) {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case (c == '.' || c == '_' || c == ':' || c == '@' || c == '-') && i > 0:
		default:
			return false
		}
	}
	return true
}

func (b Batch) ValidateDates(now time.Time) error {
	today := now.UTC().Truncate(24 * time.Hour)
	oldest := today.AddDate(0, 0, -MaxPastDays)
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
