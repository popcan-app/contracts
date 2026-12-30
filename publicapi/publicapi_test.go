package publicapi_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/contractstest"
	"github.com/popcan-app/contracts/ingest"
	"github.com/popcan-app/contracts/internal/jsonschema"
	"github.com/popcan-app/contracts/publicapi"
)

var update = flag.Bool("update", false, "rewrite golden files")

const schemas = "#/components/schemas/"

func document(t testing.TB) jsonschema.Checker {
	t.Helper()
	c, err := jsonschema.New(publicapi.OpenAPI())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func schema(t testing.TB, name string) jsonschema.Checker {
	t.Helper()
	c, err := document(t).At(schemas + name)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func encoded(t testing.TB) []byte {
	t.Helper()
	raw, err := publicapi.EncodeModels(*contractstest.Models(12))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestGolden(t *testing.T) {
	path := filepath.Join("testdata", "models.golden.json")
	raw := encoded(t)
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
		t.Fatalf("the answer changed; run go test ./publicapi -update if intended:\n%s", raw)
	}
	got, err := publicapi.DecodeModels(want)
	if err != nil || !reflect.DeepEqual(got, *contractstest.Models(12)) {
		t.Fatalf("reads as %+v, %v", got, err)
	}
	if err := schema(t, "Models").Check(want); err != nil {
		t.Fatalf("the document refuses the answer: %v", err)
	}
}

func TestEncodeRefusesABadList(t *testing.T) {
	m := *contractstest.Models(12)
	m.Sources = nil
	if _, err := publicapi.EncodeModels(m); !errors.Is(err, bundle.ErrInvalid) {
		t.Fatalf("err = %v", err)
	}
}

func TestDecodeModels(t *testing.T) {
	raw := string(encoded(t))
	replace := func(old, repl string) string {
		if !strings.Contains(raw, old) {
			t.Fatalf("no %s in the answer", old)
		}
		return strings.Replace(raw, old, repl, 1)
	}
	later := *contractstest.Models(12)
	later.List[0].Can = []string{bundle.CanTools}
	tests := []struct {
		name string
		body string
		want *bundle.Models
		err  error
	}{
		{"as sent", raw, contractstest.Models(12), nil},
		{"fields of a later version", replace(`"currency"`, `"region":{"a":[1.5]},"currency"`), contractstest.Models(12), nil},
		{"ability of a later version", replace(`"images"`, `"video"`), &later, nil},
		{"another currency", replace(`"USD"`, `"EUR"`), nil, publicapi.ErrAnswer},
		{"another unit", replace(`"micro-dollars per million tokens"`, `"dollars"`), nil, publicapi.ErrAnswer},
		{"field twice", replace(`"currency"`, `"version":1,"currency"`), nil, publicapi.ErrAnswer},
		{"price with a fraction", replace(`2000000`, `0.5`), nil, publicapi.ErrAnswer},
		{"price without input", replace(`"input":2000000,`, ``), nil, publicapi.ErrAnswer},
		{"negative price", replace(`2000000`, `-1`), nil, bundle.ErrInvalid},
		{"no models", `{"currency":"USD","unit":"micro-dollars per million tokens"}`, nil, publicapi.ErrAnswer},
		{"an empty list", `{"version":1,"changedAt":"2026-12-30T06:00:00Z","currency":"USD","unit":"micro-dollars per million tokens","models":[],"sources":[]}`, nil, bundle.ErrInvalid},
		{"trailing data", raw + "{}", nil, publicapi.ErrAnswer},
		{"html", "<html>", nil, publicapi.ErrAnswer},
		{"too large", raw + strings.Repeat(" ", publicapi.MaxModelsBytes), nil, publicapi.ErrTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := publicapi.DecodeModels([]byte(tt.body))
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if tt.want != nil && !reflect.DeepEqual(got, *tt.want) {
				t.Fatalf("reads as %+v", got)
			}
		})
	}
}

type object = map[string]any

func TestExampleOfTheDocument(t *testing.T) {
	at := any(document(t).Root)
	for _, name := range []string{"paths", publicapi.PathModels, "get", "responses", "200", "content", "application/json", "example"} {
		next, ok := at.(object)[name]
		if !ok {
			t.Fatalf("no %s in the document", name)
		}
		at = next
	}
	raw, err := json.Marshal(at)
	if err != nil {
		t.Fatal(err)
	}
	if err := schema(t, "Models").Check(raw); err != nil {
		t.Fatal(err)
	}
	if _, err := publicapi.DecodeModels(raw); err != nil {
		t.Fatal(err)
	}
}

func TestEveryReferenceOfTheDocumentResolves(t *testing.T) {
	doc := document(t)
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case object:
			if ref, ok := x["$ref"].(string); ok {
				if _, err := doc.At(ref); err != nil {
					t.Error(err)
				}
			}
			for _, sub := range x {
				walk(sub)
			}
		case []any:
			for _, sub := range x {
				walk(sub)
			}
		}
	}
	walk(doc.Root)
}

func fieldsOf(typ reflect.Type) (all, required []string) {
	for f := range typ.Fields() {
		if f.Anonymous {
			a, r := fieldsOf(f.Type)
			all, required = append(all, a...), append(required, r...)
			continue
		}
		name, options, _ := strings.Cut(f.Tag.Get("json"), ",")
		all = append(all, name)
		if options == "" {
			required = append(required, name)
		}
	}
	slices.Sort(all)
	slices.Sort(required)
	return all, required
}

func TestTheDocumentHasTheFieldsOfTheTypes(t *testing.T) {
	for name, v := range map[string]any{
		"Models": publicapi.Models{}, "Model": bundle.Model{}, "Price": bundle.Price{}, "Tier": bundle.Tier{}, "Source": bundle.Source{},
	} {
		s, err := document(t).Definition(schemas + name)
		if err != nil {
			t.Fatal(err)
		}
		var all, required []string
		for field := range s["properties"].(object) {
			all = append(all, field)
		}
		for _, field := range s["required"].([]any) {
			required = append(required, field.(string))
		}
		slices.Sort(all)
		slices.Sort(required)
		wantAll, wantRequired := fieldsOf(reflect.TypeOf(v))
		if !slices.Equal(all, wantAll) || !slices.Equal(required, wantRequired) {
			t.Errorf("%s: the document has %v, required %v; the type %v, required %v", name, all, required, wantAll, wantRequired)
		}
	}
}

func TestTheDocumentHasTheWordsAndLimitsOfThePackage(t *testing.T) {
	at := func(path ...string) object {
		s := document(t).Root["components"].(object)["schemas"].(object)
		for _, name := range path {
			s = s[name].(object)
		}
		return s
	}
	for _, tt := range []struct {
		list any
		want []string
	}{
		{at("Model", "properties", "can", "items")["examples"], bundle.Abilities()},
		{at("Model", "properties", "levels", "items")["examples"], bundle.Levels()},
		{at("Error", "properties", "error")["examples"], []string{string(ingest.KindShape), string(ingest.KindRateLimited), string(ingest.KindUnavailable)}},
	} {
		var got []string
		for _, w := range tt.list.([]any) {
			got = append(got, w.(string))
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("the document has %v, the package %v", got, tt.want)
		}
	}
	for _, tt := range []struct {
		got  any
		want float64
	}{
		{at("Models", "properties", "models")["maxItems"], bundle.MaxModels},
		{at("Models", "properties", "sources")["maxItems"], bundle.MaxSources},
		{at("Model", "properties", "aliases")["maxItems"], bundle.MaxAliases},
		{at("Model", "properties", "prices")["maxItems"], bundle.MaxPrices},
		{at("Model", "properties", "context")["maximum"], bundle.MaxContext},
		{at("Price", "properties", "tiers")["maxItems"], bundle.MaxTiers},
		{at("Money")["maximum"], bundle.MaxPrice},
		{at("CacheMoney")["maximum"], bundle.MaxPrice},
		{at("Source", "properties", "notice")["maxLength"], bundle.MaxNotice},
	} {
		if tt.got != tt.want {
			t.Errorf("the document has %v, the package %v", tt.got, tt.want)
		}
	}
}

func TestTheDocumentTakesTheErrors(t *testing.T) {
	c := schema(t, "Error")
	for _, e := range []ingest.ErrorResponse{
		{ServerTime: contractstest.Epoch(), Error: ingest.KindShape},
		{ServerTime: contractstest.Epoch(), Error: ingest.KindUnavailable, RetryAfter: 60},
	} {
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Check(raw); err != nil {
			t.Error(err)
		}
	}
}

func FuzzDecodeModels(f *testing.F) {
	raw := encoded(f)
	c := schema(f, "Models")
	f.Add(raw)
	f.Add(bytes.Replace(raw, []byte(`"images"`), []byte(`"video"`), 1))
	f.Add(bytes.Replace(raw, []byte(`"currency"`), []byte(`"x":{"a":1,"a":2},"currency"`), 1))
	f.Add([]byte(`{"currency":"USD","unit":"micro-dollars per million tokens","models":[{}]}`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		m, err := publicapi.DecodeModels(raw)
		if err != nil {
			return
		}
		again, err := publicapi.EncodeModels(m)
		if err != nil {
			t.Fatalf("a taken list cannot be written: %v", err)
		}
		if err := c.Check(again); err != nil {
			t.Fatalf("the document refuses a taken list: %v\n%s", err, again)
		}
		back, err := publicapi.DecodeModels(again)
		if err != nil {
			t.Fatalf("a taken list does not survive a round trip: %v", err)
		}
		if third, err := publicapi.EncodeModels(back); err != nil || !bytes.Equal(third, again) {
			t.Fatalf("a round trip changes the list: %v", err)
		}
	})
}
