package bundle

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/sign"
)

var update = flag.Bool("update", false, "rewrite golden files")

var (
	now       = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	rootKey   = fixedKey("seam bundle test root")
	bundleKey = fixedKey("seam bundle test bundle key")
	otherKey  = fixedKey("seam bundle test stranger")
	ownerID   = mustID("legal winner thank year wave sausage worth useful legal winner thank yellow")
	strangerI = mustID("zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo wrong")
)

const hashA = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"

func fixedKey(seed string) ed25519.PrivateKey {
	s := sha256.Sum256([]byte(seed))
	return ed25519.NewKeyFromSeed(s[:])
}

func mustID(phrase string) string {
	i, err := id.FromMnemonic(phrase)
	if err != nil {
		panic(err)
	}
	return i.ID()
}

func pub(k ed25519.PrivateKey) ed25519.PublicKey {
	p, _ := k.Public().(ed25519.PublicKey)
	return p
}

func cert(t testing.TB, root, key ed25519.PrivateKey, purpose string) Certificate {
	t.Helper()
	c, err := IssueCert(root, RootCert{
		V: CertVersion, KeyPublic: pub(key), Purpose: purpose,
		NotBefore: now.AddDate(0, -1, 0), NotAfter: now.AddDate(1, 0, 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func asset(path string) Asset {
	return Asset{SHA256: hashA, Size: 48213, URL: "https://assets.example.test/" + path}
}

func sampleBundle() Bundle {
	lettering := asset(hashA + "-lettering.webp")
	logo := asset(hashA + "-logo.webp")
	preview := asset(hashA + "-preview.webp")
	nightPreview := asset(hashA + "-night-preview.webp")
	return Bundle{
		V: FormatVersion, Version: 18, Channel: "stable", IssuedAt: now, MinVersion: "0.7.0",
		Catalog: []Achievement{{
			Slug: "screen.rotations.1k", Version: 3, Category: "screen", Series: "rotations", Tier: 2,
			Texts: map[string]Text{
				"en":    {Title: "Spin Doctor", Description: "Rotate a device 1,000 times."},
				"pt-BR": {Title: "Doutor Giro", Description: "Gire um dispositivo 1.000 vezes."},
			},
			Rule:             Rule{Kind: RuleSum, Metric: "screen.rotations", Target: 1000, Unit: "rotations"},
			Colors:           Colors{Base: "#1d3557", Ink: "#f1faee", Tab: TabMetal, Accent: "#e63946"},
			CanTexture:       asset(hashA + ".webp"),
			LetteringTexture: &lettering,
			Preview:          &preview,
			TabIcon:          "M4 4h16v16H4z",
			Variants: []Variant{
				{Name: "classic", CanTexture: asset(hashA + ".webp"), OffsetU: 0, Crop: Rect{W: 4096, H: 3072}, Default: true},
				{Name: "night", CanTexture: asset(hashA + "-night.webp"), Preview: &nightPreview, OffsetU: 2500, Crop: Rect{X: 10, Y: 20, W: 2048, H: 1536}},
			},
		}, {
			Slug: "community.supporter", Version: 1, Category: "community", Hidden: true,
			Texts:      map[string]Text{"en": {Title: "Supporter", Description: "Support Popcan once."}},
			Rule:       Rule{Kind: RuleEvent, Target: 1},
			Colors:     Colors{Base: "#ffffff", Ink: "#000000", Tab: "#ffd166", Accent: "#06d6a0"},
			CanTexture: asset(hashA + "-s.webp"),
			TabIcon:    "m12 2 l3 6 l-6 0 z",
		}},
		News: []News{{
			ID: "release-0-8", Severity: SeverityInfo, PublishAt: now.Add(-time.Hour), ExpiresAt: now.AddDate(0, 1, 0), Pinned: true, Tag: TagRelease,
			Audience: Audience{Channels: []string{"stable", "beta"}, MinVersion: "0.6.0"},
			Texts:    map[string]NewsText{"en": {Title: "Popcan 0.8", Body: "Faster screens.\nNew cans."}},
			Image:    &logo,
		}},
		Providers: []Provider{{
			Slug: "example-cloud", Region: "eu", Sort: 10, Logo: &logo, Badges: []string{"arm64"},
			PromoCode: "POPCAN10", ReferralURL: "https://cloud.example.com/r/popcan",
			Texts: map[string]ProviderText{
				"en":    {Name: "Example Cloud", Description: "ARM servers in Europe.", PromoTitle: "First month free", PromoText: "Use the code at checkout.\nNew accounts only."},
				"pt-BR": {Name: "Example Nuvem", Description: "Servidores ARM na Europa."},
			},
			Plans: []Plan{{
				ID: "a2", CPU: 2, RAMMB: 4096, DiskGB: 40, DiskKind: "nvme", TrafficTB: 20, Location: "Example City",
				PriceMinor: 499, Currency: "EUR", Period: "month", Sort: 1, Badges: []string{"best-value"},
				Texts: map[string]PlanText{"en": {Name: "ARM 2"}, "pt-BR": {Name: "ARM 2 núcleos"}},
			}},
		}},
		Support: Support{SiteURL: "https://pay.example.test", Regions: []SupportRegion{
			{Region: AnyRegion, Currency: "USD", OneTime: []int64{300, 500, 1000}, Monthly: []int64{300, 500}},
			{Region: "eu", Currency: "EUR", OneTime: []int64{300, 500, 1000}, Monthly: []int64{300}},
		}},
		Flags: []Flag{
			{Key: "news-page", Rollout: 100},
			{Key: "support-card-b", Rollout: 10, Cohorts: []CohortRange{{From: 9000, To: 9099}}},
		},
		Banner: &Banner{Severity: SeverityWarning, Texts: map[string]BannerText{"en": {Text: "Edges are catching up."}}, URL: "https://status.example.test", Until: now.Add(6 * time.Hour)},
		Edges: []Edge{
			{URL: "https://edge-1.example.test", Region: "eu", Weight: 10},
			{URL: "https://edge-2.example.test", Weight: 5},
		},
		Relays: []Relay{
			{URL: "https://eu-1.relay.example.test", Region: "eu", QADPort: 7842},
			{URL: "https://us-east-1.relay.example.test", Region: "us-east", QADPort: 7842},
		},
	}
}

func sampleState() State {
	return State{
		V: FormatVersion, ID: ownerID, Revision: 7, Bundle: 18, IssuedAt: now,
		Unlocks: []Unlock{
			{Slug: "community.supporter", At: "2026-11-30", Source: SourceSupport},
			{Slug: "screen.rotations.100", At: "2026-12-01", Source: SourceStats},
		},
		Progress: []Progress{{Slug: "screen.rotations.1k", Current: 412, Target: 1000}},
		Rarity: []Rarity{
			{Slug: "community.supporter", BasisPoints: 312},
			{Slug: "screen.rotations.100", BasisPoints: 0, New: true},
		},
		Instances: 2,
		Support:   SupportStatus{OneTimeAt: "2026-11-30", Subscription: SubscriptionActive, Months: 3},
	}
}

func seal(t testing.TB, doc Document) Envelope {
	t.Helper()
	e, err := Seal(bundleKey, cert(t, rootKey, bundleKey, PurposeBundle), doc)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s changed; run go test ./bundle -update if intended", name)
	}
}

func indent(t *testing.T, raw []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		t.Fatal(err)
	}
	return append(buf.Bytes(), '\n')
}

func TestGolden(t *testing.T) {
	tests := []struct {
		name string
		doc  Document
	}{
		{"bundle", sampleBundle()},
		{"state", sampleState()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := seal(t, tt.doc)
			raw, err := e.Encode()
			if err != nil {
				t.Fatal(err)
			}
			again, _ := seal(t, tt.doc).Encode()
			if !bytes.Equal(raw, again) {
				t.Fatal("sealing the same document twice gave different bytes")
			}
			golden(t, tt.name+".golden.json", append(raw, '\n'))
			golden(t, tt.name+".payload.golden.json", indent(t, e.Payload))
		})
	}
}

func TestOpenGolden(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "bundle.golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	e, err := DecodeEnvelope(bytes.TrimSpace(raw))
	if err != nil {
		t.Fatal(err)
	}
	b, err := OpenBundle(pub(rootKey), e, now)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(b, sampleBundle()) {
		t.Fatalf("golden bundle decodes to %+v", b)
	}
	raw, err = os.ReadFile(filepath.Join("testdata", "state.golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	e, err = DecodeEnvelope(bytes.TrimSpace(raw))
	if err != nil {
		t.Fatal(err)
	}
	s, err := OpenState(pub(rootKey), e, now, ownerID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s, sampleState()) {
		t.Fatalf("golden state decodes to %+v", s)
	}
}

func TestOpenBundleWithoutRelays(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "bundle-without-relays.json"))
	if err != nil {
		t.Fatal(err)
	}
	e, err := DecodeEnvelope(bytes.TrimSpace(raw))
	if err != nil {
		t.Fatal(err)
	}
	b, err := OpenBundle(pub(rootKey), e, now)
	if err != nil {
		t.Fatal(err)
	}
	want := sampleBundle()
	want.Relays = nil
	want.Catalog[0].Preview, want.Catalog[0].Variants[1].Preview = nil, nil
	want.News[0].Tag = ""
	want.Providers[0].Texts = map[string]ProviderText{"en": {Description: "ARM servers in Europe."}}
	want.Providers[0].Plans[0].Texts = nil
	if !reflect.DeepEqual(b, want) {
		t.Fatalf("bundle without relays decodes to %+v", b)
	}
	for _, relays := range [][]Relay{nil, {}} {
		want.Relays = relays
		payload, err := Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(payload, []byte(`"relays"`)) || !bytes.Equal(payload, e.Payload) {
			t.Fatal("an empty relay map changes the canonical payload")
		}
	}
}

func TestOpenBundleRefusesExplicitEmptyRelays(t *testing.T) {
	b := sampleBundle()
	b.Relays = nil
	payload, err := Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	c := cert(t, rootKey, bundleKey, PurposeBundle)
	if _, err := OpenBundle(pub(rootKey), signedWith(t, bundleKey, c, KindBundle, payload), now); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{`[]`, `null`} {
		bad := bytes.Replace(payload, []byte(`"support":`), []byte(`"relays":`+v+`,"support":`), 1)
		if bytes.Equal(bad, payload) {
			t.Fatal("payload has no support field to insert before")
		}
		_, err := OpenBundle(pub(rootKey), signedWith(t, bundleKey, c, KindBundle, bad), now)
		var fe *FieldError
		if !errors.As(err, &fe) || fe.Field != "relays" {
			t.Fatalf("relays %s: %v", v, err)
		}
	}
}

func TestOpenBundleRefusesSpelledOutEmptyFields(t *testing.T) {
	b := sampleBundle()
	b.News[0].Tag = ""
	b.Providers[0].Texts = map[string]ProviderText{"en": {Description: "ARM servers in Europe."}}
	b.Providers[0].Plans[0].Texts = nil
	payload, err := Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	c := cert(t, rootKey, bundleKey, PurposeBundle)
	if _, err := OpenBundle(pub(rootKey), signedWith(t, bundleKey, c, KindBundle, payload), now); err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(m map[string]any){
		"empty tag": func(m map[string]any) { field(m, "news", "tag", "") },
		"empty name": func(m map[string]any) {
			field(m, "providers", "texts", map[string]any{"en": map[string]any{"description": "ARM servers in Europe.", "name": ""}})
		},
		"empty promo": func(m map[string]any) {
			field(m, "providers", "texts", map[string]any{"en": map[string]any{"description": "ARM servers in Europe.", "promoText": "", "promoTitle": ""}})
		},
		"null plan texts": func(m map[string]any) {
			p := m["providers"].([]any)[0].(map[string]any)
			p["plans"].([]any)[0].(map[string]any)["texts"] = nil
		},
	} {
		var m map[string]any
		if err := json.Unmarshal(payload, &m); err != nil {
			t.Fatal(err)
		}
		edit(m)
		raw, _ := json.Marshal(m)
		bad, err := Canonical(raw)
		if err != nil {
			t.Fatal(err)
		}
		_, err = OpenBundle(pub(rootKey), signedWith(t, bundleKey, c, KindBundle, bad), now)
		var fe *FieldError
		if !errors.As(err, &fe) || fe.Field != "encoding" {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func field(m map[string]any, list, key string, v any) {
	m[list].([]any)[0].(map[string]any)[key] = v
}

func signedWith(t *testing.T, key ed25519.PrivateKey, c Certificate, kind Kind, payload []byte) Envelope {
	t.Helper()
	sig, err := sign.Sign(key, sign.ContextBundle, signedBytes(kind, payload))
	if err != nil {
		t.Fatal(err)
	}
	return Envelope{Kind: kind, Payload: payload, Signature: sig, Cert: c}
}

func TestOpenAttacks(t *testing.T) {
	good := seal(t, sampleBundle())
	state := seal(t, sampleState())
	goodCert := cert(t, rootKey, bundleKey, PurposeBundle)
	payload := good.Payload
	tests := []struct {
		name string
		env  func() Envelope
		root ed25519.PublicKey
		at   time.Time
		err  error
	}{
		{"valid", func() Envelope { return good }, pub(rootKey), now, nil},
		{"wrong pinned root", func() Envelope { return good }, pub(otherKey), now, ErrCert},
		{"self-issued certificate", func() Envelope {
			return signedWith(t, otherKey, cert(t, otherKey, otherKey, PurposeBundle), KindBundle, payload)
		}, pub(rootKey), now, ErrCert},
		{"core certificate signs a bundle", func() Envelope {
			return signedWith(t, bundleKey, cert(t, rootKey, bundleKey, PurposeCore), KindBundle, payload)
		}, pub(rootKey), now, ErrPurpose},
		{"certificate expired", func() Envelope { return good }, pub(rootKey), now.AddDate(2, 0, 0), ErrExpired},
		{"certificate not yet valid", func() Envelope { return good }, pub(rootKey), now.AddDate(-1, 0, 0), ErrExpired},
		{"key outside the certificate", func() Envelope { return signedWith(t, otherKey, goodCert, KindBundle, payload) }, pub(rootKey), now, ErrSignature},
		{"root key signs the bundle directly", func() Envelope { return signedWith(t, rootKey, goodCert, KindBundle, payload) }, pub(rootKey), now, ErrSignature},
		{"tampered payload", func() Envelope {
			e := good
			e.Payload = bytes.Replace(bytes.Clone(payload), []byte(`"version":18`), []byte(`"version":19`), 1)
			return e
		}, pub(rootKey), now, ErrSignature},
		{"truncated payload", func() Envelope {
			e := good
			e.Payload = payload[:len(payload)/2]
			return e
		}, pub(rootKey), now, ErrSignature},
		{"state relabelled as bundle", func() Envelope {
			e := state
			e.Kind = KindBundle
			return e
		}, pub(rootKey), now, ErrSignature},
		{"state opened as bundle", func() Envelope { return state }, pub(rootKey), now, ErrKind},
		{"unknown kind", func() Envelope {
			e := good
			e.Kind = "news"
			return e
		}, pub(rootKey), now, ErrKind},
		{"tampered certificate", func() Envelope {
			e := good
			e.Cert.Payload = bytes.Replace(bytes.Clone(e.Cert.Payload), []byte(`"purpose":"bundle"`), []byte(`"purpose":"bundlf"`), 1)
			return e
		}, pub(rootKey), now, ErrCert},
		{"root signature replayed from another context", func() Envelope {
			e := good
			sig, _ := sign.Sign(rootKey, sign.ContextBundle, e.Cert.Payload)
			e.Cert.Signature = sig
			return e
		}, pub(rootKey), now, ErrCert},
		{"non-canonical payload", func() Envelope {
			return signedWith(t, bundleKey, goodCert, KindBundle, indentRaw(payload))
		}, pub(rootKey), now, ErrCanonical},
		{"float in payload", func() Envelope {
			return signedWith(t, bundleKey, goodCert, KindBundle, bytes.Replace(bytes.Clone(payload), []byte(`"version":18`), []byte(`"version":18.5`), 1))
		}, pub(rootKey), now, ErrCanonical},
		{"unknown field in payload", func() Envelope {
			return signedWith(t, bundleKey, goodCert, KindBundle, bytes.Replace(bytes.Clone(payload), []byte(`{"banner"`), []byte(`{"admin":true,"banner"`), 1))
		}, pub(rootKey), now, ErrInvalid},
		{"signed but invalid document", func() Envelope {
			return signedWith(t, bundleKey, goodCert, KindBundle, bytes.Replace(bytes.Clone(payload), []byte(`"v":1`), []byte(`"v":2`), 1))
		}, pub(rootKey), now, ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := OpenBundle(tt.root, tt.env(), tt.at)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
		})
	}
}

func indentRaw(raw []byte) []byte {
	var buf bytes.Buffer
	_ = json.Indent(&buf, raw, "", " ")
	return buf.Bytes()
}

func TestOpenState(t *testing.T) {
	e := seal(t, sampleState())
	old := func() string {
		p, _ := id.DecodeID(ownerID)
		s, _ := id.EncodeBech32m("old", p)
		return s
	}()
	tests := []struct {
		name string
		want string
		err  error
	}{
		{"owner", ownerID, nil},
		{"owner key under another prefix", old, ErrWrongID},
		{"owner upper case", strings.ToUpper(ownerID), nil},
		{"stranger", strangerI, ErrWrongID},
		{"garbage", "pop1nope", ErrWrongID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := OpenState(pub(rootKey), e, now, tt.want); !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
		})
	}
	if _, err := OpenState(pub(rootKey), seal(t, sampleBundle()), now, ownerID); !errors.Is(err, ErrKind) {
		t.Fatalf("bundle opened as state: %v", err)
	}
}

func TestSeal(t *testing.T) {
	goodCert := cert(t, rootKey, bundleKey, PurposeBundle)
	bad := sampleBundle()
	bad.Version = 0
	tests := []struct {
		name string
		key  ed25519.PrivateKey
		cert Certificate
		doc  Document
		err  error
	}{
		{"valid", bundleKey, goodCert, sampleBundle(), nil},
		{"key does not match certificate", otherKey, goodCert, sampleBundle(), ErrKey},
		{"core certificate", bundleKey, cert(t, rootKey, bundleKey, PurposeCore), sampleBundle(), ErrKey},
		{"garbage certificate", bundleKey, Certificate{Payload: []byte("x")}, sampleBundle(), ErrKey},
		{"short key", bundleKey[:10], goodCert, sampleBundle(), ErrKey},
		{"invalid document", bundleKey, goodCert, bad, ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Seal(tt.key, tt.cert, tt.doc); !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
		})
	}
}

func TestCerts(t *testing.T) {
	core := cert(t, rootKey, otherKey, PurposeCore)
	got, err := VerifyCert(pub(rootKey), core, PurposeCore, now)
	if err != nil || !got.Equal(pub(otherKey)) {
		t.Fatalf("core cert = %x, %v", got, err)
	}
	if _, err := VerifyCert(pub(rootKey), core, PurposeBundle, now); !errors.Is(err, ErrPurpose) {
		t.Fatalf("err = %v", err)
	}
	invalidCerts := []struct {
		name string
		c    RootCert
	}{
		{"version", RootCert{V: 2, KeyPublic: pub(bundleKey), Purpose: PurposeBundle, NotBefore: now, NotAfter: now.Add(time.Hour)}},
		{"short key", RootCert{V: 1, KeyPublic: []byte{1}, Purpose: PurposeBundle, NotBefore: now, NotAfter: now.Add(time.Hour)}},
		{"purpose", RootCert{V: 1, KeyPublic: pub(bundleKey), Purpose: "pay", NotBefore: now, NotAfter: now.Add(time.Hour)}},
		{"inverted validity", RootCert{V: 1, KeyPublic: pub(bundleKey), Purpose: PurposeBundle, NotBefore: now, NotAfter: now.Add(-time.Hour)}},
		{"sub-second time", RootCert{V: 1, KeyPublic: pub(bundleKey), Purpose: PurposeBundle, NotBefore: now.Add(time.Millisecond), NotAfter: now.Add(time.Hour)}},
	}
	for _, tt := range invalidCerts {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := IssueCert(rootKey, tt.c); !errors.Is(err, ErrInvalid) {
				t.Fatalf("err = %v", err)
			}
		})
	}
	if _, err := IssueCert(rootKey[:3], RootCert{V: 1, KeyPublic: pub(bundleKey), Purpose: PurposeBundle, NotBefore: now, NotAfter: now.Add(time.Hour)}); !errors.Is(err, ErrKey) {
		t.Fatalf("short root key: %v", err)
	}
	oversized := core
	oversized.Payload = bytes.Repeat([]byte(" "), maxCert+1)
	if _, err := VerifyCert(pub(rootKey), oversized, PurposeCore, now); !errors.Is(err, ErrCert) {
		t.Fatalf("oversized cert: %v", err)
	}
}

func TestDecodeEnvelope(t *testing.T) {
	raw, _ := seal(t, sampleBundle()).Encode()
	tests := []struct {
		name string
		raw  []byte
		err  error
	}{
		{"valid", raw, nil},
		{"unknown field", bytes.Replace(raw, []byte(`{"cert"`), []byte(`{"x":1,"cert"`), 1), ErrEnvelope},
		{"unknown kind", bytes.Replace(raw, []byte(`"kind":"bundle"`), []byte(`"kind":"news"`), 1), ErrEnvelope},
		{"bad base64", bytes.Replace(raw, []byte(`"signature":"`), []byte(`"signature":"!`), 1), ErrEnvelope},
		{"trailing data", append(bytes.Clone(raw), '{', '}'), ErrEnvelope},
		{"not json", []byte("bundle"), ErrEnvelope},
		{"too large", bytes.Repeat([]byte(" "), MaxEnvelope+1), ErrTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := DecodeEnvelope(tt.raw); !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
		})
	}
}

func TestCanonical(t *testing.T) {
	tests := []struct {
		name, in, want string
		ok             bool
	}{
		{"sorts keys", `{"b":1,"a":{"d":[1,2],"c":null}}`, `{"a":{"c":null,"d":[1,2]},"b":1}`, true},
		{"strips whitespace", " { \"a\" : [ true , false ] } ", `{"a":[true,false]}`, true},
		{"keeps unicode and html", `{"a":"<é>&"}`, `{"a":"<é>&"}`, true},
		{"escapes controls", `{"a":"\u0001"}`, `{"a":"\u0001"}`, true},
		{"negative", `[-5]`, `[-5]`, true},
		{"float", `[1.5]`, "", false},
		{"exponent", `[1e3]`, "", false},
		{"negative zero", `[-0]`, "", false},
		{"too many digits", `[12345678901234567890]`, "", false},
		{"trailing data", `{} {}`, "", false},
		{"empty", ``, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Canonical([]byte(tt.in))
			if (err == nil) != tt.ok {
				t.Fatalf("err = %v", err)
			}
			if string(got) != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
			if err == nil {
				again, err := Canonical(got)
				if err != nil || !bytes.Equal(again, got) {
					t.Fatalf("not idempotent: %s, %v", again, err)
				}
			}
		})
	}
}

func TestBundleValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Bundle)
		field  string
	}{
		{"valid", func(*Bundle) {}, ""},
		{"empty lists", func(b *Bundle) {
			b.Catalog, b.News, b.Providers, b.Flags, b.Edges, b.Banner, b.Support = nil, nil, nil, nil, nil, nil, Support{}
		}, ""},
		{"format version", func(b *Bundle) { b.V = 2 }, "v"},
		{"version zero", func(b *Bundle) { b.Version = 0 }, "version"},
		{"channel", func(b *Bundle) { b.Channel = "Stable" }, "channel"},
		{"issued at zero", func(b *Bundle) { b.IssuedAt = time.Time{} }, "issuedAt"},
		{"issued at with offset", func(b *Bundle) { b.IssuedAt = now.In(time.FixedZone("x", 3600)) }, "issuedAt"},
		{"duplicate slug", func(b *Bundle) { b.Catalog[1].Slug = b.Catalog[0].Slug }, "catalog.slug"},
		{"slug with space", func(b *Bundle) { b.Catalog[0].Slug = "a b" }, "catalog.slug"},
		{"no english", func(b *Bundle) {
			b.Catalog[0].Texts = map[string]Text{"de": {Title: "x", Description: "y"}}
		}, "catalog.texts.en"},
		{"description too long", func(b *Bundle) {
			b.Catalog[0].Texts["en"] = Text{Title: "x", Description: strings.Repeat("é", 81)}
		}, "catalog.texts"},
		{"bidi override in title", func(b *Bundle) {
			b.Catalog[0].Texts["en"] = Text{Title: "evil\u202egnp.exe", Description: ""}
		}, "catalog.texts"},
		{"control character", func(b *Bundle) { b.Catalog[0].Texts["en"] = Text{Title: "a\x00b"} }, "catalog.texts"},
		{"bad locale", func(b *Bundle) { b.Catalog[0].Texts["EN_us"] = Text{Title: "x"} }, "catalog.texts"},
		{"unknown rule", func(b *Bundle) { b.Catalog[0].Rule.Kind = "lua" }, "catalog.rule.kind"},
		{"sum without metric", func(b *Bundle) { b.Catalog[0].Rule.Metric = "" }, "catalog.rule.metric"},
		{"negative target", func(b *Bundle) { b.Catalog[0].Rule.Target = -1 }, "catalog.rule.target"},
		{"named colour", func(b *Bundle) { b.Catalog[0].Colors.Base = "red" }, "catalog.colors"},
		{"upper-case hex", func(b *Bundle) { b.Catalog[0].Colors.Ink = "#FFFFFF" }, "catalog.colors"},
		{"tab", func(b *Bundle) { b.Catalog[0].Colors.Tab = "gold" }, "catalog.colors.tab"},
		{"low contrast", func(b *Bundle) { b.Catalog[0].Colors.Ink = "#1d3558" }, "catalog.colors.contrast"},
		{"script in tab icon", func(b *Bundle) { b.Catalog[0].TabIcon = "M0 0<script>z" }, "catalog.tabIcon"},
		{"unclosed tab icon", func(b *Bundle) { b.Catalog[0].TabIcon = "M4 4h16v16H4" }, "catalog.tabIcon"},
		{"bad asset hash", func(b *Bundle) { b.Catalog[0].CanTexture.SHA256 = strings.ToUpper(hashA) }, "catalog.canTexture"},
		{"asset over http", func(b *Bundle) { b.Catalog[0].CanTexture.URL = "http://assets.example.test/x.webp" }, "catalog.canTexture"},
		{"asset with credentials", func(b *Bundle) { b.Catalog[0].CanTexture.URL = "https://u:p@assets.example.test/x.webp" }, "catalog.canTexture"},
		{"javascript url", func(b *Bundle) { b.Catalog[0].CanTexture.URL = "javascript:alert(1)" }, "catalog.canTexture"},
		{"huge asset", func(b *Bundle) { b.Catalog[0].CanTexture.Size = MaxAssetBytes + 1 }, "catalog.canTexture"},
		{"empty asset", func(b *Bundle) { b.Catalog[0].CanTexture.Size = 0 }, "catalog.canTexture"},
		{"bad lettering", func(b *Bundle) { b.Catalog[0].LetteringTexture.SHA256 = "x" }, "catalog.letteringTexture"},
		{"bad preview", func(b *Bundle) { b.Catalog[0].Preview.URL = "http://assets.example.test/p.webp" }, "catalog.preview"},
		{"empty preview", func(b *Bundle) { b.Catalog[0].Preview.Size = 0 }, "catalog.preview"},
		{"bad variant preview", func(b *Bundle) { b.Catalog[0].Variants[1].Preview.SHA256 = "x" }, "catalog.variants.preview"},
		{"two defaults", func(b *Bundle) { b.Catalog[0].Variants[1].Default = true }, "catalog.variants.default"},
		{"no default", func(b *Bundle) { b.Catalog[0].Variants[0].Default = false }, "catalog.variants.default"},
		{"duplicate variant", func(b *Bundle) { b.Catalog[0].Variants[1].Name = "classic" }, "catalog.variants.name"},
		{"offset out of range", func(b *Bundle) { b.Catalog[0].Variants[1].OffsetU = 10000 }, "catalog.variants.offsetU"},
		{"crop out of range", func(b *Bundle) { b.Catalog[0].Variants[1].Crop = Rect{X: 8000, W: 400, H: 10} }, "catalog.variants.crop"},
		{"tier", func(b *Bundle) { b.Catalog[0].Tier = 11 }, "catalog.tier"},
		{"news severity", func(b *Bundle) { b.News[0].Severity = "panic" }, "news.severity"},
		{"news expires before publish", func(b *Bundle) { b.News[0].ExpiresAt = b.News[0].PublishAt }, "news.expiresAt"},
		{"news body too long", func(b *Bundle) {
			b.News[0].Texts["en"] = NewsText{Title: "x", Body: strings.Repeat("a", 4001)}
		}, "news.texts"},
		{"duplicate news", func(b *Bundle) { b.News = append(b.News, b.News[0]) }, "news.id"},
		{"news without tag", func(b *Bundle) { b.News[0].Tag = "" }, ""},
		{"news tag image", func(b *Bundle) { b.News[0].Tag = TagImage }, ""},
		{"news tag tip", func(b *Bundle) { b.News[0].Tag = TagTip }, ""},
		{"news tag product", func(b *Bundle) { b.News[0].Tag = TagProduct }, ""},
		{"news unknown tag", func(b *Bundle) { b.News[0].Tag = "security" }, "news.tag"},
		{"news upper-case tag", func(b *Bundle) { b.News[0].Tag = "Release" }, "news.tag"},
		{"news tag with bidi", func(b *Bundle) { b.News[0].Tag = "release\u202e" }, "news.tag"},
		{"news giant tag", func(b *Bundle) { b.News[0].Tag = strings.Repeat("release", 1<<12) }, "news.tag"},
		{"provider without new texts", func(b *Bundle) {
			b.Providers[0].Texts = map[string]ProviderText{"en": {Description: "ARM servers in Europe."}}
		}, ""},
		{"provider name with bidi", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.Name = "Cloud\u202egnp.exe" }) }, "providers.texts"},
		{"provider name with isolate", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.Name = "\u2067Cloud" }) }, "providers.texts"},
		{"provider name with control", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.Name = "a\x07b" }) }, "providers.texts"},
		{"provider name with newline", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.Name = "a\nb" }) }, "providers.texts"},
		{"provider name too long", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.Name = strings.Repeat("é", 81) }) }, "providers.texts"},
		{"provider name at cap", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.Name = strings.Repeat("é", 80) }) }, ""},
		{"provider name invalid utf8", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.Name = "\xff" }) }, "providers.texts"},
		{"promo title with newline", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.PromoTitle = "a\nb" }) }, "providers.texts"},
		{"promo title too long", func(b *Bundle) {
			setProviderText(b, "en", func(t *ProviderText) { t.PromoTitle = strings.Repeat("a", 121) })
		}, "providers.texts"},
		{"promo text giant", func(b *Bundle) {
			setProviderText(b, "en", func(t *ProviderText) { t.PromoText = strings.Repeat("a", 1<<20) })
		}, "providers.texts"},
		{"promo text with bidi", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.PromoText = "\u200fcode" }) }, "providers.texts"},
		{"promo text with tab", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.PromoText = "a\tb" }) }, "providers.texts"},
		{"provider name only in another locale", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.Name = "" }) }, "providers.texts.en.name"},
		{"promo title only in another locale", func(b *Bundle) {
			setProviderText(b, "en", func(t *ProviderText) { t.PromoTitle = "" })
			setProviderText(b, "pt-BR", func(t *ProviderText) { t.PromoTitle = "Primeiro mês grátis" })
		}, "providers.texts.en.promoTitle"},
		{"promo text only in another locale", func(b *Bundle) {
			setProviderText(b, "en", func(t *ProviderText) { t.PromoText = "" })
			setProviderText(b, "pt-BR", func(t *ProviderText) { t.PromoText = "Use o código." })
		}, "providers.texts.en.promoText"},
		{"provider name with line separator", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.Name = "a\u2028b" }) }, "providers.texts"},
		{"promo title with paragraph separator", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.PromoTitle = "a\u2029b" }) }, "providers.texts"},
		{"promo text with line separator", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.PromoText = "a\u2028b" }) }, "providers.texts"},
		{"provider name blank", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.Name = " " }) }, "providers.texts"},
		{"provider name zero width", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.Name = "\u200b" }) }, "providers.texts"},
		{"provider name byte order mark", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.Name = "\ufeff\u00a0" }) }, "providers.texts"},
		{"provider name untrimmed", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.Name = " Example Cloud" }) }, "providers.texts"},
		{"provider name trailing zero width", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.Name = "Example\u200b" }) }, "providers.texts"},
		{"provider name inner space", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.Name = "Example  Cloud" }) }, ""},
		{"promo title blank", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.PromoTitle = "\u3000" }) }, "providers.texts"},
		{"promo text blank lines", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.PromoText = "\n\n" }) }, "providers.texts"},
		{"promo text untrimmed", func(b *Bundle) { setProviderText(b, "en", func(t *ProviderText) { t.PromoText = "Use the code.\n" }) }, "providers.texts"},
		{"plan name blank", func(b *Bundle) { b.Providers[0].Plans[0].Texts["en"] = PlanText{Name: " "} }, "providers.plans.texts"},
		{"plan name zero width", func(b *Bundle) { b.Providers[0].Plans[0].Texts["en"] = PlanText{Name: "\u200b\u200b"} }, "providers.plans.texts"},
		{"plan name variation selector only", func(b *Bundle) { b.Providers[0].Plans[0].Texts["en"] = PlanText{Name: "\ufe0f"} }, "providers.plans.texts"},
		{"plan name untrimmed", func(b *Bundle) { b.Providers[0].Plans[0].Texts["en"] = PlanText{Name: "ARM 2 "} }, "providers.plans.texts"},
		{"plan without texts", func(b *Bundle) { b.Providers[0].Plans[0].Texts = nil }, ""},
		{"plan empty texts", func(b *Bundle) { b.Providers[0].Plans[0].Texts = map[string]PlanText{} }, "providers.plans.texts"},
		{"plan texts without english", func(b *Bundle) { b.Providers[0].Plans[0].Texts = map[string]PlanText{"de": {Name: "ARM 2"}} }, "providers.plans.texts.en"},
		{"plan empty name", func(b *Bundle) { b.Providers[0].Plans[0].Texts["pt-BR"] = PlanText{} }, "providers.plans.texts"},
		{"plan name with bidi", func(b *Bundle) { b.Providers[0].Plans[0].Texts["en"] = PlanText{Name: "ARM\u202d2"} }, "providers.plans.texts"},
		{"plan name with control", func(b *Bundle) { b.Providers[0].Plans[0].Texts["en"] = PlanText{Name: "ARM\x1b[31m"} }, "providers.plans.texts"},
		{"plan name too long", func(b *Bundle) { b.Providers[0].Plans[0].Texts["en"] = PlanText{Name: strings.Repeat("a", 81)} }, "providers.plans.texts"},
		{"plan bad locale", func(b *Bundle) { b.Providers[0].Plans[0].Texts["EN_us"] = PlanText{Name: "x"} }, "providers.plans.texts"},
		{"plan too many locales", func(b *Bundle) {
			for i := range MaxLocales {
				b.Providers[0].Plans[0].Texts["x"+string(rune('a'+i/26))+string(rune('a'+i%26))] = PlanText{Name: "x"}
			}
		}, "providers.plans.texts"},
		{"provider referral over http", func(b *Bundle) { b.Providers[0].ReferralURL = "http://cloud.example.com" }, "providers.referralUrl"},
		{"provider promo with space", func(b *Bundle) { b.Providers[0].PromoCode = "A B" }, "providers.promoCode"},
		{"plan currency", func(b *Bundle) { b.Providers[0].Plans[0].Currency = "eur" }, "providers.plans.currency"},
		{"plan negative price", func(b *Bundle) { b.Providers[0].Plans[0].PriceMinor = -1 }, "providers.plans.priceMinor"},
		{"plan disk kind", func(b *Bundle) { b.Providers[0].Plans[0].DiskKind = "tape" }, "providers.plans.diskKind"},
		{"duplicate plan", func(b *Bundle) { b.Providers[0].Plans = append(b.Providers[0].Plans, b.Providers[0].Plans[0]) }, "providers.plans.id"},
		{"support amounts not ascending", func(b *Bundle) { b.Support.Regions[0].OneTime = []int64{500, 300} }, "support.regions.amounts"},
		{"support zero amount", func(b *Bundle) { b.Support.Regions[0].Monthly = []int64{0} }, "support.regions.amounts"},
		{"support duplicate region", func(b *Bundle) { b.Support.Regions[1] = b.Support.Regions[0] }, "support.regions"},
		{"flag rollout", func(b *Bundle) { b.Flags[0].Rollout = 101 }, "flags.rollout"},
		{"flag cohort range", func(b *Bundle) { b.Flags[1].Cohorts[0] = CohortRange{From: 50, To: 10} }, "flags.cohorts"},
		{"flag cohort beyond buckets", func(b *Bundle) { b.Flags[1].Cohorts[0] = CohortRange{From: 50, To: CohortBuckets} }, "flags.cohorts"},
		{"duplicate flag", func(b *Bundle) { b.Flags[1].Key = b.Flags[0].Key }, "flags.key"},
		{"banner without text", func(b *Bundle) { b.Banner.Texts = map[string]BannerText{"en": {}} }, "banner.texts"},
		{"edge over http", func(b *Bundle) { b.Edges[0].URL = "http://edge.example.test" }, "edges.url"},
		{"duplicate edge", func(b *Bundle) { b.Edges[1].URL = b.Edges[0].URL }, "edges.url"},
		{"edge weight", func(b *Bundle) { b.Edges[0].Weight = 0 }, "edges.weight"},
		{"no relays", func(b *Bundle) { b.Relays = nil }, ""},
		{"relay over http", func(b *Bundle) { b.Relays[0].URL = "http://eu-1.relay.example.test" }, "relays.url"},
		{"relay with credentials", func(b *Bundle) { b.Relays[0].URL = "https://u:p@eu-1.relay.example.test" }, "relays.url"},
		{"duplicate relay", func(b *Bundle) { b.Relays[1].URL = b.Relays[0].URL }, "relays.url"},
		{"duplicate relay with slash", func(b *Bundle) { b.Relays[1].URL = b.Relays[0].URL + "/" }, "relays.url"},
		{"duplicate relay with default port", func(b *Bundle) { b.Relays[1].URL = b.Relays[0].URL + ":443" }, "relays.url"},
		{"relay with slash", func(b *Bundle) { b.Relays[0].URL += "/" }, ""},
		{"relay with port", func(b *Bundle) { b.Relays[0].URL += ":8443" }, ""},
		{"relay upper-case host", func(b *Bundle) { b.Relays[0].URL = "https://EU-1.relay.example.test" }, "relays.url"},
		{"relay with path", func(b *Bundle) { b.Relays[0].URL += "/relay" }, "relays.url"},
		{"relay with query", func(b *Bundle) { b.Relays[0].URL += "/?x=1" }, "relays.url"},
		{"relay with empty query", func(b *Bundle) { b.Relays[0].URL += "?" }, "relays.url"},
		{"relay ipv4 literal", func(b *Bundle) { b.Relays[0].URL = "https://203.0.113.7" }, "relays.url"},
		{"relay ipv6 literal", func(b *Bundle) { b.Relays[0].URL = "https://[2001:db8::1]:443" }, "relays.url"},
		{"relay localhost", func(b *Bundle) { b.Relays[0].URL = "https://localhost" }, "relays.url"},
		{"relay under localhost", func(b *Bundle) { b.Relays[0].URL = "https://r.localhost" }, "relays.url"},
		{"relay port zero", func(b *Bundle) { b.Relays[0].URL += ":0" }, "relays.url"},
		{"relay padded port", func(b *Bundle) { b.Relays[0].URL += ":0443" }, "relays.url"},
		{"relay without region", func(b *Bundle) { b.Relays[0].Region = "" }, "relays.region"},
		{"relay region too long", func(b *Bundle) { b.Relays[0].Region = strings.Repeat("a", MaxRelayRegion+1) }, "relays.region"},
		{"relay region with space", func(b *Bundle) { b.Relays[0].Region = "eu west" }, "relays.region"},
		{"relay qad port zero", func(b *Bundle) { b.Relays[0].QADPort = 0 }, "relays.qadPort"},
		{"relay qad port too large", func(b *Bundle) { b.Relays[0].QADPort = 65536 }, "relays.qadPort"},
		{"too many relays", func(b *Bundle) {
			for i := range MaxRelays {
				b.Relays = append(b.Relays, Relay{URL: "https://r" + strconv.Itoa(i) + ".relay.example.test", Region: "eu", QADPort: 7842})
			}
		}, "relays"},
		{"too many edges", func(b *Bundle) {
			for range MaxEdges {
				b.Edges = append(b.Edges, b.Edges[0])
			}
		}, "edges"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := sampleBundle()
			tt.mutate(&b)
			err := b.Validate()
			if tt.field == "" {
				if err != nil {
					t.Fatalf("err = %v", err)
				}
				return
			}
			var fe *FieldError
			if !errors.As(err, &fe) || fe.Field != tt.field || !errors.Is(err, ErrInvalid) {
				t.Fatalf("err = %v, want field %s", err, tt.field)
			}
		})
	}
}

func TestStateValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*State)
		field  string
	}{
		{"valid", func(*State) {}, ""},
		{"empty", func(s *State) { s.Unlocks, s.Progress, s.Rarity, s.Support = nil, nil, nil, SupportStatus{} }, ""},
		{"id with another prefix", func(s *State) {
			p, _ := id.DecodeID(ownerID)
			s.ID, _ = id.EncodeBech32m("old", p)
		}, "id"},
		{"bad id", func(s *State) { s.ID = "pop1x" }, "id"},
		{"revision", func(s *State) { s.Revision = 0 }, "revision"},
		{"unsorted unlocks", func(s *State) { s.Unlocks[0], s.Unlocks[1] = s.Unlocks[1], s.Unlocks[0] }, "unlocks"},
		{"duplicate unlock", func(s *State) { s.Unlocks[1] = s.Unlocks[0] }, "unlocks"},
		{"unknown source", func(s *State) { s.Unlocks[0].Source = "cheat" }, "unlocks"},
		{"bad date", func(s *State) { s.Unlocks[0].At = "2026-11-31" }, "unlocks"},
		{"negative progress", func(s *State) { s.Progress[0].Current = -1 }, "progress"},
		{"rarity above 100%", func(s *State) { s.Rarity[0].BasisPoints = FullRarity + 1 }, "rarity"},
		{"instances", func(s *State) { s.Instances = MaxInstances + 1 }, "instances"},
		{"subscription", func(s *State) { s.Support.Subscription = "forever" }, "support.subscription"},
		{"months", func(s *State) { s.Support.Months = -1 }, "support.months"},
		{"one-time date", func(s *State) { s.Support.OneTimeAt = "yesterday" }, "support.oneTimeAt"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := sampleState()
			tt.mutate(&s)
			err := s.Validate()
			if tt.field == "" {
				if err != nil {
					t.Fatalf("err = %v", err)
				}
				return
			}
			var fe *FieldError
			if !errors.As(err, &fe) || fe.Field != tt.field {
				t.Fatalf("err = %v, want field %s", err, tt.field)
			}
		})
	}
}

func TestValidTabIcon(t *testing.T) {
	tests := []struct {
		d  string
		ok bool
	}{
		{"M4 4h16v16H4z", true},
		{"m12,2 l3,6 l-6,0 Z", true},
		{"M1.5 1.25 L22.75 22 z", true},
		{"M4 4 C 5 5, 6 6, 7 7 A 1 1 0 0 1 8 8 Z", true},
		{"", false},
		{"z", false},
		{"L4 4 z", false},
		{"M4 4h16", false},
		{"M4 4z 5", false},
		{"M4 4 h1e9 z", false},
		{"M4 4 h100000 z", false},
		{"M4 4 h1.1234567 z", false},
		{"M4 4 h- z", false},
		{"M4 4 url(#x) z", false},
		{"M4 4\nh1 z", false},
		{"M0 0" + strings.Repeat(" L1 1", 500) + " z", false},
	}
	for _, tt := range tests {
		if got := ValidTabIcon(tt.d); got != tt.ok {
			t.Errorf("ValidTabIcon(%.30q) = %v", tt.d, got)
		}
	}
}

func TestCohort(t *testing.T) {
	p, _ := id.DecodeID(ownerID)
	old, _ := id.EncodeBech32m("old", p)
	tests := []struct {
		name, a, b string
		same       bool
	}{
		{"deterministic", ownerID, ownerID, true},
		{"another prefix is another id", ownerID, old, false},
		{"case does not matter", ownerID, strings.ToUpper(ownerID), true},
		{"other id", ownerID, strangerI, false},
	}
	for _, tt := range tests {
		if got := Cohort(tt.a, "support-card-b") == Cohort(tt.b, "support-card-b"); got != tt.same {
			t.Errorf("%s: same = %v", tt.name, got)
		}
	}
	if got, want := Cohort(ownerID, "support-card-b"), cohortVector; got != want {
		t.Fatalf("Cohort = %d, want %d", got, want)
	}
	enabled := 0
	const n = 4000
	for i := range n {
		k := fixedKey("cohort " + string(rune('a'+i%26)) + string(rune(i)))
		s, _ := id.EncodeID(pub(k))
		c := Cohort(s, "news-page")
		if c < 0 || c >= CohortBuckets {
			t.Fatalf("cohort %d out of range", c)
		}
		if (Flag{Key: "news-page", Rollout: 30}).Enabled(s) {
			enabled++
		}
	}
	if enabled < n*25/100 || enabled > n*35/100 {
		t.Fatalf("30%% rollout enabled %d of %d", enabled, n)
	}
}

const cohortVector = 6597

func TestFlagEnabled(t *testing.T) {
	c := Cohort(ownerID, "f")
	tests := []struct {
		name string
		flag Flag
		want bool
	}{
		{"full rollout", Flag{Key: "f", Rollout: 100}, true},
		{"no rollout", Flag{Key: "f"}, false},
		{"cohort range hit", Flag{Key: "f", Cohorts: []CohortRange{{From: c, To: c}}}, true},
		{"cohort range miss", Flag{Key: "f", Cohorts: []CohortRange{{From: (c + 1) % CohortBuckets, To: (c + 1) % CohortBuckets}}}, false},
	}
	for _, tt := range tests {
		if got := tt.flag.Enabled(ownerID); got != tt.want {
			t.Errorf("%s: Enabled = %v", tt.name, got)
		}
	}
}

func FuzzDecodeEnvelope(f *testing.F) {
	for _, name := range []string{"bundle.golden.json", "state.golden.json", "bundle-without-relays.json"} {
		raw, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(raw)
	}
	f.Add([]byte(`{"kind":"bundle"}`))
	f.Add([]byte(`{}`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		e, err := DecodeEnvelope(raw)
		if err != nil {
			return
		}
		if _, err := OpenBundle(pub(rootKey), e, now); err == nil && e.Kind != KindBundle {
			t.Fatal("opened a non-bundle as a bundle")
		}
		_, _ = OpenState(pub(rootKey), e, now, ownerID)
	})
}

func setProviderText(b *Bundle, locale string, edit func(*ProviderText)) {
	t := b.Providers[0].Texts[locale]
	edit(&t)
	b.Providers[0].Texts[locale] = t
}

func FuzzOpenPayload(f *testing.F) {
	c := cert(f, rootKey, bundleKey, PurposeBundle)
	b, _ := Marshal(sampleBundle())
	s, _ := Marshal(sampleState())
	f.Add(b, false)
	f.Add(s, true)
	f.Add([]byte(`{"v":1}`), false)
	noPreview := sampleBundle()
	noPreview.Catalog[0].Preview, noPreview.Catalog[0].Variants[1].Preview = nil, nil
	np, _ := Marshal(noPreview)
	f.Add(np, false)
	f.Add(bytes.Replace(b, []byte(`"tag":"release"`), []byte(`"tag":"security"`), 1), false)
	f.Add(bytes.Replace(b, []byte(`"name":"Example Cloud"`), []byte(`"name":"\u202eduolC"`), 1), false)
	f.Add(bytes.Replace(b, []byte(`"sort":1,"texts":{`), []byte(`"sort":1,"texts":{"de":{"name":""},`), 1), false)
	f.Add(bytes.Replace(b, []byte(`"name":"Example Cloud"`), []byte(`"name":"\u200b"`), 1), false)
	f.Add(bytes.Replace(b, []byte(`"name":"Example Cloud"`), []byte(`"name":"Example\u2028Cloud"`), 1), false)
	f.Fuzz(func(t *testing.T, payload []byte, state bool) {
		kind := KindBundle
		if state {
			kind = KindState
		}
		sig, _ := sign.Sign(bundleKey, sign.ContextBundle, signedBytes(kind, payload))
		e := Envelope{Kind: kind, Payload: payload, Signature: sig, Cert: c}
		if state {
			if st, err := OpenState(pub(rootKey), e, now, ownerID); err == nil && st.Validate() != nil {
				t.Fatal("opened an invalid state")
			}
			return
		}
		if bu, err := OpenBundle(pub(rootKey), e, now); err == nil && bu.Validate() != nil {
			t.Fatal("opened an invalid bundle")
		}
	})
}

func FuzzCanonical(f *testing.F) {
	f.Add([]byte(`{"b":1,"a":[true,null,"x"]}`))
	f.Add([]byte(`[1.5]`))
	f.Add([]byte(`"\ud800"`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		got, err := Canonical(raw)
		if err != nil {
			return
		}
		again, err := Canonical(got)
		if err != nil || !bytes.Equal(again, got) {
			t.Fatalf("canonical form is not stable: %q -> %q (%v)", got, again, err)
		}
	})
}

func FuzzValidTabIcon(f *testing.F) {
	f.Add("M4 4h16v16H4z")
	f.Add("m12,2 l3,6 l-6,0 Z")
	f.Add("M0 0<script>z")
	f.Fuzz(func(t *testing.T, d string) {
		if ValidTabIcon(d) && (len(d) > MaxTabIcon || strings.ContainsAny(d, "<>\"'&;()#")) {
			t.Fatalf("accepted %q", d)
		}
	})
}

func FuzzVerifyCert(f *testing.F) {
	f.Add(cert(f, rootKey, bundleKey, PurposeBundle).Payload, PurposeBundle)
	f.Add([]byte(`{"v":1}`), PurposeCore)
	f.Add([]byte(`{"keyPublic":"","notAfter":"2036-01-01T00:00:00Z","notBefore":"2026-01-01T00:00:00Z","purpose":"bundle","v":1}`), PurposeBundle)
	f.Fuzz(func(t *testing.T, payload []byte, purpose string) {
		sig, _ := sign.Sign(rootKey, sign.ContextRoot, payload)
		key, err := VerifyCert(pub(rootKey), Certificate{Payload: payload, Signature: sig}, purpose, now)
		if err == nil && (len(key) != ed25519.PublicKeySize || (purpose != PurposeBundle && purpose != PurposeCore)) {
			t.Fatalf("accepted a certificate for %q with a %d-byte key", purpose, len(key))
		}
	})
}

func TestPathRedirect(t *testing.T) {
	for _, tc := range []struct {
		provider, plan, want string
		ok                   bool
	}{
		{"example-cloud", "a2", "/r/example-cloud/a2", true},
		{"cloud.example", "plan_1", "/r/cloud.example/plan_1", true},
		{"", "a2", "", false},
		{"example-cloud", "", "", false},
		{"..", "a2", "", false},
		{"Cloud", "a2", "", false},
		{"a/b", "a2", "", false},
		{"cloud", "a2?x=1", "", false},
		{"cloud", "a2%2f", "", false},
		{strings.Repeat("a", 200), "a2", "", false},
	} {
		got, ok := PathRedirect(tc.provider, tc.plan)
		if got != tc.want || ok != tc.ok {
			t.Errorf("PathRedirect(%q, %q) = %q, %v; want %q, %v", tc.provider, tc.plan, got, ok, tc.want, tc.ok)
		}
	}
}
