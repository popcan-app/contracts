package tickets

import (
	"bytes"
	"slices"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/internal/check"
	"github.com/popcan-app/contracts/internal/suite"
)

const (
	KindText    = "text"
	KindClose   = "close"
	KindDelete  = "delete"
	KindHello   = "hello"
	KindReceipt = "receipt"

	ResultOK   = "ok"
	ResultWarn = "warn"
	ResultFail = "fail"

	maxVersion      = 64
	maxArticles     = 10
	maxCheckResults = 20
)

type Letter struct {
	V      int       `json:"v"`
	ID     string    `json:"id"`
	Kind   string    `json:"kind"`
	At     time.Time `json:"at"`
	Ticket string    `json:"ticket,omitempty"`
	Topic  string    `json:"topic,omitempty"`
	Text   string    `json:"text,omitempty"`
	About  *About    `json:"about,omitempty"`
	Public []byte    `json:"public,omitempty"`
	Got    []string  `json:"got,omitempty"`
}

type About struct {
	Version  string        `json:"version,omitempty"`
	Articles []string      `json:"articles,omitempty"`
	Checks   []CheckResult `json:"checks,omitempty"`
}

type CheckResult struct {
	ID     string `json:"id"`
	Result string `json:"result"`
}

type head struct {
	V    int       `json:"v"`
	ID   string    `json:"id"`
	Kind string    `json:"kind"`
	At   time.Time `json:"at"`
}

func Kinds() []string { return []string{KindText, KindClose, KindDelete, KindHello, KindReceipt} }

func Results() []string { return []string{ResultOK, ResultWarn, ResultFail} }

func (l Letter) only() Letter {
	out := Letter{V: l.V, ID: l.ID, Kind: l.Kind, At: l.At}
	switch l.Kind {
	case KindText:
		out.Ticket, out.Topic, out.Text, out.About = l.Ticket, l.Topic, l.Text, l.About
	case KindClose, KindDelete:
		out.Ticket = l.Ticket
	case KindHello:
		out.Public = l.Public
	case KindReceipt:
		out.Got = l.Got
	}
	return out
}

func (l Letter) encode() ([]byte, error) {
	if err := l.validate(false); err != nil {
		return nil, err
	}
	raw, err := bundle.Marshal(l)
	if err != nil {
		return nil, invalid("letter")
	}
	only, err := bundle.Marshal(l.only())
	if err != nil || !bytes.Equal(raw, only) {
		return nil, invalid("letter.kind")
	}
	if len(raw) > MaxLetter {
		return nil, ErrTooLarge
	}
	return raw, nil
}

func decodeLetter(plain []byte) (Letter, error) {
	var h head
	if err := read(plain, &h, "letter"); err != nil {
		return Letter{}, err
	}
	l := Letter{V: h.V, ID: h.ID, Kind: h.Kind, At: h.At}
	if !slices.Contains(Kinds(), h.Kind) {
		if !check.Settle(&l.Kind, nil, "") {
			return Letter{}, invalid("letter.kind")
		}
		return l, l.validateHead()
	}
	if err := read(plain, &l, "letter"); err != nil {
		return Letter{}, err
	}
	l = l.only()
	if l.Kind == KindText {
		if !check.Settle(&l.Topic, bundle.Topics(), bundle.TopicOther) {
			return Letter{}, invalid("letter.topic")
		}
		if l.About != nil {
			for i := range l.About.Checks {
				if !check.Settle(&l.About.Checks[i].Result, Results(), "") {
					return Letter{}, invalid("letter.about")
				}
			}
		}
	}
	return l, l.validate(true)
}

func (l Letter) validateHead() error {
	switch {
	case l.V != Version:
		return invalid("letter.v")
	case !ValidID(l.ID):
		return invalid("letter.id")
	case !check.Time(l.At):
		return invalid("letter.at")
	}
	return nil
}

func (l Letter) validate(read bool) error {
	if err := l.validateHead(); err != nil {
		return err
	}
	switch l.Kind {
	case KindText:
		return l.validateText(read)
	case KindClose, KindDelete:
		if !ValidID(l.Ticket) {
			return invalid("letter.ticket")
		}
	case KindHello:
		if _, err := suite.KEM().NewPublicKey(l.Public); err != nil {
			return invalid("letter.public")
		}
	case KindReceipt:
		if len(l.Got) == 0 || len(l.Got) > MaxGot || slices.ContainsFunc(l.Got, func(s string) bool { return !ValidID(s) }) {
			return invalid("letter.got")
		}
	default:
		return invalid("letter.kind")
	}
	return nil
}

func (l Letter) validateText(read bool) error {
	switch {
	case !ValidID(l.Ticket):
		return invalid("letter.ticket")
	case !slices.Contains(bundle.Topics(), l.Topic):
		return invalid("letter.topic")
	case !textOK(l.Text):
		return invalid("letter.text")
	case l.About != nil && !l.About.ok(read):
		return invalid("letter.about")
	}
	return nil
}

func (a About) ok(read bool) bool {
	if !check.Printable(a.Version, maxVersion) || len(a.Articles) > maxArticles || len(a.Checks) > maxCheckResults {
		return false
	}
	for _, id := range a.Articles {
		if !check.Slug(id) {
			return false
		}
	}
	for _, c := range a.Checks {
		if !check.Slug(c.ID) || (!slices.Contains(Results(), c.Result) && (!read || c.Result != "")) {
			return false
		}
	}
	raw, err := bundle.Marshal(a)
	return err == nil && len(raw) <= MaxAbout
}
