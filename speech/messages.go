package speech

// Start begins a phrase: its sound follows in binary messages. The device numbers its phrases.
type Start struct {
	Phrase int64 `json:"phrase"`
	Use    Use   `json:"use"`
}

// End says that the phrase is complete.
type End struct{}

// Cancel drops every phrase that has no answer yet.
type Cancel struct{}

// Ready is the first message of the server. EndMs is the pause that ends a phrase.
type Ready struct {
	Rate  int `json:"rate"`
	EndMs int `json:"endOfSpeechMs"`
}

// Heard says that the whole phrase arrived and waits to be written down.
type Heard struct {
	Phrase int64 `json:"phrase"`
}

// Partial is the text of a phrase so far; it replaces the one before.
type Partial struct {
	Phrase int64  `json:"phrase"`
	Text   string `json:"text"`
}

// Transcript is the final text of a phrase.
type Transcript struct {
	Phrase int64  `json:"phrase"`
	Text   string `json:"text"`
}

// Nothing says that nobody spoke in the phrase.
type Nothing struct {
	Phrase int64 `json:"phrase"`
}

// Error ends a phrase without a text. Without a phrase it is about a message that could not be read.
type Error struct {
	Phrase int64     `json:"phrase,omitempty"`
	Code   ErrorCode `json:"code"`
}

type ErrorCode string

const (
	CodeUnset    ErrorCode = "unset"
	CodeCloud    ErrorCode = "cloud"
	CodeConsent  ErrorCode = "consent"
	CodeRefused  ErrorCode = "refused"
	CodeTimeout  ErrorCode = "timeout"
	CodeBusy     ErrorCode = "busy"
	CodeBadInput ErrorCode = "bad_input"
	CodeFailed   ErrorCode = "failed"
)

func ErrorCodes() []ErrorCode {
	return []ErrorCode{CodeUnset, CodeCloud, CodeConsent, CodeRefused, CodeTimeout, CodeBusy, CodeBadInput, CodeFailed}
}

func (Start) Type() string      { return "start" }
func (End) Type() string        { return "end" }
func (Cancel) Type() string     { return "cancel" }
func (Ready) Type() string      { return "ready" }
func (Heard) Type() string      { return "heard" }
func (Partial) Type() string    { return "partial" }
func (Transcript) Type() string { return "transcript" }
func (Nothing) Type() string    { return "nothing" }
func (Error) Type() string      { return "error" }

func checkPhrase(n int64) error {
	if n < 1 || n > maxInt {
		return malformed("phrase")
	}
	return nil
}

func (m Start) Validate() error {
	if !known(Uses(), m.Use) {
		return malformed("use")
	}
	return checkPhrase(m.Phrase)
}

func (End) Validate() error    { return nil }
func (Cancel) Validate() error { return nil }

func (m Ready) Validate() error {
	switch {
	case m.Rate != Rate:
		return malformed("rate")
	case m.EndMs < MinEndMs || m.EndMs > MaxEndMs:
		return malformed("endOfSpeechMs")
	}
	return nil
}

func (m Heard) Validate() error { return checkPhrase(m.Phrase) }

func (m Partial) Validate() error { return Transcript(m).Validate() }

func (m Transcript) Validate() error {
	if !goodText(m.Text, MaxText) {
		return malformed("text")
	}
	return checkPhrase(m.Phrase)
}

func (m Nothing) Validate() error { return checkPhrase(m.Phrase) }

func (m Error) Validate() error {
	if !known(ErrorCodes(), m.Code) {
		return malformed("code")
	}
	if m.Phrase == 0 {
		return nil
	}
	return checkPhrase(m.Phrase)
}
