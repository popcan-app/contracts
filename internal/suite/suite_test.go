package suite

import (
	"bytes"
	"testing"
)

func TestSealOpen(t *testing.T) {
	key, err := KEM().DeriveKeyPair(bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	other, err := KEM().DeriveKeyPair(bytes.Repeat([]byte{2}, 32))
	if err != nil {
		t.Fatal(err)
	}
	plain := []byte("plain")
	sealed, err := Seal(key.PublicKey(), []byte("info"), plain)
	if err != nil || len(sealed) != len(plain)+Overhead {
		t.Fatalf("%d bytes, %v", len(sealed), err)
	}
	if again, err := Seal(key.PublicKey(), []byte("info"), plain); err != nil || bytes.Equal(again, sealed) {
		t.Fatalf("sealed twice to the same bytes, %v", err)
	}
	if got, err := Open(key, []byte("info"), sealed); err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("%q, %v", got, err)
	}
	if _, err := Open(key, []byte("other"), sealed); err == nil {
		t.Fatal("opened under another info")
	}
	if _, err := Open(other, []byte("info"), sealed); err == nil {
		t.Fatal("opened with another key")
	}
	for _, at := range []int{0, EncapsulatedKey - 1, EncapsulatedKey, len(sealed) - 1} {
		bent := bytes.Clone(sealed)
		bent[at] ^= 1
		if _, err := Open(key, []byte("info"), bent); err == nil {
			t.Fatalf("opened with byte %d changed", at)
		}
	}
	if _, err := Open(key, []byte("info"), sealed[:EncapsulatedKey-1]); err == nil {
		t.Fatal("opened a cut document")
	}
}
