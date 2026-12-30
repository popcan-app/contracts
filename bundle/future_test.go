package bundle

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/popcan-app/contracts/sign"
)

type object = map[string]any

func edited(t testing.TB, doc Document, edit func(object)) []byte {
	t.Helper()
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var m object
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	edit(m)
	raw, err = json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return indent(t, raw)
}

func at(m object, path ...any) object {
	var v any = m
	for _, p := range path {
		switch k := p.(type) {
		case string:
			v = v.(object)[k]
		case int:
			v = v.([]any)[k]
		}
	}
	return v.(object)
}

func news(v any) object {
	return object{"ratio": 0.25, "list": []any{nil, true, object{"deep": "x"}}, "value": v}
}

var textPaths = [][]any{
	{"catalog", 0, "texts"},
	{"news", 0, "texts"},
	{"providers", 0, "texts"},
	{"providers", 0, "plans", 0, "texts"},
	{"banner", "texts"},
	{"advice", 0, "why"},
	{"help", "line"},
	{"help", "articles", 0, "texts"},
}

func futureBundle(t testing.TB) []byte {
	return edited(t, sampleBundle(), func(m object) {
		m["themes"] = news("autumn")
		m["schema"] = 1.5e3
		m["Version"] = 1
		m["channel"] = "stable"
		for _, path := range textPaths {
			texts := at(m, path...)
			texts["zh-Hant-HK"] = texts["en"]
			texts["zh-Hant-HK-x-later"] = texts["en"]
			texts["de_DE"] = texts["en"]
		}
		for _, path := range [][]any{
			{"catalog", 0},
			{"catalog", 0, "texts", "en"},
			{"catalog", 0, "rule"},
			{"catalog", 0, "colors"},
			{"catalog", 0, "canTexture"},
			{"catalog", 0, "variants", 0},
			{"catalog", 0, "variants", 0, "crop"},
			{"news", 0},
			{"news", 0, "texts", "en"},
			{"providers", 0},
			{"providers", 0, "texts", "en"},
			{"providers", 0, "plans", 0},
			{"providers", 0, "plans", 0, "texts", "en"},
			{"support"},
			{"support", "regions", 0},
			{"banner"},
			{"banner", "texts", "en"},
			{"models"},
			{"models", "list", 0},
			{"models", "list", 0, "prices", 0},
			{"models", "list", 0, "prices", 0, "tiers", 0},
			{"models", "sources", 0},
			{"advice", 0},
			{"advice", 0, "task"},
			{"help"},
			{"help", "limits"},
			{"help", "key"},
			{"help", "articles", 0},
			{"help", "articles", 0, "texts", "en"},
		} {
			at(m, path...)["laterField"] = news(len(path))
		}
		rule := at(m, "catalog", 0, "rule")
		rule["kind"] = "season_sum"
		delete(rule, "metric")
		at(m, "catalog", 0, "colors")["tab"] = "holographic"
		at(m, "news", 0)["tag"] = "event"
		at(m, "news", 0)["severity"] = "celebration"
		at(m, "banner")["severity"] = "maintenance"
		plan := at(m, "providers", 0, "plans", 0)
		plan["diskKind"] = "ceph"
		model := at(m, "models", "list", 0)
		model["can"] = append(model["can"].([]any), "video")
		model["levels"] = append([]any{"adaptive"}, model["levels"].([]any)...)
		at(m, "models", "list", 2)["maker"] = "newcomer"
		at(m, "advice", 1)["for"] = "film"
		at(m, "advice", 2)["level"] = "adaptive"
		at(m, "help")["mode"] = "office-hours"
		key := at(m, "help", "key")
		key["suite"], key["public"] = "later-suite", "AAEC"
		at(m, "help", "articles", 1)["topic"] = "television"
		weekly := maps.Clone(plan)
		weekly["id"], weekly["period"] = "a2-weekly", "week"
		provider := at(m, "providers", 0)
		provider["plans"] = append(provider["plans"].([]any), weekly)
	})
}

func futureBundleRead() Bundle {
	b := sampleBundle()
	b.Catalog[0].Rule.Kind, b.Catalog[0].Rule.Metric = "", ""
	b.Catalog[0].Colors.Tab = TabMetal
	b.News[0].Tag, b.News[0].Severity = "", SeverityInfo
	b.Banner.Severity = SeverityInfo
	b.Providers[0].Plans[0].DiskKind = ""
	b.Models.List[2].Maker = "newcomer"
	b.Advice = b.Advice[:1]
	b.Help.Mode, b.Help.Key = HelpOpen, &TicketKey{}
	b.Help.Articles[1].Topic = TopicOther
	const hongKong = "zh-Hant-HK"
	b.Catalog[0].Texts[hongKong] = b.Catalog[0].Texts["en"]
	b.News[0].Texts[hongKong] = b.News[0].Texts["en"]
	b.Providers[0].Texts[hongKong] = b.Providers[0].Texts["en"]
	b.Providers[0].Plans[0].Texts[hongKong] = b.Providers[0].Plans[0].Texts["en"]
	b.Banner.Texts[hongKong] = b.Banner.Texts["en"]
	b.Advice[0].Why[hongKong] = b.Advice[0].Why["en"]
	b.Help.Line[hongKong] = b.Help.Line["en"]
	b.Help.Articles[0].Texts[hongKong] = b.Help.Articles[0].Texts["en"]
	return b
}

func futureState(t testing.TB) []byte {
	return edited(t, sampleState(), func(m object) {
		m["streaks"] = news("days")
		m["REVISION"] = 1
		for _, path := range [][]any{{"unlocks", 0}, {"progress", 0}, {"rarity", 0}, {"support"}} {
			at(m, path...)["laterField"] = news(len(path))
		}
		at(m, "unlocks", 1)["source"] = "partner"
		at(m, "support")["subscription"] = "paused"
	})
}

func futureStateRead() State {
	s := sampleState()
	s.Unlocks[1].Source = ""
	s.Support.Subscription = ""
	return s
}

func opened(t *testing.T, name string, kind Kind, payload []byte) Envelope {
	t.Helper()
	e := signedWith(t, bundleKey, cert(t, rootKey, bundleKey, PurposeBundle), kind, payload)
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	raw = bytes.Replace(raw, []byte(`{"kind"`), []byte(`{"signatures":[{"alg":"later"}],"kind"`), 1)
	golden(t, name+".payload.golden.json", payload)
	golden(t, name+".golden.json", append(raw, '\n'))
	stored, err := os.ReadFile(filepath.Join("testdata", name+".golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeEnvelope(stored)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestOpenFutureBundle(t *testing.T) {
	e := opened(t, "bundle.future", KindBundle, futureBundle(t))
	got, err := OpenBundle(pub(rootKey), e, now)
	if err != nil {
		t.Fatal(err)
	}
	if want := futureBundleRead(); !reflect.DeepEqual(got, want) {
		t.Fatalf("future bundle reads as %+v", got)
	}
}

func TestOpenFutureState(t *testing.T) {
	e := opened(t, "state.future", KindState, futureState(t))
	got, err := OpenState(pub(rootKey), e, now, ownerID)
	if err != nil {
		t.Fatal(err)
	}
	if want := futureStateRead(); !reflect.DeepEqual(got, want) {
		t.Fatalf("future state reads as %+v", got)
	}
}

func openEdited(t *testing.T, edit func(object)) (Bundle, error) {
	t.Helper()
	c := cert(t, rootKey, bundleKey, PurposeBundle)
	return OpenBundle(pub(rootKey), signedWith(t, bundleKey, c, KindBundle, edited(t, sampleBundle(), edit)), now)
}

func TestChannelIsAnUnknownField(t *testing.T) {
	for _, v := range []any{"stable", "Not a slug!", 7, nil, object{"name": "beta"}} {
		got, err := openEdited(t, func(m object) { m["channel"] = v })
		if err != nil || !reflect.DeepEqual(got, sampleBundle()) {
			t.Fatalf("channel %v: %v", v, err)
		}
	}
	raw, err := Marshal(sampleBundle())
	if err != nil || bytes.Contains(raw, []byte(`"channel"`)) {
		t.Fatalf("a writer still names a channel: %v", err)
	}
}

func TestOddLocaleCostsOnlyItself(t *testing.T) {
	odd := []string{"", "EN", "pt-br", "pt_BR", "zh-hant-hk", "zh-Hant-HK-x-later", "ca-valencia", "en\u202e", "<b>", strings.Repeat("a", maxLocaleKey)}
	for _, path := range textPaths {
		got, err := openEdited(t, func(m object) {
			texts := at(m, path...)
			for _, key := range odd {
				texts[key] = texts["en"]
			}
		})
		if err != nil || !reflect.DeepEqual(got, sampleBundle()) {
			t.Fatalf("%v: %v", path, err)
		}
	}
	if _, err := openEdited(t, func(m object) {
		delete(at(m, "providers", 0, "texts", "en"), "promoTitle")
		at(m, "providers", 0, "texts")["de_DE"] = object{"description": "x", "promoTitle": "y"}
	}); err != nil {
		t.Fatalf("a dropped text asks for English: %v", err)
	}
}

func TestLocalesReadersRefuse(t *testing.T) {
	fields := []string{"catalog.texts", "news.texts", "providers.texts", "providers.plans.texts", "banner.texts", "advice.why", "help.line", "help.articles.texts"}
	tests := []struct {
		name   string
		edit   func(object)
		suffix string
	}{
		{"nothing left", func(m object) { m["en_US"] = m["en"]; delete(m, "en"); delete(m, "pt-BR") }, ".en"},
		{"English only in another spelling", func(m object) { m["EN"] = m["en"]; delete(m, "en") }, ".en"},
		{"English only with a region", func(m object) { m["en-GB"] = m["en"]; delete(m, "en") }, ".en"},
		{"empty", func(m object) { clear(m) }, ""},
		{"over the cap with keys to drop", func(m object) {
			for i := range MaxLocales {
				m["x-"+strings.Repeat("a", i)] = m["en"]
			}
		}, ""},
		{"giant key", func(m object) { m[strings.Repeat("a", maxLocaleKey+1)] = m["en"] }, ""},
		{"malformed text under a key to drop", func(m object) {
			if _, plain := m["en"].(string); plain {
				m["de_DE"] = "a\u202eb"
				return
			}
			bad := maps.Clone(m["en"].(object))
			for k := range bad {
				bad[k] = "a\u202eb"
			}
			m["de_DE"] = bad
		}, ""},
	}
	for _, tt := range tests {
		for i, path := range textPaths {
			_, err := openEdited(t, func(m object) { tt.edit(at(m, path...)) })
			var fe *FieldError
			if !errors.As(err, &fe) || fe.Field != fields[i]+tt.suffix {
				t.Errorf("%s: err = %v, want field %s", tt.name, err, fields[i]+tt.suffix)
			}
		}
	}
}

func TestHostileLocaleKeys(t *testing.T) {
	payload, err := Marshal(sampleBundle())
	if err != nil {
		t.Fatal(err)
	}
	const text = `:{"title":"x","description":"y"}`
	keys := func(n int, key func(int) string) string {
		var s strings.Builder
		for i := range n {
			s.WriteString(`"` + key(i) + `"` + text + `,`)
		}
		return s.String()
	}
	odd := func(i int) string { return fmt.Sprintf("odd_%d", i) }
	free := MaxLocales - len(sampleBundle().Catalog[0].Texts)
	c := cert(t, rootKey, bundleKey, PurposeBundle)
	for _, tt := range []struct {
		name string
		add  string
		err  error
	}{
		{"odd keys up to the cap", keys(free, odd), nil},
		{"one odd key over the cap", keys(free+1, odd), ErrInvalid},
		{"thousands of odd keys", keys(20_000, odd), ErrInvalid},
		{"thousands of locales", keys(20_000, func(i int) string {
			return string([]byte{'a' + byte(i/676%26), 'a' + byte(i/26%26), 'a' + byte(i%26)}) + fmt.Sprintf("-%03d", i/17576)
		}), ErrInvalid},
		{"equal once the case is folded", `"PT-br"` + text + `,"pt-br"` + text + `,"pt_BR"` + text + `,"EN"` + text + `,`, nil},
		{"equal once Unicode is folded", `"\uff45\uff4e"` + text + `,"e\u0301n"` + text + `,"\u00e9n"` + text + `,`, nil},
		{"spaces and NUL around a locale", `" en"` + text + `,"en "` + text + `,"en\u0000"` + text + `,"en\n"` + text + `,`, nil},
		{"odd key twice, once escaped", `"de_DE"` + text + `,"de\u005fDE"` + text + `,`, ErrPayload},
		{"key at the cap in bytes", `"` + strings.Repeat("\u00e9", maxLocaleKey/2) + `"` + text + `,`, nil},
		{"key over the cap in bytes", `"` + strings.Repeat("\u00e9", maxLocaleKey/2) + `a"` + text + `,`, ErrInvalid},
		{"key of a megabyte", `"` + strings.Repeat("a", 1<<20) + `"` + text + `,`, ErrInvalid},
		{"invalid UTF-8", "\"en\xff\"" + text + `,`, ErrPayload},
		{"overlong UTF-8", "\"\xc1\xa5n\"" + text + `,`, ErrPayload},
		{"half a surrogate pair", `"\ud800"` + text + `,`, ErrPayload},
		{"no text", `"de_DE":null,`, ErrInvalid},
		{"text of another type", `"de_DE":["x"],`, ErrInvalid},
		{"text without a required field", `"de_DE":{"title":"x"},`, ErrInvalid},
	} {
		t.Run(tt.name, func(t *testing.T) {
			hostile := bytes.Replace(payload, []byte(`"texts":{"en":{"description":"Rotate`), []byte(`"texts":{`+tt.add+`"en":{"description":"Rotate`), 1)
			if bytes.Equal(hostile, payload) {
				t.Fatal("nothing was added")
			}
			got, err := OpenBundle(pub(rootKey), signedWith(t, bundleKey, c, KindBundle, hostile), now)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if err == nil && !reflect.DeepEqual(got, sampleBundle()) {
				t.Fatalf("reads as %+v", got.Catalog[0].Texts)
			}
		})
	}
}

func TestWritersNeverSignAnOddLocale(t *testing.T) {
	c := cert(t, rootKey, bundleKey, PurposeBundle)
	for _, key := range []string{"zh-Hant-HK-x-later", "de_DE", "pt-br", "EN", "", "en\u202e"} {
		for field, edit := range map[string]func(*Bundle){
			"catalog.texts":         func(b *Bundle) { b.Catalog[0].Texts[key] = b.Catalog[0].Texts["en"] },
			"news.texts":            func(b *Bundle) { b.News[0].Texts[key] = b.News[0].Texts["en"] },
			"providers.texts":       func(b *Bundle) { b.Providers[0].Texts[key] = b.Providers[0].Texts["en"] },
			"providers.plans.texts": func(b *Bundle) { b.Providers[0].Plans[0].Texts[key] = PlanText{Name: "x"} },
			"banner.texts":          func(b *Bundle) { b.Banner.Texts[key] = b.Banner.Texts["en"] },
			"advice.why":            func(b *Bundle) { b.Advice[0].Why[key] = b.Advice[0].Why["en"] },
			"help.line":             func(b *Bundle) { b.Help.Line[key] = b.Help.Line["en"] },
			"help.articles.texts":   func(b *Bundle) { b.Help.Articles[0].Texts[key] = b.Help.Articles[0].Texts["en"] },
		} {
			b := sampleBundle()
			edit(&b)
			_, err := Seal(bundleKey, c, b)
			var fe *FieldError
			if !errors.As(err, &fe) || fe.Field != field {
				t.Errorf("%q in %s: %v", key, field, err)
			}
		}
	}
}

func TestSealRefusesWhatOnlyReadersMeet(t *testing.T) {
	c := cert(t, rootKey, bundleKey, PurposeBundle)
	b := sampleBundle()
	tests := []struct {
		name  string
		doc   func() Document
		field string
	}{
		{"rule kind of a later version", func() Document { b := sampleBundle(); b.Catalog[0].Rule.Kind = "season_sum"; return b }, "catalog.rule.kind"},
		{"no rule kind", func() Document { b := sampleBundle(); b.Catalog[0].Rule.Kind = ""; return b }, "catalog.rule.kind"},
		{"no disk kind", func() Document { b := sampleBundle(); b.Providers[0].Plans[0].DiskKind = ""; return b }, "providers.plans.diskKind"},
		{"no period", func() Document { b := sampleBundle(); b.Providers[0].Plans[0].Period = ""; return b }, "providers.plans.period"},
		{"no unlock source", func() Document { s := sampleState(); s.Unlocks[0].Source = ""; return s }, "unlocks"},
		{"unknown subscription", func() Document { s := sampleState(); s.Support.Subscription = "paused"; return s }, "support.subscription"},
	}
	if _, err := Seal(bundleKey, c, b); err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Seal(bundleKey, c, tt.doc())
			var fe *FieldError
			if !errors.As(err, &fe) || fe.Field != tt.field {
				t.Fatalf("err = %v, want field %s", err, tt.field)
			}
		})
	}
}

func TestReadersStayStrictAboutKnownFields(t *testing.T) {
	set := func(key string, v any, path ...any) func(object) {
		return func(m object) { at(m, path...)[key] = v }
	}
	plan := []any{"providers", 0, "plans", 0}
	tests := []struct {
		name  string
		doc   Document
		edit  func(object)
		field string
	}{
		{"format version 2", sampleBundle(), set("v", 2), "v"},
		{"version as text", sampleBundle(), set("version", "18"), "json"},
		{"version missing", sampleBundle(), func(m object) { delete(m, "version") }, "version"},
		{"version only in another case", sampleBundle(), func(m object) { m["Version"] = m["version"]; delete(m, "version") }, "version"},
		{"catalog as object", sampleBundle(), set("catalog", object{}), "json"},
		{"news without English", sampleBundle(), set("texts", object{"de": object{"title": "x", "body": ""}}, "news", 0), "news.texts.en"},
		{"news over the cap", sampleBundle(), func(m object) {
			list := m["news"].([]any)
			for range MaxNews {
				list = append(list, list[0])
			}
			m["news"] = list
		}, "news"},
		{"severity missing", sampleBundle(), func(m object) { delete(at(m, "news", 0), "severity") }, "news.severity"},
		{"severity that is no name", sampleBundle(), set("severity", "Info!", "news", 0), "news.severity"},
		{"tag with a bidi control", sampleBundle(), set("tag", "event\u202e", "news", 0), "news.tag"},
		{"giant tag", sampleBundle(), set("tag", strings.Repeat("a", 1<<16), "news", 0), "news.tag"},
		{"markup as rule kind", sampleBundle(), set("kind", "<b>", "catalog", 0, "rule"), "catalog.rule.kind"},
		{"rule kind missing", sampleBundle(), func(m object) { delete(at(m, "catalog", 0, "rule"), "kind") }, "catalog.rule.kind"},
		{"later rule with a negative target", sampleBundle(), func(m object) {
			r := at(m, "catalog", 0, "rule")
			r["kind"], r["target"] = "season_sum", -1
		}, "catalog.rule.target"},
		{"broken hex tab", sampleBundle(), set("tab", "#12", "catalog", 0, "colors"), "catalog.colors.tab"},
		{"banner severity missing", sampleBundle(), func(m object) { delete(at(m, "banner"), "severity") }, "banner.severity"},
		{"period missing", sampleBundle(), func(m object) { delete(at(m, plan...), "period") }, "providers.plans.period"},
		{"disk kind that is no name", sampleBundle(), set("diskKind", "a b", plan...), "providers.plans.diskKind"},
		{"later period with a bad price", sampleBundle(), func(m object) {
			p := at(m, plan...)
			p["period"], p["priceMinor"] = "week", -5
		}, "providers.plans.priceMinor"},
		{"referral over http", sampleBundle(), set("referralUrl", "http://cloud.example.com", "providers", 0), "providers.referralUrl"},
		{"price without input", sampleBundle(), func(m object) { delete(at(m, "models", "list", 0, "prices", 0), "input") }, "models.list.prices.input"},
		{"price with null as output", sampleBundle(), set("output", nil, "models", "list", 0, "prices", 0), "models.list.prices.output"},
		{"tier without output", sampleBundle(), func(m object) { delete(at(m, "models", "list", 0, "prices", 0, "tiers", 0), "output") }, "models.list.prices.tiers.output"},
		{"plan without a price", sampleBundle(), func(m object) { delete(at(m, plan...), "priceMinor") }, "providers.plans.priceMinor"},
		{"advice without the output of its task", sampleBundle(), func(m object) { delete(at(m, "advice", 0, "task"), "output") }, "advice.task.output"},
		{"help without a mode", sampleBundle(), func(m object) { delete(at(m, "help"), "mode") }, "help.mode"},
		{"help mode that is no name", sampleBundle(), set("mode", "Open!", "help"), "help.mode"},
		{"articles only, without the line that says why", sampleBundle(), func(m object) {
			h := at(m, "help")
			h["mode"] = HelpOnly
			delete(h, "line")
		}, "help.line"},
		{"help without limits", sampleBundle(), func(m object) { delete(at(m, "help"), "limits") }, "help.limits"},
		{"help without one limit", sampleBundle(), func(m object) { delete(at(m, "help", "limits"), "perDay") }, "help.limits.perDay"},
		{"limit of nothing", sampleBundle(), set("active", 0, "help", "limits"), "help.limits.active"},
		{"limit without end", sampleBundle(), set("unanswered", MaxUnanswered+1, "help", "limits"), "help.limits.unanswered"},
		{"ticket key without a suite", sampleBundle(), func(m object) { delete(at(m, "help", "key"), "suite") }, "help.key.suite"},
		{"ticket key cut short", sampleBundle(), set("public", "AAEC", "help", "key"), "help.key.public"},
		{"ticket key of a later suite, empty", sampleBundle(), func(m object) {
			k := at(m, "help", "key")
			k["suite"], k["public"] = "later-suite", ""
		}, "help.key.public"},
		{"article twice", sampleBundle(), set("id", "phone-does-not-start", "help", "articles", 1), "help.articles.id"},
		{"article without a topic", sampleBundle(), func(m object) { delete(at(m, "help", "articles", 0), "topic") }, "help.articles.topic"},
		{"article with a bidi control", sampleBundle(), set("body", "a\u202eb", "help", "articles", 0, "texts", "en"), "help.articles.texts"},
		{"waiting as a number", sampleState(), set("waiting", 3), "json"},
		{"no news list", sampleBundle(), func(m object) { delete(m, "news") }, "news"},
		{"state without unlocks", sampleState(), func(m object) { delete(m, "unlocks") }, "unlocks"},
		{"state version 2", sampleState(), set("v", 2), "v"},
		{"state revision missing", sampleState(), func(m object) { delete(m, "revision") }, "revision"},
		{"unlock source missing", sampleState(), func(m object) { delete(at(m, "unlocks", 0), "source") }, "unlocks.source"},
		{"unlock source that is no name", sampleState(), set("source", "a\nb", "unlocks", 0), "unlocks"},
		{"subscription that is no name", sampleState(), set("subscription", "ON", "support"), "support.subscription"},
		{"instances over the cap", sampleState(), set("instances", MaxInstances+1), "instances"},
	}
	c := cert(t, rootKey, bundleKey, PurposeBundle)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := signedWith(t, bundleKey, c, tt.doc.Kind(), edited(t, tt.doc, tt.edit))
			var err error
			if tt.doc.Kind() == KindBundle {
				_, err = OpenBundle(pub(rootKey), e, now)
			} else {
				_, err = OpenState(pub(rootKey), e, now, ownerID)
			}
			var fe *FieldError
			if !errors.As(err, &fe) || fe.Field != tt.field {
				t.Fatalf("err = %v, want field %s", err, tt.field)
			}
		})
	}
}

func TestOpenPayloadBytes(t *testing.T) {
	payload, err := Marshal(sampleBundle())
	if err != nil {
		t.Fatal(err)
	}
	front := func(s string) []byte { return append([]byte("{"+s+","), payload[1:]...) }
	tests := []struct {
		name    string
		payload []byte
		err     error
	}{
		{"canonical", payload, nil},
		{"whitespace", indent(t, payload), nil},
		{"unsorted keys", front(`"zeta":1`), nil},
		{"known key again", front(`"version":99`), ErrPayload},
		{"known key again, escaped", front(`"v\u0065rsion":99`), ErrPayload},
		{"unknown key twice", front(`"zeta":1,"zeta":2`), ErrPayload},
		{"channel twice", front(`"channel":"stable","channel":"stable"`), ErrPayload},
		{"locale twice", bytes.Replace(payload, []byte(`"pt-BR":`), []byte(`"en":`), 1), ErrPayload},
		{"locale twice, escaped", bytes.Replace(payload, []byte(`"pt-BR":`), []byte(`"e\u006e":`), 1), ErrPayload},
		{"key to drop twice", bytes.Replace(payload, []byte(`"texts":{`), []byte(`"texts":{"de_DE":{},"de_DE":{},`), 1), ErrPayload},
		{"key twice inside an unknown field", front(`"zeta":[{"a":1,"a":1}]`), ErrPayload},
		{"invalid UTF-8 in an unknown field", front("\"zeta\":\"\xff\""), ErrPayload},
		{"trailing data", append(bytes.Clone(payload), "{}"...), ErrPayload},
		{"nesting without end", front(`"zeta":` + strings.Repeat("[", 1<<20)), ErrPayload},
		{"deep nesting", front(`"zeta":` + strings.Repeat("[", 1<<20) + strings.Repeat("]", 1<<20)), ErrPayload},
		{"not an object", []byte(`[]`), ErrInvalid},
		{"empty", nil, ErrPayload},
	}
	c := cert(t, rootKey, bundleKey, PurposeBundle)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := OpenBundle(pub(rootKey), signedWith(t, bundleKey, c, KindBundle, tt.payload), now)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if err == nil && !reflect.DeepEqual(got, sampleBundle()) {
				t.Fatalf("reads as %+v", got)
			}
		})
	}
}

func TestChangedUnknownFieldBreaksTheSignature(t *testing.T) {
	c := cert(t, rootKey, bundleKey, PurposeBundle)
	e := signedWith(t, bundleKey, c, KindBundle, futureBundle(t))
	e.Payload = bytes.Replace(bytes.Clone(e.Payload), []byte(`"autumn"`), []byte(`"winter"`), 1)
	if _, err := OpenBundle(pub(rootKey), e, now); !errors.Is(err, ErrSignature) {
		t.Fatalf("err = %v", err)
	}
}

func TestCertificateStaysClosed(t *testing.T) {
	good := cert(t, rootKey, bundleKey, PurposeBundle)
	for name, payload := range map[string][]byte{
		"unknown field": bytes.Replace(good.Payload, []byte(`"v":1`), []byte(`"v":1,"zone":"eu"`), 1),
		"whitespace":    append(bytes.Clone(good.Payload), ' '),
	} {
		if _, err := VerifyCert(pub(rootKey), resigned(t, payload), PurposeBundle, now); !errors.Is(err, ErrCert) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func resigned(t *testing.T, payload []byte) Certificate {
	t.Helper()
	sig, err := sign.Sign(rootKey, sign.ContextRoot, payload)
	if err != nil {
		t.Fatal(err)
	}
	return Certificate{Payload: payload, Signature: sig}
}
