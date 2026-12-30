package speech

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/popcan-app/contracts/internal/jsonschema"
)

type obj = map[string]any

type example struct {
	Name    string          `json:"name"`
	Message json.RawMessage `json:"message"`
	Offer   json.RawMessage `json:"offer"`
}

func parse[T any](t testing.TB, raw []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func messages(t testing.TB, side string) []example {
	t.Helper()
	return parse[map[string][]example](t, Examples())[side]
}

func offers(t testing.TB) []example {
	t.Helper()
	return parse[map[string][]example](t, Offers())["offers"]
}

func bytesOf(t testing.TB, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func checker(t testing.TB, schema []byte) jsonschema.Checker {
	t.Helper()
	c, err := jsonschema.New(schema)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func sameJSON(t testing.TB, a, b []byte) bool {
	t.Helper()
	return reflect.DeepEqual(parse[any](t, a), parse[any](t, b))
}

func TestEveryExampleIsReadAndWrittenBack(t *testing.T) {
	for _, side := range []struct {
		list   []example
		types  []string
		decode func([]byte) (Message, error)
		schema []byte
	}{
		{messages(t, "device"), DeviceTypes(), DecodeDevice, DeviceSchema()},
		{messages(t, "server"), ServerTypes(), DecodeServer, ServerSchema()},
	} {
		seen := map[string]bool{}
		for _, e := range side.list {
			m, err := side.decode(e.Message)
			if err != nil {
				t.Fatalf("%s: %v", e.Name, err)
			}
			seen[m.Type()] = true
			again, err := Encode(m)
			if err != nil || !sameJSON(t, e.Message, again) {
				t.Fatalf("%s: %v\n%s\n%s", e.Name, err, e.Message, again)
			}
			if err := checker(t, side.schema).Check(e.Message); err != nil {
				t.Errorf("%s: the schema: %v", e.Name, err)
			}
		}
		for _, typ := range side.types {
			if !seen[typ] {
				t.Errorf("no example of %q", typ)
			}
		}
		if len(seen) != len(side.types) {
			t.Errorf("types missing from the list: %v", seen)
		}
	}
	for _, e := range offers(t) {
		o, err := DecodeOffer(e.Offer)
		if err != nil {
			t.Fatalf("%s: %v", e.Name, err)
		}
		again, err := EncodeOffer(o)
		if err != nil || !sameJSON(t, e.Offer, again) {
			t.Fatalf("%s: %v\n%s\n%s", e.Name, err, e.Offer, again)
		}
		if err := checker(t, OfferSchema()).Check(e.Offer); err != nil {
			t.Errorf("%s: the schema: %v", e.Name, err)
		}
	}
}

func set(key string, v any) func(obj) { return func(m obj) { m[key] = v } }

func unset(key string) func(obj) { return func(m obj) { delete(m, key) } }

func at(o any, path ...any) any {
	for _, p := range path {
		switch p := p.(type) {
		case string:
			o = o.(obj)[p]
		case int:
			o = o.([]any)[p]
		}
	}
	return o
}

func in(edit func(obj), path ...any) func(obj) {
	return func(m obj) { edit(at(m, path...).(obj)) }
}

type refusal struct {
	name    string
	example string
	edit    func(obj)
	// between marks a rule between fields, which the schema does not know.
	between bool
}

func refuse(t *testing.T, list []refusal, examples []example, schema []byte, decode func([]byte) error) {
	t.Helper()
	c := checker(t, schema)
	for _, r := range list {
		t.Run(r.name, func(t *testing.T) {
			i := slices.IndexFunc(examples, func(e example) bool { return e.Name == r.example })
			if i < 0 {
				t.Fatalf("no example %q", r.example)
			}
			m := parse[obj](t, append(slices.Clone(examples[i].Message), examples[i].Offer...))
			r.edit(m)
			if err := decode(bytesOf(t, m)); !errors.Is(err, ErrMalformed) {
				t.Errorf("got %v", err)
			}
			if err := c.Check(bytesOf(t, m)); (err == nil) != r.between {
				t.Errorf("the schema: %v", err)
			}
		})
	}
}

func TestWhatIsRefused(t *testing.T) {
	refuse(t, []refusal{
		{"no phrase", "start for the chat", unset("phrase"), false},
		{"phrase 0", "start for the chat", set("phrase", 0), false},
		{"half a phrase", "start for the chat", set("phrase", 1.5), false},
		{"no use", "start for the chat", unset("use"), false},
		{"an unknown use", "start for the chat", set("use", "voicemail"), false},
	}, messages(t, "device"), DeviceSchema(), func(b []byte) error { _, err := DecodeDevice(b); return err })
	refuse(t, []refusal{
		{"another rate", "ready", set("rate", 48000), false},
		{"no pause", "ready", unset("endOfSpeechMs"), false},
		{"a pause too short", "ready", set("endOfSpeechMs", 99), false},
		{"a pause too long", "ready", set("endOfSpeechMs", MaxEndMs+1), false},
		{"heard nothing in particular", "heard", unset("phrase"), false},
		{"no words so far", "partial", set("text", ""), false},
		{"an empty text", "transcript", set("text", ""), false},
		{"two lines", "transcript", set("text", "a\nb"), false},
		{"a text turned around", "transcript", set("text", "a\u202eb"), false},
		{"too much text", "transcript", set("text", strings.Repeat("я", MaxText+1)), false},
		{"no code", "busy", unset("code"), false},
		{"a phrase below 1", "busy", set("phrase", -1), false},
	}, messages(t, "server"), ServerSchema(), func(b []byte) error { _, err := DecodeServer(b); return err })
	const all, here = "everything on the device", "the same machine"
	recognizer := []any{"models", 2}
	model := func(edit func(obj), path ...any) func(obj) {
		return in(edit, append(slices.Clone(recognizer), path...)...)
	}
	refuse(t, []refusal{
		{"no word about the machine", all, unset("here"), false},
		{"no word about live text", all, unset("live"), false},
		{"a use missing", all, in(unset("phone"), "uses"), false},
		{"a use without an answer", all, in(unset("device"), "uses", "chat"), false},
		{"no and no reason", all, in(set("device", false), "uses", "chat"), true},
		{"yes with a reason", all, in(set("reason", "key"), "uses", "chat"), true},
		{"yes on the same machine", all, set("here", true), true},
		{"the same machine as a reason elsewhere", here, set("here", false), true},
		{"no programs", all, unset("programs"), false},
		{"programs null", all, set("programs", nil), false},
		{"models null", all, set("models", nil), false},
		{"models and no program", all, set("programs", []any{}), true},
		{"only a program with needs", all, func(m obj) { m["programs"] = m["programs"].([]any)[1:] }, true},
		{"two programs for the same", all, in(set("needs", []any{}), "programs", 1), true},
		{"a program without needs", all, in(unset("needs"), "programs", 0), false},
		{"a need twice", all, in(set("needs", []any{"relaxed-simd", "relaxed-simd"}), "programs", 1), false},
		{"a path as file", all, in(set("file", "../hear.wasm"), "programs", 0), false},
		{"an address as checksum", all, in(set("sha256", "https://example.com"), "programs", 0), false},
		{"a checksum in capitals", all, in(set("sha256", strings.Repeat("A", 64)), "programs", 0), false},
		{"an empty file", all, in(set("bytes", 0), "programs", 0), false},
		{"one checksum with two sizes", all, func(m obj) {
			at(m, "models", 0, "files", 0).(obj)["sha256"] = at(m, "models", 1, "files", 0, "sha256")
		}, true},
		{"a model twice", all, func(m obj) { m["models"] = append(m["models"].([]any), at(m, "models", 0)) }, true},
		{"too many models", all, func(m obj) { m["models"] = slices.Repeat([]any{at(m, "models", 0)}, MaxModels+1) }, false},
		{"a model without files", all, model(set("files", []any{})), false},
		{"a name with a space", all, model(set("name", "en ru")), false},
		{"a recogniser of no language", all, model(unset("languages")), true},
		{"a recogniser without a clip", all, model(unset("clip")), true},
		{"a clip for a model that writes nothing", all, func(m obj) { at(m, "models", 0).(obj)["clip"] = at(m, "models", 2, "clip") }, true},
		{"a language twice", all, func(m obj) { l := at(m, "models", 2, "languages").([]any); l[1] = l[0] }, true},
		{"a language by its name", all, model(set("code", "English"), "languages", 0), false},
		{"a language the program does not know", all, model(set("codes", []any{}), "languages", 0), false},
		{"a clip in another language", all, model(set("language", "lt"), "clip"), true},
		{"a clip without its text", all, model(unset("text"), "clip"), false},
	}, offers(t), OfferSchema(), func(b []byte) error { _, err := DecodeOffer(b); return err })
}

func TestTheInputIsOneSmallJSONValue(t *testing.T) {
	good := `{"type":"heard","phrase":1}`
	for _, raw := range []string{"", "null", "[]", good + "]", good + good, `{"type":"heard","phrase":1,"phrase":2}`, `{"type":"heard","Phrase":1}`, `{"type":"heard","phrase":1,"x":"` + "\xff" + `"}`} {
		if _, err := DecodeServer([]byte(raw)); err == nil {
			t.Errorf("took %q", raw)
		}
	}
	if _, err := DecodeDevice(make([]byte, MaxDeviceMessage+1)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("device: %v", err)
	}
	if _, err := DecodeServer(make([]byte, MaxServerMessage+1)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("server: %v", err)
	}
	if _, err := DecodeOffer(make([]byte, MaxOffer+1)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("offer: %v", err)
	}
	if out, err := Encode(Transcript{Phrase: maxInt, Text: strings.Repeat("<", MaxText)}); err != nil {
		t.Errorf("the longest text does not fit: %d %v", len(out), err)
	}
}

func TestNewerSidesAreUnderstood(t *testing.T) {
	if m, err := DecodeServer([]byte(`{"type":"error","phrase":4,"code":"quota","later":{}}`)); err != nil || m != (Error{Phrase: 4, Code: CodeFailed}) {
		t.Fatalf("%+v %v", m, err)
	}
	if _, err := DecodeServer([]byte(`{"type":"speech"}`)); !errors.Is(err, ErrType) {
		t.Fatal(err)
	}
	if _, err := DecodeDevice([]byte(`{"type":"pause"}`)); !errors.Is(err, ErrType) {
		t.Fatal(err)
	}
	o := parse[obj](t, offers(t)[1].Offer)
	o["later"] = 1
	at(o, "uses").(obj)["voicemail"] = obj{"device": "maybe"}
	at(o, "uses", "call").(obj)["reason"] = "battery"
	program := parse[obj](t, bytesOf(t, at(o, "programs", 0)))
	program["needs"] = []any{"threads"}
	o["programs"] = append([]any{program}, o["programs"].([]any)...)
	at(o, "models", 0).(obj)["kind"] = "voice"
	got, err := DecodeOffer(bytesOf(t, o))
	if err != nil {
		t.Fatal(err)
	}
	if got.Uses.Call.Reason != ReasonOther || len(got.Programs) != 2 || len(got.Models) != 3 {
		t.Fatalf("%+v", got)
	}
}

func TestTheWriterIsStrict(t *testing.T) {
	for _, m := range []Message{Start{Phrase: 1}, Error{Code: "quota"}, Ready{}, Heard{}, Transcript{Phrase: 1, Text: "a\tb"}} {
		if _, err := Encode(m); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: %v", m.Type(), err)
		}
	}
	if _, err := EncodeOffer(Offer{}); !errors.Is(err, ErrMalformed) {
		t.Error(err)
	}
}

func wordsOf(t testing.TB, v any) []string {
	t.Helper()
	var out []string
	l := reflect.ValueOf(v)
	for i := range l.Len() {
		out = append(out, l.Index(i).String())
	}
	return out
}

func TestTheSchemasListTheSameWords(t *testing.T) {
	device, server, offer := checker(t, DeviceSchema()).Root, checker(t, ServerSchema()).Root, checker(t, OfferSchema()).Root
	for _, w := range []struct {
		list any
		root obj
		path []any
	}{
		{Places(), offer, []any{"$defs", "place", "enum"}},
		{Uses(), device, []any{"$defs", "use", "enum"}},
		{Uses(), offer, []any{"$defs", "permits", "required"}},
		{Reasons(), offer, []any{"$defs", "reason", "examples"}},
		{Needs(), offer, []any{"$defs", "need", "examples"}},
		{Kinds(), offer, []any{"$defs", "kind", "examples"}},
		{ErrorCodes(), server, []any{"$defs", "code", "examples"}},
	} {
		var got []string
		for _, v := range at(w.root, w.path...).([]any) {
			got = append(got, v.(string))
		}
		if want := wordsOf(t, w.list); !slices.Equal(got, want) {
			t.Errorf("%v: the schema has %v, the package %v", w.path, got, want)
		}
	}
}

func TestTheDocumentNamesEverything(t *testing.T) {
	doc, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	names := slices.Concat(DeviceTypes(), ServerTypes(), PartKinds())
	for _, l := range []any{Places(), Uses(), Reasons(), Needs(), Kinds(), ErrorCodes()} {
		names = append(names, wordsOf(t, l)...)
	}
	for _, n := range names {
		if !bytes.Contains(doc, []byte("`"+n+"`")) {
			t.Errorf("README.md does not name %q", n)
		}
	}
}

func FuzzDecodeDevice(f *testing.F) {
	for _, e := range messages(f, "device") {
		f.Add([]byte(e.Message))
	}
	fuzz(f, DeviceSchema(), DecodeDevice, Encode)
}

func FuzzDecodeServer(f *testing.F) {
	for _, e := range messages(f, "server") {
		f.Add([]byte(e.Message))
	}
	f.Add([]byte(`{"type":"error","phrase":4,"code":"quota"}`))
	fuzz(f, ServerSchema(), DecodeServer, Encode)
}

func FuzzDecodeOffer(f *testing.F) {
	for _, e := range offers(f) {
		f.Add([]byte(e.Offer))
	}
	fuzz(f, OfferSchema(), DecodeOffer, EncodeOffer)
}

func fuzz[T any](f *testing.F, schema []byte, decode func([]byte) (T, error), encode func(T) ([]byte, error)) {
	c := checker(f, schema)
	f.Add([]byte(`{"type":"end"}]`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		m, err := decode(raw)
		if err != nil {
			return
		}
		again, err := encode(m)
		if err != nil {
			t.Fatalf("what was taken cannot be written: %v", err)
		}
		if err := c.Check(again); err != nil {
			t.Fatalf("the schema refuses what was taken: %v\n%s", err, again)
		}
		m, err = decode(again)
		if err != nil {
			t.Fatalf("a round trip fails: %v", err)
		}
		if third, err := encode(m); err != nil || !bytes.Equal(again, third) {
			t.Fatalf("a round trip changes it: %v\n%s\n%s", err, again, third)
		}
	})
}
