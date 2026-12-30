package speech

import (
	"encoding/json"
	"slices"

	"github.com/popcan-app/contracts/internal/reader"
)

// Offer is what the server leaves to a device, and the files for it.
type Offer struct {
	// Here says that the device and the server are one machine.
	Here bool `json:"here"`
	// Live says that the server sends the text of a phrase while it is being said.
	Live     bool      `json:"live"`
	Uses     Permits   `json:"uses"`
	Programs []Program `json:"programs"`
	Models   []Model   `json:"models"`
}

type Permits struct {
	Chat  Permit `json:"chat"`
	Call  Permit `json:"call"`
	Phone Permit `json:"phone"`
}

// Permit says whether a device may write down one use itself, and if not, why.
type Permit struct {
	Device bool   `json:"device"`
	Reason Reason `json:"reason,omitempty"`
}

// Asset is one file, fetched by its checksum from FilePath.
type Asset struct {
	File   string `json:"file"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// FilePath is the address of a file of the offer.
func FilePath(sha256 string) string { return PathFiles + sha256 }

// Program is one build of the recogniser. Needs names what a device must have beyond plain SIMD.
type Program struct {
	Asset
	Needs []Need `json:"needs"`
}

type Need string

const NeedRelaxedSIMD Need = "relaxed-simd"

func Needs() []Need { return []Need{NeedRelaxedSIMD} }

// Kind is what a model does; the words are those of languages.json in the voice repository.
type Kind string

const (
	KindRecognizer Kind = "recognizer"
	KindSpeech     Kind = "speech"
	KindLanguage   Kind = "language"
)

func Kinds() []Kind { return []Kind{KindRecognizer, KindSpeech, KindLanguage} }

// Model is an installed model. Only a recogniser has languages and a clip.
type Model struct {
	Name      string     `json:"name"`
	Kind      Kind       `json:"kind"`
	Languages []Language `json:"languages,omitempty"`
	Files     []Asset    `json:"files"`
	Clip      *Clip      `json:"clip,omitempty"`
}

// Language is a language as the settings know it, with the codes the program has for it.
type Language struct {
	Code  string   `json:"code"`
	Codes []string `json:"codes"`
}

// Clip is a recording for the trial of a device. Language is the code the program gets with it, one the model knows and
// perhaps none of the owner's; Text is what it writes.
type Clip struct {
	Asset
	Language string `json:"language"`
	Text     string `json:"text"`
}

func (p Permit) valid(here bool) bool {
	if p.Device {
		return p.Reason == "" && !here
	}
	return known(Reasons(), p.Reason) && (p.Reason != ReasonHere || here)
}

func (a Asset) valid() bool {
	return fileRe.MatchString(a.File) && a.Bytes > 0 && a.Bytes <= maxInt && shaRe.MatchString(a.SHA256)
}

func (l Language) valid() bool {
	return langRe.MatchString(l.Code) && len(l.Codes) > 0 && len(l.Codes) <= MaxCodes && unique(l.Codes) &&
		!slices.ContainsFunc(l.Codes, func(c string) bool { return !goodText(c, maxCode) })
}

func (m Model) valid() bool {
	if !nameRe.MatchString(m.Name) || !known(Kinds(), m.Kind) || len(m.Files) == 0 || len(m.Files) > MaxFiles {
		return false
	}
	if slices.ContainsFunc(m.Files, func(a Asset) bool { return !a.valid() }) {
		return false
	}
	if m.Kind != KindRecognizer {
		return len(m.Languages) == 0 && m.Clip == nil
	}
	if len(m.Languages) == 0 || len(m.Languages) > MaxLanguages || m.Clip == nil {
		return false
	}
	var names []string
	for _, l := range m.Languages {
		if !l.valid() {
			return false
		}
		names = append(names, l.Code)
	}
	c := m.Clip
	return unique(names) && c.valid() && goodText(c.Language, maxCode) && goodText(c.Text, MaxText)
}

func (o Offer) Validate() error {
	for _, p := range []Permit{o.Uses.Chat, o.Uses.Call, o.Uses.Phone} {
		if !p.valid(o.Here) {
			return malformed("uses")
		}
	}
	if !o.goodPrograms() {
		return malformed("programs")
	}
	if o.Models == nil || len(o.Models) > MaxModels {
		return malformed("models")
	}
	names := make([]string, 0, len(o.Models))
	for _, m := range o.Models {
		if !m.valid() {
			return malformed("models")
		}
		names = append(names, m.Name)
	}
	if !unique(names) {
		return malformed("models")
	}
	if !o.oneSizePerChecksum() {
		return malformed("files")
	}
	return nil
}

func (o Offer) goodPrograms() bool {
	if o.Programs == nil || len(o.Programs) > len(Needs())+1 {
		return false
	}
	plain := false
	for i, p := range o.Programs {
		if !p.valid() || p.Needs == nil || !unique(p.Needs) || slices.ContainsFunc(p.Needs, func(n Need) bool { return !known(Needs(), n) }) {
			return false
		}
		if slices.ContainsFunc(o.Programs[:i], func(q Program) bool { return slices.Equal(p.Needs, q.Needs) }) {
			return false
		}
		plain = plain || len(p.Needs) == 0
	}
	return plain || len(o.Programs) == 0 && len(o.Models) == 0
}

func (o Offer) oneSizePerChecksum() bool {
	size := map[string]int64{}
	same := func(a Asset) bool {
		n, seen := size[a.SHA256]
		size[a.SHA256] = a.Bytes
		return !seen || n == a.Bytes
	}
	for _, p := range o.Programs {
		if !same(p.Asset) {
			return false
		}
	}
	for _, m := range o.Models {
		if slices.ContainsFunc(m.Files, func(a Asset) bool { return !same(a) }) || m.Clip != nil && !same(m.Clip.Asset) {
			return false
		}
	}
	return true
}

// EncodeOffer checks an offer and writes it.
func EncodeOffer(o Offer) ([]byte, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	out, err := json.Marshal(o)
	if err != nil {
		return nil, malformed("json")
	}
	if len(out) > MaxOffer {
		return nil, ErrTooLarge
	}
	return out, nil
}

// DecodeOffer reads an offer. Fields it does not know are skipped, a program with an unknown need and a model of an
// unknown kind are left out, and an unknown reason becomes "other".
func DecodeOffer(raw []byte) (Offer, error) {
	if len(raw) > MaxOffer {
		return Offer{}, ErrTooLarge
	}
	var o Offer
	if reader.Unmarshal(raw, &o) != nil {
		return Offer{}, malformed("json")
	}
	for _, p := range []*Permit{&o.Uses.Chat, &o.Uses.Call, &o.Uses.Phone} {
		if p.Reason != "" && !known(Reasons(), p.Reason) {
			p.Reason = ReasonOther
		}
	}
	o.Programs = slices.DeleteFunc(o.Programs, func(p Program) bool {
		return slices.ContainsFunc(p.Needs, func(n Need) bool { return n != "" && !known(Needs(), n) })
	})
	o.Models = slices.DeleteFunc(o.Models, func(m Model) bool { return m.Kind != "" && !known(Kinds(), m.Kind) })
	if err := o.Validate(); err != nil {
		return Offer{}, err
	}
	return o, nil
}
