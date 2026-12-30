package calls

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type example struct {
	Name    string          `json:"name"`
	Message json.RawMessage `json:"message"`
}

type exampleFile struct {
	Device []example `json:"device"`
	Server []example `json:"server"`
}

func examples(t testing.TB) exampleFile {
	t.Helper()
	var f exampleFile
	if err := json.Unmarshal(Examples(), &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func sameJSON(t testing.TB, a, b []byte) bool {
	t.Helper()
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		t.Fatalf("not JSON: %s %s", a, b)
	}
	return reflect.DeepEqual(x, y)
}

func TestEveryExampleIsReadAndWrittenBack(t *testing.T) {
	side := func(list []example, types []string, decode func([]byte) (Message, error)) {
		seen := map[string]bool{}
		for _, e := range list {
			m, err := decode(e.Message)
			if err != nil {
				t.Fatalf("%s: %v", e.Name, err)
			}
			seen[m.Type()] = true
			again, err := Encode(m)
			if err != nil {
				t.Fatalf("%s: %v", e.Name, err)
			}
			if !sameJSON(t, e.Message, again) {
				t.Fatalf("%s: a field got lost:\n%s\n%s", e.Name, e.Message, again)
			}
		}
		for _, typ := range types {
			if !seen[typ] {
				t.Errorf("no example of %q", typ)
			}
			delete(seen, typ)
		}
		if len(seen) > 0 {
			t.Errorf("types missing from the list: %v", seen)
		}
	}
	f := examples(t)
	side(f.Device, DeviceTypes(), DecodeDevice)
	side(f.Server, ServerTypes(), DecodeServer)
}

func exampleOf(t testing.TB, name string) map[string]any {
	t.Helper()
	f := examples(t)
	for _, e := range append(f.Device, f.Server...) {
		if e.Name == name {
			var m map[string]any
			if err := json.Unmarshal(e.Message, &m); err != nil {
				t.Fatal(err)
			}
			return m
		}
	}
	t.Fatalf("no example %q", name)
	return nil
}

type obj = map[string]any

func firstCall(m obj) obj { return m["calls"].([]any)[0].(obj) }

func firstWait(m obj) obj { return m["waits"].([]any)[0].(obj) }

func bytesOf(t testing.TB, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type refusal struct {
	name    string
	example string
	edit    func(m obj)
	want    error
	// between marks a rule between fields, which the schema does not know.
	between bool
}

func set(key string, v any) func(obj) { return func(m obj) { m[key] = v } }

func unset(key string) func(obj) { return func(m obj) { delete(m, key) } }

func inCall(edit func(obj)) func(obj) { return func(m obj) { edit(firstCall(m)) } }

func inWait(edit func(obj)) func(obj) { return func(m obj) { edit(firstWait(m)) } }

func deviceRefusals() []refusal {
	return []refusal{
		{"another version", "hello", set("v", 2), ErrVersion, false},
		{"no version", "hello", unset("v"), ErrVersion, false},
		{"a short id", "hello", set("id", "abc"), ErrMalformed, false},
		{"an unknown type", "decline", set("type", "forward"), ErrType, false},
		{"no request number", "decline", unset("req"), ErrMalformed, false},
		{"request number 0", "decline", set("req", 0), ErrMalformed, false},
		{"a fraction as request number", "decline", set("req", 1.5), ErrMalformed, false},
		{"no call", "hang up", unset("call"), ErrMalformed, false},
		{"a path as call", "hang up", set("call", "../x"), ErrMalformed, false},
		{"no sound to answer with", "answer", unset("sdp"), ErrMalformed, false},
		{"sound that is no offer", "take", set("sdp", "hello"), ErrMalformed, false},
		{"too much sound", "new sound", set("sdp", "v=0\r\n"+strings.Repeat("a", MaxSDP)), ErrMalformed, false},
		{"ending the call it answers", "answer", set("end", "tc_4kd92n"), ErrMalformed, true},
		{"a dial without a key", "dial", unset("key"), ErrMalformed, false},
		{"a dial to a name", "dial", set("to", "anna"), ErrMalformed, false},
		{"a dial to nothing", "dial", set("to", "+ -"), ErrMalformed, false},
		{"a dial to another line of text", "dial", set("to", "123\n456"), ErrMalformed, false},
		{"an unknown confirmation", "dial", set("confirmed", "yes"), ErrMalformed, false},
		{"captions written by nobody known", "dial", set("captions", "server"), ErrMalformed, false},
		{"captions that are no word", "answer", set("captions", true), ErrMalformed, false},
		{"captions elsewhere with a take", "take", set("captions", "agent"), ErrMalformed, false},
		{"captions elsewhere with new sound", "new sound", set("captions", "agent"), ErrMalformed, false},
		{"hold without on", "hold", unset("on"), ErrMalformed, false},
		{"a key that is none", "keys", set("keys", "12x"), ErrMalformed, false},
		{"too many keys", "keys", set("keys", strings.Repeat("1", MaxKeys+1)), ErrMalformed, false},
		{"nothing to say", "say", set("text", ""), ErrMalformed, false},
		{"too much to say", "say", set("text", strings.Repeat("я", MaxSay+1)), ErrMalformed, false},
		{"a control character to say", "say", set("text", "a\u0007b"), ErrMalformed, false},
	}
}

func serverRefusals() []refusal {
	return []refusal{
		{"another version", "welcome", set("v", 2), ErrVersion, false},
		{"no limits", "welcome", unset("limits"), ErrMalformed, false},
		{"no rights", "welcome", unset("rights"), ErrMalformed, false},
		{"no waits", "nothing going on", unset("waits"), ErrMalformed, false},
		{"no calls", "nothing going on", unset("calls"), ErrMalformed, false},
		{"one call twice", "ringing", func(m obj) { m["calls"] = []any{firstCall(m), firstCall(m)} }, ErrMalformed, true},
		{"too many calls", "ringing", func(m obj) { m["calls"] = slices.Repeat([]any{firstCall(m)}, MaxListed+1) }, ErrMalformed, false},
		{"an unknown state", "ringing", inCall(set("state", "queued")), ErrMalformed, false},
		{"no way it went", "ringing", inCall(unset("direction")), ErrMalformed, false},
		{"no recording state", "ringing", inCall(unset("recording")), ErrMalformed, false},
		{"no notice state", "ringing", inCall(unset("notice")), ErrMalformed, false},
		{"no list of actions", "ringing", inCall(unset("may")), ErrMalformed, false},
		{"a name that turns text around", "ringing", inCall(set("name", "a\u202eb")), ErrMalformed, false},
		{"a line and an app", "ringing", inCall(func(c obj) { c["source"].(obj)["app"] = "com.example" }), ErrMalformed, true},
		{"an app without its name", "a call inside an app", inCall(func(c obj) { delete(c["source"].(obj), "name") }), ErrMalformed, true},
		{"somebody has a ringing call", "ringing", inCall(set("by", obj{"kind": "device"})), ErrMalformed, true},
		{"nobody has an active call", "the notice plays before the recording", inCall(unset("by")), ErrMalformed, true},
		{"an agent is you", "an agent has a call for a code", inCall(func(c obj) { c["by"].(obj)["you"] = true }), ErrMalformed, true},
		{"an agent reconnects", "reconnecting", inCall(set("by", obj{"kind": "agent"})), ErrMalformed, true},
		{"the number of a call for a code", "an agent has a call for a code", inCall(set("number", "+14155550123")), ErrMalformed, true},
		{"the name of a call for a code", "an agent has a call for a code", inCall(set("name", "123456")), ErrMalformed, true},
		{"answered before it started", "reconnecting", inCall(set("answered", 1)), ErrMalformed, true},
		{"active and never answered", "held while recorded", inCall(unset("answered")), ErrMalformed, true},
		{"a wait for the device that ended before the answer", "reconnecting", inCall(set("until", 1)), ErrMalformed, true},
		{"no end to reconnecting", "reconnecting", inCall(unset("until")), ErrMalformed, true},
		{"ended for no reason", "ended", inCall(unset("reason")), ErrMalformed, true},
		{"ended at no time", "ended", inCall(unset("ended")), ErrMalformed, true},
		{"a reason while it rings", "ringing", inCall(set("reason", "missed")), ErrMalformed, true},
		{"a call in was busy", "ended", inCall(set("reason", "busy")), ErrMalformed, true},
		{"recording while held", "held while recorded", inCall(set("recording", "on")), ErrMalformed, true},
		{"recording while it rings", "ringing", inCall(set("recording", "on")), ErrMalformed, true},
		{"waiting for no notice", "the notice plays before the recording", inCall(set("notice", "played")), ErrMalformed, true},
		{"an action the state does not have", "ringing", inCall(set("may", []any{"hold"})), ErrMalformed, true},
		{"keys for a call somebody else has", "an agent has a call for a code", inCall(set("may", []any{"keys"})), ErrMalformed, true},
		{"hanging up the call of another device", "reconnecting", inCall(func(c obj) {
			delete(c["by"].(obj), "you")
			c["may"] = []any{"hangup"}
		}), ErrMalformed, true},
		{"an action twice", "ringing", inCall(set("may", []any{"answer", "answer"})), ErrMalformed, false},
		{"an unknown way to wait", "waits of the owner", inWait(set("mode", "text")), ErrMalformed, false},
		{"a wait without an end", "waits of the owner", inWait(unset("until")), ErrMalformed, false},
		{"an agent's wait without a task", "an agent has a call for a code", inWait(unset("task")), ErrMalformed, true},
		{"confirm without a reason", "ask the owner first", unset("reason"), ErrMalformed, true},
		{"a reason with another code", "taken", set("reason", "short"), ErrMalformed, true},
		{"an ok to nothing", "ok", unset("req"), ErrMalformed, false},
		{"an empty caption", "caption", unset("text"), ErrMalformed, true},
		{"a caption and a problem", "caption", set("code", "unset"), ErrMalformed, true},
	}
}

func TestWhatIsRefused(t *testing.T) {
	run := func(list []refusal, decode func([]byte) (Message, error)) {
		for _, r := range list {
			t.Run(r.name, func(t *testing.T) {
				m := exampleOf(t, r.example)
				if _, err := decode(bytesOf(t, m)); err != nil {
					t.Fatalf("the example itself: %v", err)
				}
				r.edit(m)
				if _, err := decode(bytesOf(t, m)); !errors.Is(err, r.want) {
					t.Fatalf("got %v, want %v", err, r.want)
				}
			})
		}
	}
	run(deviceRefusals(), DecodeDevice)
	run(serverRefusals(), DecodeServer)
}

func TestTheInputIsOneSmallJSONValue(t *testing.T) {
	good := `{"type":"ok","req":1}`
	for _, raw := range []string{"", "null", "[]", good + "]", good + good, `{"type":"ok","req":1,"x":"` + "\xff" + `"}`} {
		if _, err := DecodeServer([]byte(raw)); err == nil {
			t.Errorf("took %q", raw)
		}
	}
	if _, err := DecodeServer(make([]byte, MaxServerMessage+1)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("server: %v", err)
	}
	if _, err := DecodeDevice(make([]byte, MaxDeviceMessage+1)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("device: %v", err)
	}
	if _, err := DecodePush(make([]byte, MaxPush+1)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("push: %v", err)
	}
}

func TestNewerSidesAreUnderstood(t *testing.T) {
	m := exampleOf(t, "ended")
	m["later"] = 1
	c := firstCall(m)
	c["later"], c["reason"], c["may"] = obj{"x": 1}, "transferred", []any{"callback"}
	got, err := DecodeServer(bytesOf(t, m))
	if err != nil {
		t.Fatal(err)
	}
	if c := got.(State).Calls[0]; c.Reason != EndFailed || c.May == nil || len(c.May) != 0 {
		t.Fatalf("%+v", c)
	}
	got, err = DecodeServer([]byte(`{"type":"error","req":4,"code":"quota","reason":"premium"}`))
	if err != nil || got != (Error{Req: 4, Code: CodeFailed}) {
		t.Fatalf("%+v %v", got, err)
	}
	got, err = DecodeServer([]byte(`{"type":"caption","call":"c","code":"later"}`))
	if err != nil || got != (Caption{Call: "c", Code: CaptionFailed}) {
		t.Fatalf("%+v %v", got, err)
	}
	w := exampleOf(t, "welcome")
	w["rights"] = []any{"dial", "history"}
	got, err = DecodeServer(bytesOf(t, w))
	if err != nil || !slices.Equal(got.(Welcome).Rights, []Right{RightDial}) {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := DecodeDevice([]byte(`{"type":"hello","v":1,"id":"kP3xVw9sQ2mZr7tB","name":"later"}`)); err != nil {
		t.Fatal(err)
	}
}

func TestTheWriterIsStrict(t *testing.T) {
	for _, m := range []Message{
		Error{Req: 1, Code: "quota"},
		Caption{Call: "c", Code: "later"},
		State{},
		Welcome{V: 1, Time: 1, Limits: DefaultLimits(), Rights: []Right{"history"}},
		Hold{},
	} {
		if _, err := Encode(m); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: %v", m.Type(), err)
		}
	}
}

func TestAnotherVersionIsNamedWhateverElseItChanged(t *testing.T) {
	if _, err := DecodeDevice([]byte(`{"type":"hello","v":2,"id":{"tab":"x"}}`)); !errors.Is(err, ErrVersion) {
		t.Errorf("hello: %v", err)
	}
	if _, err := DecodeServer([]byte(`{"type":"welcome","v":2,"time":"later"}`)); !errors.Is(err, ErrVersion) {
		t.Errorf("welcome: %v", err)
	}
	if _, err := DecodePush([]byte(`{"v":2,"call":7}`)); !errors.Is(err, ErrVersion) {
		t.Errorf("push: %v", err)
	}
}

func TestRequestOf(t *testing.T) {
	for raw, want := range map[string]int64{
		`{"type":"forward","req":7}`:         7,
		`{"type":"hold","req":7,"call":"c"}`: 7,
		`{"type":"hold","req":-1}`:           0,
		`{"type":"hold","req":"7"}`:          0,
		`{"type":"hold"}`:                    0,
		`{`:                                  0,
	} {
		if got := RequestOf([]byte(raw)); got != want {
			t.Errorf("%s: %d, want %d", raw, got, want)
		}
	}
}

func TestAPushSaysOnlyThatThereIsACall(t *testing.T) {
	raw := `{"v":1,"call":"tc_4kd92n","until":1798156830000}`
	p, err := DecodePush([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if !sameJSON(t, []byte(raw), bytesOf(t, p)) {
		t.Fatalf("%+v", p)
	}
	var fields []string
	for f := range reflect.TypeFor[Push]().Fields() {
		fields = append(fields, f.Name)
	}
	if !slices.Equal(fields, []string{"V", "Call", "Until"}) {
		t.Fatalf("a push carries %v", fields)
	}
	for _, bad := range []string{`{"v":2,"call":"c","until":1}`, `{"v":1,"until":1}`, `{"v":1,"call":"c"}`, `{"v":1,"call":"c","until":1}]`} {
		if _, err := DecodePush([]byte(bad)); err == nil {
			t.Errorf("took %s", bad)
		}
	}
}

func TestStatesAndActions(t *testing.T) {
	holders := []*Holder{nil, {Kind: ByDevice, You: true}, {Kind: ByDevice}, {Kind: ByAgent}, {Kind: ByWait}, {Kind: ByVoicemail}}
	for _, s := range CallStates() {
		if s.Leads(s) || Ended.Leads(s) {
			t.Errorf("%s leads where it must not", s)
		}
		if s != Ended && !s.Leads(Ended) {
			t.Errorf("%s never ends", s)
		}
		for _, by := range holders {
			for _, a := range s.Possible(by) {
				if !known(Actions(), a) || !slices.Contains(DeviceTypes(), string(a)) {
					t.Errorf("%s offers %q, which no message asks for", s, a)
				}
			}
		}
	}
	for _, by := range holders[1:] {
		mine, other := []Action{DoMedia, DoHold, DoMute, DoRecord, DoKeys, DoSay}, []Action{DoTake, DoListen}
		if by.You {
			mine, other = other, mine
		}
		if slices.ContainsFunc(mine, func(a Action) bool { return known(Active.Possible(by), a) }) {
			t.Errorf("%+v: a device may do what only the one that has the call may, or take what it has", by)
		}
		if by.You != known(Active.Possible(by), DoSay) || by.You && !known(Active.Possible(by), other[0]) {
			t.Errorf("%+v: the device that has the call may not use it", by)
		}
	}
	if known(Active.Possible(&Holder{Kind: ByDevice}), DoHangup) {
		t.Error("a device may hang up the call of another device")
	}
}

func TestADeviceDoesNotFightForItsPlace(t *testing.T) {
	for code, want := range map[int]bool{
		CloseReplaced: false, CloseSignedOut: false, CloseVersion: false, CloseInvalid: false,
		CloseSlow: true, CloseFull: true, 1001: true, 1006: true, 1012: true,
	} {
		if Returns(code) != want {
			t.Errorf("%d: %v", code, !want)
		}
	}
}

func TestTheDocumentNamesEverything(t *testing.T) {
	doc, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	names := append(DeviceTypes(), ServerTypes()...)
	add := func(v any) {
		l := reflect.ValueOf(v)
		for i := range l.Len() {
			names = append(names, l.Index(i).String())
		}
	}
	for _, l := range []any{
		CallStates(), Actions(), SourceKinds(), Directions(), HolderKinds(), Recordings(), Notices(), EndReasons(),
		WaitModes(), WaitOwners(), Rights(), ErrorCodes(), CaptionCodes(), CaptionPlaces(), ConfirmReasons(),
	} {
		add(l)
	}
	for _, n := range names {
		if !bytes.Contains(doc, []byte("`"+n+"`")) {
			t.Errorf("README.md does not name %q", n)
		}
	}
	for _, s := range CallStates() {
		var next []string
		for _, to := range CallStates() {
			if s.Leads(to) {
				next = append(next, "`"+string(to)+"`")
			}
		}
		row := "| `" + string(s) + "` | " + strings.Join(next, ", ") + " |"
		if len(next) == 0 {
			row = "| `" + string(s) + "` | nothing |"
		}
		if !bytes.Contains(doc, []byte(row)) {
			t.Errorf("README.md has no row %s", row)
		}
	}
}
