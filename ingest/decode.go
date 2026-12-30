package ingest

import (
	"bytes"
	"compress/gzip"
	jsonv2 "encoding/json/v2"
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
	if err := jsonv2.Unmarshal(body, &b, jsonv2.RejectUnknownMembers(true)); err != nil {
		return Batch{}, nil, shape("json")
	}
	keys := newIndex()
	dropped := dropUnknown(&b, keys)
	if err := b.validate(keys); err != nil {
		return Batch{}, nil, err
	}
	return b, dropped, nil
}

func dropUnknown(b *Batch, keys index) []string {
	var dropped []string
	drop := func(values map[string]int64, known func(string) (Key, bool)) map[string]int64 {
		for name := range values {
			if _, ok := known(name); !ok {
				dropped = append(dropped, name)
				delete(values, name)
			}
		}
		if len(values) == 0 {
			return nil
		}
		return values
	}
	for i := range b.Days {
		d := &b.Days[i]
		d.Counters = drop(d.Counters, keys.counter)
		d.Gauges = drop(d.Gauges, keys.gauge)
	}
	slices.Sort(dropped)
	dropped = slices.Compact(dropped)
	return dropped[:min(len(dropped), maxDropped)]
}

const maxDropped = 64
