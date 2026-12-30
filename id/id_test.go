package id

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

var vectors = []struct {
	entropy, mnemonic, trezorSeed, id string
}{
	{
		"00000000000000000000000000000000",
		"abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about",
		"c55257c360c07c72029aebc1b53c05ed0362ada38ead3e3e9efa3708e53495531f09a6987599d18264c1e1c92f2cf141630c7a3c4ab7c81b2f001698e7463b04",
		"pop1l0pu5syp60vms2keyz0c6d2z2d8zhph8n7ed20qaf4anjkj28a9snqs6cv",
	},
	{
		"7f7f7f7f7f7f7f7f7f7f7f7f7f7f7f7f",
		"legal winner thank year wave sausage worth useful legal winner thank yellow",
		"2e8905819b8723fe2c1d161860e5ee1830318dbf49a83bd451cfb8440c28bd6fa457fe1296106559a3c80937a1c1069be3a3a5bd381ee6260e8d9739fce1f607",
		"pop1tzvpwvw4ewfnyh0m7g5wvs9p7mzhuzcxrttprtkk0ldvg5g5ml6q4gu6vj",
	},
	{
		"ffffffffffffffffffffffffffffffff",
		"zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo wrong",
		"ac27495480225222079d7be181583751e86f571027b0497b5b5d11218e0a8a13332572917f0f8e5a589620c6f15b11c61dee327651a14c34e18231052e48c069",
		"pop1fg74n4as9m7pysrfamv0mlhzehf30qc8etn4ux5fxgcmev23hy2s6uvf3q",
	},
	{
		"9e885d952ad362caeb4efe34a8e91bd2",
		"ozone drill grab fiber curtain grace pudding thank cruise elder eight picnic",
		"274ddc525802f7c828d8ef7ddbcdc5304e87ac3535913611fbbfa986d0c9e5476c91689f9c8a54fd55bd38606aa6a8595ad213d4c9c9f9aca3fb217069a41028",
		"pop15mgngzcddqh6qmat7sdrg9gxv8nz890l7334ppgvrjcjhc3pn8cscc66k5",
	},
}

func TestVectors(t *testing.T) {
	for _, v := range vectors {
		t.Run(v.entropy, func(t *testing.T) {
			entropy, _ := hex.DecodeString(v.entropy)
			m, err := MnemonicFromEntropy(entropy)
			if err != nil || m != v.mnemonic {
				t.Fatalf("mnemonic = %q, %v", m, err)
			}
			seed, err := Seed(m, "TREZOR")
			if err != nil || hex.EncodeToString(seed) != v.trezorSeed {
				t.Fatalf("seed = %x, %v", seed, err)
			}
			id, err := FromMnemonic(m)
			if err != nil {
				t.Fatal(err)
			}
			if id.ID() != v.id || len(id.ID()) != IDLength {
				t.Fatalf("id = %s", id.ID())
			}
			pub, err := DecodeID(id.ID())
			if err != nil || !bytes.Equal(pub, id.PublicKey()) {
				t.Fatalf("DecodeID = %x, %v", pub, err)
			}
		})
	}
}

func TestParseMnemonic(t *testing.T) {
	tests := []struct {
		name, in, want string
		err            error
	}{
		{"normalizes", "  Abandon abandon\tabandon abandon abandon abandon\nabandon abandon abandon abandon abandon ABOUT ", vectors[0].mnemonic, nil},
		{"too few", "abandon abandon", "", ErrWordCount},
		{"thirteen", vectors[0].mnemonic + " zoo", "", ErrWordCount},
		{"empty", "", "", ErrWordCount},
		{"huge", strings.Repeat("abandon ", 1000), "", ErrWordCount},
		{"checksum", strings.Replace(vectors[0].mnemonic, "about", "abandon", 1), "", ErrChecksum},
		{"unknown word", strings.Replace(vectors[0].mnemonic, "about", "popcan", 1), "", &UnknownWordError{Position: 12}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseMnemonic(tt.in)
			var uw *UnknownWordError
			switch {
			case errors.As(tt.err, &uw):
				var gotUW *UnknownWordError
				if !errors.As(err, &gotUW) || gotUW.Position != uw.Position {
					t.Fatalf("err = %v", err)
				}
			case !errors.Is(err, tt.err):
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if got != tt.want {
				t.Fatalf("got %q", got)
			}
		})
	}
}

func TestGenerate(t *testing.T) {
	tests := []struct {
		name    string
		entropy []byte
		want    string
		ok      bool
	}{
		{"zero entropy", make([]byte, EntropyBytes), vectors[0].id, true},
		{"ff entropy", bytes.Repeat([]byte{0xff}, EntropyBytes), vectors[2].id, true},
		{"short entropy", []byte{1}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Generate(bytes.NewReader(tt.entropy))
			if (err == nil) != tt.ok {
				t.Fatalf("err = %v", err)
			}
			if err != nil {
				if !errors.Is(err, ErrEntropy) {
					t.Fatalf("err = %v, want ErrEntropy", err)
				}
				return
			}
			if got.ID() != tt.want {
				t.Fatalf("id = %s", got.ID())
			}
			again, err := FromMnemonic(got.Mnemonic())
			if err != nil || again.ID() != got.ID() {
				t.Fatalf("round trip = %v, %v", again, err)
			}
		})
	}
	if _, err := Generate(nil); !errors.Is(err, ErrEntropy) {
		t.Fatalf("nil reader: err = %v", err)
	}
}

func TestSign(t *testing.T) {
	id, _ := FromMnemonic(vectors[3].mnemonic)
	other, _ := FromMnemonic(vectors[0].mnemonic)
	sig := id.Sign("popcan-test", []byte("popcan"))
	if hex.EncodeToString(sig) != "ff7d46ffab1ccaa7516e6cf6cc7c8543c119beebba00a8c5b4a5979ca5d7ff92bbfec44e7f8ac321688c41dd3ee79a56fee2609b82ba0ff5cc09a791f3804000" {
		t.Fatalf("signature = %x", sig)
	}
	tests := []struct {
		name string
		pub  ed25519.PublicKey
		msg  []byte
		want bool
	}{
		{"framed", id.PublicKey(), []byte("popcan-test\npopcan"), true},
		{"unframed", id.PublicKey(), []byte("popcan"), false},
		{"other context", id.PublicKey(), []byte("popcan-tesu\npopcan"), false},
		{"shifted newline", id.PublicKey(), []byte("popcan-test\n\npopcan"), false},
		{"other key", other.PublicKey(), []byte("popcan-test\npopcan"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ed25519.Verify(tt.pub, tt.msg, sig); got != tt.want {
				t.Fatalf("Verify = %v", got)
			}
		})
	}
}

func TestDecodeID(t *testing.T) {
	pub, _ := DecodeID(vectors[0].id)
	old, _ := EncodeBech32m("old", pub)
	foreign, _ := EncodeBech32m("bc", pub)
	short, _ := EncodeBech32m(HRP, make([]byte, 31))
	long, _ := EncodeBech32m(HRP, make([]byte, 33))
	tests := []struct {
		name string
		in   string
		ok   bool
	}{
		{"valid", vectors[0].id, true},
		{"upper case", strings.ToUpper(vectors[0].id), true},
		{"retired prefix", old, false},
		{"retired prefix upper case", strings.ToUpper(old), false},
		{"mixed case", "P" + vectors[0].id[1:], false},
		{"typo", vectors[0].id[:20] + "q" + vectors[0].id[21:], false},
		{"other prefix", foreign, false},
		{"short key", short, false},
		{"long key", long, false},
		{"empty", "", false},
		{"oversized", "pop1" + strings.Repeat("q", 200), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := DecodeID(tt.in)
			if (err == nil) != tt.ok {
				t.Fatalf("err = %v", err)
			}
			if err != nil {
				if !errors.Is(err, ErrInvalidID) {
					t.Fatalf("err = %v, want ErrInvalidID", err)
				}
				return
			}
			if !bytes.Equal(got, pub) {
				t.Fatalf("key = %x, want %x", got, pub)
			}
		})
	}
}

func TestCanonical(t *testing.T) {
	pub, _ := DecodeID(vectors[1].id)
	old, _ := EncodeBech32m("old", pub)
	tests := []struct{ in, want string }{
		{vectors[1].id, vectors[1].id},
		{strings.ToUpper(vectors[1].id), vectors[1].id},
		{old, ""},
		{"pop1nope", ""},
	}
	for _, tt := range tests {
		got, err := Canonical(tt.in)
		if got != tt.want || (err == nil) != (tt.want != "") {
			t.Errorf("Canonical(%q) = %q, %v", tt.in, got, err)
		}
	}
}

func TestEncodeID(t *testing.T) {
	if _, err := EncodeID(make([]byte, 31)); !errors.Is(err, ErrInvalidID) {
		t.Fatalf("err = %v", err)
	}
}

func TestBech32mVectors(t *testing.T) {
	valid := []string{
		"A1LQFN3A",
		"a1lqfn3a",
		"an83characterlonghumanreadablepartthatcontainsthetheexcludedcharactersbioandnumber11sg7hg6",
		"abcdef1l7aum6echk45nj3s0wdvt2fg8x9yrzpqzd3ryx",
		"11llllllllllllllllllllllllllllllllllllllllllllllllllllllllllllllllllllllllllllllllllludsr8",
		"split1checkupstagehandshakeupstreamerranterredcaperredlc445v",
		"?1v759aa",
	}
	for _, s := range valid {
		t.Run(s, func(t *testing.T) {
			hrp, data, err := DecodeBech32m(s)
			if err != nil {
				t.Fatal(err)
			}
			again, err := encode5(hrp, data)
			if err != nil || again != strings.ToLower(s) {
				t.Fatalf("re-encoded %q, %v", again, err)
			}
		})
	}
	invalid := []string{
		"\x201xj0phk",
		"\x7f1g6xzxy",
		"\x801vctc34",
		"an84characterslonghumanreadablepartthatcontainsthetheexcludedcharactersbioandnumber11d6pts4",
		"qyrz8wqd2c9m",
		"1qyrz8wqd2c9m",
		"y1b0jsk6g",
		"lt1igcx5c0",
		"in1muywd",
		"mm1crxm3i",
		"au1s5cgom",
		"M1VUXWEZ",
		"16plkw9",
		"1p2gdwpf",
		"a1lqfn3q",
		"abcdef1qpzry9x8gf2tvdw0s3jn54khce6mua7lmqqqxw",
	}
	for _, s := range invalid {
		t.Run("invalid", func(t *testing.T) {
			if _, _, err := DecodeBech32m(s); !errors.Is(err, ErrBech32) {
				t.Fatalf("%q: err = %v", s, err)
			}
		})
	}
}

func TestShort(t *testing.T) {
	pub, _ := DecodeID(vectors[0].id)
	other, _ := EncodeBech32m("other", pub)
	tests := []struct{ in, want string }{
		{vectors[0].id, "pop1l0pu…s6cv"},
		{other, other[:10] + "…" + other[len(other)-4:]},
		{"pop1abc", "pop1abc"},
		{"nonsense", "nonsense"},
	}
	for _, tt := range tests {
		if got := Short(tt.in); got != tt.want {
			t.Errorf("Short(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func FuzzParseMnemonic(f *testing.F) {
	for _, v := range vectors {
		f.Add(v.mnemonic)
	}
	f.Add("")
	f.Add("abandon abandon")
	f.Add(strings.ToUpper(vectors[1].mnemonic))
	f.Fuzz(func(t *testing.T, phrase string) {
		m, err := ParseMnemonic(phrase)
		if err != nil {
			return
		}
		again, err := ParseMnemonic(m)
		if err != nil || again != m {
			t.Fatalf("normalized phrase does not round trip: %v", err)
		}
	})
}

func FuzzDecodeID(f *testing.F) {
	for _, v := range vectors {
		f.Add(v.id)
	}
	f.Add("")
	f.Add("pop1")
	pub, _ := DecodeID(vectors[0].id)
	old, _ := EncodeBech32m("old", pub)
	f.Add(old)
	f.Fuzz(func(t *testing.T, s string) {
		pub, err := DecodeID(s)
		if err != nil {
			if !errors.Is(err, ErrInvalidID) {
				t.Fatalf("err = %v", err)
			}
			return
		}
		enc, err := EncodeID(pub)
		if err != nil {
			t.Fatal(err)
		}
		back, err := DecodeID(enc)
		if err != nil || !bytes.Equal(back, pub) {
			t.Fatalf("re-encoded ID does not decode to the same key: %v", err)
		}
	})
}

func TestDeriveKeyUnlinkable(t *testing.T) {
	phrase := vectors[1].mnemonic
	ident, err := FromMnemonic(phrase)
	if err != nil {
		t.Fatal(err)
	}
	other, err := DeriveKey(phrase, "popcan-test/ed25519/v1")
	if err != nil {
		t.Fatal(err)
	}
	if ident.PublicKey().Equal(other.Public()) {
		t.Fatal("another info string gives the ID key")
	}
	again, err := DeriveKey(strings.ToUpper(phrase), "popcan-test/ed25519/v1")
	if err != nil || !again.Equal(other) {
		t.Fatalf("derivation is not stable: %v", err)
	}
	same, err := DeriveKey(phrase, KeyInfo)
	if err != nil || !ident.PublicKey().Equal(same.Public()) {
		t.Fatalf("the ID info differs from FromMnemonic: %v", err)
	}
	if _, err := DeriveKey("abandon", KeyInfo); err == nil {
		t.Fatal("derived from a bad phrase")
	}
	if _, err := DeriveKey(phrase, ""); !errors.Is(err, ErrDerive) {
		t.Fatalf("empty info: %v", err)
	}
}
