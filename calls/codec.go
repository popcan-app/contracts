package calls

import (
	"embed"
	"encoding/json"
	"slices"
	"unicode/utf8"
)

// Message is one message of either side.
type Message interface {
	Type() string
	Validate() error
}

// DeviceTypes are the types a device sends, ServerTypes those the server sends.
func DeviceTypes() []string {
	return []string{"hello", "dial", "answer", "decline", "hangup", "listen", "take", "media", "hold", "mute", "record", "keys", "say"}
}

func ServerTypes() []string {
	return []string{"welcome", "state", "media", "ok", "error", "caption"}
}

type head struct {
	Type string `json:"type"`
	Req  int64  `json:"req"`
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
	out := slices.Concat([]byte(`{"type":"`+m.Type()+`",`), body[1:])
	limit := MaxServerMessage
	if fromDevice(m) {
		limit = MaxDeviceMessage
	}
	if len(out) > limit {
		return nil, ErrTooLarge
	}
	return out, nil
}

func fromDevice(m Message) bool {
	switch m.(type) {
	case Welcome, State, Sound, OK, Error, Caption:
		return false
	}
	return true
}

func open(raw []byte, limit int) (head, error) {
	if len(raw) > limit {
		return head{}, ErrTooLarge
	}
	var h head
	if !utf8.Valid(raw) || json.Unmarshal(raw, &h) != nil {
		return head{}, malformed("json")
	}
	return h, nil
}

func anotherVersion(raw []byte) bool {
	var h struct {
		V int `json:"v"`
	}
	return json.Unmarshal(raw, &h) == nil && h.V != Version
}

// RequestOf is the request number of a device's message that DecodeDevice refused, so the server can answer it with an
// error. It is 0 when there is none; then the server closes the connection.
func RequestOf(raw []byte) int64 {
	h, err := open(raw, MaxDeviceMessage)
	if err != nil || !goodRequest(h.Req) {
		return 0
	}
	return h.Req
}

// DecodeDevice reads a message of a device. Fields it does not know are skipped.
func DecodeDevice(raw []byte) (Message, error) {
	h, err := open(raw, MaxDeviceMessage)
	if err != nil {
		return nil, err
	}
	switch h.Type {
	case "hello":
		if anotherVersion(raw) {
			return nil, ErrVersion
		}
		return read[Hello](raw)
	case "dial":
		return read[Dial](raw)
	case "answer":
		return read[Answer](raw)
	case "decline":
		return read[Decline](raw)
	case "hangup":
		return read[Hangup](raw)
	case "listen":
		return read[Listen](raw)
	case "take":
		return read[Take](raw)
	case "media":
		return read[Media](raw)
	case "hold":
		return read[Hold](raw)
	case "mute":
		return read[Mute](raw)
	case "record":
		return read[Record](raw)
	case "keys":
		return read[Keys](raw)
	case "say":
		return read[Say](raw)
	}
	return nil, ErrType
}

// DecodeServer reads a message of the server. Fields it does not know are skipped, and so are rights and actions; a
// code or an end reason it does not know becomes "failed". A device skips a message refused with ErrType.
func DecodeServer(raw []byte) (Message, error) {
	h, err := open(raw, MaxServerMessage)
	if err != nil {
		return nil, err
	}
	switch h.Type {
	case "welcome":
		if anotherVersion(raw) {
			return nil, ErrVersion
		}
		return read(raw, func(m *Welcome) { m.Rights = onlyKnown(m.Rights, Rights()) })
	case "state":
		return read(raw, func(m *State) {
			for i := range m.Calls {
				c := &m.Calls[i]
				c.May = onlyKnown(c.May, Actions())
				if c.Reason != "" && !known(EndReasons(), c.Reason) {
					c.Reason = EndFailed
				}
			}
		})
	case "media":
		return read[Sound](raw)
	case "ok":
		return read[OK](raw)
	case "error":
		return read(raw, func(m *Error) {
			if m.Code != "" && !known(ErrorCodes(), m.Code) {
				m.Code, m.Reason = CodeFailed, ""
			}
		})
	case "caption":
		return read(raw, func(m *Caption) {
			if m.Code != "" && !known(CaptionCodes(), m.Code) {
				m.Code = CaptionFailed
			}
		})
	}
	return nil, ErrType
}

func read[T Message](raw []byte, fit ...func(*T)) (Message, error) {
	var m T
	if json.Unmarshal(raw, &m) != nil {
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

func onlyKnown[T comparable](list, all []T) []T {
	return slices.DeleteFunc(list, func(v T) bool { return !known(all, v) })
}

// Push is all a push service is told about a call.
type Push struct {
	V     int    `json:"v"`
	Call  string `json:"call"`
	Until int64  `json:"until"`
}

func (p Push) Validate() error {
	switch {
	case p.V != Version:
		return ErrVersion
	case !idRe.MatchString(p.Call):
		return malformed("call")
	case !goodTime(p.Until):
		return malformed("until")
	}
	return nil
}

// DecodePush reads a push. Fields it does not know are skipped.
func DecodePush(raw []byte) (Push, error) {
	if len(raw) > MaxPush {
		return Push{}, ErrTooLarge
	}
	if anotherVersion(raw) {
		return Push{}, ErrVersion
	}
	var p Push
	if !utf8.Valid(raw) || json.Unmarshal(raw, &p) != nil {
		return Push{}, malformed("json")
	}
	if err := p.Validate(); err != nil {
		return Push{}, err
	}
	return p, nil
}

//go:embed schema/device.json schema/server.json schema/push.json testdata/messages.json testdata/flows.json
var files embed.FS

func file(name string) []byte {
	b, _ := files.ReadFile(name)
	return b
}

// DeviceSchema, ServerSchema and PushSchema are the JSON Schemas (2020-12) of the messages.
func DeviceSchema() []byte { return file("schema/device.json") }
func ServerSchema() []byte { return file("schema/server.json") }
func PushSchema() []byte   { return file("schema/push.json") }

// Examples is a JSON document with valid messages of both sides, Flows one with whole conversations. The tests of the
// server and of every device read them.
func Examples() []byte { return file("testdata/messages.json") }
func Flows() []byte    { return file("testdata/flows.json") }
