package speech

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"slices"
	"testing"
)

const ms = Rate / 1000

func TestTheCutsKeepTheRule(t *testing.T) {
	kinds, names := map[string]bool{}, map[string]bool{}
	longest, dropped, open := 0, 0, 0
	for _, c := range parse[CutFile](t, Cuts()).Cuts {
		if names[c.Name] {
			t.Errorf("%s comes twice", c.Name)
		}
		names[c.Name] = true
		h, total := sha256.New(), 0
		for _, p := range c.Sound {
			kinds[p.Kind] = true
			pcm := p.PCM()
			if !p.valid() || len(pcm) != p.Samples {
				t.Fatalf("%s: %+v", c.Name, p)
			}
			total += len(pcm)
			if err := binary.Write(h, binary.LittleEndian, pcm); err != nil {
				t.Fatal(err)
			}
		}
		if got := hex.EncodeToString(h.Sum(nil)); got != c.SHA256 {
			t.Errorf("%s: the sound is %s", c.Name, got)
		}
		limit, end := MaxPhrase, 0
		if c.MaxMs > 0 {
			limit = min(limit, c.MaxMs*ms)
		}
		for _, p := range c.Phrases {
			n := p.To - p.From
			if p.From < end || p.Told-p.From < 60*ms || p.Told-p.From > 300*ms || p.To <= p.Told || p.To > total || n%FrameSamples != 0 || n > limit {
				t.Errorf("%s: %+v", c.Name, p)
			}
			if !p.Kept {
				dropped++
			}
			longest, end = max(longest, n), p.To
		}
		if c.Open != nil {
			open++
			if c.Open.From < end || c.Open.Told > total {
				t.Errorf("%s: %+v", c.Name, c.Open)
			}
		}
	}
	for _, k := range PartKinds() {
		if !kinds[k] {
			t.Errorf("no sound has a %s", k)
		}
	}
	if longest != MaxPhrase || dropped == 0 || open == 0 {
		t.Errorf("a case is missing: %d %d %d", longest, dropped, open)
	}
}

func TestPartsAreMadeInWholeNumbers(t *testing.T) {
	for _, c := range []struct {
		part Part
		want []int16
	}{
		{Part{Kind: "silence", Samples: 3}, []int16{0, 0, 0}},
		{Part{Kind: "noise", Samples: 3, Peak: 10, Seed: 1}, []int16{5, 0, -4}},
		{Part{Kind: "tone", Samples: 7, Peak: 10, Period: 6}, []int16{-10, -4, 3, 10, 3, -4, -10}},
		{Part{Kind: "voice", Samples: 8, Peak: 10, Soft: 2, Beat: 4, Period: 4}, []int16{-10, 0, 10, 0, -2, 0, 2, 0}},
		{Part{Kind: "square", Samples: 5, Peak: 9, Period: 4}, []int16{9, 9, -9, -9, 9}},
		{Part{Kind: "reset"}, nil},
		{Part{Kind: "tone", Samples: 5, Peak: 9}, nil},
		{Part{Kind: "voice", Samples: 5, Peak: 9, Period: 4}, nil},
		{Part{Kind: "noise", Samples: 5, Peak: 9}, nil},
		{Part{Kind: "silence", Samples: -1}, nil},
		{Part{Kind: "song", Samples: 5}, nil},
	} {
		if got := c.part.PCM(); !slices.Equal(got, c.want) {
			t.Errorf("%+v: %v", c.part, got)
		}
	}
}
