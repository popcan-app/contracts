package ingest

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite golden files")

var v1Counters = []string{
	"devices.created", "devices.deleted", "devices.online_minutes", "devices.wakeups",
	"devices.image_updates", "devices.update_rollbacks", "devices.reconcile_recoveries", "devices.eco_minutes",
	"apps.installed",
	"screen.sessions", "screen.minutes", "screen.sessions_night",
	"clipboard.syncs",
	"clients.paired", "clients.pwa_installs",
	"notifications.captured", "notifications.forwarded", "notifications.replied", "notifications.dismissed", "notifications.digests",
	"mcp.calls", "mcp.agent_minutes", "mcp.actions", "mcp.takeovers",
	"skills.created", "skills.runs_ok", "skills.runs_failed", "skills.repaired",
	"snapshots.created", "snapshots.restored", "snapshots.restore_cancelled",
	"backups.exported", "backups.imported",
	"storage.critical_events",
	"dev.webview_sessions", "dev.frida_runs", "dev.logcat_opens", "dev.crashes_viewed", "dev.traffic_rules", "dev.routes_simulated",
	"panel.mascot_pokes", "panel.dark_theme",
}

var v2Counters = []string{
	"screen.rotations", "input.scrolls", "input.taps", "input.keys", "screen.minutes_landscape",
	"panel.sessions", "panel.minutes", "server.restarts",
}

var v2Gauges = []string{"devices.count", "devices.shade_only", "uptime.longest_device_minutes"}

func TestRegistry(t *testing.T) {
	keys := Keys()
	if !slices.IsSortedFunc(keys, func(a, b Key) int { return strings.Compare(a.Name, b.Name) }) {
		t.Fatal("registry is not sorted")
	}
	for i := 1; i < len(keys); i++ {
		if keys[i].Name == keys[i-1].Name {
			t.Fatalf("%s twice", keys[i].Name)
		}
	}
	for _, k := range keys {
		if k.Max <= 0 || (k.Kind != Counter && k.Kind != Gauge) || (k.PerDevice && k.Kind != Counter) {
			t.Fatalf("bad key %+v", k)
		}
	}
	for _, name := range append(slices.Clone(v1Counters), v2Counters...) {
		if !KnownCounter(name) || KnownGauge(name) {
			t.Errorf("%s is not a counter", name)
		}
	}
	for _, name := range v2Gauges {
		if !KnownGauge(name) || KnownCounter(name) {
			t.Errorf("%s is not a gauge", name)
		}
	}
	if want := len(v1Counters) + len(v2Counters) + len(v2Gauges); len(keys) != want {
		t.Fatalf("registry has %d keys, want %d", len(keys), want)
	}
	if _, ok := Lookup("uptime.longest_device_days"); ok {
		t.Fatal("the day-granular v1 gauge is still registered")
	}
}

func TestBoundsDocumented(t *testing.T) {
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, table, ok := strings.Cut(string(readme), "## Registry and bounds")
	if !ok {
		t.Fatal("README.md has no registry section")
	}
	var documented []string
	for line := range strings.SplitSeq(table, "\n") {
		if strings.HasPrefix(line, "| `") {
			documented = append(documented, line)
		}
	}
	var want []string
	for _, k := range Keys() {
		bound := strconv.FormatInt(k.Max, 10)
		if k.PerDevice {
			bound += " × devices.count"
		}
		want = append(want, fmt.Sprintf("| `%s` | %s | %s |", k.Name, k.Kind, bound))
	}
	if !slices.Equal(documented, want) {
		t.Fatalf("README.md key table differs from the registry; want:\n%s", strings.Join(want, "\n"))
	}
}

func TestKeyLimit(t *testing.T) {
	online, _ := Lookup(KeyOnlineMinutes)
	screen, _ := Lookup(KeyScreenMinutes)
	tests := []struct {
		key     Key
		devices int64
		want    int64
	}{
		{online, 0, 1440},
		{online, 3, 4320},
		{online, 10000, 1440 * MaxDevices},
		{online, -5, 1440},
		{screen, 3, 1440 * 8},
	}
	for _, tt := range tests {
		if got := tt.key.Limit(tt.devices); got != tt.want {
			t.Errorf("%s.Limit(%d) = %d, want %d", tt.key.Name, tt.devices, got, tt.want)
		}
	}
}

func sample() Batch {
	return Batch{
		V:        Version,
		Instance: "in_5kq2w8c9x3m1t7ba",
		Seq:      412,
		Server:   Server{Version: "0.7.0", Bundle: 18, Channel: "stable"},
		Days: []Day{
			{
				Date:     "2026-12-04",
				Online:   true,
				Counters: map[string]int64{"screen.rotations": 14, "input.scrolls": 830, "devices.online_minutes": 4320},
				Gauges:   map[string]int64{"uptime.longest_device_minutes": 59040, "devices.count": 3},
			},
			{Date: "2026-12-03", Online: false},
		},
	}
}

func encode(t *testing.T, b any) []byte {
	t.Helper()
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestGolden(t *testing.T) {
	raw, err := json.MarshalIndent(sample(), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')
	path := filepath.Join("testdata", "batch.golden.json")
	if *update {
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, want) {
		t.Fatalf("batch encoding changed; run go test ./ingest -update if intended:\n%s", raw)
	}
	got, dropped, err := Decode(want)
	if err != nil || len(dropped) != 0 || !reflect.DeepEqual(got, sample()) {
		t.Fatalf("golden does not decode back: %+v %v %v", got, dropped, err)
	}
}

func TestDecode(t *testing.T) {
	mutate := func(f func(*Batch)) []byte {
		b := sample()
		f(&b)
		return encode(t, b)
	}
	replace := func(old, repl string) []byte {
		return []byte(strings.Replace(string(encode(t, sample())), old, repl, 1))
	}
	tests := []struct {
		name    string
		body    []byte
		err     error
		field   string
		dropped []string
	}{
		{"valid", encode(t, sample()), nil, "", nil},
		{"unknown counter dropped", replace(`"input.scrolls"`, `"input.swipes"`), nil, "", []string{"input.swipes"}},
		{"unknown gauge dropped", replace(`"devices.count"`, `"devices.hats"`), nil, "", []string{"devices.hats"}},
		{"counter in gauges dropped", replace(`"devices.count"`, `"devices.online_minutes"`), nil, "", []string{"devices.online_minutes"}},
		{"unknown top-level field", replace(`"seq"`, `"extra":1,"seq"`), ErrShape, "json", nil},
		{"unknown server field", replace(`"channel"`, `"os":"x","channel"`), ErrShape, "json", nil},
		{"unknown day field", replace(`"online"`, `"mood":"x","online"`), ErrShape, "json", nil},
		{"trailing data", append(encode(t, sample()), []byte(` {}`)...), ErrShape, "json", nil},
		{"not json", []byte("v=2"), ErrShape, "json", nil},
		{"empty", nil, ErrShape, "json", nil},
		{"float counter", replace(`830`, `830.5`), ErrShape, "json", nil},
		{"overflowing counter", replace(`830`, `99999999999999999999`), ErrShape, "json", nil},
		{"too large", bytes.Repeat([]byte(" "), MaxBody+1), ErrTooLarge, "", nil},
		{"v1", mutate(func(b *Batch) { b.V = 1 }), ErrShape, "v", nil},
		{"no instance", mutate(func(b *Batch) { b.Instance = "" }), ErrShape, "instance", nil},
		{"instance without prefix", mutate(func(b *Batch) { b.Instance = "5kq2w8c9x3m1t7ba" }), ErrShape, "instance", nil},
		{"instance upper case", mutate(func(b *Batch) { b.Instance = "in_5KQ2W8C9X3M1T7BA" }), ErrShape, "instance", nil},
		{"instance too long", mutate(func(b *Batch) { b.Instance = "in_" + strings.Repeat("a", 33) }), ErrShape, "instance", nil},
		{"seq zero", mutate(func(b *Batch) { b.Seq = 0 }), ErrShape, "seq", nil},
		{"no version", mutate(func(b *Batch) { b.Server.Version = "" }), ErrShape, "server.version", nil},
		{"version with control", mutate(func(b *Batch) { b.Server.Version = "0.7\x00" }), ErrShape, "server.version", nil},
		{"negative bundle", mutate(func(b *Batch) { b.Server.Bundle = -1 }), ErrShape, "server.bundle", nil},
		{"bad channel", mutate(func(b *Batch) { b.Server.Channel = "Stable!" }), ErrShape, "server.channel", nil},
		{"no days", mutate(func(b *Batch) { b.Days = nil }), ErrShape, "days", nil},
		{"too many days", mutate(func(b *Batch) {
			b.Days = nil
			for i := range MaxDays + 1 {
				b.Days = append(b.Days, Day{Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i).Format(time.DateOnly)})
			}
		}), ErrShape, "days", nil},
		{"bad date", mutate(func(b *Batch) { b.Days[0].Date = "2026-12-4" }), ErrShape, "days.date", nil},
		{"duplicate date", mutate(func(b *Batch) { b.Days[1].Date = b.Days[0].Date }), ErrShape, "days.date", nil},
		{"zero counter", mutate(func(b *Batch) { b.Days[0].Counters["input.taps"] = 0 }), ErrShape, "days.counters", nil},
		{"negative counter", mutate(func(b *Batch) { b.Days[0].Counters["input.taps"] = -4 }), ErrShape, "days.counters", nil},
		{"negative gauge", mutate(func(b *Batch) { b.Days[0].Gauges["devices.count"] = -1 }), ErrShape, "days.gauges", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, dropped, err := Decode(tt.body)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			var se *ShapeError
			if tt.field != "" && (!errors.As(err, &se) || se.Field != tt.field) {
				t.Fatalf("err = %v, want field %s", err, tt.field)
			}
			if !slices.Equal(dropped, tt.dropped) {
				t.Fatalf("dropped = %v, want %v", dropped, tt.dropped)
			}
			if err == nil {
				for _, d := range got.Days {
					for k := range d.Counters {
						if !KnownCounter(k) {
							t.Fatalf("unknown counter %s kept", k)
						}
					}
					for k := range d.Gauges {
						if !KnownGauge(k) {
							t.Fatalf("unknown gauge %s kept", k)
						}
					}
				}
			}
		})
	}
}

func TestDroppedCapped(t *testing.T) {
	b := sample()
	for i := range 200 {
		b.Days[0].Counters[fmt.Sprintf("x.k%03d", i)] = 1
	}
	_, dropped, err := Decode(encode(t, b))
	if err != nil || len(dropped) != maxDropped || !slices.IsSorted(dropped) {
		t.Fatalf("dropped = %d, %v", len(dropped), err)
	}
}

func TestValidateDates(t *testing.T) {
	now := time.Date(2026, 12, 5, 23, 59, 0, 0, time.UTC)
	tests := []struct {
		date string
		ok   bool
	}{
		{"2026-12-05", true},
		{"2026-12-06", true},
		{"2026-12-07", false},
		{"2026-09-06", true},
		{"2026-09-05", false},
		{"1970-01-01", false},
	}
	for _, tt := range tests {
		b := Batch{Days: []Day{{Date: tt.date}}}
		if err := b.ValidateDates(now); (err == nil) != tt.ok || (err != nil && !errors.Is(err, ErrDate)) {
			t.Errorf("%s: err = %v", tt.date, err)
		}
	}
}

func TestClip(t *testing.T) {
	tests := []struct {
		name     string
		day      Day
		want     Day
		clipped  []string
		describe string
	}{
		{
			name: "within bounds",
			day:  Day{Counters: map[string]int64{"devices.online_minutes": 4320}, Gauges: map[string]int64{"devices.count": 3}},
			want: Day{Counters: map[string]int64{"devices.online_minutes": 4320}, Gauges: map[string]int64{"devices.count": 3}},
		},
		{
			name:    "online minutes per device",
			day:     Day{Counters: map[string]int64{"devices.online_minutes": 5000}, Gauges: map[string]int64{"devices.count": 3}},
			want:    Day{Counters: map[string]int64{"devices.online_minutes": 4320}, Gauges: map[string]int64{"devices.count": 3}},
			clipped: []string{"devices.online_minutes"},
		},
		{
			name:    "online minutes without a device count",
			day:     Day{Counters: map[string]int64{"devices.online_minutes": 5000}},
			want:    Day{Counters: map[string]int64{"devices.online_minutes": 1440}},
			clipped: []string{"devices.online_minutes"},
		},
		{
			name: "every limit at once",
			day: Day{
				Counters: map[string]int64{"devices.online_minutes": 1 << 40, "screen.minutes": 99999, "screen.minutes_landscape": 99999, "input.taps": 1 << 50},
				Gauges:   map[string]int64{"devices.count": 100000, "devices.shade_only": 100000, "uptime.longest_device_minutes": 1 << 60},
			},
			want: Day{
				Counters: map[string]int64{"devices.online_minutes": 1440 * 256, "screen.minutes": 11520, "screen.minutes_landscape": 11520, "input.taps": 1000000},
				Gauges:   map[string]int64{"devices.count": 256, "devices.shade_only": 256, "uptime.longest_device_minutes": 576000},
			},
			clipped: []string{"devices.count", "devices.online_minutes", "devices.shade_only", "input.taps", "screen.minutes", "screen.minutes_landscape", "uptime.longest_device_minutes"},
		},
		{
			name:    "landscape never exceeds screen minutes",
			day:     Day{Counters: map[string]int64{"screen.minutes": 30, "screen.minutes_landscape": 40}},
			want:    Day{Counters: map[string]int64{"screen.minutes": 30, "screen.minutes_landscape": 30}},
			clipped: []string{"screen.minutes_landscape"},
		},
		{
			name:    "shade-only devices never exceed devices",
			day:     Day{Gauges: map[string]int64{"devices.count": 2, "devices.shade_only": 5}},
			want:    Day{Gauges: map[string]int64{"devices.count": 2, "devices.shade_only": 2}},
			clipped: []string{"devices.shade_only"},
		},
		{
			name:    "negative values",
			day:     Day{Counters: map[string]int64{"input.taps": -1}, Gauges: map[string]int64{"devices.count": -3}},
			want:    Day{Counters: map[string]int64{"input.taps": 0}, Gauges: map[string]int64{"devices.count": 0}},
			clipped: []string{"devices.count", "input.taps"},
		},
		{
			name: "unknown keys untouched",
			day:  Day{Counters: map[string]int64{"x.y": 1 << 60}},
			want: Day{Counters: map[string]int64{"x.y": 1 << 60}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Clip(&tt.day)
			if !slices.Equal(got, tt.clipped) {
				t.Fatalf("clipped = %v, want %v", got, tt.clipped)
			}
			if !maps.Equal(tt.day.Counters, tt.want.Counters) || !maps.Equal(tt.day.Gauges, tt.want.Gauges) {
				t.Fatalf("day = %+v, want %+v", tt.day, tt.want)
			}
		})
	}
}

func gzipped(t testing.TB, raw []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if _, err := zw.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestInflate(t *testing.T) {
	plain := encode(t, sample())
	bomb := gzipped(t, bytes.Repeat([]byte("0"), 10<<20))
	var big []byte
	for block := sha256.Sum256(nil); len(big) <= MaxCompressed; block = sha256.Sum256(block[:]) {
		big = append(big, block[:]...)
	}
	tests := []struct {
		name     string
		body     []byte
		encoding string
		want     []byte
		err      error
	}{
		{"identity", plain, "", plain, nil},
		{"explicit identity", plain, "identity", plain, nil},
		{"gzip", gzipped(t, plain), "gzip", plain, nil},
		{"gzip upper case", gzipped(t, plain), " GZIP ", plain, nil},
		{"gzip bomb", bomb, "gzip", nil, ErrTooLarge},
		{"compressed too large", gzipped(t, big), "gzip", nil, ErrTooLarge},
		{"plain too large", bytes.Repeat([]byte("a"), MaxBody+1), "", nil, ErrTooLarge},
		{"corrupt gzip", []byte("not gzip at all"), "gzip", nil, ErrEncoding},
		{"truncated gzip", gzipped(t, plain)[:20], "gzip", nil, ErrEncoding},
		{"deflate", plain, "deflate", nil, ErrEncoding},
		{"br", plain, "br", nil, ErrEncoding},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Inflate(tt.body, tt.encoding)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if !bytes.Equal(got, tt.want) {
				t.Fatalf("got %d bytes", len(got))
			}
		})
	}
	if len(bomb) > MaxCompressed {
		t.Fatalf("the bomb fixture is %d bytes and no longer tests the decoded cap", len(bomb))
	}
}

func TestErrorKinds(t *testing.T) {
	tests := []struct {
		kind ErrorKind
		want int
	}{
		{KindSignature, http.StatusUnauthorized},
		{KindClock, http.StatusUnauthorized},
		{KindMerged, http.StatusConflict},
		{KindDeleted, http.StatusGone},
		{KindTooLarge, http.StatusRequestEntityTooLarge},
		{KindShape, http.StatusUnprocessableEntity},
		{KindRateLimited, http.StatusTooManyRequests},
		{KindUnavailable, http.StatusServiceUnavailable},
		{"teapot", 0},
	}
	for _, tt := range tests {
		if got := tt.kind.Status(); got != tt.want {
			t.Errorf("%s.Status() = %d, want %d", tt.kind, got, tt.want)
		}
	}
}

func TestDecodeAnswer(t *testing.T) {
	at := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	into := "pop1l0pu5syp60vms2keyz0c6d2z2d8zhph8n7ed20qaf4anjkj28a9snqs6cv"
	legacyInto := "molo1l0pu5syp60vms2keyz0c6d2z2d8zhph8n7ed20qaf4anjkj28a9s7shtqh"
	tests := []struct {
		name   string
		status int
		body   string
		want   Answer
		ok     bool
	}{
		{
			"accepted", 202, `{"serverTime":"2026-12-05T10:00:00Z","accepted":true,"dropped":["x.y"]}`,
			Answer{Status: 202, ServerTime: at, Accepted: true, Dropped: []string{"x.y"}},
			true,
		},
		{"accepted false", 202, `{"serverTime":"2026-12-05T10:00:00Z","accepted":false}`, Answer{}, false},
		{
			"rate limited", 429, `{"serverTime":"2026-12-05T10:00:00Z","error":"rate_limited","retryAfter":60}`,
			Answer{Status: 429, ServerTime: at, Error: KindRateLimited, RetryAfter: time.Minute},
			true,
		},
		{
			"merged", 409, `{"serverTime":"2026-12-05T10:00:00Z","error":"merged","into":"` + into + `"}`,
			Answer{Status: 409, ServerTime: at, Error: KindMerged, Into: into},
			true,
		},
		{
			"merged into a legacy id", 409, `{"serverTime":"2026-12-05T10:00:00Z","error":"merged","into":"` + legacyInto + `"}`,
			Answer{Status: 409, ServerTime: at, Error: KindMerged, Into: into},
			true,
		},
		{"merged into garbage", 409, `{"serverTime":"2026-12-05T10:00:00Z","error":"merged","into":"pop1x"}`, Answer{}, false},
		{"merged into hostile text", 409, `{"serverTime":"2026-12-05T10:00:00Z","error":"merged","into":"\u202e<script>"}`, Answer{}, false},
		{"merged without into", 409, `{"serverTime":"2026-12-05T10:00:00Z","error":"merged"}`, Answer{}, false},
		{"into on another kind", 410, `{"serverTime":"2026-12-05T10:00:00Z","error":"deleted","into":"pop1x"}`, Answer{}, false},
		{"status mismatch", 503, `{"serverTime":"2026-12-05T10:00:00Z","error":"rate_limited"}`, Answer{}, false},
		{"huge retry", 503, `{"serverTime":"2026-12-05T10:00:00Z","error":"unavailable","retryAfter":99999999}`, Answer{}, false},
		{"negative retry", 503, `{"serverTime":"2026-12-05T10:00:00Z","error":"unavailable","retryAfter":-1}`, Answer{}, false},
		{"unknown field", 422, `{"serverTime":"2026-12-05T10:00:00Z","error":"shape","x":1}`, Answer{}, false},
		{"html", 502, `<html>bad gateway</html>`, Answer{}, false},
		{"oversized", 202, strings.Repeat(" ", MaxAnswer+1), Answer{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := DecodeAnswer(tt.status, []byte(tt.body))
			if (err == nil) != tt.ok {
				t.Fatalf("err = %v", err)
			}
			if err != nil && !errors.Is(err, ErrAnswer) {
				t.Fatalf("err = %v, want ErrAnswer", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func FuzzDecode(f *testing.F) {
	golden, err := os.ReadFile(filepath.Join("testdata", "batch.golden.json"))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(golden)
	f.Add([]byte(`{"v":2}`))
	f.Add([]byte(`{"v":2,"instance":"in_aaaaaaaa","seq":1,"server":{"version":"1","bundle":0,"channel":"dev"},"days":[{"date":"2026-01-01","online":true,"counters":{"x":1}}]}`))
	f.Add([]byte(`[]`))
	f.Fuzz(func(t *testing.T, body []byte) {
		b, dropped, err := Decode(body)
		if err != nil {
			if !errors.Is(err, ErrShape) && !errors.Is(err, ErrTooLarge) {
				t.Fatalf("err = %v", err)
			}
			return
		}
		if err := b.Validate(); err != nil {
			t.Fatalf("decoded batch fails Validate: %v", err)
		}
		if len(dropped) > maxDropped || !slices.IsSorted(dropped) {
			t.Fatalf("dropped = %v", dropped)
		}
		for i := range b.Days {
			Clip(&b.Days[i])
		}
	})
}

func FuzzInflate(f *testing.F) {
	plain := []byte(`{"v":2}`)
	f.Add(plain, "")
	f.Add(gzipped(f, plain), "gzip")
	f.Add([]byte{0x1f, 0x8b, 8, 0, 0, 0, 0, 0}, "gzip")
	f.Fuzz(func(t *testing.T, body []byte, encoding string) {
		out, err := Inflate(body, encoding)
		if err == nil && len(out) > MaxBody {
			t.Fatalf("inflated %d bytes", len(out))
		}
	})
}

func FuzzDecodeAnswer(f *testing.F) {
	f.Add(202, []byte(`{"serverTime":"2026-12-05T10:00:00Z","accepted":true}`))
	f.Add(429, []byte(`{"serverTime":"2026-12-05T10:00:00Z","error":"rate_limited","retryAfter":60}`))
	f.Add(409, []byte(`{"serverTime":"2026-12-05T10:00:00Z","error":"merged","into":"pop1x"}`))
	f.Fuzz(func(t *testing.T, status int, body []byte) {
		a, err := DecodeAnswer(status, body)
		if err == nil && (a.RetryAfter < 0 || len(a.Dropped) > maxDropped) {
			t.Fatalf("accepted %+v", a)
		}
	})
}
