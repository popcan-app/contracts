package bundle

import (
	"slices"

	"github.com/popcan-app/contracts/internal/check"
)

const (
	MaxAdvice = 64
	MaxTask   = 1_000_000_000

	ForQuick    = "quick"
	ForEveryday = "everyday"
	ForHard     = "hard"
	ForPictures = "pictures"
	ForListen   = "listen"
	ForSpeak    = "speak"

	ConnectionAnthropic   = "anthropic"
	ConnectionOpenAI      = "openai"
	ConnectionGemini      = "gemini"
	ConnectionClaude      = "claude"
	ConnectionCodex       = "codex"
	ConnectionCopilot     = "copilot"
	ConnectionAntigravity = "antigravity"
)

type Advice struct {
	For        string            `json:"for"`
	Connection string            `json:"connection"`
	Model      string            `json:"model"`
	Ref        string            `json:"ref,omitempty"`
	Level      string            `json:"level,omitempty"`
	Why        map[string]string `json:"why"`
	Task       *Task             `json:"task,omitempty"`
	CheckedOn  string            `json:"checkedOn"`
}

type Task struct {
	Input     int64 `json:"input"`
	CacheRead int64 `json:"cacheRead,omitempty"`
	Output    int64 `json:"output"`
}

func AdviceFor() []string {
	return []string{ForQuick, ForEveryday, ForHard, ForPictures, ForListen, ForSpeak}
}

func Connections() []string {
	return []string{
		ConnectionAnthropic, ConnectionOpenAI, ConnectionGemini,
		ConnectionClaude, ConnectionCodex, ConnectionCopilot, ConnectionAntigravity,
	}
}

func MaxLines(purpose string) int {
	switch purpose {
	case ForQuick, ForEveryday, ForHard:
		return 1
	case ForPictures, ForListen, ForSpeak:
		return 3
	}
	return 0
}

func (b *Bundle) settleAdvice() error {
	if len(b.Advice) > MaxAdvice {
		return invalid("advice")
	}
	var kept []Advice
	for _, a := range b.Advice {
		purpose, connection, level := a.For, a.Connection, a.Level
		if err := settle(&purpose, AdviceFor(), "", "advice.for"); err != nil {
			return err
		}
		if err := settle(&connection, Connections(), "", "advice.connection"); err != nil {
			return err
		}
		if err := settleOptional(&level, Levels(), "advice.level"); err != nil {
			return err
		}
		if err := settleTexts(a.Why, "advice.why", lineOK); err != nil {
			return err
		}
		if err := a.validateRest(); err != nil {
			return err
		}
		if purpose != "" && connection != "" && level == a.Level {
			kept = append(kept, a)
		}
	}
	b.Advice = kept
	return nil
}

func (b Bundle) validateAdvice() error {
	if len(b.Advice) > MaxAdvice {
		return invalid("advice")
	}
	type pair struct{ purpose, connection string }
	models := map[pair][]string{}
	for _, a := range b.Advice {
		switch {
		case !slices.Contains(AdviceFor(), a.For):
			return invalid("advice.for")
		case !slices.Contains(Connections(), a.Connection):
			return invalid("advice.connection")
		case a.Level != "" && !slices.Contains(Levels(), a.Level):
			return invalid("advice.level")
		}
		if err := a.validateRest(); err != nil {
			return err
		}
		p := pair{a.For, a.Connection}
		if len(models[p]) == MaxLines(a.For) || slices.Contains(models[p], a.Model) {
			return invalid("advice")
		}
		models[p] = append(models[p], a.Model)
		if a.Ref == "" {
			continue
		}
		model, ok := b.listed(a.Ref)
		if !ok || model.Retired {
			return invalid("advice.ref")
		}
		if a.Level != "" && !slices.Contains(model.Levels, a.Level) {
			return invalid("advice.level")
		}
	}
	return nil
}

func (b Bundle) listed(ref string) (Model, bool) {
	if b.Models == nil {
		return Model{}, false
	}
	model, ok := b.Models.Find(ref)
	return model, ok && model.ID == ref
}

func (a Advice) validateRest() error {
	switch {
	case !modelOK(a.Model):
		return invalid("advice.model")
	case a.Ref != "" && !modelOK(a.Ref):
		return invalid("advice.ref")
	case !check.Date(a.CheckedOn):
		return invalid("advice.checkedOn")
	case a.Task != nil && !a.Task.ok():
		return invalid("advice.task")
	}
	return texts(a.Why, "advice.why", lineOK)
}

func lineOK(s string) bool { return s != "" && check.Shown(s, 200, false) }

func (t Task) ok() bool {
	return t.Input >= 1 && t.Input <= MaxTask && t.Output >= 0 && t.Output <= MaxTask && t.CacheRead >= 0 && t.CacheRead <= t.Input
}
