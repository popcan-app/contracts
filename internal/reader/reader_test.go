package reader

import (
	"errors"
	"testing"
	"time"
)

type rates struct {
	Input int64  `json:"input"`
	Cache *int64 `json:"cache,omitempty"`
}

type item struct {
	At time.Time `json:"at"`
	Rates
	Tiers []rates `json:"tiers,omitempty"`
}

type Rates struct {
	Output int64 `json:"output"`
}

type doc struct {
	V     int              `json:"v"`
	Raw   []byte           `json:"raw,omitempty"`
	Items []item           `json:"items"`
	Texts map[string]rates `json:"texts,omitempty"`
	One   *rates           `json:"one,omitempty"`
}

func TestUnmarshal(t *testing.T) {
	const good = `{"at":"2026-12-30T00:00:00Z","output":0}`
	tests := []struct{ name, raw, field string }{
		{"zero is there", `{"v":0,"items":[` + good + `]}`, ""},
		{"null list", `{"v":1,"items":null}`, ""},
		{"null optional", `{"v":1,"items":[],"one":null,"texts":null}`, ""},
		{"unknown fields", `{"v":1,"items":[],"later":[{"x":null}]}`, ""},
		{"no list", `{"v":1}`, "items"},
		{"missing", `{"items":[]}`, "v"},
		{"null", `{"v":null,"items":[]}`, "v"},
		{"in another case", `{"V":1,"items":[]}`, "v"},
		{"embedded", `{"v":1,"items":[{"at":"2026-12-30T00:00:00Z"}]}`, "items.output"},
		{"time", `{"v":1,"items":[{"output":1}]}`, "items.at"},
		{"nested list", `{"v":1,"items":[{"at":"2026-12-30T00:00:00Z","output":0,"tiers":[{"input":1},{"cache":2}]}]}`, "items.tiers.input"},
		{"map", `{"v":1,"items":[],"texts":{"en":{}}}`, "texts.input"},
		{"pointer", `{"v":1,"items":[],"one":{}}`, "one.input"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var d doc
			err := Unmarshal([]byte(tt.raw), &d)
			if tt.field == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			missing, ok := errors.AsType[*MissingError](err)
			if !ok || missing.Field != tt.field {
				t.Fatalf("err = %v, want %s", err, tt.field)
			}
		})
	}
	var d doc
	if err := Unmarshal([]byte(`{"v":1,"v":2,"items":[]}`), &d); err == nil {
		t.Fatal("took a key given twice")
	}
}
