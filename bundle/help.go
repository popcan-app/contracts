package bundle

import (
	"slices"
	"time"

	"github.com/popcan-app/contracts/internal/check"
	"github.com/popcan-app/contracts/internal/suite"
)

const (
	MaxArticles   = 200
	MaxHelpBytes  = 256 << 10
	MaxActive     = 10
	MaxUnanswered = 10
	MaxPerDay     = 20
	ReopenFor     = 7 * 24 * time.Hour

	HelpOpen    = "open"
	HelpRunning = "running"
	HelpOnly    = "help"

	TopicPhone    = "phone"
	TopicSignIn   = "sign-in"
	TopicAddress  = "address"
	TopicAgents   = "agents"
	TopicCalls    = "calls"
	TopicApps     = "apps"
	TopicPayment  = "payment"
	TopicSecurity = "security"
	TopicOther    = "other"

	WhyMode   = "mode"
	WhyActive = "active"
	WhyDay    = "day"

	maxLaterKey = 4 << 10
)

type Help struct {
	Mode     string            `json:"mode"`
	Line     map[string]string `json:"line,omitempty"`
	Limits   HelpLimits        `json:"limits"`
	Key      *TicketKey        `json:"key,omitempty"`
	Articles []Article         `json:"articles"`
}

type HelpLimits struct {
	Active     int `json:"active"`
	Unanswered int `json:"unanswered"`
	PerDay     int `json:"perDay"`
}

type TicketKey struct {
	Suite  string `json:"suite"`
	Public []byte `json:"public"`
}

type Article struct {
	ID    string                 `json:"id"`
	Topic string                 `json:"topic"`
	Texts map[string]ArticleText `json:"texts"`
}

type ArticleText struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

func (t ArticleText) ok() bool {
	return t.Title != "" && check.Shown(t.Title, 120, false) && t.Body != "" && check.Text(t.Body, 4000, true)
}

func HelpModes() []string { return []string{HelpOpen, HelpRunning, HelpOnly} }

func Topics() []string {
	return []string{
		TopicPhone, TopicSignIn, TopicAddress, TopicAgents, TopicCalls, TopicApps,
		TopicPayment, TopicSecurity, TopicOther,
	}
}

type Standing struct {
	Active     int
	Today      int
	Open       bool
	Unread     bool
	LastClosed time.Time
}

func (h *Help) Shows(now time.Time, s Standing) bool {
	if h == nil {
		return false
	}
	if h.Mode != HelpRunning {
		return true
	}
	return s.Open || s.Unread || (!s.LastClosed.IsZero() && !now.After(s.LastClosed.Add(ReopenFor)))
}

func (h *Help) MayOpen(now time.Time, topic string, s Standing) (ok bool, why string) {
	always := topic == TopicSecurity || topic == TopicPayment
	switch {
	case h == nil:
		return false, WhyMode
	case !always && (h.Mode == HelpOnly || !h.Shows(now, s)):
		return false, WhyMode
	case s.Active >= h.Limits.Active:
		return false, WhyActive
	case s.Today >= h.Limits.PerDay:
		return false, WhyDay
	}
	return true, ""
}

func (h *Help) settle() error {
	if err := settle(&h.Mode, HelpModes(), HelpOpen, "help.mode"); err != nil {
		return err
	}
	if h.Line != nil {
		if err := settleTexts(h.Line, "help.line", lineOK); err != nil {
			return err
		}
	}
	if h.Key != nil {
		if err := settle(&h.Key.Suite, []string{suite.Name}, "", "help.key.suite"); err != nil {
			return err
		}
		if h.Key.Suite == "" {
			if len(h.Key.Public) == 0 || len(h.Key.Public) > maxLaterKey {
				return invalid("help.key.public")
			}
			h.Key.Public = nil
		}
	}
	for i := range h.Articles {
		a := &h.Articles[i]
		if err := settle(&a.Topic, Topics(), TopicOther, "help.articles.topic"); err != nil {
			return err
		}
		if err := settleTexts(a.Texts, "help.articles.texts", ArticleText.ok); err != nil {
			return err
		}
	}
	return nil
}

func (h Help) validate(read bool) error {
	switch {
	case !slices.Contains(HelpModes(), h.Mode):
		return invalid("help.mode")
	case h.Mode == HelpOnly && h.Line == nil:
		return invalid("help.line")
	case h.Limits.Active < 1 || h.Limits.Active > MaxActive:
		return invalid("help.limits.active")
	case h.Limits.Unanswered < 1 || h.Limits.Unanswered > MaxUnanswered:
		return invalid("help.limits.unanswered")
	case h.Limits.PerDay < 1 || h.Limits.PerDay > MaxPerDay:
		return invalid("help.limits.perDay")
	case len(h.Articles) > MaxArticles:
		return invalid("help.articles")
	}
	if h.Line != nil {
		if err := texts(h.Line, "help.line", lineOK); err != nil {
			return err
		}
	}
	if h.Key != nil && (!read || h.Key.Suite != "") {
		if err := h.Key.validate(); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, a := range h.Articles {
		if !check.Slug(a.ID) || seen[a.ID] {
			return invalid("help.articles.id")
		}
		seen[a.ID] = true
		if !slices.Contains(Topics(), a.Topic) {
			return invalid("help.articles.topic")
		}
		if err := texts(a.Texts, "help.articles.texts", ArticleText.ok); err != nil {
			return err
		}
	}
	raw, err := Marshal(h)
	if err != nil || len(raw) > MaxHelpBytes {
		return invalid("help")
	}
	return nil
}

func (k TicketKey) validate() error {
	if k.Suite != suite.Name {
		return invalid("help.key.suite")
	}
	if _, err := suite.KEM().NewPublicKey(k.Public); err != nil {
		return invalid("help.key.public")
	}
	return nil
}
