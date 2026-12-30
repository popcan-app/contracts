package speech

// CutFile is the document of Cuts.
type CutFile struct {
	Cuts []Cut `json:"cuts"`
}

// Cut is a made sound and the phrases in it. Positions count samples from the start of the sound.
type Cut struct {
	Name string `json:"name"`
	// EndMs is the pause that ends a phrase, MaxMs its longest length; 0 is that of MaxPhrase.
	EndMs int    `json:"endMs"`
	MaxMs int    `json:"maxMs,omitempty"`
	Sound []Part `json:"sound"`
	// SHA256 is the checksum of the whole sound as signed 16-bit little-endian samples.
	SHA256  string      `json:"sha256"`
	Phrases []CutPhrase `json:"phrases"`
	// Open is the phrase still being said when the sound stops.
	Open *CutOpen `json:"open,omitempty"`
}

// CutPhrase is a phrase from From up to To, not included. Its start was known after Told samples, its end after To. One
// that is not Kept was too short and is dropped.
type CutPhrase struct {
	Told int  `json:"told"`
	From int  `json:"from"`
	To   int  `json:"to"`
	Kept bool `json:"kept"`
}

type CutOpen struct {
	Told int `json:"told"`
	From int `json:"from"`
}

// Part is a piece of a made sound; README.md has the rule of every kind.
type Part struct {
	Kind    string `json:"kind"`
	Samples int    `json:"samples,omitempty"`
	Peak    int    `json:"peak,omitempty"`
	Soft    int    `json:"soft,omitempty"`
	Beat    int    `json:"beat,omitempty"`
	Period  int    `json:"period,omitempty"`
	Seed    uint32 `json:"seed,omitempty"`
}

func PartKinds() []string { return []string{"silence", "noise", "tone", "voice", "square", "reset"} }

const maxPart = 60 * Rate

func (p Part) valid() bool {
	if p.Samples < 0 || p.Samples > maxPart || p.Peak < 0 || p.Peak > 1<<15-1 || p.Soft < 0 || p.Soft > p.Peak {
		return false
	}
	switch p.Kind {
	case "silence", "reset":
		return true
	case "noise":
		return p.Seed != 0
	case "voice":
		return p.Period >= 2 && p.Period%2 == 0 && p.Beat > 0
	case "tone", "square":
		return p.Period >= 2 && p.Period%2 == 0
	}
	return false
}

// PCM makes the samples of a part. It is nil for a reset and for a part that makes no sense.
func (p Part) PCM() []int16 {
	if !p.valid() || p.Samples == 0 {
		return nil
	}
	out := make([]int16, p.Samples)
	half, x := p.Period/2, p.Seed
	for i := range out {
		switch p.Kind {
		case "noise":
			x ^= x << 13
			x ^= x >> 17
			x ^= x << 5
			out[i] = int16(int(x%uint32(2*p.Peak+1)) - p.Peak)
		case "square":
			out[i] = int16(p.Peak)
			if i%p.Period >= half {
				out[i] = int16(-p.Peak)
			}
		case "tone", "voice":
			peak, at := p.Peak, i%p.Period
			if p.Kind == "voice" && i/p.Beat%2 == 1 {
				peak = p.Soft
			}
			out[i] = int16(2*peak*min(at, p.Period-at)/half - peak)
		}
	}
	return out
}
