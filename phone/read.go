package phone

import (
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"

	"github.com/popcan-app/contracts/internal/reader"
)

type wire struct {
	V        jsontext.Value `json:"v"`
	ID       jsontext.Value `json:"id"`
	Rev      jsontext.Value `json:"rev"`
	Version  jsontext.Value `json:"version"`
	TTL      jsontext.Value `json:"ttl"`
	Platform jsontext.Value `json:"platform"`
	Size     jsontext.Value `json:"size"`
	Tree     jsontext.Value `json:"tree"`
	Taps     jsontext.Value `json:"taps"`
	Links    jsontext.Value `json:"links"`
}

// Decode reads a snapshot as a phone does, which is often older than the server. Fields it does not know are skipped,
// and a value it cannot use is left out with the presses that rest on it; README.md has the rule of every field. What it
// returns can therefore fail Validate.
func Decode(raw []byte) (Snapshot, error) {
	if len(raw) > MaxSnapshot {
		return Snapshot{}, ErrTooLarge
	}
	var w wire
	if jsonv2.Unmarshal(raw, &w) != nil {
		return Snapshot{}, ErrMalformed
	}
	if v, ok := read[int](w.V); !ok || v != Version {
		return Snapshot{}, ErrVersion
	}
	id, _ := read[string](w.ID)
	if !widgetRe.MatchString(id) {
		return Snapshot{}, ErrMalformed
	}
	if err := checkTree(w.Tree); err != nil {
		return Snapshot{}, err
	}
	s := Snapshot{V: Version, ID: id, TTL: MinTTL, Tree: w.Tree}
	if rev, _ := read[string](w.Rev); revRe.MatchString(rev) {
		s.Rev = rev
	}
	if ttl, ok := read[int](w.TTL); ok {
		s.TTL = min(max(ttl, MinTTL), MaxTTL)
	}
	if p, _ := read[string](w.Platform); frames[p] != nil {
		s.Platform = p
	}
	if size, _ := read[string](w.Size); frames[PlatformAndroid][size] != (Frame{}) {
		s.Size = size
	}
	s.Frame, _ = FrameOf(s.Platform, s.Size)
	version, dated := read[int64](w.Version)
	if dated = dated && version >= 0; dated {
		s.Version = version
	}
	if !s.readPresses(w, dated && s.Size != "") {
		return Snapshot{}, ErrMalformed
	}
	return s, nil
}

// readPresses fills Taps and Links, and reports false for more of them than a snapshot holds. Without served, a press
// could not tell the server what the owner looked at, so only those that open a page stay.
func (s *Snapshot) readPresses(w wire, served bool) bool {
	taps, _ := read[map[string]jsontext.Value](w.Taps)
	links, _ := read[[]jsontext.Value](w.Links)
	if len(taps) > MaxTaps || len(links) > MaxLinks {
		return false
	}
	named := make(map[string]int, len(links))
	good := make([]Link, 0, len(links))
	for _, raw := range links {
		var l struct {
			ActionID jsontext.Value `json:"actionId"`
			Kind     jsontext.Value `json:"kind"`
			Path     jsontext.Value `json:"path"`
		}
		if jsonv2.Unmarshal(raw, &l) != nil {
			continue
		}
		id, ok := read[string](l.ActionID)
		if !ok {
			continue
		}
		named[id]++
		kind, _ := read[string](l.Kind)
		path, _ := read[string](l.Path)
		if link := (Link{ActionID: id, Kind: kind, Path: path}); link.valid() {
			good = append(good, link)
		}
	}
	s.Links = make([]Link, 0, len(good))
	opens := make(map[string]bool, len(good))
	for _, l := range good {
		if named[l.ActionID] == 1 {
			s.Links = append(s.Links, l)
			opens[l.ActionID] = true
		}
	}
	var gone []string
	for place, raw := range taps {
		id, _ := read[string](raw)
		if !placeRe.MatchString(place) || !actionRe.MatchString(id) || !opens[id] && (named[id] > 0 || !served) {
			gone = append(gone, place)
			continue
		}
		if s.Taps == nil {
			s.Taps = make(map[string]string, len(taps))
		}
		s.Taps[place] = id
	}
	for _, place := range gone {
		s.dropAround(place)
	}
	if len(s.Taps) == 0 {
		s.Taps = nil
	}
	return true
}

// dropAround leaves out the places around one that was left out: they would take its press and do something else. The
// id of an item may hold any character, so nothing after # is a place around another.
func (s *Snapshot) dropAround(place string) {
	for i, c := range []byte(place) {
		if c == '.' || c == '#' {
			delete(s.Taps, place[:i])
		}
		if c == '#' {
			return
		}
	}
}

func read[T any](raw jsontext.Value) (T, bool) {
	var v T
	if len(raw) == 0 || raw.Kind() == 'n' || jsonv2.Unmarshal(raw, &v) != nil {
		var none T
		return none, false
	}
	return v, true
}

// Check is for the server, before a snapshot leaves: it refuses everything Decode would leave out, a missing field and
// one the contract does not have.
func Check(raw []byte) error {
	if len(raw) > MaxSnapshot {
		return ErrTooLarge
	}
	var s, known Snapshot
	var w wire
	if reader.Unmarshal(raw, &s) != nil || jsonv2.Unmarshal(raw, &known, jsonv2.RejectUnknownMembers(true)) != nil ||
		jsonv2.Unmarshal(raw, &w) != nil || len(w.Taps) > 0 && w.Taps.Kind() == 'n' {
		return ErrMalformed
	}
	return s.Validate()
}

// SameTree says whether both snapshots carry the same tree. One without a readable rev is never the same as another.
func (s Snapshot) SameTree(other Snapshot) bool { return s.Rev != "" && s.Rev == other.Rev }
