package calls

import "slices"

type CallState string

const (
	Ringing      CallState = "ringing"
	Connecting   CallState = "connecting"
	Active       CallState = "active"
	Reconnecting CallState = "reconnecting"
	Ended        CallState = "ended"
)

func CallStates() []CallState {
	return []CallState{Ringing, Connecting, Active, Reconnecting, Ended}
}

// Leads says whether a call may go from one state straight to another. A device may see a longer jump, because it gets
// only the newest state.
func (s CallState) Leads(to CallState) bool {
	switch s {
	case Ringing:
		return to == Connecting || to == Active || to == Ended
	case Connecting:
		return to == Ringing || to == Active || to == Ended
	case Active:
		return to == Reconnecting || to == Ended
	case Reconnecting:
		return to == Active || to == Ended
	}
	return false
}

// Action is something a device may ask for on a call; its name is the type of the message.
type Action string

const (
	DoAnswer  Action = "answer"
	DoDecline Action = "decline"
	DoHangup  Action = "hangup"
	DoListen  Action = "listen"
	DoTake    Action = "take"
	DoMedia   Action = "media"
	DoHold    Action = "hold"
	DoMute    Action = "mute"
	DoRecord  Action = "record"
	DoKeys    Action = "keys"
	DoSay     Action = "say"
)

func Actions() []Action {
	return []Action{DoAnswer, DoDecline, DoHangup, DoListen, DoTake, DoMedia, DoHold, DoMute, DoRecord, DoKeys, DoSay}
}

// Possible are the actions a call in this state can offer to a device, by who has the call.
func (s CallState) Possible(by *Holder) []Action {
	if s == Ringing {
		return []Action{DoAnswer, DoDecline}
	}
	if by == nil {
		return nil
	}
	mine, device := by.You, by.Kind == ByDevice
	switch {
	case s == Connecting && mine:
		return []Action{DoHangup, DoMute}
	case s == Connecting && !device:
		return []Action{DoHangup}
	case s == Active && mine:
		return []Action{DoHangup, DoMedia, DoHold, DoMute, DoRecord, DoKeys, DoSay}
	case s == Active && device, s == Reconnecting && !mine:
		return []Action{DoTake}
	case s == Active && by.Kind == ByVoicemail:
		return []Action{DoHangup}
	case s == Active:
		return []Action{DoHangup, DoListen, DoTake}
	case s == Reconnecting:
		return []Action{DoHangup, DoMedia}
	}
	return nil
}

type SourceKind string

const (
	SourceLine SourceKind = "line"
	SourceApp  SourceKind = "app"
)

func SourceKinds() []SourceKind { return []SourceKind{SourceLine, SourceApp} }

// Source is where a call comes from: a line of the owner, or an app on the phone with its real name.
type Source struct {
	Kind SourceKind `json:"kind"`
	Line string     `json:"line,omitempty"`
	App  string     `json:"app,omitempty"`
	Name string     `json:"name,omitempty"`
}

type Direction string

const (
	In  Direction = "in"
	Out Direction = "out"
)

func Directions() []Direction { return []Direction{In, Out} }

type HolderKind string

const (
	ByDevice    HolderKind = "device"
	ByAgent     HolderKind = "agent"
	ByWait      HolderKind = "wait"
	ByVoicemail HolderKind = "voicemail"
)

func HolderKinds() []HolderKind { return []HolderKind{ByDevice, ByAgent, ByWait, ByVoicemail} }

// Holder is who has a call. You marks the device that reads the message; no other device's id is ever told.
type Holder struct {
	Kind HolderKind `json:"kind"`
	You  bool       `json:"you,omitempty"`
	// Name is the device's or the task's, as the panel shows it.
	Name string `json:"name,omitempty"`
	Task string `json:"task,omitempty"`
	Site string `json:"site,omitempty"`
}

type Recording string

const (
	RecordingOff     Recording = "off"
	RecordingWaiting Recording = "waiting"
	RecordingOn      Recording = "on"
	RecordingPaused  Recording = "paused"
)

func Recordings() []Recording {
	return []Recording{RecordingOff, RecordingWaiting, RecordingOn, RecordingPaused}
}

type Notice string

const (
	NoticeNone    Notice = "none"
	NoticePlaying Notice = "playing"
	NoticePlayed  Notice = "played"
	NoticeFailed  Notice = "failed"
)

func Notices() []Notice { return []Notice{NoticeNone, NoticePlaying, NoticePlayed, NoticeFailed} }

// EndReason is why a call ended; the call history keeps it too.
type EndReason string

const (
	EndHangup     EndReason = "hangup"
	EndRemote     EndReason = "remote"
	EndDeclined   EndReason = "declined"
	EndMissed     EndReason = "missed"
	EndVoicemail  EndReason = "voicemail"
	EndCancelled  EndReason = "cancelled"
	EndBusy       EndReason = "busy"
	EndRejected   EndReason = "rejected"
	EndUnanswered EndReason = "unanswered"
	EndLost       EndReason = "lost"
	EndSilent     EndReason = "silent"
	EndLimit      EndReason = "limit"
	EndSignedOut  EndReason = "signedout"
	EndFailed     EndReason = "failed"
)

func EndReasons() []EndReason {
	return []EndReason{
		EndHangup, EndRemote, EndDeclined, EndMissed, EndVoicemail, EndCancelled, EndBusy, EndRejected, EndUnanswered,
		EndLost, EndSilent, EndLimit, EndSignedOut, EndFailed,
	}
}

// Call is the record of one call as one device sees it. Times are milliseconds since 1970 on the server's clock.
type Call struct {
	ID        string    `json:"id"`
	Source    Source    `json:"source"`
	Direction Direction `json:"direction"`
	// Number is missing when the caller hides it, and in every call of a wait, where it may be the code.
	Number   string    `json:"number,omitempty"`
	Name     string    `json:"name,omitempty"`
	Wait     string    `json:"wait,omitempty"`
	State    CallState `json:"state"`
	By       *Holder   `json:"by,omitempty"`
	Held     bool      `json:"held,omitempty"`
	Muted    bool      `json:"muted,omitempty"`
	Started  int64     `json:"started"`
	Answered int64     `json:"answered,omitempty"`
	// Until is when a reconnecting call ends if its device does not come back.
	Until     int64     `json:"until,omitempty"`
	Ended     int64     `json:"ended,omitempty"`
	Reason    EndReason `json:"reason,omitempty"`
	Recording Recording `json:"recording"`
	Notice    Notice    `json:"notice"`
	May       []Action  `json:"may"`
}

type WaitMode string

const (
	// WaitNumber expects the code in the caller's number and never answers.
	WaitNumber WaitMode = "number"
	// WaitVoice expects a voice that says the code and answers at once.
	WaitVoice WaitMode = "voice"
	// WaitUnknown lets the call ring for WaitRing, then answers.
	WaitUnknown WaitMode = "unknown"
)

func WaitModes() []WaitMode { return []WaitMode{WaitNumber, WaitVoice, WaitUnknown} }

type WaitOwner string

const (
	WaitOfOwner WaitOwner = "owner"
	WaitOfAgent WaitOwner = "agent"
)

func WaitOwners() []WaitOwner { return []WaitOwner{WaitOfOwner, WaitOfAgent} }

// Wait is an open wait for a call with a code. It never holds the code.
type Wait struct {
	ID   string   `json:"id"`
	Line string   `json:"line"`
	Mode WaitMode `json:"mode"`
	// From is the number the call is expected from, when that is known.
	From  string    `json:"from,omitempty"`
	For   WaitOwner `json:"for"`
	Task  string    `json:"task,omitempty"`
	Site  string    `json:"site,omitempty"`
	Until int64     `json:"until"`
}

const (
	maxNumber = 64
	maxName   = 200
	maxSite   = 253
	maxApp    = 255
)

func (s Source) valid() bool {
	switch s.Kind {
	case SourceLine:
		return idRe.MatchString(s.Line) && s.App == "" && s.Name == ""
	case SourceApp:
		return len(s.App) <= maxApp && appRe.MatchString(s.App) && goodText(s.Name, maxName) && s.Line == ""
	}
	return false
}

func (h Holder) valid() bool {
	if !known(HolderKinds(), h.Kind) || !optionalText(h.Name, maxName) || !optionalText(h.Site, maxSite) {
		return false
	}
	if h.You && h.Kind != ByDevice || h.Kind != ByAgent && (h.Task != "" || h.Site != "") {
		return false
	}
	return h.Task == "" || idRe.MatchString(h.Task)
}

func (c Call) Validate() error {
	if !idRe.MatchString(c.ID) {
		return malformed("call id")
	}
	if !c.Source.valid() {
		return malformed("call source")
	}
	if !known(Directions(), c.Direction) || !known(CallStates(), c.State) {
		return malformed("call state")
	}
	if !optionalText(c.Number, maxNumber) || !optionalText(c.Name, maxName) {
		return malformed("call number")
	}
	if c.Wait != "" && (!idRe.MatchString(c.Wait) || c.Number != "" || c.Name != "" || c.Direction != In || c.Source.Kind != SourceLine) {
		return malformed("call wait")
	}
	if !c.goodHolder() {
		return malformed("call by")
	}
	if !c.goodTimes() {
		return malformed("call times")
	}
	if !c.goodReason() {
		return malformed("call reason")
	}
	if !c.goodRecording() {
		return malformed("call recording")
	}
	possible := c.State.Possible(c.By)
	if c.May == nil || !unique(c.May) || slices.ContainsFunc(c.May, func(a Action) bool { return !known(possible, a) }) {
		return malformed("call may")
	}
	return nil
}

func (c Call) goodHolder() bool {
	if c.By == nil {
		return c.State == Ringing || c.State == Ended
	}
	if !c.By.valid() || c.By.Kind == ByVoicemail && c.Direction != In || c.By.Kind == ByWait && c.Wait == "" {
		return false
	}
	switch c.State {
	case Ringing:
		return false
	case Connecting:
		return c.By.Kind == ByDevice || c.By.Kind == ByAgent
	case Reconnecting:
		return c.By.Kind == ByDevice
	}
	return true
}

func (c Call) goodTimes() bool {
	talking := c.State == Active || c.State == Reconnecting
	switch {
	case !goodTime(c.Started), c.State == Ringing && c.Direction != In:
		return false
	case talking && c.Answered == 0, !talking && c.State != Ended && c.Answered != 0:
		return false
	case c.Answered != 0 && (c.Answered < c.Started || !goodTime(c.Answered)):
		return false
	case (c.State == Reconnecting) != (c.Until != 0), c.Until != 0 && (c.Until < c.Answered || !goodTime(c.Until)):
		return false
	case (c.State == Ended) != (c.Ended != 0), c.Ended != 0 && (c.Ended < max(c.Started, c.Answered) || !goodTime(c.Ended)):
		return false
	}
	return true
}

func (c Call) goodReason() bool {
	if c.State != Ended {
		return c.Reason == ""
	}
	switch c.Reason {
	case EndHangup, EndRemote, EndSilent:
		return c.Answered != 0
	case EndVoicemail:
		return c.Direction == In && c.Answered != 0
	case EndDeclined, EndMissed:
		return c.Direction == In
	case EndCancelled, EndBusy, EndRejected, EndUnanswered:
		return c.Direction == Out && c.Answered == 0
	}
	return known(EndReasons(), c.Reason)
}

func (c Call) goodRecording() bool {
	if !known(Recordings(), c.Recording) || !known(Notices(), c.Notice) {
		return false
	}
	talking := c.State == Active || c.State == Reconnecting
	switch {
	case !talking && (c.Recording != RecordingOff || c.Notice == NoticePlaying):
		return false
	case !talking && c.State != Ended && c.Notice != NoticeNone:
		return false
	case c.Held && !talking, c.Muted && !talking && c.State != Connecting:
		return false
	case c.Recording == RecordingOn && c.Held, c.Recording == RecordingPaused && !c.Held:
		return false
	case c.Recording == RecordingWaiting && c.Notice != NoticePlaying:
		return false
	}
	return true
}

func (w Wait) Validate() error {
	switch {
	case !idRe.MatchString(w.ID):
		return malformed("wait id")
	case !idRe.MatchString(w.Line):
		return malformed("wait line")
	case !known(WaitModes(), w.Mode):
		return malformed("wait mode")
	case !optionalText(w.From, maxNumber):
		return malformed("wait from")
	case !known(WaitOwners(), w.For), w.Task != "" && !idRe.MatchString(w.Task), !optionalText(w.Site, maxSite):
		return malformed("wait for")
	case w.For == WaitOfAgent && w.Task == "":
		return malformed("wait task")
	case !goodTime(w.Until):
		return malformed("wait until")
	}
	return nil
}
