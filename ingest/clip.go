package ingest

import "slices"

func Clip(d *Day) []string {
	devices := min(max(d.Gauges[KeyDevicesCount], 0), MaxDevices)
	limit := func(k Key) int64 {
		l := k.Limit(devices)
		switch k.Name {
		case KeyDevicesShade:
			l = min(l, devices)
		case KeyLandscapeMinute:
			if screen, ok := d.Counters[KeyScreenMinutes]; ok {
				l = min(l, max(screen, 0))
			}
		}
		return l
	}
	var clipped []string
	clip := func(values map[string]int64) {
		for name, v := range values {
			k, ok := Lookup(name)
			if !ok {
				continue
			}
			l := limit(k)
			switch {
			case v > l:
				values[name] = l
				clipped = append(clipped, name)
			case v < 0:
				values[name] = 0
				clipped = append(clipped, name)
			}
		}
	}
	clip(d.Gauges)
	clip(d.Counters)
	slices.Sort(clipped)
	return clipped
}
