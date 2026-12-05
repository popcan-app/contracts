package bundle

import (
	"slices"
	"time"
)

const (
	FormatVersion = 1

	MaxEnvelope    = 4 << 20
	MaxCatalog     = 1000
	MaxNews        = 200
	MaxProviders   = 100
	MaxPlans       = 50
	MaxFlags       = 500
	MaxEdges       = 32
	MaxRelays      = 256
	MaxRelayRegion = 32
	MaxLocales     = 32
	MaxVariants    = 8
	MaxBadges      = 8
	MaxRegions     = 300
	MaxAmounts     = 8
	MaxCohorts     = 16
	MaxAssetBytes  = 32 << 20
	MinContrast    = 3.0

	PathBundle = "/v2/bundle"
)

func PathState(id string) string { return "/v2/ids/" + id + "/state" }

func PathRedirect(provider, plan string) (string, bool) {
	if !slugOK(provider) || !slugOK(plan) {
		return "", false
	}
	return "/r/" + provider + "/" + plan, true
}

type Bundle struct {
	V          int           `json:"v"`
	Version    int64         `json:"version"`
	Channel    string        `json:"channel"`
	IssuedAt   time.Time     `json:"issuedAt"`
	MinVersion string        `json:"minVersion,omitempty"`
	Catalog    []Achievement `json:"catalog"`
	News       []News        `json:"news"`
	Providers  []Provider    `json:"providers"`
	Support    Support       `json:"support"`
	Flags      []Flag        `json:"flags"`
	Banner     *Banner       `json:"banner,omitempty"`
	Edges      []Edge        `json:"edges"`
	Relays     []Relay       `json:"relays,omitempty"`
}

type Asset struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	URL    string `json:"url"`
}

type Achievement struct {
	Slug             string          `json:"slug"`
	Version          int             `json:"version"`
	Category         string          `json:"category"`
	Series           string          `json:"series,omitempty"`
	Tier             int             `json:"tier,omitempty"`
	Hidden           bool            `json:"hidden,omitempty"`
	Retired          bool            `json:"retired,omitempty"`
	Texts            map[string]Text `json:"texts"`
	Rule             Rule            `json:"rule"`
	Colors           Colors          `json:"colors"`
	CanTexture       Asset           `json:"canTexture"`
	LetteringTexture *Asset          `json:"letteringTexture,omitempty"`
	Preview          *Asset          `json:"preview,omitempty"`
	TabIcon          string          `json:"tabIcon"`
	Variants         []Variant       `json:"variants,omitempty"`
}

type Text struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type Rule struct {
	Kind   string `json:"kind"`
	Metric string `json:"metric,omitempty"`
	Target int64  `json:"target"`
	Unit   string `json:"unit,omitempty"`
}

const (
	RuleSum            = "sum"
	RuleMax            = "max"
	RuleStreak         = "streak"
	RuleDaysSinceFirst = "days_since_first"
	RuleEvent          = "event"
	RuleRatio          = "ratio"
	RuleCombo          = "combo"
	TabMetal           = "metal"
)

func RuleKinds() []string {
	return []string{RuleSum, RuleMax, RuleStreak, RuleDaysSinceFirst, RuleEvent, RuleRatio, RuleCombo}
}

type Colors struct {
	Base   string `json:"base"`
	Ink    string `json:"ink"`
	Tab    string `json:"tab"`
	Accent string `json:"accent"`
}

type Variant struct {
	Name       string `json:"name"`
	CanTexture Asset  `json:"canTexture"`
	Preview    *Asset `json:"preview,omitempty"`
	OffsetU    int    `json:"offsetU"`
	Crop       Rect   `json:"crop"`
	Default    bool   `json:"default,omitempty"`
}

type Rect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

type News struct {
	ID        string              `json:"id"`
	Severity  string              `json:"severity"`
	PublishAt time.Time           `json:"publishAt"`
	ExpiresAt time.Time           `json:"expiresAt,omitzero"`
	Pinned    bool                `json:"pinned,omitempty"`
	Tag       string              `json:"tag,omitempty"`
	Audience  Audience            `json:"audience,omitzero"`
	Texts     map[string]NewsText `json:"texts"`
	Image     *Asset              `json:"image,omitempty"`
}

type Audience struct {
	Channels   []string `json:"channels,omitempty"`
	MinVersion string   `json:"minVersion,omitempty"`
}

type NewsText struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

const (
	SeverityInfo     = "info"
	SeverityWarning  = "warning"
	SeverityCritical = "critical"
)

const (
	TagRelease = "release"
	TagImage   = "image"
	TagTip     = "tip"
	TagProduct = "product"
)

func NewsTags() []string { return []string{TagRelease, TagImage, TagTip, TagProduct} }

type Provider struct {
	Slug        string                  `json:"slug"`
	Region      string                  `json:"region"`
	Sort        int                     `json:"sort"`
	Logo        *Asset                  `json:"logo,omitempty"`
	Badges      []string                `json:"badges,omitempty"`
	PromoCode   string                  `json:"promoCode,omitempty"`
	ReferralURL string                  `json:"referralUrl,omitempty"`
	Texts       map[string]ProviderText `json:"texts"`
	Plans       []Plan                  `json:"plans"`
}

type ProviderText struct {
	Name        string `json:"name,omitempty"`
	Description string `json:"description"`
	PromoTitle  string `json:"promoTitle,omitempty"`
	PromoText   string `json:"promoText,omitempty"`
}

type Plan struct {
	ID         string              `json:"id"`
	CPU        int                 `json:"cpu"`
	RAMMB      int                 `json:"ramMb"`
	DiskGB     int                 `json:"diskGb"`
	DiskKind   string              `json:"diskKind"`
	TrafficTB  int                 `json:"trafficTb"`
	Location   string              `json:"location"`
	PriceMinor int64               `json:"priceMinor"`
	Currency   string              `json:"currency"`
	Period     string              `json:"period"`
	Sort       int                 `json:"sort"`
	Badges     []string            `json:"badges,omitempty"`
	Texts      map[string]PlanText `json:"texts,omitempty"`
}

type PlanText struct {
	Name string `json:"name"`
}

type Support struct {
	SiteURL string          `json:"siteUrl"`
	Regions []SupportRegion `json:"regions"`
}

type SupportRegion struct {
	Region   string  `json:"region"`
	Currency string  `json:"currency"`
	OneTime  []int64 `json:"oneTime"`
	Monthly  []int64 `json:"monthly"`
}

const AnyRegion = "*"

type Flag struct {
	Key     string        `json:"key"`
	Rollout int           `json:"rollout"`
	Cohorts []CohortRange `json:"cohorts,omitempty"`
}

type CohortRange struct {
	From int `json:"from"`
	To   int `json:"to"`
}

type Banner struct {
	Severity string                `json:"severity"`
	Texts    map[string]BannerText `json:"texts"`
	URL      string                `json:"url,omitempty"`
	Until    time.Time             `json:"until,omitzero"`
}

type BannerText struct {
	Text string `json:"text"`
}

type Edge struct {
	URL    string `json:"url"`
	Region string `json:"region,omitempty"`
	Weight int    `json:"weight"`
}

type Relay struct {
	URL     string `json:"url"`
	Region  string `json:"region"`
	QADPort int    `json:"qadPort"`
}

func (Bundle) Kind() Kind { return KindBundle }

func (b Bundle) Validate() error {
	switch {
	case b.V != FormatVersion:
		return invalid("v")
	case b.Version < 1:
		return invalid("version")
	case !slugOK(b.Channel):
		return invalid("channel")
	case !timeOK(b.IssuedAt):
		return invalid("issuedAt")
	case !printableOK(b.MinVersion, maxVersion):
		return invalid("minVersion")
	case len(b.Catalog) > MaxCatalog:
		return invalid("catalog")
	case len(b.News) > MaxNews:
		return invalid("news")
	case len(b.Providers) > MaxProviders:
		return invalid("providers")
	case len(b.Flags) > MaxFlags:
		return invalid("flags")
	case len(b.Edges) > MaxEdges:
		return invalid("edges")
	case len(b.Relays) > MaxRelays:
		return invalid("relays")
	}
	seen := map[string]bool{}
	for _, a := range b.Catalog {
		if err := a.validate(); err != nil {
			return err
		}
		if seen[a.Slug] {
			return invalid("catalog.slug")
		}
		seen[a.Slug] = true
	}
	clear(seen)
	for _, n := range b.News {
		if err := n.validate(); err != nil {
			return err
		}
		if seen[n.ID] {
			return invalid("news.id")
		}
		seen[n.ID] = true
	}
	clear(seen)
	for _, p := range b.Providers {
		if err := p.validate(); err != nil {
			return err
		}
		if seen[p.Slug] {
			return invalid("providers.slug")
		}
		seen[p.Slug] = true
	}
	if err := b.Support.validate(); err != nil {
		return err
	}
	clear(seen)
	for _, f := range b.Flags {
		if err := f.validate(); err != nil {
			return err
		}
		if seen[f.Key] {
			return invalid("flags.key")
		}
		seen[f.Key] = true
	}
	if b.Banner != nil {
		if err := b.Banner.validate(); err != nil {
			return err
		}
	}
	clear(seen)
	for _, e := range b.Edges {
		if !httpsOK(e.URL) || seen[e.URL] {
			return invalid("edges.url")
		}
		seen[e.URL] = true
		if e.Region != "" && !slugOK(e.Region) {
			return invalid("edges.region")
		}
		if e.Weight < 1 || e.Weight > 1000 {
			return invalid("edges.weight")
		}
	}
	clear(seen)
	for _, r := range b.Relays {
		origin, ok := relayOrigin(r.URL)
		if !ok || seen[origin] {
			return invalid("relays.url")
		}
		seen[origin] = true
		if !slugOK(r.Region) || len(r.Region) > MaxRelayRegion {
			return invalid("relays.region")
		}
		if r.QADPort < 1 || r.QADPort > 65535 {
			return invalid("relays.qadPort")
		}
	}
	return nil
}

func (a Asset) validate(field string) error {
	if len(a.SHA256) != 64 || a.Size < 1 || a.Size > MaxAssetBytes || !httpsOK(a.URL) {
		return invalid(field)
	}
	for i := range len(a.SHA256) {
		c := a.SHA256[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return invalid(field)
		}
	}
	return nil
}

func texts[T any](m map[string]T, field string, ok func(T) bool) error {
	if len(m) == 0 || len(m) > MaxLocales {
		return invalid(field)
	}
	if _, has := m["en"]; !has {
		return invalid(field + ".en")
	}
	for locale, t := range m {
		if !localeOK(locale) || !ok(t) {
			return invalid(field)
		}
	}
	return nil
}

func (a Achievement) validate() error {
	switch {
	case !slugOK(a.Slug):
		return invalid("catalog.slug")
	case a.Version < 1:
		return invalid("catalog.version")
	case !slugOK(a.Category):
		return invalid("catalog.category")
	case a.Series != "" && !slugOK(a.Series):
		return invalid("catalog.series")
	case a.Tier < 0 || a.Tier > 10:
		return invalid("catalog.tier")
	case !slices.Contains(RuleKinds(), a.Rule.Kind):
		return invalid("catalog.rule.kind")
	case a.Rule.Metric != "" && !slugOK(a.Rule.Metric), a.Rule.Kind != RuleEvent && a.Rule.Metric == "":
		return invalid("catalog.rule.metric")
	case a.Rule.Target < 0:
		return invalid("catalog.rule.target")
	case a.Rule.Unit != "" && !slugOK(a.Rule.Unit):
		return invalid("catalog.rule.unit")
	case !hexColorOK(a.Colors.Base), !hexColorOK(a.Colors.Ink), !hexColorOK(a.Colors.Accent):
		return invalid("catalog.colors")
	case a.Colors.Tab != TabMetal && !hexColorOK(a.Colors.Tab):
		return invalid("catalog.colors.tab")
	case !contrastAtLeast(a.Colors.Base, a.Colors.Ink, MinContrast):
		return invalid("catalog.colors.contrast")
	case !ValidTabIcon(a.TabIcon):
		return invalid("catalog.tabIcon")
	case len(a.Variants) > MaxVariants:
		return invalid("catalog.variants")
	}
	if err := texts(a.Texts, "catalog.texts", func(t Text) bool {
		return t.Title != "" && textOK(t.Title, 80, false) && textOK(t.Description, 80, false)
	}); err != nil {
		return err
	}
	if err := a.CanTexture.validate("catalog.canTexture"); err != nil {
		return err
	}
	if a.LetteringTexture != nil {
		if err := a.LetteringTexture.validate("catalog.letteringTexture"); err != nil {
			return err
		}
	}
	if a.Preview != nil {
		if err := a.Preview.validate("catalog.preview"); err != nil {
			return err
		}
	}
	names := map[string]bool{}
	defaults := 0
	for _, v := range a.Variants {
		if !slugOK(v.Name) || names[v.Name] {
			return invalid("catalog.variants.name")
		}
		names[v.Name] = true
		if v.Default {
			defaults++
		}
		if v.OffsetU < 0 || v.OffsetU > 9999 {
			return invalid("catalog.variants.offsetU")
		}
		if !v.Crop.ok() {
			return invalid("catalog.variants.crop")
		}
		if err := v.CanTexture.validate("catalog.variants.canTexture"); err != nil {
			return err
		}
		if v.Preview != nil {
			if err := v.Preview.validate("catalog.variants.preview"); err != nil {
				return err
			}
		}
	}
	if len(a.Variants) > 0 && defaults != 1 {
		return invalid("catalog.variants.default")
	}
	return nil
}

const maxPixels = 8192

func (r Rect) ok() bool {
	return r.X >= 0 && r.Y >= 0 && r.W > 0 && r.H > 0 && r.X+r.W <= maxPixels && r.Y+r.H <= maxPixels
}

func severityOK(s string) bool {
	return s == SeverityInfo || s == SeverityWarning || s == SeverityCritical
}

func (n News) validate() error {
	switch {
	case !slugOK(n.ID):
		return invalid("news.id")
	case !severityOK(n.Severity):
		return invalid("news.severity")
	case !timeOK(n.PublishAt):
		return invalid("news.publishAt")
	case !optionalTimeOK(n.ExpiresAt) || (!n.ExpiresAt.IsZero() && !n.ExpiresAt.After(n.PublishAt)):
		return invalid("news.expiresAt")
	case len(n.Audience.Channels) > 8 || !printableOK(n.Audience.MinVersion, maxVersion):
		return invalid("news.audience")
	case n.Tag != "" && !slices.Contains(NewsTags(), n.Tag):
		return invalid("news.tag")
	}
	for _, c := range n.Audience.Channels {
		if !slugOK(c) {
			return invalid("news.audience")
		}
	}
	if n.Image != nil {
		if err := n.Image.validate("news.image"); err != nil {
			return err
		}
	}
	return texts(n.Texts, "news.texts", func(t NewsText) bool {
		return t.Title != "" && textOK(t.Title, 120, false) && textOK(t.Body, 4000, true)
	})
}

func (p Provider) validate() error {
	switch {
	case !slugOK(p.Slug):
		return invalid("providers.slug")
	case !slugOK(p.Region):
		return invalid("providers.region")
	case len(p.Badges) > MaxBadges:
		return invalid("providers.badges")
	case !printableOK(p.PromoCode, maxShort):
		return invalid("providers.promoCode")
	case p.ReferralURL != "" && !httpsOK(p.ReferralURL):
		return invalid("providers.referralUrl")
	case len(p.Plans) > MaxPlans:
		return invalid("providers.plans")
	}
	for _, b := range p.Badges {
		if !slugOK(b) {
			return invalid("providers.badges")
		}
	}
	if p.Logo != nil {
		if err := p.Logo.validate("providers.logo"); err != nil {
			return err
		}
	}
	if err := texts(p.Texts, "providers.texts", func(t ProviderText) bool {
		return shownOK(t.Name, 80, false) && textOK(t.Description, 500, true) &&
			shownOK(t.PromoTitle, 120, false) && shownOK(t.PromoText, 500, true)
	}); err != nil {
		return err
	}
	en := p.Texts["en"]
	for _, t := range p.Texts {
		switch {
		case t.Name != "" && en.Name == "":
			return invalid("providers.texts.en.name")
		case t.PromoTitle != "" && en.PromoTitle == "":
			return invalid("providers.texts.en.promoTitle")
		case t.PromoText != "" && en.PromoText == "":
			return invalid("providers.texts.en.promoText")
		}
	}
	ids := map[string]bool{}
	for _, pl := range p.Plans {
		if !slugOK(pl.ID) || ids[pl.ID] {
			return invalid("providers.plans.id")
		}
		ids[pl.ID] = true
		if err := pl.validate(); err != nil {
			return err
		}
	}
	return nil
}

func (pl Plan) validate() error {
	switch {
	case pl.CPU < 1 || pl.CPU > 1024:
		return invalid("providers.plans.cpu")
	case pl.RAMMB < 1 || pl.RAMMB > 1<<24:
		return invalid("providers.plans.ramMb")
	case pl.DiskGB < 1 || pl.DiskGB > 1<<20:
		return invalid("providers.plans.diskGb")
	case pl.DiskKind != "ssd" && pl.DiskKind != "nvme" && pl.DiskKind != "hdd":
		return invalid("providers.plans.diskKind")
	case pl.TrafficTB < 0 || pl.TrafficTB > 1<<16:
		return invalid("providers.plans.trafficTb")
	case !textOK(pl.Location, maxShort, false):
		return invalid("providers.plans.location")
	case pl.PriceMinor < 0:
		return invalid("providers.plans.priceMinor")
	case !currencyOK(pl.Currency):
		return invalid("providers.plans.currency")
	case pl.Period != "hour" && pl.Period != "month" && pl.Period != "year":
		return invalid("providers.plans.period")
	case len(pl.Badges) > MaxBadges:
		return invalid("providers.plans.badges")
	}
	for _, b := range pl.Badges {
		if !slugOK(b) {
			return invalid("providers.plans.badges")
		}
	}
	if pl.Texts == nil {
		return nil
	}
	return texts(pl.Texts, "providers.plans.texts", func(t PlanText) bool { return t.Name != "" && shownOK(t.Name, 80, false) })
}

func (s Support) validate() error {
	if s.SiteURL != "" && !httpsOK(s.SiteURL) {
		return invalid("support.siteUrl")
	}
	if len(s.Regions) > MaxRegions {
		return invalid("support.regions")
	}
	seen := map[string]bool{}
	for _, r := range s.Regions {
		if r.Region != AnyRegion && !slugOK(r.Region) {
			return invalid("support.regions.region")
		}
		if !currencyOK(r.Currency) {
			return invalid("support.regions.currency")
		}
		key := r.Region + "/" + r.Currency
		if seen[key] {
			return invalid("support.regions")
		}
		seen[key] = true
		if !amountsOK(r.OneTime) || !amountsOK(r.Monthly) {
			return invalid("support.regions.amounts")
		}
	}
	return nil
}

func amountsOK(a []int64) bool {
	if len(a) > MaxAmounts {
		return false
	}
	for i, v := range a {
		if v < 1 || (i > 0 && v <= a[i-1]) {
			return false
		}
	}
	return true
}

func (f Flag) validate() error {
	if !slugOK(f.Key) {
		return invalid("flags.key")
	}
	if f.Rollout < 0 || f.Rollout > 100 {
		return invalid("flags.rollout")
	}
	if len(f.Cohorts) > MaxCohorts {
		return invalid("flags.cohorts")
	}
	for _, c := range f.Cohorts {
		if c.From < 0 || c.To > CohortBuckets-1 || c.From > c.To {
			return invalid("flags.cohorts")
		}
	}
	return nil
}

func (b Banner) validate() error {
	switch {
	case !severityOK(b.Severity):
		return invalid("banner.severity")
	case b.URL != "" && !httpsOK(b.URL):
		return invalid("banner.url")
	case !optionalTimeOK(b.Until):
		return invalid("banner.until")
	}
	return texts(b.Texts, "banner.texts", func(t BannerText) bool { return t.Text != "" && textOK(t.Text, 280, false) })
}
