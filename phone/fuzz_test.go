package phone

import (
	"encoding/json"
	"strings"
	"testing"
)

func FuzzDecode(f *testing.F) {
	f.Add(fixture(f))
	f.Add([]byte(`{"v":1}`))
	f.Add(append(fixture(f), ']'))
	f.Add([]byte(``))
	f.Fuzz(func(t *testing.T, raw []byte) {
		s, err := Decode(raw)
		if err != nil {
			return
		}
		if !json.Valid(raw) {
			t.Fatalf("took input that is not one JSON value: %q", raw)
		}
		again, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Decode(again); err != nil {
			t.Fatalf("a taken snapshot does not survive a round trip: %v", err)
		}
		for _, l := range s.Links {
			if !strings.HasPrefix(l.Path, "/") || strings.HasPrefix(l.Path, "//") || strings.Contains(l.Path, ":") {
				t.Fatalf("took a path that leaves the server: %q", l.Path)
			}
		}
	})
}

func FuzzParsePath(f *testing.F) {
	for _, p := range []string{"/wallet", "/pages/a/b", "/pages/a/b?id=1&mode=qr", "//x", "/pages/a/b?"} {
		f.Add(p)
	}
	f.Fuzz(func(t *testing.T, p string) {
		got, err := ParsePath(p)
		if err != nil {
			return
		}
		r := Resolved{Kind: got.Kind, Path: got.Path, Params: got.Params}
		if r.Validate() != nil {
			t.Fatalf("%q parsed but its parts do not resolve", p)
		}
		if strings.ContainsAny(p, ":#%/\\ ") && got.Kind == KindPage && strings.ContainsAny(p[len(got.Path):], ":#%/\\ ") {
			t.Fatalf("%q carries characters a param never has", p)
		}
	})
}

func FuzzDecodeResolved(f *testing.F) {
	f.Add([]byte(`{"kind":"page","path":"/pages/a/b","params":{"id":"1"}}`))
	f.Add([]byte(`{"kind":"route","path":"/wallet"}`))
	f.Add([]byte(`{"kind":"route","path":"/wallet"}}`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		r, err := DecodeResolved(raw)
		if err != nil {
			return
		}
		if !json.Valid(raw) {
			t.Fatalf("took input that is not one JSON value: %q", raw)
		}
		if _, err := ParsePath(r.Path); err != nil {
			t.Fatalf("took a path ParsePath refuses: %q", r.Path)
		}
	})
}
