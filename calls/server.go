package calls

import "slices"

// Right is something a device was allowed when it signed in, beyond answering calls.
type Right string

const (
	RightDial   Right = "dial"
	RightListen Right = "listen"
)

func Rights() []Right { return []Right{RightDial, RightListen} }

// Limits are the limits this server keeps, times in milliseconds.
type Limits struct {
	Calls     int   `json:"calls"`
	PerDevice int   `json:"perDevice"`
	Message   int   `json:"message"`
	Say       int   `json:"say"`
	Sound     int64 `json:"soundMs"`
	Return    int64 `json:"returnMs"`
	Call      int64 `json:"callMs"`
}

// DefaultLimits are the limits of the first release.
func DefaultLimits() Limits {
	return Limits{
		Calls: MaxCalls, PerDevice: CallsPerDevice, Message: MaxDeviceMessage, Say: MaxSay,
		Sound: SoundWait.Milliseconds(), Return: ReturnWait.Milliseconds(), Call: MaxCall.Milliseconds(),
	}
}

// Welcome answers a hello. Time is the server's clock, which every other time in the messages follows.
type Welcome struct {
	V      int     `json:"v"`
	Time   int64   `json:"time"`
	Limits Limits  `json:"limits"`
	Rights []Right `json:"rights"`
}

// State is everything there is: it replaces the state before it.
type State struct {
	Calls []Call `json:"calls"`
	Waits []Wait `json:"waits"`
}

// Sound is the server's "media": the answer to the offer that came with the request.
type Sound struct {
	Req  int64  `json:"req"`
	Call string `json:"call"`
	SDP  string `json:"sdp"`
}

type OK struct {
	Req int64 `json:"req"`
}

type Error struct {
	Req  int64     `json:"req"`
	Code ErrorCode `json:"code"`
	// Reason comes with the code "confirm" only.
	Reason ConfirmReason `json:"reason,omitempty"`
}

// Caption is what the other side just said, or why it cannot be written down.
type Caption struct {
	Call string      `json:"call"`
	Text string      `json:"text,omitempty"`
	Code CaptionCode `json:"code,omitempty"`
}

type ErrorCode string

const (
	CodeInvalid   ErrorCode = "invalid"
	CodeGone      ErrorCode = "gone"
	CodeTaken     ErrorCode = "taken"
	CodeBusy      ErrorCode = "busy"
	CodeFull      ErrorCode = "full"
	CodeSound     ErrorCode = "sound"
	CodeNoVoice   ErrorCode = "novoice"
	CodePaused    ErrorCode = "paused"
	CodeEmergency ErrorCode = "emergency"
	CodeConfirm   ErrorCode = "confirm"
	CodeRefused   ErrorCode = "refused"
	CodeUnset     ErrorCode = "unset"
	CodeConsent   ErrorCode = "consent"
	CodeFailed    ErrorCode = "failed"
)

func ErrorCodes() []ErrorCode {
	return []ErrorCode{
		CodeInvalid, CodeGone, CodeTaken, CodeBusy, CodeFull, CodeSound, CodeNoVoice, CodePaused, CodeEmergency,
		CodeConfirm, CodeRefused, CodeUnset, CodeConsent, CodeFailed,
	}
}

type CaptionCode string

const (
	CaptionConsent CaptionCode = "consent"
	CaptionUnset   CaptionCode = "unset"
	CaptionFailed  CaptionCode = "failed"
)

func CaptionCodes() []CaptionCode {
	return []CaptionCode{CaptionConsent, CaptionUnset, CaptionFailed}
}

func (Welcome) Type() string { return "welcome" }
func (State) Type() string   { return "state" }
func (Sound) Type() string   { return "media" }
func (OK) Type() string      { return "ok" }
func (Error) Type() string   { return "error" }
func (Caption) Type() string { return "caption" }

func known[T comparable](list []T, v T) bool { return slices.Contains(list, v) }

func (m Welcome) Validate() error {
	l := m.Limits
	switch {
	case m.V != Version:
		return ErrVersion
	case !goodTime(m.Time):
		return malformed("time")
	case l.Calls < 1 || l.PerDevice < 1 || l.Message < 1 || l.Say < 1 || !goodTime(l.Sound) || !goodTime(l.Return) || !goodTime(l.Call):
		return malformed("limits")
	case m.Rights == nil || !unique(m.Rights) || slices.ContainsFunc(m.Rights, func(r Right) bool { return !known(Rights(), r) }):
		return malformed("rights")
	}
	return nil
}

func (m State) Validate() error {
	if m.Calls == nil || len(m.Calls) > MaxListed {
		return malformed("calls")
	}
	if m.Waits == nil || len(m.Waits) > MaxWaits {
		return malformed("waits")
	}
	ids := make([]string, 0, len(m.Calls))
	for _, c := range m.Calls {
		if err := c.Validate(); err != nil {
			return err
		}
		ids = append(ids, c.ID)
	}
	if !unique(ids) {
		return malformed("calls")
	}
	ids = ids[:0]
	for _, w := range m.Waits {
		if err := w.Validate(); err != nil {
			return err
		}
		ids = append(ids, w.ID)
	}
	if !unique(ids) {
		return malformed("waits")
	}
	return nil
}

func (m Sound) Validate() error { return WithSound(m).Validate() }

func (m OK) Validate() error {
	if !goodRequest(m.Req) {
		return malformed("req")
	}
	return nil
}

func (m Error) Validate() error {
	switch {
	case !goodRequest(m.Req):
		return malformed("req")
	case !known(ErrorCodes(), m.Code):
		return malformed("code")
	case (m.Code == CodeConfirm) != (m.Reason != ""), m.Reason != "" && !known(ConfirmReasons(), m.Reason):
		return malformed("reason")
	}
	return nil
}

func (m Caption) Validate() error {
	switch {
	case !idRe.MatchString(m.Call):
		return malformed("call")
	case (m.Text == "") == (m.Code == ""):
		return malformed("text")
	case m.Text != "" && !goodText(m.Text, MaxCaption):
		return malformed("text")
	case m.Code != "" && !known(CaptionCodes(), m.Code):
		return malformed("code")
	}
	return nil
}
