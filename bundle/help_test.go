package bundle

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/popcan-app/contracts/internal/suite"
)

func sampleKey() *TicketKey {
	key, err := suite.KEM().DeriveKeyPair(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		panic(err)
	}
	return &TicketKey{Suite: suite.Name, Public: key.PublicKey().Bytes()}
}

func sampleHelp() *Help {
	return &Help{
		Mode:   HelpRunning,
		Line:   map[string]string{"en": "New tickets open again on Monday."},
		Limits: HelpLimits{Active: 2, Unanswered: 5, PerDay: 3},
		Key:    sampleKey(),
		Articles: []Article{
			{ID: "phone-does-not-start", Topic: TopicPhone, Texts: map[string]ArticleText{
				"en":    {Title: "The phone does not start", Body: "Restart it first.\nThen look at the checks."},
				"pt-BR": {Title: "O telefone não inicia", Body: "Reinicie primeiro."},
			}},
			{ID: "lost-password", Topic: TopicSignIn, Texts: map[string]ArticleText{"en": {Title: "Password lost", Body: "Set a new one on the server."}}},
		},
	}
}

func TestHelpValidate(t *testing.T) {
	for _, tt := range []struct {
		name  string
		edit  func(*Help)
		field string
	}{
		{"as it is", func(*Help) {}, ""},
		{"no key and no articles", func(h *Help) { h.Key, h.Articles = nil, nil }, ""},
		{"no line", func(h *Help) { h.Line = nil }, ""},
		{"articles only without a line", func(h *Help) { h.Mode, h.Line = HelpOnly, nil }, "help.line"},
		{"line without English", func(h *Help) { h.Line = map[string]string{"de": "x"} }, "help.line.en"},
		{"empty line", func(h *Help) { h.Line["en"] = "" }, "help.line"},
		{"line of two lines", func(h *Help) { h.Line["en"] = "a\nb" }, "help.line"},
		{"long line", func(h *Help) { h.Line["en"] = strings.Repeat("я", 201) }, "help.line"},
		{"later mode", func(h *Help) { h.Mode = "office-hours" }, "help.mode"},
		{"limits at the top", func(h *Help) { h.Limits = HelpLimits{MaxActive, MaxUnanswered, MaxPerDay} }, ""},
		{"active over the top", func(h *Help) { h.Limits.Active = MaxActive + 1 }, "help.limits.active"},
		{"no unanswered text", func(h *Help) { h.Limits.Unanswered = 0 }, "help.limits.unanswered"},
		{"negative day", func(h *Help) { h.Limits.PerDay = -1 }, "help.limits.perDay"},
		{"later suite", func(h *Help) { h.Key.Suite = "later-suite" }, "help.key.suite"},
		{"no suite", func(h *Help) { h.Key = &TicketKey{} }, "help.key.suite"},
		{"short key", func(h *Help) { h.Key.Public = h.Key.Public[1:] }, "help.key.public"},
		{"key that is no key", func(h *Help) { h.Key.Public = bytes.Repeat([]byte{0xff}, len(h.Key.Public)) }, "help.key.public"},
		{"later topic", func(h *Help) { h.Articles[0].Topic = "television" }, "help.articles.topic"},
		{"article id that is no slug", func(h *Help) { h.Articles[0].ID = "../x" }, "help.articles.id"},
		{"same article twice", func(h *Help) { h.Articles[1].ID = h.Articles[0].ID }, "help.articles.id"},
		{"article without a body", func(h *Help) { h.Articles[0].Texts["en"] = ArticleText{Title: "x"} }, "help.articles.texts"},
		{"invisible title", func(h *Help) { h.Articles[0].Texts["en"] = ArticleText{Title: "\u200b", Body: "x"} }, "help.articles.texts"},
		{"long body", func(h *Help) { h.Articles[0].Texts["en"] = ArticleText{Title: "x", Body: strings.Repeat("a", 4001)} }, "help.articles.texts"},
		{"too many articles", func(h *Help) { h.Articles = articles(MaxArticles+1, "x") }, "help.articles"},
		{"as many articles as fit", func(h *Help) { h.Articles = articles(MaxArticles, "x") }, ""},
		{"over the size of all", func(h *Help) { h.Articles = articles(MaxArticles, strings.Repeat("a", 2000)) }, "help"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := sampleBundle()
			tt.edit(b.Help)
			err := b.Validate()
			var fe *FieldError
			if tt.field == "" && err == nil {
				return
			}
			if !errors.As(err, &fe) || fe.Field != tt.field {
				t.Fatalf("err = %v, want field %q", err, tt.field)
			}
		})
	}
}

func articles(n int, body string) []Article {
	list := make([]Article, n)
	for i := range list {
		list[i] = Article{ID: fmt.Sprintf("a%d", i), Topic: TopicOther, Texts: map[string]ArticleText{"en": {Title: "x", Body: body}}}
	}
	return list
}

func TestShowsAndMayOpen(t *testing.T) {
	limits := HelpLimits{Active: 2, Unanswered: 5, PerDay: 3}
	closed := func(ago time.Duration) Standing { return Standing{LastClosed: now.Add(-ago)} }
	for _, tt := range []struct {
		name  string
		mode  string
		topic string
		s     Standing
		shows bool
		why   string
	}{
		{"open, newcomer", HelpOpen, TopicPhone, Standing{}, true, ""},
		{"open, one below the limits", HelpOpen, TopicPhone, Standing{Active: 1, Today: 2, Open: true}, true, ""},
		{"open, active", HelpOpen, TopicPhone, Standing{Active: 2, Open: true}, true, WhyActive},
		{"open, day", HelpOpen, TopicPhone, Standing{Today: 3}, true, WhyDay},
		{"open, both", HelpOpen, TopicPhone, Standing{Active: 3, Today: 9}, true, WhyActive},
		{"running, newcomer", HelpRunning, TopicPhone, Standing{}, false, WhyMode},
		{"running, open talk", HelpRunning, TopicPhone, Standing{Active: 1, Open: true}, true, ""},
		{"running, talk opened by support", HelpRunning, TopicPhone, Standing{Open: true}, true, ""},
		{"running, unread message", HelpRunning, TopicPhone, Standing{Unread: true}, true, ""},
		{"running, just closed", HelpRunning, TopicPhone, closed(0), true, ""},
		{"running, last second", HelpRunning, TopicPhone, closed(ReopenFor), true, ""},
		{"running, a second later", HelpRunning, TopicPhone, closed(ReopenFor + time.Second), false, WhyMode},
		{"running, closed by a clock ahead", HelpRunning, TopicPhone, closed(-time.Hour), true, ""},
		{"running, active", HelpRunning, TopicPhone, Standing{Active: 2, Open: true}, true, WhyActive},
		{"help, newcomer", HelpOnly, TopicPhone, Standing{}, true, WhyMode},
		{"help, open talk", HelpOnly, TopicPhone, Standing{Active: 1, Open: true}, true, WhyMode},
		{"help, topic of a later version", HelpOnly, "television", Standing{}, true, WhyMode},
		{"help, security", HelpOnly, TopicSecurity, Standing{}, true, ""},
		{"help, payment", HelpOnly, TopicPayment, Standing{}, true, ""},
		{"running, security of a newcomer", HelpRunning, TopicSecurity, Standing{}, false, ""},
		{"security, active", HelpOpen, TopicSecurity, Standing{Active: 2}, true, WhyActive},
		{"payment, day", HelpOnly, TopicPayment, Standing{Today: 3}, true, WhyDay},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := Help{Mode: tt.mode, Limits: limits}
			if h.Shows(now, tt.s) != tt.shows {
				t.Errorf("shows = %v", !tt.shows)
			}
			if ok, why := h.MayOpen(now, tt.topic, tt.s); ok != (tt.why == "") || why != tt.why {
				t.Errorf("may open = %v, %q", ok, why)
			}
		})
	}
}

func TestWithoutHelpNobodyMayWrite(t *testing.T) {
	var b Bundle
	if b.Help.Shows(now, Standing{Open: true, Unread: true}) {
		t.Error("a page that is not there is shown")
	}
	for _, topic := range Topics() {
		if ok, why := b.Help.MayOpen(now, topic, Standing{}); ok || why != WhyMode {
			t.Errorf("%s: %v, %q", topic, ok, why)
		}
	}
}

func TestWaitingIsLeftOutWhenFalse(t *testing.T) {
	s := sampleState()
	s.Waiting = false
	raw, err := Marshal(s)
	if err != nil || bytes.Contains(raw, []byte("waiting")) {
		t.Fatalf("%s, %v", raw, err)
	}
}
