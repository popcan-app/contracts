package ingest

import "slices"

func Clip(d *Day) []string {
	keys := newIndex()
	var clipped []string
	bring := func(values map[string]int64, name string, limit int64, keepZero bool) {
		v, ok := values[name]
		if !ok || (v >= 0 && v <= limit) {
			return
		}
		v = max(min(v, limit), 0)
		if v == 0 && !keepZero {
			delete(values, name)
		} else {
			values[name] = v
		}
		clipped = append(clipped, name)
	}
	for name := range d.Gauges {
		if k, ok := keys.gauge(name); ok {
			bring(d.Gauges, name, k.Max, true)
		}
	}
	for name := range d.Counters {
		if k, ok := keys.counter(name); ok {
			bring(d.Counters, name, k.Max, false)
		}
	}
	for _, r := range Relations() {
		bring(d.Counters, r.Part, d.Counters[r.Whole], false)
	}
	for model := range d.Models {
		bring(d.Models, model, MaxTokens, false)
	}
	slices.Sort(clipped)
	return slices.Compact(clipped)
}
