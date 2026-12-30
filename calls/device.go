package calls

// Hello is the first message of a connection. ID is random, made by the tab or app, and names it when it comes back.
type Hello struct {
	V  int    `json:"v"`
	ID string `json:"id"`
}

// Dial calls a number over a line. The same key never calls twice.
type Dial struct {
	Req  int64  `json:"req"`
	Key  string `json:"key"`
	Line string `json:"line"`
	To   string `json:"to"`
	SDP  string `json:"sdp"`
	// Confirmed is the reason of the "confirm" error the owner said yes to.
	Confirmed ConfirmReason `json:"confirmed,omitempty"`
	Captions  CaptionPlace  `json:"captions,omitempty"`
}

// Answer takes a ringing call. End names the call of this device that ends once the new one has sound.
type Answer struct {
	Req  int64  `json:"req"`
	Call string `json:"call"`
	SDP  string `json:"sdp"`
	End  string `json:"end,omitempty"`

	Captions CaptionPlace `json:"captions,omitempty"`
}

// OnCall is a message that names a call and nothing else.
type OnCall struct {
	Req  int64  `json:"req"`
	Call string `json:"call"`
}

// WithSound is a message that names a call and brings a sound offer for it.
type WithSound struct {
	Req  int64  `json:"req"`
	Call string `json:"call"`
	SDP  string `json:"sdp"`
}

// Switch is a message that turns something of a call on or off.
type Switch struct {
	Req  int64  `json:"req"`
	Call string `json:"call"`
	On   *bool  `json:"on"`
}

type (
	Decline struct{ OnCall }
	Hangup  struct{ OnCall }
	Listen  struct{ WithSound }
	Hold    struct{ Switch }
	Mute    struct{ Switch }
	Record  struct{ Switch }

	Take struct {
		WithSound
		Captions CaptionPlace `json:"captions,omitempty"`
	}
	Media struct {
		WithSound
		Captions CaptionPlace `json:"captions,omitempty"`
	}
)

// CaptionPlace is who writes the captions of a call while the sound of this message lasts. Left out it is the server.
type CaptionPlace string

const CaptionsDevice CaptionPlace = "device"

func CaptionPlaces() []CaptionPlace { return []CaptionPlace{CaptionsDevice} }

func (p CaptionPlace) valid() bool { return p == "" || known(CaptionPlaces(), p) }

type Keys struct {
	Req  int64  `json:"req"`
	Call string `json:"call"`
	Keys string `json:"keys"`
}

type Say struct {
	Req  int64  `json:"req"`
	Call string `json:"call"`
	Text string `json:"text"`
}

// ConfirmReason is why a number needs the owner's yes before each call.
type ConfirmReason string

const (
	ConfirmPremium   ConfirmReason = "premium"
	ConfirmShared    ConfirmReason = "shared"
	ConfirmSatellite ConfirmReason = "satellite"
	ConfirmShort     ConfirmReason = "short"
)

func ConfirmReasons() []ConfirmReason {
	return []ConfirmReason{ConfirmPremium, ConfirmShared, ConfirmSatellite, ConfirmShort}
}

func (Hello) Type() string   { return "hello" }
func (Dial) Type() string    { return "dial" }
func (Answer) Type() string  { return "answer" }
func (Decline) Type() string { return "decline" }
func (Hangup) Type() string  { return "hangup" }
func (Listen) Type() string  { return "listen" }
func (Take) Type() string    { return "take" }
func (Media) Type() string   { return "media" }
func (Hold) Type() string    { return "hold" }
func (Mute) Type() string    { return "mute" }
func (Record) Type() string  { return "record" }
func (Keys) Type() string    { return "keys" }
func (Say) Type() string     { return "say" }

func (m Hello) Validate() error {
	if m.V != Version {
		return ErrVersion
	}
	if !randomRe.MatchString(m.ID) {
		return malformed("id")
	}
	return nil
}

func (m Dial) Validate() error {
	switch {
	case !goodRequest(m.Req):
		return malformed("req")
	case !randomRe.MatchString(m.Key):
		return malformed("key")
	case !idRe.MatchString(m.Line):
		return malformed("line")
	case !toRe.MatchString(m.To) || !dialRe.MatchString(m.To):
		return malformed("to")
	case !goodSDP(m.SDP):
		return malformed("sdp")
	case m.Confirmed != "" && !known(ConfirmReasons(), m.Confirmed):
		return malformed("confirmed")
	case !m.Captions.valid():
		return malformed("captions")
	}
	return nil
}

func (m Answer) Validate() error {
	if m.End != "" && (!idRe.MatchString(m.End) || m.End == m.Call) {
		return malformed("end")
	}
	if !m.Captions.valid() {
		return malformed("captions")
	}
	return WithSound{m.Req, m.Call, m.SDP}.Validate()
}

func (m Take) Validate() error {
	if !m.Captions.valid() {
		return malformed("captions")
	}
	return m.WithSound.Validate()
}

func (m Media) Validate() error {
	if !m.Captions.valid() {
		return malformed("captions")
	}
	return m.WithSound.Validate()
}

func (m OnCall) Validate() error {
	switch {
	case !goodRequest(m.Req):
		return malformed("req")
	case !idRe.MatchString(m.Call):
		return malformed("call")
	}
	return nil
}

func (m WithSound) Validate() error {
	if !goodSDP(m.SDP) {
		return malformed("sdp")
	}
	return OnCall{m.Req, m.Call}.Validate()
}

func (m Switch) Validate() error {
	if m.On == nil {
		return malformed("on")
	}
	return OnCall{m.Req, m.Call}.Validate()
}

func (m Keys) Validate() error {
	if !keysRe.MatchString(m.Keys) {
		return malformed("keys")
	}
	return OnCall{m.Req, m.Call}.Validate()
}

func (m Say) Validate() error {
	if !goodText(m.Text, MaxSay) {
		return malformed("text")
	}
	return OnCall{m.Req, m.Call}.Validate()
}
