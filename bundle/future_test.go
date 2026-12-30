package bundle

import (
	"bytes"
	"encoding/json"
	"errors"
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

func futureBundle(t testing.TB) []byte {
	return edited(t, sampleBundle(), func(m object) {
		m["themes"] = news("autumn")
		m["schema"] = 1.5e3
		m["Version"] = 1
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
