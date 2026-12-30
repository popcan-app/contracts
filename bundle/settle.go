package bundle

import (
	"slices"

	"github.com/popcan-app/contracts/internal/check"
)

func settle(v *string, known []string, neutral, field string) error {
	if !check.Settle(v, known, neutral) {
		return invalid(field)
	}
	return nil
}

func settleOptional(v *string, known []string, field string) error {
	if *v == "" {
		return nil
	}
	return settle(v, known, "", field)
}

func settleTexts[T any](m map[string]T, field string, ok func(T) bool) error {
	if len(m) == 0 || len(m) > MaxLocales {
		return invalid(field)
	}
	if _, has := m["en"]; !has {
		return invalid(field + ".en")
	}
	for locale, t := range m {
		if len(locale) > maxLocaleKey || !ok(t) {
			return invalid(field)
		}
		if !localeOK(locale) {
			delete(m, locale)
		}
	}
	return nil
}

func (b *Bundle) settle() error {
	if b.V != FormatVersion {
		return invalid("v")
	}
	for i := range b.Catalog {
		a := &b.Catalog[i]
		if err := settle(&a.Rule.Kind, RuleKinds(), "", "catalog.rule.kind"); err != nil {
			return err
		}
		if err := settleTexts(a.Texts, "catalog.texts", Text.ok); err != nil {
			return err
		}
		if hexColorOK(a.Colors.Tab) {
			continue
		}
		if err := settle(&a.Colors.Tab, []string{TabMetal}, TabMetal, "catalog.colors.tab"); err != nil {
			return err
		}
	}
	for i := range b.News {
		n := &b.News[i]
		if err := settle(&n.Severity, Severities(), SeverityInfo, "news.severity"); err != nil {
			return err
		}
		if err := settleOptional(&n.Tag, NewsTags(), "news.tag"); err != nil {
			return err
		}
		if err := settleTexts(n.Texts, "news.texts", NewsText.ok); err != nil {
			return err
		}
	}
	for i := range b.Providers {
		if err := settleTexts(b.Providers[i].Texts, "providers.texts", ProviderText.ok); err != nil {
			return err
		}
		for j := range b.Providers[i].Plans {
			pl := &b.Providers[i].Plans[j]
			if err := settle(&pl.DiskKind, DiskKinds(), "", "providers.plans.diskKind"); err != nil {
				return err
			}
			if err := settle(&pl.Period, Periods(), "", "providers.plans.period"); err != nil {
				return err
			}
			if pl.Texts == nil {
				continue
			}
			if err := settleTexts(pl.Texts, "providers.plans.texts", PlanText.ok); err != nil {
				return err
			}
		}
	}
	if b.Banner != nil {
		if err := settle(&b.Banner.Severity, Severities(), SeverityInfo, "banner.severity"); err != nil {
			return err
		}
		if err := settleTexts(b.Banner.Texts, "banner.texts", BannerText.ok); err != nil {
			return err
		}
	}
	if b.Models != nil {
		if err := b.Models.Settle(); err != nil {
			return err
		}
	}
	if err := b.settleAdvice(); err != nil {
		return err
	}
	if b.Help != nil {
		if err := b.Help.settle(); err != nil {
			return err
		}
	}
	if err := b.validate(true); err != nil {
		return err
	}
	for i := range b.Providers {
		p := &b.Providers[i]
		p.Plans = slices.DeleteFunc(p.Plans, func(pl Plan) bool { return pl.Period == "" })
	}
	return nil
}

func (s *State) settle() error {
	if s.V != FormatVersion {
		return invalid("v")
	}
	for i := range s.Unlocks {
		if err := settle(&s.Unlocks[i].Source, Sources(), "", "unlocks"); err != nil {
			return err
		}
	}
	if err := settleOptional(&s.Support.Subscription, Subscriptions(), "support.subscription"); err != nil {
		return err
	}
	return s.validate(true)
}
