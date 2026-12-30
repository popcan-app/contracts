package bundle

import (
	"slices"
	"strings"
	"time"

	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/internal/check"
)

const (
	MaxStateEntries = 2000
	MaxInstances    = 1000
	MaxMonths       = 1200
	FullRarity      = 10000
)

type State struct {
	V         int           `json:"v"`
	ID        string        `json:"id"`
	Revision  int64         `json:"revision"`
	Bundle    int64         `json:"bundle"`
	IssuedAt  time.Time     `json:"issuedAt"`
	Unlocks   []Unlock      `json:"unlocks"`
	Progress  []Progress    `json:"progress"`
	Rarity    []Rarity      `json:"rarity"`
	Instances int           `json:"instances"`
	Support   SupportStatus `json:"support"`
	Waiting   bool          `json:"waiting,omitempty"`
}

type Unlock struct {
	Slug   string `json:"slug"`
	At     string `json:"at"`
	Source string `json:"source"`
}

const (
	SourceStats   = "stats"
	SourceSupport = "support"
	SourceMerge   = "merge"
	SourceRetro   = "retro"
	SourceManual  = "manual"
)

func Sources() []string {
	return []string{SourceStats, SourceSupport, SourceMerge, SourceRetro, SourceManual}
}

type Progress struct {
	Slug    string `json:"slug"`
	Current int64  `json:"current"`
	Target  int64  `json:"target"`
}

type Rarity struct {
	Slug        string `json:"slug"`
	BasisPoints int    `json:"basisPoints"`
	New         bool   `json:"new,omitempty"`
}

type SupportStatus struct {
	OneTimeAt    string `json:"oneTimeAt,omitempty"`
	Subscription string `json:"subscription,omitempty"`
	Months       int    `json:"months"`
}

const (
	SubscriptionActive   = "active"
	SubscriptionInactive = "inactive"
)

func Subscriptions() []string { return []string{SubscriptionActive, SubscriptionInactive} }

func (State) Kind() Kind { return KindState }

func (s State) Validate() error { return s.validate(false) }

func (s State) validate(read bool) error {
	canonical, err := id.Canonical(s.ID)
	switch {
	case s.V != FormatVersion:
		return invalid("v")
	case err != nil || canonical != s.ID:
		return invalid("id")
	case s.Revision < 1:
		return invalid("revision")
	case s.Bundle < 0:
		return invalid("bundle")
	case !check.Time(s.IssuedAt):
		return invalid("issuedAt")
	case len(s.Unlocks) > MaxStateEntries || !sortedBySlug(s.Unlocks, func(u Unlock) string { return u.Slug }):
		return invalid("unlocks")
	case len(s.Progress) > MaxStateEntries || !sortedBySlug(s.Progress, func(p Progress) string { return p.Slug }):
		return invalid("progress")
	case len(s.Rarity) > MaxStateEntries || !sortedBySlug(s.Rarity, func(r Rarity) string { return r.Slug }):
		return invalid("rarity")
	case s.Instances < 0 || s.Instances > MaxInstances:
		return invalid("instances")
	case s.Support.OneTimeAt != "" && !check.Date(s.Support.OneTimeAt):
		return invalid("support.oneTimeAt")
	case s.Support.Subscription != "" && !slices.Contains(Subscriptions(), s.Support.Subscription):
		return invalid("support.subscription")
	case s.Support.Months < 0 || s.Support.Months > MaxMonths:
		return invalid("support.months")
	}
	for _, u := range s.Unlocks {
		if !check.Date(u.At) || (!slices.Contains(Sources(), u.Source) && (!read || u.Source != "")) {
			return invalid("unlocks")
		}
	}
	for _, p := range s.Progress {
		if p.Current < 0 || p.Target < 0 {
			return invalid("progress")
		}
	}
	for _, r := range s.Rarity {
		if r.BasisPoints < 0 || r.BasisPoints > FullRarity {
			return invalid("rarity")
		}
	}
	return nil
}

func sortedBySlug[T any](items []T, slug func(T) string) bool {
	for i, it := range items {
		if !check.Slug(slug(it)) {
			return false
		}
		if i > 0 && strings.Compare(slug(items[i-1]), slug(it)) >= 0 {
			return false
		}
	}
	return true
}
