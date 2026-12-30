package calls

import (
	"bytes"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/popcan-app/contracts/internal/jsonschema"
)

func newChecker(t testing.TB, raw []byte) jsonschema.Checker {
	t.Helper()
	c, err := jsonschema.New(raw)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestTheSchemasTakeEveryExample(t *testing.T) {
	f := examples(t)
	for _, side := range []struct {
		schema []byte
		list   []example
	}{{DeviceSchema(), f.Device}, {ServerSchema(), f.Server}} {
		c := newChecker(t, side.schema)
		for _, e := range side.list {
			if err := c.Check(e.Message); err != nil {
				t.Errorf("%s: %v", e.Name, err)
			}
		}
	}
	if err := newChecker(t, PushSchema()).Check([]byte(`{"v":1,"call":"c","until":1}`)); err != nil {
		t.Error(err)
	}
}

func TestTheSchemasRefuseWhatTheDecodersRefuse(t *testing.T) {
	run := func(schema []byte, list []refusal) {
		c := newChecker(t, schema)
		for _, r := range list {
			m := exampleOf(t, r.example)
			r.edit(m)
			if err := c.Check(bytesOf(t, m)); (err == nil) != r.between {
				t.Errorf("%s: %v", r.name, err)
			}
		}
	}
	run(DeviceSchema(), deviceRefusals())
	run(ServerSchema(), serverRefusals())
}

func TestTheSchemasListTheSameWords(t *testing.T) {
	device, server := newChecker(t, DeviceSchema()).Root, newChecker(t, ServerSchema()).Root
	at := func(root obj, path ...string) obj {
		v := root["$defs"].(obj)
		for _, p := range path {
			v = v[p].(obj)
		}
		return v
	}
	words := func(s obj, key string) []string {
		var out []string
		for _, w := range s[key].([]any) {
			out = append(out, w.(string))
		}
		return out
	}
	same := func(name string, got []string, list any) {
		t.Helper()
		l := reflect.ValueOf(list)
		var want []string
		for i := range l.Len() {
			want = append(want, l.Index(i).String())
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: the schema has %v, the package %v", name, got, want)
		}
	}
	call := func(field string) obj { return at(server, "call", "properties", field) }
	same("states", words(call("state"), "enum"), CallStates())
	same("directions", words(call("direction"), "enum"), Directions())
	same("recordings", words(call("recording"), "enum"), Recordings())
	same("notices", words(call("notice"), "enum"), Notices())
	same("reasons", words(at(server, "endReason"), "examples"), EndReasons())
	same("actions", words(at(server, "action"), "examples"), Actions())
	same("sources", words(at(server, "source", "properties", "kind"), "enum"), SourceKinds())
	same("holders", words(at(server, "holder", "properties", "kind"), "enum"), HolderKinds())
	same("modes", words(at(server, "wait", "properties", "mode"), "enum"), WaitModes())
	same("owners", words(at(server, "wait", "properties", "for"), "enum"), WaitOwners())
	same("rights", words(at(server, "welcome", "properties", "rights", "items"), "examples"), Rights())
	same("codes", words(at(server, "error", "properties", "code"), "examples"), ErrorCodes())
	same("caption codes", words(at(server, "caption", "properties", "code"), "examples"), CaptionCodes())
	same("confirm", words(at(server, "confirm"), "enum"), ConfirmReasons())
	same("confirm", words(at(device, "confirm"), "enum"), ConfirmReasons())
	same("caption places", words(at(device, "captions"), "enum"), CaptionPlaces())
	for _, side := range []struct {
		root  obj
		types []string
	}{{device, DeviceTypes()}, {server, ServerTypes()}} {
		var got []string
		for _, o := range side.root["oneOf"].([]any) {
			got = append(got, strings.TrimPrefix(o.(obj)["$ref"].(string), "#/$defs/"))
		}
		same("types", got, side.types)
	}
}

func FuzzDecodeDevice(f *testing.F) {
	for _, e := range examples(f).Device {
		f.Add([]byte(e.Message))
	}
	fuzzDecode(f, DeviceSchema(), DecodeDevice)
}

func FuzzDecodeServer(f *testing.F) {
	for _, e := range examples(f).Server {
		f.Add([]byte(e.Message))
	}
	f.Add([]byte(`{"type":"error","req":4,"code":"quota","reason":"premium"}`))
	fuzzDecode(f, ServerSchema(), DecodeServer)
}

func fuzzDecode(f *testing.F, schema []byte, decode func([]byte) (Message, error)) {
	c := newChecker(f, schema)
	f.Add([]byte(`{"type":"ok"}]`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		RequestOf(raw)
		m, err := decode(raw)
		if err != nil {
			return
		}
		again, err := Encode(m)
		if err != nil {
			t.Fatalf("a taken message cannot be written: %v", err)
		}
		if err := c.Check(again); err != nil {
			t.Fatalf("the schema refuses a taken message: %v\n%s", err, again)
		}
		m, err = decode(again)
		if err != nil {
			t.Fatalf("a taken message does not survive a round trip: %v", err)
		}
		if third, err := Encode(m); err != nil || !bytes.Equal(again, third) {
			t.Fatalf("a round trip changes the message: %v\n%s\n%s", err, again, third)
		}
	})
}

func FuzzDecodePush(f *testing.F) {
	c := newChecker(f, PushSchema())
	f.Add([]byte(`{"v":1,"call":"tc_4kd92n","until":1798156830000}`))
	f.Add([]byte(`{"v":1,"call":"c","until":1}]`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		p, err := DecodePush(raw)
		if err != nil {
			return
		}
		if err := c.Check(bytesOf(t, p)); err != nil {
			t.Fatal(err)
		}
	})
}
