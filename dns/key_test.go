package dns

import (
	"crypto/ed25519"
	"errors"
	"strings"
	"testing"

	"github.com/popcan-app/contracts/id"
)

func TestDeriveKeyUnlinkable(t *testing.T) {
	k, err := DeriveKey(phrase)
	if err != nil {
		t.Fatal(err)
	}
	ident, err := id.FromMnemonic(phrase)
	if err != nil {
		t.Fatal(err)
	}
	if pubOf(k).Equal(ident.PublicKey()) {
		t.Fatal("the DNS key is the Popcan ID key")
	}
	again, err := id.DeriveKey(strings.ToUpper(phrase), KeyInfo)
	if err != nil || !again.Equal(k) {
		t.Fatalf("derivation is not stable: %v", err)
	}
	idKey, err := id.DeriveKey(phrase, id.KeyInfo)
	if err != nil || !pubOf(idKey).Equal(ident.PublicKey()) {
		t.Fatalf("id.DeriveKey with the ID info differs from FromMnemonic: %v", err)
	}
	if _, err := DeriveKey("abandon"); err == nil {
		t.Fatal("derived from a bad phrase")
	}
	if _, err := id.DeriveKey(phrase, ""); !errors.Is(err, id.ErrDerive) {
		t.Fatalf("empty info: %v", err)
	}
}

func TestKeyText(t *testing.T) {
	s := keyText(t, dnsKey)
	if len(s) != KeyTextLen {
		t.Fatalf("len %d", len(s))
	}
	got, err := ParseKey(s)
	if err != nil || !got.Equal(pubOf(dnsKey)) {
		t.Fatalf("round trip: %v", err)
	}
	small := make(ed25519.PublicKey, 32)
	small[0] = 1
	smallText := b64.EncodeToString(small)
	for _, bad := range []string{"", s[:42], s + "A", s[:42] + "=", strings.Replace(s, s[:1], "+", 1), " " + s[1:], smallText} {
		if _, err := ParseKey(bad); !errors.Is(err, ErrKey) {
			t.Fatalf("%q: %v", bad, err)
		}
	}
	if _, err := EncodeKey(small); !errors.Is(err, ErrKey) {
		t.Fatal("encoded a small-order key")
	}
}
