package phone

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

const (
	press = "m3xq5n2k7p4r6s2t"
	other = "a2b3c4d5e6f7g2h3"
)

var hostilePaths = []string{
	"", " ", "/", "https://evil.example/wallet", "HTTPS://evil.example", "//evil.example/wallet", "///evil.example",
	`/\evil.example`, `\\evil.example`, "https:/wallet", "javascript:alert(1)", "intent://scan/#Intent;scheme=zxing;end",
	"popcan://wallet", "file:///etc/hosts", "data:text/html,x", "tel:112", "/wallet:80", "https://me:secret@evil.example/wallet",
	"/pages/me:secret@evil.example/b", "/pages/a/b@evil.example", "/../wallet", "/pages/../wallet", "/pages/a/../../wallet",
	"/pages/a/./b", "/pages/a/..", "/pages/a/%2e%2e", "/pages/a%2fb/c", "/pages//b", "/pages/a//b", "/./wallet", "/wallet/..",
	"/wallet\n", "/wallet\r\nHost: evil.example", "/wallet\x00", "\t/wallet", " /wallet", "/wallet ", "/pages/a/b\n",
	"/pages/a/b?id=1\n", "/pages/a/b\x7f", "/pages/a/\u202eb", "/wallet\u200b", "/w\u0430llet", "/wallet#top",
	"/pages/a/b?next=//evil.example", "/pages/a/b?next=https://evil.example", "/pages/a/b?id=..%2f", "/pages/a/b?id=1;x=2",
	"/pages/a/b?id=1&id=2", "/pages/a/b?" + strings.Repeat("x", MaxPath),
}

func future(t testing.TB) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/snapshot.future.json")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func withLink(t testing.TB, kind, path string) []byte {
	t.Helper()
	return change(t, func(m map[string]any) {
		m["taps"] = map[string]any{"face": press, "face.buttons.0": press, "face.buttons.1": other}
		m["links"] = []any{map[string]any{"actionId": press, "kind": kind, "path": path}}
	})
}

func mustDecode(t testing.TB, raw []byte) Snapshot {
	t.Helper()
	s, err := Decode(raw)
	if err != nil {
		t.Fatalf("the whole widget is gone: %v", err)
	}
	return s
}

func TestASnapshotFromTheFuture(t *testing.T) {
	const golden = "testdata/snapshot.future.read.golden.json"
	s := mustDecode(t, future(t))
	got, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if *update {
		if err := os.WriteFile(golden, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("read as\n%s", got)
	}
	if taps := map[string]string{"face.buttons.0": press, "face.buttons.1": other}; !maps.Equal(s.Taps, taps) {
		t.Fatalf("presses %v", s.Taps)
	}
	if Check(future(t)) == nil || s.Validate() == nil {
		t.Fatal("a server of today may send it")
	}
}

func TestAnUnknownLinkCostsOnlyItsOwnPress(t *testing.T) {
	links := map[string][2]string{
		"a route of a later version": {KindRoute, "/album"},
		"a kind of a later version":  {"sheet", "/pages/scan-docs/last"},
		"a later kind, a known path": {"sheet", "/wallet"},
		"no kind":                    {"", "/wallet"},
		"a kind that lies":           {KindPage, "/wallet"},
	}
	for _, p := range hostilePaths {
		links["route "+p] = [2]string{KindRoute, p}
		links["page "+p] = [2]string{KindPage, p}
	}
	for name, l := range links {
		t.Run(name, func(t *testing.T) {
			raw := withLink(t, l[0], l[1])
			s := mustDecode(t, raw)
			if s.Links == nil || len(s.Links) != 0 {
				t.Fatalf("links %+v", s.Links)
			}
			if !maps.Equal(s.Taps, map[string]string{"face.buttons.1": other}) {
				t.Fatalf("a place whose link is gone can still be pressed: %v", s.Taps)
			}
			if !bytes.Contains(s.Tree, []byte("Documents")) {
				t.Fatalf("tree %s", s.Tree)
			}
			if !errors.Is(Check(raw), ErrMalformed) {
				t.Fatal("a server may send it")
			}
		})
	}
}

func TestALinkThatCannotBeRead(t *testing.T) {
	good := map[string]any{"actionId": press, "kind": KindRoute, "path": "/wallet"}
	tests := map[string]struct {
		links any
		want  map[string]string
		left  int
	}{
		"two links of one press": {[]any{good, map[string]any{"actionId": press, "kind": KindRoute, "path": "/stash"}}, map[string]string{"b": other}, 0},
		"a known and an unknown": {[]any{map[string]any{"actionId": press, "kind": KindRoute, "path": "/album"}, good}, map[string]string{"b": other}, 0},
		"a path of another type": {[]any{map[string]any{"actionId": press, "kind": KindRoute, "path": 7}}, map[string]string{"b": other}, 0},
		"no path":                {[]any{map[string]any{"actionId": press, "kind": KindRoute}}, map[string]string{"b": other}, 0},
		"no press":               {[]any{map[string]any{"kind": KindRoute, "path": "/wallet"}, good}, map[string]string{"a": press, "b": other}, 1},
		"an odd press":           {[]any{map[string]any{"actionId": "A B", "kind": KindRoute, "path": "/wallet"}, good}, map[string]string{"a": press, "b": other}, 1},
		"no object":              {[]any{nil, 7, "/wallet", []any{}, good}, map[string]string{"a": press, "b": other}, 1},
		"no list":                {map[string]any{"a": good}, map[string]string{"a": press, "b": other}, 0},
		"null":                   {nil, map[string]string{"a": press, "b": other}, 0},
	}
	for name, c := range tests {
		t.Run(name, func(t *testing.T) {
			s := mustDecode(t, change(t, func(m map[string]any) {
				m["taps"] = map[string]any{"a": press, "b": other}
				m["links"] = c.links
			}))
			if s.Links == nil || len(s.Links) != c.left || !maps.Equal(s.Taps, c.want) {
				t.Fatalf("taps %v, links %+v", s.Taps, s.Links)
			}
		})
	}
}

func TestAPlaceAroundALostOneIsLostToo(t *testing.T) {
	const lost = "k7p4r6s2tm3xq5n2"
	tests := map[string]struct{ taps, want map[string]string }{
		"a button on a pressable face": {
			map[string]string{"face": other, "face.buttons.0": lost, "face.buttons.1": press},
			map[string]string{"face.buttons.1": press},
		},
		"an item of a pressable block": {
			map[string]string{"blocks.1": other, "blocks.1#a": lost, "blocks.1#b": other, "blocks.10": other},
			map[string]string{"blocks.1#b": other, "blocks.10": other},
		},
		"items whose ids look nested": {
			map[string]string{"blocks.1#a": other, "blocks.1#a.b": lost, "blocks.1#a#b": lost},
			map[string]string{"blocks.1#a": other},
		},
		"a lost place around a good one": {
			map[string]string{"blocks.1": lost, "blocks.1.blocks.0": other},
			map[string]string{"blocks.1.blocks.0": other},
		},
		"nothing is left": {map[string]string{"face": other, "face.rows.0": lost}, nil},
	}
	for name, c := range tests {
		t.Run(name, func(t *testing.T) {
			s := mustDecode(t, change(t, func(m map[string]any) {
				m["taps"] = c.taps
				m["links"] = []any{
					map[string]any{"actionId": lost, "kind": KindRoute, "path": "/album"},
					map[string]any{"actionId": press, "kind": KindRoute, "path": "/wallet"},
				}
			}))
			if !reflect.DeepEqual(s.Taps, c.want) {
				t.Fatalf("taps %v", s.Taps)
			}
		})
	}
}

func TestAFieldThatCannotBeRead(t *testing.T) {
	frame, _ := FrameOf(PlatformAndroid, "s")
	both := map[string]string{"face.buttons.0": press, "face.buttons.1": other}
	opens := map[string]string{"face.buttons.0": press}
	tests := []struct {
		name, field string
		values      []any
		change      func(s *Snapshot)
	}{
		{"rev", "rev", []any{nil, 7, "", "a b", strings.Repeat("a", 65)}, func(s *Snapshot) { s.Rev = "" }},
		{"version", "version", []any{nil, -1, 1.5, "7", 1e30}, func(s *Snapshot) { s.Version, s.Taps = 0, opens }},
		{"ttl short or unreadable", "ttl", []any{nil, 5, -1, 60.5, "1800", 1e30}, func(s *Snapshot) { s.TTL = MinTTL }},
		{"ttl long", "ttl", []any{MaxTTL + 1, 1 << 40}, func(s *Snapshot) { s.TTL = MaxTTL }},
		{"platform", "platform", []any{nil, 7, "", "watch", "Android"}, func(s *Snapshot) { s.Platform, s.Frame = "", Frame{} }},
		{"size", "size", []any{nil, 7, "", "w", "S"}, func(s *Snapshot) { s.Size, s.Frame, s.Taps = "", Frame{}, opens }},
		{"frame", "frame", []any{nil, 7, map[string]any{"w": -1}, map[string]any{"w": 1 << 30, "h": 1, "tap": 1, "pill": 1, "paged": true}}, func(s *Snapshot) { s.Frame = frame }},
		{"taps", "taps", []any{nil, 7, []any{press}, map[string]any{"a": 7, "b c": other, "d": "A B"}}, func(s *Snapshot) { s.Taps = nil }},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			for _, v := range append(c.values, "missing") {
				if v == "missing" && c.name == "ttl long" {
					continue
				}
				raw := change(t, func(m map[string]any) {
					m["taps"] = map[string]any{"face.buttons.0": press, "face.buttons.1": other}
					m[c.field] = v
					if v == "missing" {
						delete(m, c.field)
					}
				})
				want := mustDecode(t, fixture(t))
				want.Taps = both
				c.change(&want)
				got := mustDecode(t, raw)
				if want.Tree = got.Tree; !reflect.DeepEqual(got, want) {
					t.Fatalf("%v:\ngot  %+v\nwant %+v", v, got, want)
				}
				if c.field != "taps" && !errors.Is(Check(raw), ErrMalformed) {
					t.Fatalf("%v: a server may send it", v)
				}
			}
		})
	}
}

func TestSameTree(t *testing.T) {
	a := mustDecode(t, fixture(t))
	if !a.SameTree(a) {
		t.Fatal("a tree is not the same as itself")
	}
	a.Rev = ""
	if a.SameTree(a) {
		t.Fatal("two trees nobody can compare are the same")
	}
}

func TestCheck(t *testing.T) {
	if err := Check(fixture(t)); err != nil {
		t.Fatal(err)
	}
	if err := Check(make([]byte, MaxSnapshot+1)); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(m map[string]any){
		"an unknown field":          func(m map[string]any) { m["later"] = 1 },
		"an unknown field of frame": func(m map[string]any) { m["frame"].(map[string]any)["later"] = 1 },
		"no links":                  func(m map[string]any) { delete(m, "links") },
		"links null":                func(m map[string]any) { m["links"] = nil },
		"taps null":                 func(m map[string]any) { m["taps"] = nil },
		"an odd place":              func(m map[string]any) { m["taps"] = map[string]any{"a b": press} },
		"an odd action":             func(m map[string]any) { m["taps"] = map[string]any{"a": "A B"} },
		"two links of one press": func(m map[string]any) {
			m["links"] = slices.Repeat(m["links"].([]any), 2)
		},
	} {
		if err := Check(change(t, edit)); !errors.Is(err, ErrMalformed) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}
