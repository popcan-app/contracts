package bundle

import (
	"math"
	"math/bits"
	"slices"
	"time"

	"github.com/popcan-app/contracts/ingest"
	"github.com/popcan-app/contracts/internal/check"
)

const (
	MaxModels      = 200
	MaxAliases     = 8
	MaxPrices      = 4
	MaxTiers       = 2
	MaxSources     = 4
	MaxNotice      = 2 << 10
	MaxModelsBytes = 256 << 10
	MaxPrice       = 10_000_000_000
	MaxContext     = 10_000_000

	maxMaker = 32
	maxWords = 32
)

type Models struct {
	Version   int64     `json:"version"`
	ChangedAt time.Time `json:"changedAt"`
	List      []Model   `json:"list"`
	Sources   []Source  `json:"sources"`
}

type Model struct {
	Maker   string   `json:"maker"`
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Aliases []string `json:"aliases,omitempty"`
	Context int64    `json:"context"`
	Can     []string `json:"can,omitempty"`
	Levels  []string `json:"levels,omitempty"`
	Retired bool     `json:"retired,omitempty"`
	Prices  []Price  `json:"prices"`
}

type Price struct {
	From string `json:"from"`
	Rates
	Tiers []Tier `json:"tiers,omitempty"`
}

type Rates struct {
	Input        int64  `json:"input"`
	Output       int64  `json:"output"`
	CacheRead    *int64 `json:"cacheRead,omitempty"`
	CacheWrite   *int64 `json:"cacheWrite,omitempty"`
	CacheWrite1h *int64 `json:"cacheWrite1h,omitempty"`
}

type Tier struct {
	Above int64 `json:"above"`
	Rates
}

type Source struct {
	Name      string `json:"name"`
	URL       string `json:"url"`
	License   string `json:"license"`
	Copyright string `json:"copyright"`
	Notice    string `json:"notice"`
}

const (
	CanAudio    = "audio"
	CanImages   = "images"
	CanPDF      = "pdf"
	CanThinking = "thinking"
	CanTools    = "tools"
	CanVectors  = "vectors"

	LevelNone    = "none"
	LevelMinimal = "minimal"
	LevelLow     = "low"
	LevelMedium  = "medium"
	LevelHigh    = "high"
	LevelXHigh   = "xhigh"
	LevelMax     = "max"
)

func Abilities() []string {
	return []string{CanAudio, CanImages, CanPDF, CanThinking, CanTools, CanVectors}
}

func Levels() []string {
	return []string{LevelNone, LevelMinimal, LevelLow, LevelMedium, LevelHigh, LevelXHigh, LevelMax}
}

func (m Models) Find(name string) (Model, bool) {
	for _, model := range m.List {
		if model.ID == name || slices.Contains(model.Aliases, name) {
			return model, true
		}
	}
	return Model{}, false
}

func (m Model) PriceAt(now time.Time) (Price, bool) {
	day := now.UTC().Format(time.DateOnly)
	for _, p := range slices.Backward(m.Prices) {
		if p.From <= day {
			return p, true
		}
	}
	return Price{}, false
}

func (p Price) RatesFor(inputTokens int64) Rates {
	for _, t := range slices.Backward(p.Tiers) {
		if inputTokens > t.Above {
			return t.Rates
		}
	}
	return p.Rates
}

type Tokens struct {
	Input        int64
	CacheRead    int64
	CacheWrite   int64
	CacheWrite1h int64
	Output       int64
}

func (p Price) Cost(t Tokens) (int64, bool) {
	plain := t.Input
	for _, cached := range []int64{t.CacheRead, t.CacheWrite, t.CacheWrite1h} {
		if cached < 0 || cached > plain {
			return 0, false
		}
		plain -= cached
	}
	if plain < 0 || t.Output < 0 {
		return 0, false
	}
	r := p.RatesFor(t.Input)
	write := or(r.CacheWrite, r.Input)
	var hi, lo uint64
	for _, part := range [][2]int64{
		{plain, r.Input},
		{t.CacheRead, or(r.CacheRead, r.Input)},
		{t.CacheWrite, write},
		{t.CacheWrite1h, or(r.CacheWrite1h, write)},
		{t.Output, r.Output},
	} {
		if part[1] < 0 || part[1] > MaxPrice {
			return 0, false
		}
		h, l := bits.Mul64(uint64(part[0]), uint64(part[1]))
		var carry uint64
		lo, carry = bits.Add64(lo, l, 0)
		hi += h + carry
	}
	const million = 1_000_000
	if hi >= million {
		return 0, false
	}
	cost, _ := bits.Div64(hi, lo, million)
	if cost > math.MaxInt64 {
		return 0, false
	}
	return int64(cost), true
}

func or(rate *int64, fallback int64) int64 {
	if rate == nil {
		return fallback
	}
	return *rate
}

func (m Models) Validate() error {
	switch {
	case m.Version < 1:
		return invalid("models.version")
	case !check.Time(m.ChangedAt):
		return invalid("models.changedAt")
	case len(m.List) == 0 || len(m.List) > MaxModels:
		return invalid("models.list")
	case len(m.Sources) == 0 || len(m.Sources) > MaxSources:
		return invalid("models.sources")
	}
	names := map[string]bool{}
	for i, model := range m.List {
		if err := model.validate(); err != nil {
			return err
		}
		for _, name := range append([]string{model.ID}, model.Aliases...) {
			if names[name] {
				return invalid("models.list.id")
			}
			names[name] = true
		}
		if i == 0 {
			continue
		}
		before := m.List[i-1]
		if model.Maker < before.Maker || (model.Maker == before.Maker && model.ID <= before.ID) {
			return invalid("models.list")
		}
	}
	sources := map[string]bool{}
	for _, s := range m.Sources {
		if !s.ok() || sources[s.Name] {
			return invalid("models.sources")
		}
		sources[s.Name] = true
	}
	raw, err := Marshal(m)
	if err != nil || len(raw) > MaxModelsBytes {
		return invalid("models")
	}
	return nil
}

func (m *Models) Settle() error {
	for i := range m.List {
		model := &m.List[i]
		var err error
		if model.Can, err = settleWords(model.Can, Abilities(), "models.list.can"); err != nil {
			return err
		}
		if model.Levels, err = settleWords(model.Levels, Levels(), "models.list.levels"); err != nil {
			return err
		}
	}
	return m.Validate()
}

func settleWords(words, known []string, field string) ([]string, error) {
	if len(words) > maxWords {
		return nil, invalid(field)
	}
	var kept []string
	for _, w := range words {
		if err := settle(&w, known, "", field); err != nil {
			return nil, err
		}
		if w != "" {
			kept = append(kept, w)
		}
	}
	return kept, nil
}

func modelOK(name string) bool { return ingest.ValidModel(name) && name != ingest.Other }

func (m Model) validate() error {
	switch {
	case !check.Slug(m.Maker) || len(m.Maker) > maxMaker:
		return invalid("models.list.maker")
	case !modelOK(m.ID):
		return invalid("models.list.id")
	case m.Name == "" || !check.Shown(m.Name, 80, false):
		return invalid("models.list.name")
	case len(m.Aliases) > MaxAliases || !ascending(m.Aliases):
		return invalid("models.list.aliases")
	case m.Context < 1 || m.Context > MaxContext:
		return invalid("models.list.context")
	case !inOrder(m.Can, Abilities()):
		return invalid("models.list.can")
	case !inOrder(m.Levels, Levels()):
		return invalid("models.list.levels")
	case len(m.Prices) == 0 || len(m.Prices) > MaxPrices:
		return invalid("models.list.prices")
	}
	for _, a := range m.Aliases {
		if !modelOK(a) {
			return invalid("models.list.aliases")
		}
	}
	for i, p := range m.Prices {
		if !check.Date(p.From) || (i > 0 && p.From <= m.Prices[i-1].From) {
			return invalid("models.list.prices.from")
		}
		if err := p.validate(); err != nil {
			return err
		}
	}
	return nil
}

func (p Price) validate() error {
	if !p.ok() {
		return invalid("models.list.prices")
	}
	if len(p.Tiers) > MaxTiers {
		return invalid("models.list.prices.tiers")
	}
	above := int64(0)
	for _, t := range p.Tiers {
		if t.Above <= above || t.Above > MaxContext || !t.ok() {
			return invalid("models.list.prices.tiers")
		}
		above = t.Above
	}
	return nil
}

func (r Rates) ok() bool {
	for _, rate := range []*int64{&r.Input, &r.Output, r.CacheRead, r.CacheWrite, r.CacheWrite1h} {
		if rate != nil && (*rate < 0 || *rate > MaxPrice) {
			return false
		}
	}
	return true
}

func (s Source) ok() bool {
	return s.Name != "" && check.Shown(s.Name, 80, false) && check.HTTPS(s.URL) &&
		s.License != "" && check.Shown(s.License, 80, false) && s.Copyright != "" && check.Shown(s.Copyright, 200, false) &&
		s.Notice != "" && len(s.Notice) <= MaxNotice && check.Text(s.Notice, MaxNotice, true)
}

func ascending(list []string) bool {
	for i := 1; i < len(list); i++ {
		if list[i] <= list[i-1] {
			return false
		}
	}
	return true
}

func inOrder(list, known []string) bool {
	last := -1
	for _, w := range list {
		i := slices.Index(known, w)
		if i <= last {
			return false
		}
		last = i
	}
	return true
}
