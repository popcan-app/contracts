package phone

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func FuzzDecode(f *testing.F) {
	f.Add(fixture(f))
	f.Add([]byte(`{"v":1}`))
	f.Add(append(fixture(f), ']'))
	f.Add([]byte(``))
	f.Add(future(f))
	for _, p := range hostilePaths {
		f.Add(withLink(f, KindPage, p))
	}
	f.Add([]byte(`{"v":1,"id":"a","tree":{"version":1},"taps":{"face":"x","face.rows.0":"y"},"links":[{"actionId":"x","kind":"route","path":"/wallet"},{"actionId":"x","kind":"route","path":"/stash"},7,null]}`))
	f.Add([]byte(`{"v":1,"id":"a","tree":{"version":1},"taps":[],"links":{},"ttl":1e99,"version":-1,"size":{},"rev":null}`))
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
		same, err := Decode(again)
		if err != nil {
			t.Fatalf("a taken snapshot does not survive a round trip: %v", err)
		}
		same.Tree = s.Tree
		if !reflect.DeepEqual(s, same) {
			t.Fatalf("read again it is another snapshot:\n%+v\n%+v", s, same)
		}
		sound := s
		sound.Rev, sound.Platform, sound.Size = "a", PlatformIOS, "s"
		sound.Frame, _ = FrameOf(PlatformIOS, "s")
		if err := sound.Validate(); err != nil {
			t.Fatalf("a value was neither good nor left out: %v in %+v", err, s)
		}
		if want, _ := FrameOf(s.Platform, s.Size); s.Frame != want {
			t.Fatalf("frame %+v of %q %q", s.Frame, s.Platform, s.Size)
		}
		for _, l := range s.Links {
			if !strings.HasPrefix(l.Path, "/") || strings.HasPrefix(l.Path, "//") || strings.ContainsAny(l.Path, ":\\@#%\n\x00") {
				t.Fatalf("took a path that leaves the server: %q", l.Path)
			}
		}
		if Check(raw) == nil && s.Validate() != nil {
			t.Fatal("a server may send what a phone cannot read whole")
		}
	})
}

func FuzzParsePath(f *testing.F) {
	for _, p := range []string{"/wallet", "/pages/a/b", "/pages/a/b?id=1&mode=qr", "//x", "/pages/a/b?"} {
		f.Add(p)
	}
	for _, p := range hostilePaths {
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
	f.Add([]byte(`{"kind":"page","path":"/pages/a/b","params":{"a=1&b":"2"}}`))
	f.Add([]byte(`{"kind":"route","path":"/wallet"}}`))
	f.Add([]byte(`{"kind":"route","path":"/later"}`))
	f.Add([]byte(`{"kind":"route","path":"/wallet","path":"//evil.example"}`))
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
		for k, v := range r.Params {
			if !keyRe.MatchString(k) || !valueRe.MatchString(v) {
				t.Fatalf("took the param %q=%q", k, v)
			}
		}
	})
}
