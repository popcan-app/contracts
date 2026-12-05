package dns

import (
	_ "embed"
	"net/netip"
	"strings"
	"sync"
)

type Range struct {
	Prefix netip.Prefix
	Global bool
	Source string
	Name   string
}

//go:embed ranges.txt
var rangesText string

var parsedRanges = sync.OnceValues(func() ([]Range, error) { return parseRanges(rangesText) })

func parseRanges(text string) ([]Range, error) {
	var out []Range
	seen := map[netip.Prefix]bool{}
	for line := range strings.Lines(text) {
		f := strings.SplitN(strings.TrimSuffix(line, "\n"), "\t", 4)
		if len(f) != 4 || f[3] == "" || (f[2] != "iana" && f[2] != "extra") || (f[1] != "yes" && f[1] != "no") {
			return nil, ErrMalformed
		}
		p, err := netip.ParsePrefix(f[0])
		if err != nil || p != p.Masked() || p.String() != f[0] || seen[p] {
			return nil, ErrMalformed
		}
		seen[p] = true
		out = append(out, Range{Prefix: p, Global: f[1] == "yes", Source: f[2], Name: f[3]})
	}
	return out, nil
}

func SpecialRanges() []Range {
	r, err := parsedRanges()
	if err != nil {
		return nil
	}
	return append([]Range(nil), r...)
}

func Special(a netip.Addr) (Range, bool) {
	ranges, err := parsedRanges()
	if err != nil {
		return Range{}, false
	}
	best, found := Range{}, false
	for _, r := range ranges {
		if r.Prefix.Contains(a) && (!found || r.Prefix.Bits() > best.Prefix.Bits()) {
			best, found = r, true
		}
	}
	return best, found
}

func Public(a netip.Addr) bool {
	if !a.IsValid() || a.Zone() != "" || a.Is4In6() {
		return false
	}
	if _, err := parsedRanges(); err != nil {
		return false
	}
	r, found := Special(a)
	return !found || r.Global
}

func CheckAddress(a netip.Addr, own []netip.Prefix) error {
	if !Public(a) {
		return ErrAddress
	}
	for _, p := range own {
		if p.Contains(a) {
			return ErrAddress
		}
	}
	return nil
}
