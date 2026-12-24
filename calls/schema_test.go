package calls

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// checker knows the part of JSON Schema the files in schema/ use and refuses any other keyword.
type checker struct{ root obj }

func newChecker(t testing.TB, raw []byte) checker {
	t.Helper()
	var root obj
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	return checker{root}
}

var unicodeEscape = regexp.MustCompile(`\\u([0-9a-f]{4})`)

func (c checker) check(s obj, v any) error {
	for key, want := range s {
		if err := c.keyword(key, want, s, v); err != nil {
			return err
		}
	}
	return nil
}

func (c checker) keyword(key string, want any, s obj, v any) error {
	text, isText := v.(string)
	number, isNumber := v.(float64)
	list, isList := v.([]any)
	object, isObject := v.(obj)
	fail := func() error { return fmt.Errorf("%s %v", key, want) }
	switch key {
	case "$schema", "$defs", "title", "description", "examples":
	case "$ref":
		def, ok := c.root["$defs"].(obj)[strings.TrimPrefix(want.(string), "#/$defs/")].(obj)
		if !ok {
			return fmt.Errorf("no definition %v", want)
		}
		return c.check(def, v)
	case "oneOf":
		n := 0
		for _, o := range want.([]any) {
			if c.check(o.(obj), v) == nil {
				n++
			}
		}
		if n != 1 {
			return fmt.Errorf("oneOf matches %d", n)
		}
	case "type":
		ok := map[string]bool{
			"string": isText, "integer": isNumber && number == math.Trunc(number), "array": isList, "object": isObject,
			"boolean": v == true || v == false,
		}
		if !ok[want.(string)] {
			return fail()
		}
	case "const":
		if !reflect.DeepEqual(want, v) {
			return fail()
		}
	case "enum":
		if !slices.Contains(want.([]any), v) {
			return fail()
		}
	case "pattern":
		re := regexp.MustCompile(unicodeEscape.ReplaceAllString(want.(string), `\x{$1}`))
		if isText && !re.MatchString(text) {
			return fail()
		}
	case "minLength", "maxLength":
		n, limit := utf8.RuneCountInString(text), int(want.(float64))
		if isText && (key == "minLength" && n < limit || key == "maxLength" && n > limit) {
			return fail()
		}
	case "minimum":
		if isNumber && number < want.(float64) {
			return fail()
		}
	case "maximum":
		if isNumber && number > want.(float64) {
			return fail()
		}
	case "required":
		for _, k := range want.([]any) {
			if _, ok := object[k.(string)]; isObject && !ok {
				return fmt.Errorf("no %v", k)
			}
		}
	case "properties":
		for k, sub := range want.(obj) {
			if field, ok := object[k]; ok {
				if err := c.check(sub.(obj), field); err != nil {
					return fmt.Errorf("%s: %w", k, err)
				}
			}
		}
	case "items":
		for _, item := range list {
			if err := c.check(want.(obj), item); err != nil {
				return err
			}
		}
	case "maxItems":
		if len(list) > int(want.(float64)) {
			return fail()
		}
	case "uniqueItems":
		for i := range list {
			if slices.ContainsFunc(list[:i], func(o any) bool { return reflect.DeepEqual(o, list[i]) }) {
				return fail()
			}
		}
	default:
		return fmt.Errorf("the checker does not know %q", key)
	}
	return nil
}

func (c checker) raw(raw []byte) error {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	return c.check(c.root, v)
}

func TestTheSchemasTakeEveryExample(t *testing.T) {
	f := examples(t)
	for _, side := range []struct {
		schema []byte
		list   []example
	}{{DeviceSchema(), f.Device}, {ServerSchema(), f.Server}} {
		c := newChecker(t, side.schema)
		for _, e := range side.list {
			if err := c.raw(e.Message); err != nil {
				t.Errorf("%s: %v", e.Name, err)
			}
		}
	}
	if err := newChecker(t, PushSchema()).raw([]byte(`{"v":1,"call":"c","until":1}`)); err != nil {
		t.Error(err)
	}
}

func TestTheSchemasRefuseWhatTheDecodersRefuse(t *testing.T) {
	run := func(schema []byte, list []refusal) {
		c := newChecker(t, schema)
		for _, r := range list {
			m := exampleOf(t, r.example)
			r.edit(m)
			if err := c.raw(bytesOf(t, m)); (err == nil) != r.between {
				t.Errorf("%s: %v", r.name, err)
			}
		}
	}
	run(DeviceSchema(), deviceRefusals())
	run(ServerSchema(), serverRefusals())
}

func TestTheSchemasListTheSameWords(t *testing.T) {
	device, server := newChecker(t, DeviceSchema()).root, newChecker(t, ServerSchema()).root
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
		if err := c.raw(again); err != nil {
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
		if err := c.raw(bytesOf(t, p)); err != nil {
			t.Fatal(err)
		}
	})
}
