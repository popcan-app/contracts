package speech

import (
	"bytes"
	"flag"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite speech.ts")

func TestTheTypeScriptIsMadeFromTheSchemas(t *testing.T) {
	want := typeScript(t)
	if *update {
		if err := os.WriteFile("speech.ts", want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if !bytes.Equal(TypeScript(), want) {
		t.Fatalf("speech.ts changed; run go test ./speech -update if intended:\n%s", want)
	}
}

func title(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

func typeScript(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	line := func(format string, a ...any) { fmt.Fprintf(&out, format+"\n", a...) }
	line("// Made from the schemas of github.com/popcan-app/contracts/speech. Do not edit.\n")
	for _, c := range []struct {
		name  string
		value any
	}{
		{"LISTEN_PATH", PathListen},
		{"OFFER_PATH", PathOffer},
		{"FILES_PATH", PathFiles},
		{"RATE", Rate},
		{"FRAME_SAMPLES", FrameSamples},
		{"MAX_PHRASE", MaxPhrase},
		{"MAX_SOUND", MaxSound},
		{"MAX_WAITING", MaxWaiting},
		{"MAX_TEXT", MaxText},
		{"CAPTION_END_MS", CaptionEndMs},
		{"CAPTION_MAX_MS", CaptionMaxMs},
	} {
		line("export const %s = %s", c.name, bytesOf(t, c.value))
	}
	for _, s := range []struct {
		schema []byte
		suffix string
		root   string
	}{{DeviceSchema(), "Message", "DeviceMessage"}, {ServerSchema(), "Message", "ServerMessage"}, {OfferSchema(), "", "Offer"}} {
		root := checker(t, s.schema).Root
		defs := root["$defs"].(obj)
		names := map[string]string{}
		for _, name := range slices.Sorted(maps.Keys(defs)) {
			def := defs[name].(obj)
			words := def["enum"]
			if words == nil {
				words = def["examples"]
			}
			if words == nil {
				names[name] = title(name) + s.suffix
				if def["type"] != "object" {
					names[name] = typeOfSchema(t, def, nil)
				}
				continue
			}
			names[name] = title(name)
			var list []string
			for _, w := range words.([]any) {
				list = append(list, fmt.Sprintf("%q", w))
			}
			line("\nexport const %ss = [%s] as const", name, strings.Join(list, ", "))
			line("export type %s = (typeof %ss)[number]", title(name), name)
		}
		for _, name := range slices.Sorted(maps.Keys(defs)) {
			if def := defs[name].(obj); def["type"] == "object" {
				line("\nexport type %s = %s", names[name], typeOfSchema(t, def, names))
			}
		}
		if options, ok := root["oneOf"].([]any); ok {
			var list []string
			for _, o := range options {
				list = append(list, typeOfSchema(t, o.(obj), names))
			}
			union := "export type " + s.root + " = " + strings.Join(list, " | ")
			if len(union) > 120 {
				union = "export type " + s.root + " =\n  | " + strings.Join(list, "\n  | ")
			}
			line("\n%s", union)
		} else {
			line("\nexport type %s = %s", s.root, typeOfSchema(t, root, names))
		}
	}
	return out.Bytes()
}

func typeOfSchema(t *testing.T, s obj, names map[string]string) string {
	t.Helper()
	if ref, ok := s["$ref"].(string); ok {
		return names[strings.TrimPrefix(ref, "#/$defs/")]
	}
	if c, ok := s["const"]; ok {
		return string(bytesOf(t, c))
	}
	switch s["type"] {
	case "string", "boolean":
		return s["type"].(string)
	case "integer":
		return "number"
	case "array":
		return typeOfSchema(t, s["items"].(obj), names) + "[]"
	case "object":
		fields := s["properties"].(obj)
		var order []string
		for _, r := range s["required"].([]any) {
			order = append(order, r.(string))
		}
		required := len(order)
		for _, name := range slices.Sorted(maps.Keys(fields)) {
			if !slices.Contains(order, name) {
				order = append(order, name)
			}
		}
		var out strings.Builder
		out.WriteString("{\n")
		for i, name := range order {
			mark := ""
			if i >= required {
				mark = "?"
			}
			fmt.Fprintf(&out, "  %s%s: %s\n", name, mark, typeOfSchema(t, fields[name].(obj), names))
		}
		return out.String() + "}"
	}
	t.Fatalf("no type for %v", s)
	return ""
}
