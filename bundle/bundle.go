package bundle

import (
	"slices"
	"time"

	"github.com/popcan-app/contracts/internal/check"
)

const (
	FormatVersion = 1

	MaxEnvelope   = 4 << 20
	MaxCatalog    = 1000
	MaxNews       = 200
	MaxProviders  = 100
	MaxPlans      = 50
	MaxLocales    = 32
	MaxVariants   = 8
	MaxBadges     = 8
	MaxRegions    = 300
	MaxAmounts    = 8
	MaxAssetBytes = 32 << 20
	MinContrast   = 3.0

	PathBundle = "/v2/bundle"
)

func PathState(id string) string { return "/v2/ids/" + id + "/state" }

func PathRedirect(provider, plan string) (string, bool) {
	if !check.Slug(provider) || !check.Slug(plan) {
		return "", false
	}
	return "/r/" + provider + "/" + plan, true
}

type Bundle struct {
	V         int           `json:"v"`
	Version   int64         `json:"version"`
	IssuedAt  time.Time     `json:"issuedAt"`
	Catalog   []Achievement `json:"catalog"`
	News      []News        `json:"news"`
	Providers []Provider    `json:"providers"`
	Support   Support       `json:"support"`
	Banner    *Banner       `json:"banner,omitempty"`
	Models    *Models       `json:"models,omitempty"`
	Advice    []Advice      `json:"advice,omitempty"`
	Help      *Help         `json:"help,omitempty"`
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

func (t Text) ok() bool {
	return t.Title != "" && check.Text(t.Title, 80, false) && check.Text(t.Description, 80, false)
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
	Texts     map[string]NewsText `json:"texts"`
	Image     *Asset              `json:"image,omitempty"`
}

type NewsText struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

func (t NewsText) ok() bool {
	return t.Title != "" && check.Text(t.Title, 120, false) && check.Text(t.Body, 4000, true)
}

const (
	SeverityInfo     = "info"
	SeverityWarning  = "warning"
	SeverityCritical = "critical"
)

func Severities() []string { return []string{SeverityInfo, SeverityWarning, SeverityCritical} }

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

func (t ProviderText) ok() bool {
	return check.Shown(t.Name, 80, false) && check.Text(t.Description, 500, true) &&
		check.Shown(t.PromoTitle, 120, false) && check.Shown(t.PromoText, 500, true)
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

const (
	DiskSSD  = "ssd"
	DiskNVMe = "nvme"
	DiskHDD  = "hdd"

	PeriodHour  = "hour"
	PeriodMonth = "month"
	PeriodYear  = "year"
)

func DiskKinds() []string { return []string{DiskSSD, DiskNVMe, DiskHDD} }

func Periods() []string { return []string{PeriodHour, PeriodMonth, PeriodYear} }

type PlanText struct {
	Name string `json:"name"`
}

func (t PlanText) ok() bool { return t.Name != "" && check.Shown(t.Name, 80, false) }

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

type Banner struct {
	Severity string                `json:"severity"`
	Texts    map[string]BannerText `json:"texts"`
	URL      string                `json:"url,omitempty"`
	Until    time.Time             `json:"until,omitzero"`
}

type BannerText struct {
	Text string `json:"text"`
}

func (t BannerText) ok() bool { return t.Text != "" && check.Text(t.Text, 280, false) }

func (Bundle) Kind() Kind { return KindBundle }

func (b Bundle) Validate() error { return b.validate(false) }

func (b Bundle) validate(read bool) error {
	switch {
	case b.V != FormatVersion:
		return invalid("v")
	case b.Version < 1:
		return invalid("version")
	case !check.Time(b.IssuedAt):
		return invalid("issuedAt")
	case len(b.Catalog) > MaxCatalog:
		return invalid("catalog")
	case len(b.News) > MaxNews:
		return invalid("news")
	case len(b.Providers) > MaxProviders:
		return invalid("providers")
	}
	seen := map[string]bool{}
	for _, a := range b.Catalog {
		if err := a.validate(read); err != nil {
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
		if err := p.validate(read); err != nil {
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
	if b.Banner != nil {
		if err := b.Banner.validate(); err != nil {
			return err
		}
	}
	if b.Models != nil {
		if err := b.Models.Validate(); err != nil {
			return err
		}
	}
	if err := b.validateAdvice(); err != nil {
		return err
	}
	if b.Help != nil {
		return b.Help.validate(read)
	}
	return nil
}

func (a Asset) validate(field string) error {
	if len(a.SHA256) != 64 || a.Size < 1 || a.Size > MaxAssetBytes || !check.HTTPS(a.URL) {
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

func (a Achievement) validate(read bool) error {
	unknownRule := read && a.Rule.Kind == ""
	switch {
	case !check.Slug(a.Slug):
		return invalid("catalog.slug")
	case a.Version < 1:
		return invalid("catalog.version")
	case !check.Slug(a.Category):
		return invalid("catalog.category")
	case a.Series != "" && !check.Slug(a.Series):
		return invalid("catalog.series")
	case a.Tier < 0 || a.Tier > 10:
		return invalid("catalog.tier")
	case !unknownRule && !slices.Contains(RuleKinds(), a.Rule.Kind):
		return invalid("catalog.rule.kind")
	case a.Rule.Metric != "" && !check.Slug(a.Rule.Metric), !unknownRule && a.Rule.Kind != RuleEvent && a.Rule.Metric == "":
		return invalid("catalog.rule.metric")
	case a.Rule.Target < 0:
		return invalid("catalog.rule.target")
	case a.Rule.Unit != "" && !check.Slug(a.Rule.Unit):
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
	if err := texts(a.Texts, "catalog.texts", Text.ok); err != nil {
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
		if !check.Slug(v.Name) || names[v.Name] {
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

func severityOK(s string) bool { return slices.Contains(Severities(), s) }

func (n News) validate() error {
	switch {
	case !check.Slug(n.ID):
		return invalid("news.id")
	case !severityOK(n.Severity):
		return invalid("news.severity")
	case !check.Time(n.PublishAt):
		return invalid("news.publishAt")
	case !optionalTimeOK(n.ExpiresAt) || (!n.ExpiresAt.IsZero() && !n.ExpiresAt.After(n.PublishAt)):
		return invalid("news.expiresAt")
	case n.Tag != "" && !slices.Contains(NewsTags(), n.Tag):
		return invalid("news.tag")
	}
	if n.Image != nil {
		if err := n.Image.validate("news.image"); err != nil {
			return err
		}
	}
	return texts(n.Texts, "news.texts", NewsText.ok)
}

func (p Provider) validate(read bool) error {
	switch {
	case !check.Slug(p.Slug):
		return invalid("providers.slug")
	case !check.Slug(p.Region):
		return invalid("providers.region")
	case len(p.Badges) > MaxBadges:
		return invalid("providers.badges")
	case !check.Printable(p.PromoCode, maxShort):
		return invalid("providers.promoCode")
	case p.ReferralURL != "" && !check.HTTPS(p.ReferralURL):
		return invalid("providers.referralUrl")
	case len(p.Plans) > MaxPlans:
		return invalid("providers.plans")
	}
	for _, b := range p.Badges {
		if !check.Slug(b) {
			return invalid("providers.badges")
		}
	}
	if p.Logo != nil {
		if err := p.Logo.validate("providers.logo"); err != nil {
			return err
		}
	}
	if err := texts(p.Texts, "providers.texts", ProviderText.ok); err != nil {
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
		if !check.Slug(pl.ID) || ids[pl.ID] {
			return invalid("providers.plans.id")
		}
		ids[pl.ID] = true
		if err := pl.validate(read); err != nil {
			return err
		}
	}
	return nil
}

func (pl Plan) validate(read bool) error {
	switch {
	case pl.CPU < 1 || pl.CPU > 1024:
		return invalid("providers.plans.cpu")
	case pl.RAMMB < 1 || pl.RAMMB > 1<<24:
		return invalid("providers.plans.ramMb")
	case pl.DiskGB < 1 || pl.DiskGB > 1<<20:
		return invalid("providers.plans.diskGb")
	case !slices.Contains(DiskKinds(), pl.DiskKind) && (!read || pl.DiskKind != ""):
		return invalid("providers.plans.diskKind")
	case pl.TrafficTB < 0 || pl.TrafficTB > 1<<16:
		return invalid("providers.plans.trafficTb")
	case !check.Text(pl.Location, maxShort, false):
		return invalid("providers.plans.location")
	case pl.PriceMinor < 0:
		return invalid("providers.plans.priceMinor")
	case !currencyOK(pl.Currency):
		return invalid("providers.plans.currency")
	case !slices.Contains(Periods(), pl.Period) && (!read || pl.Period != ""):
		return invalid("providers.plans.period")
	case len(pl.Badges) > MaxBadges:
		return invalid("providers.plans.badges")
	}
	for _, b := range pl.Badges {
		if !check.Slug(b) {
			return invalid("providers.plans.badges")
		}
	}
	if pl.Texts == nil {
		return nil
	}
	return texts(pl.Texts, "providers.plans.texts", PlanText.ok)
}

func (s Support) validate() error {
	if s.SiteURL != "" && !check.HTTPS(s.SiteURL) {
		return invalid("support.siteUrl")
	}
	if len(s.Regions) > MaxRegions {
		return invalid("support.regions")
	}
	seen := map[string]bool{}
	for _, r := range s.Regions {
		if r.Region != AnyRegion && !check.Slug(r.Region) {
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

func (b Banner) validate() error {
	switch {
	case !severityOK(b.Severity):
		return invalid("banner.severity")
	case b.URL != "" && !check.HTTPS(b.URL):
		return invalid("banner.url")
	case !optionalTimeOK(b.Until):
		return invalid("banner.until")
	}
	return texts(b.Texts, "banner.texts", BannerText.ok)
}
