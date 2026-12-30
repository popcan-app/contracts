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

	"github.com/popcan-app/contracts/id"
)

var update = flag.Bool("update", false, "rewrite golden files")

func TestRegistry(t *testing.T) {
	keys := Keys()
	if !slices.IsSortedFunc(keys, func(a, b Key) int { return strings.Compare(a.Name, b.Name) }) {
		t.Fatal("registry is not sorted")
	}
	kinds := map[Kind]int{}
	for i, k := range keys {
		if i > 0 && k.Name == keys[i-1].Name {
			t.Fatalf("%s twice", k.Name)
		}
		if k.Max < 1 || k.Step < 1 || k.Max%k.Step != 0 || (k.Kind == Flag) != (k.Max == 1) || (k.Once && k.Kind != Flag) {
			t.Fatalf("bad key %+v", k)
		}
		if KnownGauge(k.Name) != (k.Kind == Gauge) || KnownCounter(k.Name) == (k.Kind == Gauge) {
			t.Fatalf("%s is known in the wrong map", k.Name)
		}
		if got, ok := Lookup(k.Name); !ok || got != k {
			t.Fatalf("Lookup(%s) = %+v", k.Name, got)
		}
		kinds[k.Kind]++
	}
	if want := map[Kind]int{Flag: 63, Counter: 21, Gauge: 4}; !maps.Equal(kinds, want) {
		t.Fatalf("kinds = %v, want %v", kinds, want)
	}
	for _, r := range Relations() {
		if !KnownCounter(r.Part) || !KnownCounter(r.Whole) {
			t.Fatalf("relation %+v names an unknown counter", r)
		}
	}
	for _, name := range []string{"", "section.", "section.root", "devices.count", "Agent.day", "fail.phone.unknown"} {
		if KnownCounter(name) || KnownGauge(name) {
			t.Errorf("%q is known", name)
		}
	}
}

func TestKeysOfFamilies(t *testing.T) {
	tests := []struct {
		name string
		of   func(string) (string, bool)
		list []string
	}{
		{"section", KeySection, Sections()},
		{"phone fault", KeyPhoneFault, PhoneFaults()},
		{"agent fault", KeyAgentFault, AgentFaults()},
		{"agent tokens", KeyAgentTokens, Agents()},
	}
	for _, tt := range tests {
		for _, v := range tt.list {
			if key, ok := tt.of(v); !ok || !KnownCounter(key) {
				t.Errorf("%s %s: %q, %v", tt.name, v, key, ok)
			}
		}
		for _, v := range []string{"", "nope", "Home", "home/secret"} {
			if key, ok := tt.of(v); ok || key != "" {
				t.Errorf("%s %q gives %q", tt.name, v, key)
			}
		}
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
			line = strings.TrimSuffix(line, " |")
			documented = append(documented, line[:strings.LastIndex(line, " | ")])
		}
	}
	var want []string
	for _, k := range Keys() {
		kind := k.Kind.String()
		if k.Once {
			kind += ", once ever"
		}
		step := "exact"
		if k.Kind == Flag {
			step = "-"
		}
		if k.Step > 1 {
			step = "up to " + strconv.FormatInt(k.Step, 10)
			if k.Down {
				step = "down to " + strconv.FormatInt(k.Step, 10)
			}
		}
		want = append(want, fmt.Sprintf("| `%s` | %s | %d | %s", k.Name, kind, k.Max, step))
	}
	if !slices.Equal(documented, want) {
		t.Fatalf("README.md key table differs from the registry; want:\n%s", strings.Join(want, "\n"))
	}
}

func TestRound(t *testing.T) {
	tests := []struct {
		key         string
		total, want int64
	}{
		{KeyPhoneReadyMinutes, 59, 0},
		{KeyPhoneReadyMinutes, 60, 60},
		{KeyPhoneReadyMinutes, 1439, 1380},
		{KeyPhoneReadyMinutes, 1441, 1440},
		{KeyPhoneWatchMinutes, 1, 10},
		{KeyPhoneWatchMinutes, 1439, 1440},
		{KeyPhoneApps, 0, 0},
		{KeyPhoneApps, 31, 35},
		{KeyChatsStarted, 201, 200},
		{KeyAgentDay, 7, 1},
		{KeySkillsRuns, 13, 13},
		{KeyTasksRuns, -4, 0},
		{KeyTasksRuns, 1 << 62, 5000},
		{"agent.tokens.claude", 410_001, 420_000},
	}
	for _, tt := range tests {
		k, ok := Lookup(tt.key)
		if !ok {
			t.Fatalf("no key %s", tt.key)
		}
		if got := k.Round(tt.total); got != tt.want {
			t.Errorf("%s: Round(%d) = %d, want %d", tt.key, tt.total, got, tt.want)
		}
	}
	if (Key{}).Round(5) != 0 {
		t.Error("the zero key rounds to something")
	}
	if RoundTokens(1) != TokensStep || RoundTokens(0) != 0 || RoundTokens(MaxTokens+1) != MaxTokens {
		t.Error("RoundTokens")
	}
}

func sample() Batch {
	return Batch{
		V:        Version,
		Instance: "in_5kq2w8c9x3m1t7ba",
		Seq:      41,
		Server:   Server{Version: "0.7.0", Arch: ArchAMD64, Kind: MachineUnknown, Apps: []string{"immich", Other}},
		Days: []Day{
			{
				Date: "2026-12-04",
				Counters: map[string]int64{
					"agent.day": 1, "agent.tokens.claude": 420000, "backups.away": 1, "backups.made": 1, "chats.started": 5,
					"inbox.app_notes": 1, "panel.wide": 1, "phone.ready_minutes": 1380, "phone.updates": 1,
					"phone.watch_minutes": 40, "section.home": 1, "section.phone": 1, "section.tasks": 1, "section.usage": 1,
					"skills.runs": 14, "skills.runs_ok": 13, "tasks.runs": 10,
				},
				Models: map[string]int64{"claude-opus-5-6": 400000, Other: 20000},
				Gauges: map[string]int64{"machines.count": 1, "phone.apps": 35, "server_apps.count": 3, "skills.count": 5},
			},
			{Date: "2026-12-03"},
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
	if err != nil || dropped != nil || !reflect.DeepEqual(got, sample()) {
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
		{"unknown counter dropped", replace(`"chats.started"`, `"chats.secret"`), nil, "", []string{"chats.secret"}},
		{"unknown gauge dropped", replace(`"phone.apps"`, `"phone.hats"`), nil, "", []string{"phone.hats"}},
		{"counter in gauges dropped", replace(`"machines.count"`, `"agent.day"`), nil, "", []string{"agent.day"}},
		{"gauge in counters dropped", replace(`"tasks.runs"`, `"skills.count"`), nil, "", []string{"skills.count"}},
		{"unknown top-level field", replace(`"seq"`, `"extra":1,"seq"`), ErrShape, "json", nil},
		{"unknown server field", replace(`"arch"`, `"os":"x","arch"`), ErrShape, "json", nil},
		{"unknown day field", replace(`"date"`, `"mood":"x","date"`), ErrShape, "json", nil},
		{"field in another case", replace(`"seq"`, `"Seq"`), ErrShape, "json", nil},
		{"field twice", replace(`"seq"`, `"seq":1,"seq"`), ErrShape, "json", nil},
		{"counter twice", replace(`"agent.day"`, `"agent.day":1,"agent.day"`), ErrShape, "json", nil},
		{"model twice", replace(`"other":20000`, `"other":20000,"other":10000`), ErrShape, "json", nil},
		{"invalid UTF-8", replace(`"chats.started"`, "\"chats.\xff\""), ErrShape, "json", nil},
		{"trailing data", append(encode(t, sample()), []byte(` {}`)...), ErrShape, "json", nil},
		{"not json", []byte("v=2"), ErrShape, "json", nil},
		{"empty", nil, ErrShape, "json", nil},
		{"float counter", replace(`1380`, `1380.5`), ErrShape, "json", nil},
		{"overflowing counter", replace(`1380`, `99999999999999999999`), ErrShape, "json", nil},
		{"too large", bytes.Repeat([]byte(" "), MaxBody+1), ErrTooLarge, "", nil},
		{"v1", mutate(func(b *Batch) { b.V = 1 }), ErrShape, "v", nil},
		{"no instance", mutate(func(b *Batch) { b.Instance = "" }), ErrShape, "instance", nil},
		{"instance without prefix", mutate(func(b *Batch) { b.Instance = "5kq2w8c9x3m1t7ba" }), ErrShape, "instance", nil},
		{"instance upper case", mutate(func(b *Batch) { b.Instance = "in_5KQ2W8C9X3M1T7BA" }), ErrShape, "instance", nil},
		{"instance too long", mutate(func(b *Batch) { b.Instance = "in_" + strings.Repeat("a", 33) }), ErrShape, "instance", nil},
		{"seq zero", mutate(func(b *Batch) { b.Seq = 0 }), ErrShape, "seq", nil},
		{"no version", mutate(func(b *Batch) { b.Server.Version = "" }), ErrShape, "server.version", nil},
		{"version with control", mutate(func(b *Batch) { b.Server.Version = "0.7\x00" }), ErrShape, "server.version", nil},
		{"no arch", mutate(func(b *Batch) { b.Server.Arch = "" }), ErrShape, "server.arch", nil},
		{"unknown arch", mutate(func(b *Batch) { b.Server.Arch = "riscv64" }), ErrShape, "server.arch", nil},
		{"unknown machine", mutate(func(b *Batch) { b.Server.Kind = "Ann's MacBook" }), ErrShape, "server.kind", nil},
		{"no machine", mutate(func(b *Batch) { b.Server.Kind = "" }), ErrShape, "server.kind", nil},
		{"app with a path", mutate(func(b *Batch) { b.Server.Apps = []string{"../immich"} }), ErrShape, "server.apps", nil},
		{"app twice", mutate(func(b *Batch) { b.Server.Apps = []string{"immich", "immich"} }), ErrShape, "server.apps", nil},
		{"apps not sorted", mutate(func(b *Batch) { b.Server.Apps = []string{"memos", "immich"} }), ErrShape, "server.apps", nil},
		{"too many apps", mutate(func(b *Batch) {
			b.Server.Apps = nil
			for i := range MaxApps + 1 {
				b.Server.Apps = append(b.Server.Apps, fmt.Sprintf("app-%02d", i))
			}
		}), ErrShape, "server.apps", nil},
		{"no apps", mutate(func(b *Batch) { b.Server.Apps = nil }), nil, "", nil},
		{"no days", mutate(func(b *Batch) { b.Days = nil }), ErrShape, "days", nil},
		{"too many days", mutate(func(b *Batch) {
			b.Days = nil
			for i := range MaxDays + 1 {
				b.Days = append(b.Days, Day{Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i).Format(time.DateOnly)})
			}
		}), ErrShape, "days", nil},
		{"bad date", mutate(func(b *Batch) { b.Days[0].Date = "2026-12-4" }), ErrShape, "days.date", nil},
		{"duplicate date", mutate(func(b *Batch) { b.Days[1].Date = b.Days[0].Date }), ErrShape, "days.date", nil},
		{"zero counter", mutate(func(b *Batch) { b.Days[0].Counters["agent.day"] = 0 }), ErrShape, "days.counters", nil},
		{"negative counter", mutate(func(b *Batch) { b.Days[0].Counters["agent.day"] = -4 }), ErrShape, "days.counters", nil},
		{"counter finer than its step", mutate(func(b *Batch) { b.Days[0].Counters["phone.watch_minutes"] = 37 }), ErrShape, "days.counters", nil},
		{"exact tokens", mutate(func(b *Batch) { b.Days[0].Counters["agent.tokens.claude"] = 412_345 }), ErrShape, "days.counters", nil},
		{"negative gauge", mutate(func(b *Batch) { b.Days[0].Gauges["phone.apps"] = -5 }), ErrShape, "days.gauges", nil},
		{"gauge finer than its step", mutate(func(b *Batch) { b.Days[0].Gauges["phone.apps"] = 33 }), ErrShape, "days.gauges", nil},
		{"zero gauge", mutate(func(b *Batch) { b.Days[0].Gauges["phone.apps"] = 0 }), nil, "", nil},
		{"model with a path", mutate(func(b *Batch) { b.Days[0].Models["http://10.0.0.5/v1"] = TokensStep }), ErrShape, "days.models", nil},
		{"model with a space", mutate(func(b *Batch) { b.Days[0].Models["my model"] = TokensStep }), ErrShape, "days.models", nil},
		{"model name too long", mutate(func(b *Batch) { b.Days[0].Models[strings.Repeat("m", maxModel+1)] = TokensStep }), ErrShape, "days.models", nil},
		{"model with exact tokens", mutate(func(b *Batch) { b.Days[0].Models[Other] = 1 }), ErrShape, "days.models", nil},
		{"model without tokens", mutate(func(b *Batch) { b.Days[0].Models[Other] = 0 }), ErrShape, "days.models", nil},
		{"most models", mutate(func(b *Batch) { b.Days[0].Models = models(MaxModels) }), nil, "", nil},
		{"too many models", mutate(func(b *Batch) { b.Days[0].Models = models(MaxModels + 1) }), ErrShape, "days.models", nil},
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

func models(n int) map[string]int64 {
	m := map[string]int64{}
	for i := range n {
		m[fmt.Sprintf("model-%02d", i)] = TokensStep
	}
	return m
}

func TestFullBatchFits(t *testing.T) {
	b := sample()
	b.Server.Apps = nil
	for i := range MaxApps {
		b.Server.Apps = append(b.Server.Apps, fmt.Sprintf("%0*d", maxApp, i))
	}
	b.Days = nil
	for i := range MaxDays {
		d := Day{
			Date:     time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i).Format(time.DateOnly),
			Counters: map[string]int64{}, Models: map[string]int64{}, Gauges: map[string]int64{},
		}
		for _, k := range Keys() {
			if k.Kind == Gauge {
				d.Gauges[k.Name] = k.Max
			} else {
				d.Counters[k.Name] = k.Max
			}
		}
		for m := range MaxModels {
			d.Models[fmt.Sprintf("%0*d", maxModel, i*MaxModels+m)] = MaxTokens
		}
		b.Days = append(b.Days, d)
	}
	raw := encode(t, b)
	packed := gzipped(t, raw)
	if len(raw) > MaxBody || len(packed) > MaxCompressed {
		t.Fatalf("a full batch takes %d bytes, %d compressed", len(raw), len(packed))
	}
	if _, dropped, err := Decode(raw); err != nil || dropped != nil {
		t.Fatalf("dropped %v, err %v", dropped, err)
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
	type values = map[string]int64
	tests := []struct {
		name      string
		day, want Day
		clipped   []string
	}{
		{"within bounds", sample().Days[0], sample().Days[0], nil},
		{
			"every limit at once",
			Day{
				Counters: values{"agent.day": 9, "phone.ready_minutes": 1 << 50, "agent.tokens.other": 1 << 60},
				Models:   values{"m": 1 << 60, Other: TokensStep},
				Gauges:   values{"machines.count": 1 << 40, "phone.apps": 505},
			},
			Day{
				Counters: values{"agent.day": 1, "phone.ready_minutes": 1440, "agent.tokens.other": MaxTokens},
				Models:   values{"m": MaxTokens, Other: TokensStep},
				Gauges:   values{"machines.count": 16, "phone.apps": 500},
			},
			[]string{"agent.day", "agent.tokens.other", "m", "machines.count", "phone.apps", "phone.ready_minutes"},
		},
		{
			"no more good runs than runs",
			Day{Counters: values{"skills.runs": 3, "skills.runs_ok": 4, "repairs.done": 2, "repairs.fixed": 2}},
			Day{Counters: values{"skills.runs": 3, "skills.runs_ok": 3, "repairs.done": 2, "repairs.fixed": 2}},
			[]string{"skills.runs_ok"},
		},
		{
			"the whole is clipped first",
			Day{Counters: values{"repairs.done": 1000, "repairs.fixed": 1000}},
			Day{Counters: values{"repairs.done": 100, "repairs.fixed": 100}},
			[]string{"repairs.done", "repairs.fixed"},
		},
		{
			"a part without its whole goes",
			Day{Counters: values{"skills.runs_ok": 4, "repairs.fixed": 1}},
			Day{Counters: values{}},
			[]string{"repairs.fixed", "skills.runs_ok"},
		},
		{
			"negative values",
			Day{Counters: values{"tasks.runs": -1}, Models: values{"m": -1}, Gauges: values{"phone.apps": -3}},
			Day{Counters: values{}, Models: values{}, Gauges: values{"phone.apps": 0}},
			[]string{"m", "phone.apps", "tasks.runs"},
		},
		{"unknown keys untouched", Day{Counters: values{"x.y": 1 << 60}}, Day{Counters: values{"x.y": 1 << 60}}, nil},
		{"empty day", Day{}, Day{}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Clip(&tt.day); !slices.Equal(got, tt.clipped) {
				t.Fatalf("clipped = %v, want %v", got, tt.clipped)
			}
			if !reflect.DeepEqual(tt.day, tt.want) {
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
	intoKey, _ := id.DecodeID(into)
	oldInto, _ := id.EncodeBech32m("old", intoKey)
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
			"merged into another prefix", 409, `{"serverTime":"2026-12-05T10:00:00Z","error":"merged","into":"` + oldInto + `"}`,
			Answer{},
			false,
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
	f.Add([]byte(`{"v":2,"instance":"in_aaaaaaaa","seq":1,"server":{"version":"1","arch":"arm64","kind":"mac"},"days":[{"date":"2026-01-01","counters":{"x":1,"skills.runs_ok":2},"models":{"m":10000}}]}`))
	f.Add([]byte(`{"v":2,"seq":1,"seq":2}`))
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
			d := &b.Days[i]
			Clip(d)
			if d.validate(newIndex()) != nil || Clip(d) != nil {
				t.Fatalf("clipped day = %+v", d)
			}
			for _, r := range Relations() {
				if d.Counters[r.Part] > d.Counters[r.Whole] {
					t.Fatalf("%s above %s", r.Part, r.Whole)
				}
			}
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
