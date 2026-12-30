package tickets

import (
	"bytes"
	"crypto/hpke"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/sign"
)

func FuzzCheck(f *testing.F) {
	f.Add(sealedLetter(f, textLetter()))
	f.Add([]byte(`{"key":"","sealed":"","suite":"","v":1}`))
	f.Add([]byte(`{}`))
	f.Fuzz(func(t *testing.T, body []byte) {
		r, err := decodeRequest(body)
		if err != nil {
			return
		}
		if again, err := bundle.Marshal(r); err != nil || !bytes.Equal(again, body) {
			t.Fatalf("a second form of one request: %q", body)
		}
	})
}

func FuzzOpen(f *testing.F) {
	for _, l := range letters(f) {
		f.Add(encoded(f, l))
	}
	for _, plain := range futureLetters(f) {
		f.Add(plain)
	}
	f.Add([]byte(`{"v":1} {}`))
	alice, keys := ident(f, aliceWords), []hpke.PrivateKey{coreKey(f, "now")}
	path := Path(alice.ID())
	f.Fuzz(func(t *testing.T, plain []byte) {
		if len(plain) == 0 || len(plain) > MaxLetter {
			return
		}
		body := rawLetter(t, plain)
		r := post(t, alice, body, now)
		_, _, l, err := Open(keys, http.MethodPost, path, r.Header, body, now)
		if err != nil {
			if !errors.Is(err, ErrInvalid) {
				t.Fatal(err)
			}
			return
		}
		if l.Kind != "" && l.validate(true) != nil || l.validateHead() != nil {
			t.Fatalf("opened an invalid letter: %+v", l)
		}
	})
}

func FuzzOpenRequest(f *testing.F) {
	alice := ident(f, aliceWords)
	raw, err := os.ReadFile(filepath.Join("testdata", "letters.golden.json"))
	if err != nil {
		f.Fatal(err)
	}
	var stored []sent
	if err := json.Unmarshal(raw, &stored); err != nil {
		f.Fatal(err)
	}
	body := []byte(stored[0].Body)
	f.Add(http.MethodPost, stored[0].Target, alice.ID(), stored[0].SentAt, stored[0].Signature, body)
	f.Add("GET", "/v2/ids//tickets", "", "", "", []byte(nil))
	keys := []hpke.PrivateKey{coreKey(f, "now")}
	f.Fuzz(func(t *testing.T, method, target, popID, sentAt, signature string, b []byte) {
		h := http.Header{}
		h.Set(sign.HeaderID, popID)
		h.Set(sign.HeaderSentAt, sentAt)
		h.Set(sign.HeaderSignature, signature)
		got, _, _, err := Open(keys, method, target, h, b, now)
		if err == nil && (got != alice.ID() || !bytes.Equal(b, body)) {
			t.Fatal("opened a letter nobody signed")
		}
	})
}

func FuzzVerifyBox(f *testing.F) {
	good := sealedBox(f, contents())
	f.Add(good, false)
	f.Add(payloadOf(f, good), true)
	f.Add([]byte(`{"v":1}`), true)
	f.Fuzz(func(t *testing.T, raw []byte, sign bool) {
		if sign {
			raw = signedAs(t, bundle.KindBox, raw)
		}
		if b, err := VerifyBox(pub(rootKey), raw, now); err == nil && b.Validate() != nil {
			t.Fatal("verified an invalid box")
		}
	})
}

func payloadOf(f *testing.F, raw []byte) []byte {
	e, err := bundle.DecodeEnvelope(raw)
	if err != nil {
		f.Fatal(err)
	}
	return e.Payload
}

func FuzzOpenBox(f *testing.F) {
	plain, err := bundle.Marshal(contents())
	if err != nil {
		f.Fatal(err)
	}
	f.Add(plain)
	f.Add(futureContents(f))
	f.Add([]byte(`{"got":null,"threads":null,"v":1}`))
	f.Add([]byte(`{"got":[],"got":[],"threads":[],"v":1}`))
	f.Fuzz(func(t *testing.T, plain []byte) {
		if len(plain) > MaxContents {
			return
		}
		_, c, err := openAlice(t, rawBox(t, plain, nil))
		if err != nil {
			if !errors.Is(err, ErrInvalid) {
				t.Fatal(err)
			}
			return
		}
		if c.validate(true) != nil {
			t.Fatalf("opened invalid contents: %+v", c)
		}
	})
}

func FuzzClean(f *testing.F) {
	f.Add(" a\r\nb\t\u202ec\xff ")
	f.Add("\u200b\n")
	f.Fuzz(func(t *testing.T, text string) {
		got := Clean(text)
		if Clean(got) != got {
			t.Fatalf("cleaning twice differs: %q", got)
		}
		if raw, err := bundle.Marshal(got); err != nil || Size(got) != len(raw)-2 {
			t.Fatalf("size of %q", got)
		}
		if got != "" && Size(got) <= MaxText && !textOK(got) {
			t.Fatalf("a cleaned text is refused: %q", got)
		}
	})
}
