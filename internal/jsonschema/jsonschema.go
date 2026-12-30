package jsonschema

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

type Object = map[string]any

var ErrSchema = errors.New("jsonschema: malformed schema")

type Checker struct {
	Root Object
	from Object
}

func New(raw []byte) (Checker, error) {
	var root Object
	if err := json.Unmarshal(raw, &root); err != nil {
		return Checker{}, ErrSchema
	}
	return Checker{Root: root, from: root}, nil
}

func (c Checker) At(ref string) (Checker, error) {
	s, err := c.Definition(ref)
	if err != nil {
		return Checker{}, err
	}
	return Checker{Root: c.Root, from: s}, nil
}

func (c Checker) Check(raw []byte) error {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	return c.check(c.from, v)
}

func (c Checker) Definition(ref string) (Object, error) {
	path, ok := strings.CutPrefix(ref, "#/")
	if !ok {
		return nil, fmt.Errorf("no definition %s", ref)
	}
	at := c.Root
	for name := range strings.SplitSeq(path, "/") {
		next, ok := at[name].(Object)
		if !ok {
			return nil, fmt.Errorf("no definition %s", ref)
		}
		at = next
	}
	return at, nil
}

func (c Checker) check(s Object, v any) error {
	for key, want := range s {
		if err := c.keyword(key, want, v); err != nil {
			return err
		}
	}
	return nil
}

func (c Checker) keyword(key string, want, v any) error {
	switch key {
	case "$schema", "$defs", "title", "description", "examples":
		return nil
	case "$ref":
		ref, _ := want.(string)
		def, err := c.Definition(ref)
		if err != nil {
			return err
		}
		return c.check(def, v)
	case "oneOf":
		return c.oneOf(want, v)
	case "properties":
		return c.properties(want, v)
	case "items":
		return c.items(want, v)
	}
	ok, known := matches(key, want, v)
	if !known {
		return fmt.Errorf("the checker does not know %q: %v", key, want)
	}
	if !ok {
		return fmt.Errorf("%s %v", key, want)
	}
	return nil
}

func (c Checker) oneOf(want, v any) error {
	options, _ := want.([]any)
	n := 0
	for _, o := range options {
		s, ok := o.(Object)
		if !ok {
			return ErrSchema
		}
		if c.check(s, v) == nil {
			n++
		}
	}
	if n != 1 {
		return fmt.Errorf("oneOf matches %d", n)
	}
	return nil
}

func (c Checker) properties(want, v any) error {
	fields, ok := want.(Object)
	if !ok {
		return ErrSchema
	}
	object, _ := v.(Object)
	for name, sub := range fields {
		s, ok := sub.(Object)
		if !ok {
			return ErrSchema
		}
		field, has := object[name]
		if !has {
			continue
		}
		if err := c.check(s, field); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

func (c Checker) items(want, v any) error {
	s, ok := want.(Object)
	if !ok {
		return ErrSchema
	}
	list, _ := v.([]any)
	for _, item := range list {
		if err := c.check(s, item); err != nil {
			return err
		}
	}
	return nil
}

func matches(key string, want, v any) (ok, known bool) {
	text, isText := v.(string)
	number, isNumber := v.(float64)
	list, isList := v.([]any)
	object, isObject := v.(Object)
	words, _ := want.([]any)
	limit, isLimit := want.(float64)
	switch key {
	case "type":
		return isType(want, v), true
	case "const":
		return reflect.DeepEqual(want, v), true
	case "enum":
		return slices.ContainsFunc(words, func(w any) bool { return reflect.DeepEqual(w, v) }), true
	case "pattern":
		pattern, isPattern := want.(string)
		re, err := regexp.Compile(unicodeEscapes(pattern))
		return !isText || (err == nil && re.MatchString(text)), isPattern && err == nil
	case "required":
		return !isObject || !slices.ContainsFunc(words, func(w any) bool {
			name, isName := w.(string)
			_, has := object[name]
			return !isName || !has
		}), true
	case "uniqueItems":
		for i := range list {
			if slices.ContainsFunc(list[:i], func(o any) bool { return reflect.DeepEqual(o, list[i]) }) {
				return false, true
			}
		}
		return true, true
	case "minLength":
		return !isText || float64(utf8.RuneCountInString(text)) >= limit, isLimit
	case "maxLength":
		return !isText || float64(utf8.RuneCountInString(text)) <= limit, isLimit
	case "minimum":
		return !isNumber || number >= limit, isLimit
	case "maximum":
		return !isNumber || number <= limit, isLimit
	case "minItems":
		return !isList || float64(len(list)) >= limit, isLimit
	case "maxItems":
		return !isList || float64(len(list)) <= limit, isLimit
	}
	return false, false
}

func isType(want, v any) bool {
	switch x := v.(type) {
	case string:
		return want == "string"
	case bool:
		return want == "boolean"
	case float64:
		return want == "integer" && x == math.Trunc(x)
	case []any:
		return want == "array"
	case Object:
		return want == "object"
	}
	return false
}

func unicodeEscapes(pattern string) string {
	return regexp.MustCompile(`\\u([0-9a-f]{4})`).ReplaceAllString(pattern, `\x{$1}`)
}
