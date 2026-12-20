package phone

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
)

const (
	Version = 1
	// MaxSnapshot bounds a whole render answer.
	MaxSnapshot = 1 << 20
	// MaxTree bounds the widget tree inside it.
	MaxTree = 512 << 10
	// MaxLinks is how many links one snapshot carries.
	MaxLinks = 64
	// MaxTaps is how many pressable places one snapshot names.
	MaxTaps = 256
	// MinTTL and MaxTTL bound how many seconds a phone keeps a snapshot before it asks again.
	MinTTL = 60
	MaxTTL = 24 * 60 * 60
	// MaxParams is how many params a link to a page carries.
	MaxParams = 8
	// MaxPath bounds a link's path with its query.
	MaxPath = 1024

	PlatformAndroid = "android"
	PlatformIOS     = "ios"

	KindPage  = "page"
	KindRoute = "route"

	PagesPrefix = "/pages/"
)

var (
	ErrTooLarge  = errors.New("phone: snapshot too large")
	ErrMalformed = errors.New("phone: malformed snapshot")
	ErrVersion   = errors.New("phone: unknown snapshot version")
	ErrPath      = errors.New("phone: invalid link path")

	revRe    = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	widgetRe = regexp.MustCompile(`^[a-z0-9-]{1,48}$`)
	actionRe = regexp.MustCompile(`^[a-z0-9]{1,64}$`)
	placeRe  = regexp.MustCompile(`^[\x21-\x7E]{1,256}$`)
	slugRe   = regexp.MustCompile(`^[a-z](?:[a-z0-9-]{0,62}[a-z0-9])?$`)
	pageRe   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$`)
	keyRe    = regexp.MustCompile(`^[a-z][A-Za-z0-9_]{0,31}$`)
	valueRe  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

// Routes are the pages of the panel a widget may open, besides the pages of modules.
var Routes = []string{"/achievements", "/backups", "/calendar", "/contacts", "/inbox", "/settings", "/stash", "/support", "/wallet"}

func Platforms() []string { return []string{PlatformAndroid, PlatformIOS} }

func Sizes() []string { return []string{"s", "m", "l"} }

// Frame is the box a home-screen widget of one size has on one platform, in points, as the label kit draws it.
type Frame struct {
	W     int  `json:"w"`
	H     int  `json:"h"`
	Tap   int  `json:"tap"`
	Pill  int  `json:"pill"`
	Paged bool `json:"paged"`
}

var frames = map[string]map[string]Frame{
	PlatformIOS: {
		"s": {W: 158, H: 158, Tap: 44, Pill: 36, Paged: true},
		"m": {W: 338, H: 158, Tap: 44, Pill: 36, Paged: true},
		"l": {W: 338, H: 354, Tap: 44, Pill: 36, Paged: true},
	},
	PlatformAndroid: {
		"s": {W: 172, H: 234, Tap: 48, Pill: 40},
		"m": {W: 360, H: 234, Tap: 48, Pill: 40},
		"l": {W: 360, H: 359, Tap: 48, Pill: 40},
	},
}

// FrameOf is the frame of a size on a platform.
func FrameOf(platform, size string) (Frame, bool) {
	f, ok := frames[platform][size]
	return f, ok
}

// Link is a press on the widget that opens a page: the phone opens path under the server's own origin, never another.
type Link struct {
	ActionID string `json:"actionId"`
	Kind     string `json:"kind"`
	Path     string `json:"path"`
}

// Snapshot is what GET /api/v1/widgets/{id}/render answers.
type Snapshot struct {
	V   int    `json:"v"`
	ID  string `json:"id"`
	Rev string `json:"rev"`
	// Version is the widget's updatedAt, which a press sends back as its version.
	Version  int64  `json:"version"`
	TTL      int    `json:"ttl"`
	Platform string `json:"platform"`
	Size     string `json:"size"`
	Frame    Frame  `json:"frame"`
	// Tree is the widget in the label kit's widget schema version 1, as the panel draws it.
	Tree json.RawMessage `json:"tree"`
	// Taps names the action id of everything that can be pressed, by its place in the tree.
	Taps  map[string]string `json:"taps,omitempty"`
	Links []Link            `json:"links"`
}

// Decode reads a snapshot. Fields it does not know are skipped, so the server may add optional ones without a new v.
func Decode(raw []byte) (Snapshot, error) {
	if len(raw) > MaxSnapshot {
		return Snapshot{}, ErrTooLarge
	}
	var s Snapshot
	if !decodeOne(raw, &s) {
		return Snapshot{}, ErrMalformed
	}
	if err := s.Validate(); err != nil {
		return Snapshot{}, err
	}
	return s, nil
}

// Validate checks a snapshot as Decode does, for the side that writes it.
func (s Snapshot) Validate() error {
	if s.V != Version {
		return ErrVersion
	}
	f, ok := FrameOf(s.Platform, s.Size)
	switch {
	case !ok || f != s.Frame:
		return ErrMalformed
	case !widgetRe.MatchString(s.ID) || !revRe.MatchString(s.Rev):
		return ErrMalformed
	case s.TTL < MinTTL || s.TTL > MaxTTL || s.Version < 0:
		return ErrMalformed
	case len(s.Taps) > MaxTaps || len(s.Links) > MaxLinks:
		return ErrMalformed
	}
	if err := checkTree(s.Tree); err != nil {
		return err
	}
	for place, id := range s.Taps {
		if !placeRe.MatchString(place) || !actionRe.MatchString(id) {
			return ErrMalformed
		}
	}
	seen := make(map[string]bool, len(s.Links))
	for _, l := range s.Links {
		if !actionRe.MatchString(l.ActionID) || seen[l.ActionID] {
			return ErrMalformed
		}
		seen[l.ActionID] = true
		t, err := ParsePath(l.Path)
		if err != nil || t.Kind != l.Kind {
			return ErrMalformed
		}
	}
	return nil
}

func decodeOne(raw []byte, v any) bool {
	d := json.NewDecoder(bytes.NewReader(raw))
	if d.Decode(v) != nil {
		return false
	}
	var rest json.RawMessage
	return d.Decode(&rest) == io.EOF
}

func checkTree(raw json.RawMessage) error {
	if len(raw) == 0 || len(raw) > MaxTree {
		return ErrMalformed
	}
	var head struct {
		Version *int `json:"version"`
	}
	if raw[0] != '{' || json.Unmarshal(raw, &head) != nil || head.Version == nil || *head.Version != 1 {
		return ErrMalformed
	}
	return nil
}

// Target is where a link's path leads.
type Target struct {
	Kind   string
	Path   string
	Module string
	Page   string
	Params map[string]string
}

// ParsePath reads the path of a link, or of an App Link or Universal Link the phone was opened with: one of Routes, or
// /pages/<module>/<page> with at most 8 params as a query, keys sorted and each once. Anything else, including a
// scheme, a host or a fragment, is refused.
func ParsePath(p string) (Target, error) {
	if len(p) > MaxPath || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") {
		return Target{}, ErrPath
	}
	if slices.Contains(Routes, p) {
		return Target{Kind: KindRoute, Path: p}, nil
	}
	rest, ok := strings.CutPrefix(p, PagesPrefix)
	if !ok {
		return Target{}, ErrPath
	}
	where, query, asks := strings.Cut(rest, "?")
	module, page, ok := strings.Cut(where, "/")
	if !ok || !slugRe.MatchString(module) || module == "types" || !pageRe.MatchString(page) {
		return Target{}, ErrPath
	}
	t := Target{Kind: KindPage, Path: PagesPrefix + module + "/" + page, Module: module, Page: page}
	if !asks {
		return t, nil
	}
	parts := strings.Split(query, "&")
	if query == "" || len(parts) > MaxParams {
		return Target{}, ErrPath
	}
	t.Params = make(map[string]string, len(parts))
	last := ""
	for _, kv := range parts {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || !keyRe.MatchString(k) || !valueRe.MatchString(v) || k <= last {
			return Target{}, ErrPath
		}
		t.Params[k], last = v, k
	}
	return t, nil
}

// Resolved is what GET /api/v1/open/resolve answers: the panel's path without the params, and the params apart.
type Resolved struct {
	Kind   string            `json:"kind"`
	Path   string            `json:"path"`
	Params map[string]string `json:"params,omitempty"`
}

// DecodeResolved reads a resolve answer and checks it as ParsePath does.
func DecodeResolved(raw []byte) (Resolved, error) {
	if len(raw) > MaxPath*4 {
		return Resolved{}, ErrTooLarge
	}
	var r Resolved
	if !decodeOne(raw, &r) {
		return Resolved{}, ErrMalformed
	}
	if err := r.Validate(); err != nil {
		return Resolved{}, err
	}
	return r, nil
}

// Validate checks that the path and params together are a link ParsePath takes.
func (r Resolved) Validate() error {
	if len(r.Params) > MaxParams {
		return ErrMalformed
	}
	full := r.Path
	if len(r.Params) > 0 {
		keys := make([]string, 0, len(r.Params))
		for k := range r.Params {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = k + "=" + r.Params[k]
		}
		full += "?" + strings.Join(parts, "&")
	}
	t, err := ParsePath(full)
	if err != nil || t.Kind != r.Kind || t.Path != r.Path {
		return ErrMalformed
	}
	return nil
}
