package phone

import (
	"bytes"
	"encoding/json"
	"errors"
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
	if _, err := Decode(raw); err == nil {
		t.Fatal("took a place with a space")
	}
}

func change(t *testing.T, edit func(m map[string]any)) []byte {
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
	link := func(path, kind string) func(m map[string]any) {
		return func(m map[string]any) {
			m["links"] = []any{map[string]any{"actionId": "m3xq5n2k7p4r6s2t", "kind": kind, "path": path}}
		}
	}
	cases := map[string]struct {
		edit func(m map[string]any)
		want error
	}{
		"another version":        {func(m map[string]any) { m["v"] = 2 }, ErrVersion},
		"an unknown platform":    {func(m map[string]any) { m["platform"] = "web" }, ErrMalformed},
		"a wide size":            {func(m map[string]any) { m["size"] = "w" }, ErrMalformed},
		"a frame of another one": {func(m map[string]any) { m["platform"] = "ios" }, ErrMalformed},
		"a ttl too short":        {func(m map[string]any) { m["ttl"] = 5 }, ErrMalformed},
		"a ttl too long":         {func(m map[string]any) { m["ttl"] = MaxTTL + 1 }, ErrMalformed},
		"no rev":                 {func(m map[string]any) { delete(m, "rev") }, ErrMalformed},
		"a version below zero":   {func(m map[string]any) { m["version"] = -1 }, ErrMalformed},
		"a tree that is a list":  {func(m map[string]any) { m["tree"] = []any{1} }, ErrMalformed},
		"a tree of version 2":    {func(m map[string]any) { m["tree"] = map[string]any{"version": 2} }, ErrMalformed},
		"no tree":                {func(m map[string]any) { delete(m, "tree") }, ErrMalformed},
		"a web address":          {link("https://example.com/pages/a/b", KindPage), ErrMalformed},
		"another host":           {link("//example.com/pages/a/b", KindPage), ErrMalformed},
		"a kind that lies":       {link("/wallet", KindPage), ErrMalformed},
		"a route not listed":     {link("/agent", KindRoute), ErrMalformed},
		"an odd action id":       {func(m map[string]any) { m["taps"] = map[string]any{"face": "A B"} }, ErrMalformed},
		"two links of one tap": {func(m map[string]any) {
			l := map[string]any{"actionId": "m3xq5n2k7p4r6s2t", "kind": KindRoute, "path": "/wallet"}
			m["links"] = []any{l, l}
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
	for _, p := range bad {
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
	} {
		if _, err := DecodeResolved([]byte(raw)); err == nil {
			t.Fatalf("%s was taken", raw)
		}
	}
}
