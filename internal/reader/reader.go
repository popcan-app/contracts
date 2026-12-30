package reader

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"reflect"
	"strings"
)

type MissingError struct {
	Field string
}

func (e *MissingError) Error() string { return "missing field " + e.Field }

func Unmarshal(raw []byte, v any) error {
	if err := json.Unmarshal(raw, v); err != nil {
		return err
	}
	return check(raw, reflect.TypeOf(v), "")
}

func check(raw jsontext.Value, t reflect.Type, path string) error {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if raw.Kind() == 'n' || !nests(t) {
		return nil
	}
	switch t.Kind() {
	case reflect.Struct:
		var members map[string]jsontext.Value
		if err := json.Unmarshal(raw, &members); err != nil {
			return err
		}
		return checkFields(members, t, path)
	case reflect.Map:
		var members map[string]jsontext.Value
		if err := json.Unmarshal(raw, &members); err != nil {
			return err
		}
		for _, m := range members {
			if err := check(m, t.Elem(), path); err != nil {
				return err
			}
		}
	case reflect.Slice:
		var items []jsontext.Value
		if err := json.Unmarshal(raw, &items); err != nil {
			return err
		}
		for _, item := range items {
			if err := check(item, t.Elem(), path); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkFields(members map[string]jsontext.Value, t reflect.Type, path string) error {
	for f := range t.Fields() {
		if f.Anonymous {
			if err := checkFields(members, f.Type, path); err != nil {
				return err
			}
			continue
		}
		name, options, _ := strings.Cut(f.Tag.Get("json"), ",")
		full := strings.TrimPrefix(path+"."+name, ".")
		value, ok := members[name]
		if options == "" && (!ok || (value.Kind() == 'n' && f.Type.Kind() != reflect.Slice)) {
			return &MissingError{Field: full}
		}
		if !ok {
			continue
		}
		if err := check(value, f.Type, full); err != nil {
			return err
		}
	}
	return nil
}

func nests(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Struct:
		return t.NumField() > 0 && t.Field(0).IsExported()
	case reflect.Map, reflect.Slice:
		e := t.Elem()
		for e.Kind() == reflect.Pointer {
			e = e.Elem()
		}
		return nests(e)
	}
	return false
}
