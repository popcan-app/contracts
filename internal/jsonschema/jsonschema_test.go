package jsonschema

import "testing"

func TestCheck(t *testing.T) {
	c, err := New([]byte(`{
		"$defs": {"name": {"type": "string", "pattern": "^[^\\u202e]+$", "minLength": 2, "maxLength": 4}},
		"type": "object",
		"required": ["name"],
		"properties": {
			"name": {"$ref": "#/$defs/name"},
			"n": {"type": "integer", "minimum": 1, "maximum": 3},
			"list": {"type": "array", "minItems": 1, "maxItems": 2, "uniqueItems": true, "items": {"enum": ["a", "b", "c"]}},
			"on": {"const": true},
			"either": {"oneOf": [{"type": "string"}, {"type": "boolean"}]},
			"lost": {"$ref": "#/$defs/none"},
			"odd": {"multipleOf": 2}
		}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	for raw, want := range map[string]bool{
		`{"name":"ab"}`:                        true,
		`{"name":"ab","later":1}`:              true,
		`{"name":"ab","n":3,"list":["a"]}`:     true,
		`{"name":"ab","on":true,"either":"x"}`: true,
		`{}`:                                   false,
		`[]`:                                   false,
		`{"name":"a"}`:                         false,
		`{"name":"abcde"}`:                     false,
		`{"name":"a\u202e"}`:                   false,
		`{"name":"ab","n":0}`:                  false,
		`{"name":"ab","n":4}`:                  false,
		`{"name":"ab","n":1.5}`:                false,
		`{"name":"ab","list":[]}`:              false,
		`{"name":"ab","list":["a","a"]}`:       false,
		`{"name":"ab","list":["a","b","c"]}`:   false,
		`{"name":"ab","list":["z"]}`:           false,
		`{"name":"ab","on":false}`:             false,
		`{"name":"ab","either":1}`:             false,
		`{"name":"ab","lost":1}`:               false,
		`{"name":"ab","odd":2}`:                false,
		`{"name":null}`:                        false,
		`{"name":"ab"} x`:                      false,
	} {
		if err := c.Check([]byte(raw)); (err == nil) != want {
			t.Errorf("%s: %v", raw, err)
		}
	}
	name, err := c.At("#/$defs/name")
	if err != nil || name.Check([]byte(`"abc"`)) != nil || name.Check([]byte(`{"name":"abc"}`)) == nil {
		t.Errorf("a definition alone: %v", err)
	}
	for _, ref := range []string{"", "#/$defs/none", "other.json#/$defs/name"} {
		if _, err := c.At(ref); err == nil {
			t.Errorf("%q resolves", ref)
		}
	}
	if _, err := New([]byte(`[]`)); err == nil {
		t.Error("a list is a schema")
	}
}
