package speech

import (
	"embed"
	"encoding/json"
	jsonv2 "encoding/json/v2"

	"github.com/popcan-app/contracts/internal/reader"
)

// Message is one text message of either side.
type Message interface {
	Type() string
	Validate() error
}

// DeviceTypes are the types a device sends, ServerTypes those the server sends.
func DeviceTypes() []string { return []string{"start", "end", "cancel"} }

func ServerTypes() []string {
	return []string{"ready", "heard", "partial", "transcript", "nothing", "error"}
}

// Encode checks a message and writes it.
func Encode(m Message) ([]byte, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	body, err := json.Marshal(m)
	if err != nil {
		return nil, malformed("json")
	}
	out := []byte(`{"type":"` + m.Type() + `"`)
	if len(body) > 2 {
		out = append(out, ',')
	}
	out = append(out, body[1:]...)
	limit := MaxServerMessage
	if known(DeviceTypes(), m.Type()) {
		limit = MaxDeviceMessage
	}
	if len(out) > limit {
		return nil, ErrTooLarge
	}
	return out, nil
}

func typeOf(raw []byte, limit int) (string, error) {
	if len(raw) > limit {
		return "", ErrTooLarge
	}
	var h struct {
		Type string `json:"type"`
	}
	if jsonv2.Unmarshal(raw, &h) != nil {
		return "", malformed("json")
	}
	return h.Type, nil
}

// DecodeDevice reads a message of a device. Fields it does not know are skipped.
func DecodeDevice(raw []byte) (Message, error) {
	typ, err := typeOf(raw, MaxDeviceMessage)
	if err != nil {
		return nil, err
	}
	switch typ {
	case "start":
		return read[Start](raw)
	case "end":
		return read[End](raw)
	case "cancel":
		return read[Cancel](raw)
	}
	return nil, ErrType
}

// DecodeServer reads a message of the server. Fields it does not know are skipped, and a code it does not know becomes
// "failed". A device skips a message refused with ErrType.
func DecodeServer(raw []byte) (Message, error) {
	typ, err := typeOf(raw, MaxServerMessage)
	if err != nil {
		return nil, err
	}
	switch typ {
	case "ready":
		return read[Ready](raw)
	case "heard":
		return read[Heard](raw)
	case "partial":
		return read[Partial](raw)
	case "transcript":
		return read[Transcript](raw)
	case "nothing":
		return read[Nothing](raw)
	case "error":
		return read(raw, func(m *Error) {
			if m.Code != "" && !known(ErrorCodes(), m.Code) {
				m.Code = CodeFailed
			}
		})
	}
	return nil, ErrType
}

func read[T Message](raw []byte, fit ...func(*T)) (Message, error) {
	var m T
	if reader.Unmarshal(raw, &m) != nil {
		return nil, malformed("json")
	}
	for _, f := range fit {
		f(&m)
	}
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return m, nil
}

//go:embed schema/device.json schema/server.json schema/offer.json speech.ts testdata/messages.json testdata/offers.json testdata/cuts.json
var files embed.FS

func file(name string) []byte {
	b, _ := files.ReadFile(name)
	return b
}

// DeviceSchema, ServerSchema and OfferSchema are JSON Schemas (2020-12), TypeScript the same as types and lists of words.
func DeviceSchema() []byte { return file("schema/device.json") }
func ServerSchema() []byte { return file("schema/server.json") }
func OfferSchema() []byte  { return file("schema/offer.json") }
func TypeScript() []byte   { return file("speech.ts") }

// Examples is a JSON document with valid messages of both sides, Offers one with valid offers, and Cuts one that says
// where made sounds are cut into phrases (CutFile). The tests of the server and of every device read them.
func Examples() []byte { return file("testdata/messages.json") }
func Offers() []byte   { return file("testdata/offers.json") }
func Cuts() []byte     { return file("testdata/cuts.json") }
