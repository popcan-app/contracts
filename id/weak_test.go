package id

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
)

func mustHex(t testing.TB, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

var smallOrder = []string{
	"0100000000000000000000000000000000000000000000000000000000000000",
	"ecffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
	"0000000000000000000000000000000000000000000000000000000000000000",
	"0000000000000000000000000000000000000000000000000000000000000080",
	"26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc05",
	"26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc85",
	"c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac037a",
	"c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac03fa",
}

func TestSmallOrderKeysAreForgeable(t *testing.T) {
	var rs [][]byte
	for _, h := range smallOrder {
		rs = append(rs, mustHex(t, h))
	}
	for _, h := range smallOrder {
		pub := ed25519.PublicKey(mustHex(t, h))
		forged := false
		for m := 0; m < 64 && !forged; m++ {
			msg := []byte("forged " + strconv.Itoa(m))
			for _, r := range rs {
				if ed25519.Verify(pub, msg, append(bytes.Clone(r), make([]byte, 32)...)) {
					forged = true
					break
				}
			}
		}
		if !forged {
			t.Fatalf("%s is not a small-order point", h)
		}
	}
}

func TestWeakKeysRejected(t *testing.T) {
	nonCanonical := "eeffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f"
	for _, h := range append(append([]string{}, smallOrder...), nonCanonical,
		"0100000000000000000000000000000000000000000000000000000000000080",
		"edffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f") {
		pub := ed25519.PublicKey(mustHex(t, h))
		s, err := EncodeBech32m(HRP, pub)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := DecodeID(s); !errors.Is(err, ErrInvalidID) {
			t.Errorf("DecodeID accepted weak key %s", h)
		}
		if _, err := EncodeID(pub); !errors.Is(err, ErrInvalidID) {
			t.Errorf("EncodeID accepted weak key %s", h)
		}
	}
}

func TestIdentityNeverFormatsSecrets(t *testing.T) {
	i, err := FromMnemonic(vectors[1].mnemonic)
	if err != nil {
		t.Fatal(err)
	}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q"} {
		for _, v := range []any{i, *i} {
			out := fmt.Sprintf(verb, v)
			if strings.Contains(out, "legal") || strings.Contains(out, "winner") || !strings.Contains(out, i.ID()) {
				t.Fatalf("%s of %T = %q", verb, v, out)
			}
		}
	}
}
