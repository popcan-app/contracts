package phone

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func fixture(t testing.TB) []byte {
	t.Helper()
	return bytes.TrimSpace(Example())
}

func TestTheFixtureIsAValidSnapshot(t *testing.T) {
	s, err := Decode(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	if s.Size != "s" || s.Frame.W != 172 || len(s.Links) != 1 || s.Links[0].Kind != KindPage {
		t.Fatalf("decoded %+v", s)
	}
	if s.Taps["face.buttons.0"] != s.Links[0].ActionID {
		t.Fatalf("the place of a face button is face.buttons.<index>: %v", s.Taps)
	}
	first := Example()
	first[0] = 'x'
	if Example()[0] != '{' {
		t.Fatal("Example hands out its own bytes")
	}
}

func TestASnapshotTakesFieldsItDoesNotKnow(t *testing.T) {
	raw := bytes.Replace(fixture(t), []byte(`{"v":1,`), []byte(`{"v":1,"later":{"x":1},`), 1)
	if _, err := Decode(raw); err != nil {
		t.Fatal(err)
	}
}

func TestAPlaceNamesAnItemByItsOwnID(t *testing.T) {
	raw := change(t, func(m map[string]any) { m["taps"] = map[string]any{"blocks.2#a/b:c?d": "m3xq5n2k7p4r6s2t"} })
	if _, err := Decode(raw); err != nil {
		t.Fatal(err)
	}
	raw = change(t, func(m map[string]any) { m["taps"] = map[string]any{"blocks.2#a b": "m3xq5n2k7p4r6s2t"} })
	s, err := Decode(raw)
	if err != nil || len(s.Taps) != 0 {
		t.Fatalf("a place with a space: %v %v", s.Taps, err)
	}
}

func change(t testing.TB, edit func(m map[string]any)) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(fixture(t), &m); err != nil {
		t.Fatal(err)
	}
	edit(m)
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestASnapshotIsRefused(t *testing.T) {
	many := func(n int) map[string]any {
		m := make(map[string]any, n)
		for i := range n {
			m[fmt.Sprintf("later %d", i)] = 7
		}
		return m
	}
	cases := map[string]struct {
		edit func(m map[string]any)
		want error
	}{
		"another version":        {func(m map[string]any) { m["v"] = 2 }, ErrVersion},
		"no version":             {func(m map[string]any) { delete(m, "v") }, ErrVersion},
		"a version as a text":    {func(m map[string]any) { m["v"] = "1" }, ErrVersion},
		"no id":                  {func(m map[string]any) { delete(m, "id") }, ErrMalformed},
		"an id that is a path":   {func(m map[string]any) { m["id"] = "../wallet" }, ErrMalformed},
		"a tree that is a list":  {func(m map[string]any) { m["tree"] = []any{1} }, ErrMalformed},
		"a tree of version 2":    {func(m map[string]any) { m["tree"] = map[string]any{"version": 2} }, ErrMalformed},
		"no tree":                {func(m map[string]any) { delete(m, "tree") }, ErrMalformed},
		"a tree over its cap":    {func(m map[string]any) { m["tree"] = map[string]any{"version": 1, "x": strings.Repeat("x", MaxTree)} }, ErrMalformed},
		"more taps, all unknown": {func(m map[string]any) { m["taps"] = many(MaxTaps + 1) }, ErrMalformed},
		"more links, all unknown": {func(m map[string]any) {
			m["links"] = slices.Repeat([]any{map[string]any{"kind": "later"}}, MaxLinks+1)
		}, ErrMalformed},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode(change(t, c.edit)); !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
	for _, tail := range []string{" {}", "]", "}", " ]", "x", "1"} {
		if _, err := Decode(append(fixture(t), []byte(tail)...)); !errors.Is(err, ErrMalformed) {
			t.Fatalf("trailing %q: %v", tail, err)
		}
	}
	if _, err := Decode(append(fixture(t), []byte(" \n")...)); err != nil {
		t.Fatalf("trailing space: %v", err)
	}
	for _, twice := range []string{
		`"id":"scan-docs"`, `"size":"s"`, `"face.buttons.0":"m3xq5n2k7p4r6s2t"`, `"kind":"page"`, `"palette":"paper"`,
	} {
		raw := bytes.Replace(fixture(t), []byte(twice), []byte(twice+","+twice), 1)
		if _, err := Decode(raw); !errors.Is(err, ErrMalformed) {
			t.Fatalf("a key given twice, %s: %v", twice, err)
		}
	}
	if _, err := Decode(make([]byte, MaxSnapshot+1)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversize: %v", err)
	}
}

func TestFramesFollowTheKit(t *testing.T) {
	for _, p := range Platforms() {
		for _, s := range Sizes() {
			f, ok := FrameOf(p, s)
			if !ok || f.W <= 0 || f.H <= 0 || f.Tap < 44 {
				t.Fatalf("%s %s: %+v", p, s, f)
			}
		}
	}
	if _, ok := FrameOf("web", "s"); ok {
		t.Fatal("the web is not a phone")
	}
}

func TestParsePath(t *testing.T) {
	good := map[string]Target{
		"/wallet":                     {Kind: KindRoute, Path: "/wallet"},
		"/pages/scan-docs/scan":       {Kind: KindPage, Path: "/pages/scan-docs/scan", Module: "scan-docs", Page: "scan"},
		"/pages/a/b?id=7&mode=qr.x-1": {Kind: KindPage, Path: "/pages/a/b", Module: "a", Page: "b", Params: map[string]string{"id": "7", "mode": "qr.x-1"}},
	}
	for p, want := range good {
		got, err := ParsePath(p)
		if err != nil || got.Kind != want.Kind || got.Path != want.Path || got.Module != want.Module || got.Page != want.Page || len(got.Params) != len(want.Params) {
			t.Fatalf("%s: %+v %v", p, got, err)
		}
		for k, v := range want.Params {
			if got.Params[k] != v {
				t.Fatalf("%s: %s=%s", p, k, got.Params[k])
			}
		}
	}
	bad := []string{
		"", "wallet", "/wallet/", "/wallet?x=1", "//evil/pages/a/b", "https://evil/pages/a/b", "/pages/a", "/pages/A/b",
		"/pages/types/b", "/pages/a/b/c", "/pages/a/b?", "/pages/a/b?mode=qr&id=7", "/pages/a/b?id=1&id=2",
		"/pages/a/b?id", "/pages/a/b?id=", "/pages/a/b?id=a%20b", "/pages/a/b#x", "/pages/a/b?Id=1",
		"/pages/a/b?a=1&b=1&c=1&d=1&e=1&f=1&g=1&h=1&i=1", "/pages/a/" + strings.Repeat("x", 65),
		"/pages/a/b?id=" + strings.Repeat("x", 65), "/pages/a/b?id=1#x",
	}
	for _, p := range append(bad, hostilePaths...) {
		if _, err := ParsePath(p); !errors.Is(err, ErrPath) {
			t.Fatalf("%q was taken", p)
		}
	}
}

func TestDecodeResolved(t *testing.T) {
	for _, raw := range []string{
		`{"kind":"page","path":"/pages/scan-docs/scan","params":{"mode":"qr"}}`,
		`{"kind":"page","path":"/pages/scan-docs/scan"}`,
		`{"kind":"route","path":"/wallet"}`,
	} {
		if _, err := DecodeResolved([]byte(raw)); err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
	}
	for _, raw := range []string{
		`{"kind":"page","path":"/pages/scan-docs/scan?mode=qr"}`,
		`{"kind":"route","path":"/wallet","params":{"a":"b"}}`,
		`{"kind":"page","path":"/wallet"}`,
		`{"kind":"page","path":"https://evil/pages/a/b"}`,
		`{"kind":"page","path":"/pages/a/b","params":{"x":"a b"}}`,
		`{"kind":"route","path":"/wallet"} {}`,
		`{"kind":"route","path":"/wallet"}}`,
		`{"kind":"route","path":"/wallet"}]`,
		`{"kind":"route","path":"/later"}`,
		`{"kind":"later","path":"/wallet"}`,
		`{"kind":"route"}`,
		`{"kind":"route","path":"/wallet","path":"/stash"}`,
		`{"kind":"route","path":"/wallet","params":7}`,
		`{"kind":"page","path":"/pages/a/b","params":{"x":"1","y":7}}`,
		`{"Kind":"route","Path":"/wallet"}`,
		`{"kind":"page","path":"/pages/a/b","params":{"a=1&b":"2"}}`,
		`{"kind":"page","path":"/pages/a/b","params":{"a":"1&b=2"}}`,
		`{"kind":"page","path":"/pages/a/b","params":{"":"1"}}`,
		`{"kind":"page","path":"/pages/a/b","params":{"a":"1#x"}}`,
	} {
		if r, err := DecodeResolved([]byte(raw)); err == nil || !reflect.DeepEqual(r, Resolved{}) {
			t.Fatalf("%s was taken: %+v", raw, r)
		}
	}
}
