package bundle

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func sampleModels() *Models {
	return &Models{
		Version: 12, ChangedAt: now,
		List: []Model{
			{
				Maker: "acme", ID: "acme-large-2", Name: "Acme Large 2", Aliases: []string{"acme-large-2-20261101", "acme-large-2.0"},
				Context: 1_000_000, Can: []string{CanImages, CanPDF, CanThinking, CanTools}, Levels: []string{LevelLow, LevelMedium, LevelHigh},
				Prices: []Price{
					{
						From:  "2026-11-01",
						Input: 2_000_000, Output: 10_000_000, CacheRead: new(int64(200_000)), CacheWrite: new(int64(2_500_000)), CacheWrite1h: new(int64(4_000_000)),
						Tiers: []Tier{{Above: 200_000, Input: 4_000_000, Output: 15_000_000, CacheRead: new(int64(400_000))}},
					},
					{From: "2027-01-01", Input: 3_000_000, Output: 12_000_000, CacheRead: new(int64(0))},
				},
			},
			{
				Maker: "acme", ID: "acme-old-1", Name: "Acme Old 1", Context: 128_000, Can: []string{CanTools}, Retired: true,
				Prices: []Price{{From: "2026-11-01", Input: 500_000, Output: 1_500_000}},
			},
			{
				Maker: "example", ID: "example-vectors", Name: "Example Vectors", Context: 8192, Can: []string{CanVectors},
				Prices: []Price{{From: "2026-11-01", Input: 20_000}},
			},
		},
		Sources: []Source{{
			Name: "Example Price List", URL: "https://prices.example.test", License: "MIT",
			Copyright: "Copyright (c) 2026 Example", Notice: "MIT License\n\nCopyright (c) 2026 Example\n\nPermission is hereby granted.",
		}},
	}
}

func sampleAdvice() []Advice {
	return []Advice{
		{
			For: ForEveryday, Connection: ConnectionAnthropic, Model: "acme-large-2", Ref: "acme-large-2", Level: LevelMedium,
			Why:  map[string]string{"en": "Good answers at a middling price.", "de": "Gute Antworten zu mittlerem Preis."},
			Task: &Task{Input: 40_000, CacheRead: 30_000, Output: 2_000}, CheckedOn: "2026-12-01",
		},
		{For: ForPictures, Connection: ConnectionOpenAI, Model: "picture-2", Why: map[string]string{"en": "Sharp text in pictures."}, CheckedOn: "2026-12-01"},
		{For: ForPictures, Connection: ConnectionOpenAI, Model: "picture-1", Why: map[string]string{"en": "Cheaper."}, CheckedOn: "2026-12-01"},
	}
}

func TestModelsValidate(t *testing.T) {
	large := func(m *Models) *Model { return &m.List[0] }
	tests := []struct {
		name  string
		edit  func(m *Models)
		field string
	}{
		{"sample", func(*Models) {}, ""},
		{"maker nobody knows yet", func(m *Models) { m.List[2].Maker = "zeta" }, ""},
		{"version 0", func(m *Models) { m.Version = 0 }, "models.version"},
		{"no time", func(m *Models) { m.ChangedAt = time.Time{} }, "models.changedAt"},
		{"no models", func(m *Models) { m.List = nil }, "models.list"},
		{"not sorted", func(m *Models) { m.List[0], m.List[1] = m.List[1], m.List[0] }, "models.list"},
		{"most models", func(m *Models) { m.List = manyModels(MaxModels) }, ""},
		{"too many models", func(m *Models) { m.List = manyModels(MaxModels + 1) }, "models.list"},
		{"maker with a space", func(m *Models) { large(m).Maker = "a b" }, "models.list.maker"},
		{"maker too long", func(m *Models) { large(m).Maker = strings.Repeat("a", 33) }, "models.list.maker"},
		{"id with a path", func(m *Models) { large(m).ID = "../acme" }, "models.list.id"},
		{"id with a slash", func(m *Models) { large(m).ID = "acme/large" }, "models.list.id"},
		{"id is the word for all others", func(m *Models) { large(m).ID = "other" }, "models.list.id"},
		{"longest id", func(m *Models) { m.List[2].ID = strings.Repeat("e", 80) }, ""},
		{"id too long", func(m *Models) { m.List[2].ID = strings.Repeat("e", 81) }, "models.list.id"},
		{"two makers, one id", func(m *Models) { m.List[2].ID = "acme-large-2" }, "models.list.id"},
		{"alias takes over another model", func(m *Models) { m.List[2].Aliases = []string{"acme-large-2"} }, "models.list.id"},
		{"alias of two models", func(m *Models) { m.List[2].Aliases = []string{"acme-large-2.0"} }, "models.list.id"},
		{"alias is the id", func(m *Models) { large(m).Aliases = []string{"acme-large-2"} }, "models.list.id"},
		{"aliases not sorted", func(m *Models) { slices.Reverse(large(m).Aliases) }, "models.list.aliases"},
		{"alias with a space", func(m *Models) { large(m).Aliases = []string{"a b"} }, "models.list.aliases"},
		{"most aliases", func(m *Models) { large(m).Aliases = numbered(MaxAliases) }, ""},
		{"too many aliases", func(m *Models) { large(m).Aliases = numbered(MaxAliases + 1) }, "models.list.aliases"},
		{"no name", func(m *Models) { large(m).Name = "" }, "models.list.name"},
		{"name with a bidi control", func(m *Models) { large(m).Name = "Acme\u202e" }, "models.list.name"},
		{"name too long", func(m *Models) { large(m).Name = strings.Repeat("a", 81) }, "models.list.name"},
		{"no context", func(m *Models) { large(m).Context = 0 }, "models.list.context"},
		{"context too large", func(m *Models) { large(m).Context = MaxContext + 1 }, "models.list.context"},
		{"unknown ability", func(m *Models) { large(m).Can = []string{"smell"} }, "models.list.can"},
		{"ability twice", func(m *Models) { large(m).Can = []string{CanTools, CanTools} }, "models.list.can"},
		{"levels out of order", func(m *Models) { large(m).Levels = []string{LevelHigh, LevelLow} }, "models.list.levels"},
		{"no price", func(m *Models) { large(m).Prices = nil }, "models.list.prices"},
		{"most prices", func(m *Models) { large(m).Prices = manyPrices(MaxPrices) }, ""},
		{"too many prices", func(m *Models) { large(m).Prices = manyPrices(MaxPrices + 1) }, "models.list.prices"},
		{"day twice", func(m *Models) { large(m).Prices[1].From = "2026-11-01" }, "models.list.prices.from"},
		{"day that is none", func(m *Models) { large(m).Prices[1].From = "2027-02-30" }, "models.list.prices.from"},
		{"negative price", func(m *Models) { large(m).Prices[0].Output = -1 }, "models.list.prices"},
		{"negative cache price", func(m *Models) { large(m).Prices[0].CacheRead = new(int64(-1)) }, "models.list.prices"},
		{"highest price", func(m *Models) { large(m).Prices[0].Output = MaxPrice }, ""},
		{"price too high", func(m *Models) { large(m).Prices[0].CacheWrite1h = new(int64(MaxPrice + 1)) }, "models.list.prices"},
		{"tier from 0", func(m *Models) { large(m).Prices[0].Tiers[0].Above = 0 }, "models.list.prices.tiers"},
		{"tier with a bad price", func(m *Models) { large(m).Prices[0].Tiers[0].Input = -1 }, "models.list.prices.tiers"},
		{"most tiers", func(m *Models) { large(m).Prices[0].Tiers = []Tier{{Above: 1}, {Above: 2}} }, ""},
		{"too many tiers", func(m *Models) { large(m).Prices[0].Tiers = []Tier{{Above: 1}, {Above: 2}, {Above: 3}} }, "models.list.prices.tiers"},
		{"tiers not ascending", func(m *Models) { large(m).Prices[0].Tiers = []Tier{{Above: 2}, {Above: 2}} }, "models.list.prices.tiers"},
		{"no source", func(m *Models) { m.Sources = nil }, "models.sources"},
		{"source twice", func(m *Models) { m.Sources = append(m.Sources, m.Sources[0]) }, "models.sources"},
		{"source without a notice", func(m *Models) { m.Sources[0].Notice = "" }, "models.sources"},
		{"longest notice", func(m *Models) { m.Sources[0].Notice = strings.Repeat("n", MaxNotice) }, ""},
		{"notice too long", func(m *Models) { m.Sources[0].Notice = strings.Repeat("n", MaxNotice+1) }, "models.sources"},
		{"source over http", func(m *Models) { m.Sources[0].URL = "http://prices.example.test" }, "models.sources"},
		{"all of it too large", func(m *Models) {
			m.List = manyModels(MaxModels)
			for i := range m.List {
				m.List[i].Prices = manyPrices(MaxPrices)
				m.List[i].Aliases = nil
				for a := range MaxAliases {
					m.List[i].Aliases = append(m.List[i].Aliases, fmt.Sprintf("n%079d", i*MaxAliases+a))
				}
			}
		}, "models"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := sampleBundle()
			b.Advice = nil
			tt.edit(b.Models)
			checkField(t, b.Validate(), tt.field)
		})
	}
}

func checkField(t *testing.T, err error, field string) {
	t.Helper()
	var fe *FieldError
	if field == "" && err == nil {
		return
	}
	if !errors.As(err, &fe) || fe.Field != field {
		t.Fatalf("err = %v, want field %q", err, field)
	}
}

func numbered(n int) []string {
	var out []string
	for i := range n {
		out = append(out, fmt.Sprintf("name-%03d", i))
	}
	return out
}

func manyModels(n int) []Model {
	var out []Model
	for _, name := range numbered(n) {
		out = append(out, Model{Maker: "acme", ID: name, Name: name, Context: 1, Prices: manyPrices(1)})
	}
	return out
}

func manyPrices(n int) []Price {
	var out []Price
	for i := range n {
		full := Rates{Input: MaxPrice, Output: MaxPrice, CacheRead: new(int64(MaxPrice)), CacheWrite: new(int64(MaxPrice)), CacheWrite1h: new(int64(MaxPrice))}
		out = append(out, Price{From: fmt.Sprintf("2027-01-%02d", i+1), Rates: full, Tiers: []Tier{{Above: 1000, Rates: full}, {Above: 2000, Rates: full}}})
	}
	return out
}

func TestAdviceValidate(t *testing.T) {
	tests := []struct {
		name  string
		edit  func(b *Bundle)
		field string
	}{
		{"sample", func(*Bundle) {}, ""},
		{"none", func(b *Bundle) { b.Advice = nil }, ""},
		{"unknown purpose", func(b *Bundle) { b.Advice[0].For = "gossip" }, "advice.for"},
		{"unknown connection", func(b *Bundle) { b.Advice[0].Connection = "compatible" }, "advice.connection"},
		{"unknown level", func(b *Bundle) { b.Advice[0].Level = "extreme" }, "advice.level"},
		{"level the model does not have", func(b *Bundle) { b.Advice[0].Level = LevelMax }, "advice.level"},
		{"no level", func(b *Bundle) { b.Advice[0].Level = "" }, ""},
		{"model of a CLI outside the list", func(b *Bundle) { b.Advice[0].Model = "large" }, ""},
		{"no model", func(b *Bundle) { b.Advice[0].Model = "" }, "advice.model"},
		{"model with a space", func(b *Bundle) { b.Advice[0].Model = "rm -rf" }, "advice.model"},
		{"ref outside the list", func(b *Bundle) { b.Advice[0].Ref = "acme-9" }, "advice.ref"},
		{"ref by another name", func(b *Bundle) { b.Advice[0].Ref = "acme-large-2.0" }, "advice.ref"},
		{"ref to a retired model", func(b *Bundle) { b.Advice[0].Ref, b.Advice[0].Level = "acme-old-1", "" }, "advice.ref"},
		{"ref without a list", func(b *Bundle) { b.Models = nil }, "advice.ref"},
		{"no English", func(b *Bundle) { delete(b.Advice[0].Why, "en") }, "advice.why.en"},
		{"two lines of text", func(b *Bundle) { b.Advice[0].Why["en"] = "a\nb" }, "advice.why"},
		{"longest reason", func(b *Bundle) { b.Advice[0].Why["en"] = strings.Repeat("w", 200) }, ""},
		{"reason too long", func(b *Bundle) { b.Advice[0].Why["en"] = strings.Repeat("w", 201) }, "advice.why"},
		{"no day", func(b *Bundle) { b.Advice[0].CheckedOn = "" }, "advice.checkedOn"},
		{"more cached than read", func(b *Bundle) { b.Advice[0].Task.CacheRead = 40_001 }, "advice.task"},
		{"task without input", func(b *Bundle) { b.Advice[0].Task = &Task{Output: 1} }, "advice.task"},
		{"two for everyday", func(b *Bundle) {
			again := b.Advice[0]
			again.Model = "acme-large-3"
			b.Advice = append(b.Advice, again)
		}, "advice"},
		{"same model twice", func(b *Bundle) { b.Advice = append(b.Advice, b.Advice[1]) }, "advice"},
		{"three for pictures", func(b *Bundle) { b.Advice = append(b.Advice, picture(b, "picture-0")) }, ""},
		{"four for pictures", func(b *Bundle) { b.Advice = append(b.Advice, picture(b, "picture-0"), picture(b, "picture-00")) }, "advice"},
		{"too many lines", func(b *Bundle) { b.Advice = slices.Repeat(b.Advice[:1], MaxAdvice+1) }, "advice"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := sampleBundle()
			tt.edit(&b)
			checkField(t, b.Validate(), tt.field)
		})
	}
}

func picture(b *Bundle, model string) Advice {
	a := b.Advice[1]
	a.Model = model
	return a
}

func TestFindModel(t *testing.T) {
	m := *sampleModels()
	for name, want := range map[string]string{
		"acme-large-2": "acme-large-2", "acme-large-2.0": "acme-large-2", "example-vectors": "example-vectors",
		"Acme-large-2": "", "acme": "", "": "",
	} {
		got, ok := m.Find(name)
		if ok != (want != "") || got.ID != want {
			t.Errorf("Find(%q) = %q, %v", name, got.ID, ok)
		}
	}
}

func TestPriceAt(t *testing.T) {
	m := sampleModels().List[0]
	tests := []struct {
		at   string
		want string
	}{
		{"2026-10-31T23:59:59Z", ""},
		{"2026-11-01T00:00:00Z", "2026-11-01"},
		{"2026-12-31T23:59:59Z", "2026-11-01"},
		{"2027-01-01T00:30:00+01:00", "2026-11-01"},
		{"2027-01-01T00:00:00Z", "2027-01-01"},
		{"2040-01-01T00:00:00Z", "2027-01-01"},
	}
	for _, tt := range tests {
		at, err := time.Parse(time.RFC3339, tt.at)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := m.PriceAt(at); ok != (tt.want != "") || got.From != tt.want {
			t.Errorf("%s: price from %q, want %q", tt.at, got.From, tt.want)
		}
	}
}

func TestCost(t *testing.T) {
	m := sampleModels()
	tiered, later := m.List[0].Prices[0], m.List[0].Prices[1]
	bare := m.List[1].Prices[0]
	tests := []struct {
		name  string
		price Price
		used  Tokens
		want  int64
		ok    bool
	}{
		{"nothing", tiered, Tokens{}, 0, true},
		{"input and output", tiered, Tokens{Input: 100_000, Output: 10_000}, 200_000 + 100_000, true},
		{"at the limit", tiered, Tokens{Input: 200_000, Output: 1000}, 400_000 + 10_000, true},
		{"one above the limit prices all of it", tiered, Tokens{Input: 200_001, Output: 1000}, 800_004 + 15_000, true},
		{"cached tokens count towards the limit", tiered, Tokens{Input: 250_000, CacheRead: 240_000}, 10_000*4 + 240_000*4/10, true},
		{"output does not count towards the limit", tiered, Tokens{Input: 150_000, Output: 100_000}, 300_000 + 1_000_000, true},
		{"every kind of cache", tiered, Tokens{Input: 4000, CacheRead: 1000, CacheWrite: 1000, CacheWrite1h: 1000}, 2000 + 200 + 2500 + 4000, true},
		{"a tier takes no cache price from below", tiered, Tokens{Input: 300_000, CacheWrite: 300_000}, 1_200_000, true},
		{"free cache is not a missing price", later, Tokens{Input: 1000, CacheRead: 1000}, 0, true},
		{"missing cache price is the input price", bare, Tokens{Input: 3000, CacheRead: 1000, CacheWrite: 1000, CacheWrite1h: 1000}, 1500, true},
		{"missing long write is the short one", Price{Input: 1_000_000, CacheWrite: new(int64(1_250_000))}, Tokens{Input: 1000, CacheWrite1h: 1000}, 1250, true},
		{"less than a micro-dollar", bare, Tokens{Input: 1}, 0, true},
		{"parts are added before rounding", bare, Tokens{Input: 2, CacheRead: 1}, 1, true},
		{"more cached than read", tiered, Tokens{Input: 10, CacheRead: 6, CacheWrite: 5}, 0, false},
		{"negative", tiered, Tokens{Input: 10, Output: -1}, 0, false},
		{"beyond int64", Price{Input: MaxPrice, Output: MaxPrice}, Tokens{Input: math.MaxInt64, Output: math.MaxInt64}, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, ok := tt.price.Cost(tt.used); got != tt.want || ok != tt.ok {
				t.Fatalf("cost = %d, %v, want %d, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestReadersOfModelsAndAdvice(t *testing.T) {
	model := []any{"models", "list", 0}
	set := func(key string, v any, path ...any) func(object) {
		return func(m object) { at(m, path...)[key] = v }
	}
	tests := []struct {
		name  string
		edit  func(object)
		field string
		want  func(b *Bundle)
	}{
		{"neither", func(m object) { delete(m, "models"); delete(m, "advice") }, "", func(b *Bundle) { b.Models, b.Advice = nil, nil }},
		{"later ability", set("can", []any{"images", "smell", "tools"}, model...), "", func(b *Bundle) { b.Models.List[0].Can = []string{CanImages, CanTools} }},
		{"later level of a model", set("levels", []any{"low", "medium", "beyond"}, model...), "", func(b *Bundle) { b.Models.List[0].Levels = []string{LevelLow, LevelMedium} }},
		{"later purpose", set("for", "gossip", "advice", 1), "", func(b *Bundle) { b.Advice = slices.Delete(b.Advice, 1, 2) }},
		{"later connection", set("connection", "grid", "advice", 0), "", func(b *Bundle) { b.Advice = b.Advice[1:] }},
		{"later level of advice", set("level", "beyond", "advice", 0), "", func(b *Bundle) { b.Advice = b.Advice[1:] }},
		{"ability that is no name", set("can", []any{"<b>"}, model...), "models.list.can", nil},
		{"abilities without end", set("can", slices.Repeat([]any{"smell"}, maxWords+1), model...), "models.list.can", nil},
		{"level that is no name", set("levels", []any{"HIGH"}, model...), "models.list.levels", nil},
		{"purpose missing", func(m object) { delete(at(m, "advice", 0), "for") }, "advice.for", nil},
		{"connection that is no name", set("connection", "Open AI", "advice", 0), "advice.connection", nil},
		{"later purpose with a bad day", func(m object) {
			a := at(m, "advice", 0)
			a["for"], a["checkedOn"] = "gossip", "soon"
		}, "advice.checkedOn", nil},
		{"price with a fraction", set("input", 1.5, "models", "list", 0, "prices", 0), "json", nil},
		{"price as text", set("input", "2", "models", "list", 0, "prices", 0), "json", nil},
		{"alias taking over a model", set("aliases", []any{"example-vectors"}, model...), "models.list.id", nil},
	}
	c := cert(t, rootKey, bundleKey, PurposeBundle)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := OpenBundle(pub(rootKey), signedWith(t, bundleKey, c, KindBundle, edited(t, sampleBundle(), tt.edit)), now)
			if tt.want == nil {
				checkField(t, err, tt.field)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := sampleBundle()
			tt.want(&want)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("reads as %+v", got)
			}
		})
	}
}

func TestETag(t *testing.T) {
	tag := ETag([]byte("body"))
	if len(tag) != 34 || tag == ETag([]byte("other body")) || tag != ETag([]byte("body")) {
		t.Fatalf("tag = %s", tag)
	}
	for header, want := range map[string]bool{
		"": false, tag: true, "W/" + tag: true, `"x", ` + tag: true, "*": true, tag[1:33]: false, `"x"`: false,
		strings.Repeat(`"x",`, maxIfNoneMatch) + tag: false,
	} {
		if ETagMatches(header, tag) != want {
			t.Errorf("%.60q matches = %v", header, !want)
		}
	}
}
