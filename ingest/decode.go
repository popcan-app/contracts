package ingest

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"slices"
	"strings"
)

func Inflate(body []byte, contentEncoding string) ([]byte, error) {
	switch strings.ToLower(strings.TrimSpace(contentEncoding)) {
	case "", "identity":
		if len(body) > MaxBody {
			return nil, ErrTooLarge
		}
		return body, nil
	case "gzip":
	default:
		return nil, ErrEncoding
	}
	if len(body) > MaxCompressed {
		return nil, ErrTooLarge
	}
	zr, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return nil, ErrEncoding
	}
	zr.Multistream(false)
	out, err := io.ReadAll(io.LimitReader(zr, MaxBody+1))
	if err != nil {
		return nil, ErrEncoding
	}
	if len(out) > MaxBody {
		return nil, ErrTooLarge
	}
	return out, nil
}

func Decode(body []byte) (Batch, []string, error) {
	if len(body) > MaxBody {
		return Batch{}, nil, ErrTooLarge
	}
	var b Batch
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&b); err != nil {
		return Batch{}, nil, shape("json")
	}
	if _, err := dec.Token(); err != io.EOF {
		return Batch{}, nil, shape("json")
	}
	dropped := dropUnknown(&b)
	if err := b.Validate(); err != nil {
		return Batch{}, nil, err
	}
	return b, dropped, nil
}

func dropUnknown(b *Batch) []string {
	var dropped []string
	for i := range b.Days {
		d := &b.Days[i]
		for k := range d.Counters {
			if !KnownCounter(k) {
				dropped = append(dropped, k)
				delete(d.Counters, k)
			}
		}
		for k := range d.Gauges {
			if !KnownGauge(k) {
				dropped = append(dropped, k)
				delete(d.Gauges, k)
			}
		}
		if len(d.Counters) == 0 {
			d.Counters = nil
		}
		if len(d.Gauges) == 0 {
			d.Gauges = nil
		}
	}
	slices.Sort(dropped)
	dropped = slices.Compact(dropped)
	if len(dropped) > maxDropped {
		dropped = dropped[:maxDropped]
	}
	return dropped
}

const maxDropped = 64
