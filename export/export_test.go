package export

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hpke"
	"crypto/sha256"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/sign"
)

var update = flag.Bool("update", false, "rewrite golden files")

var now = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

func key(label string) ed25519.PrivateKey {
	seed := sha256.Sum256([]byte("export test key " + label))
	return ed25519.NewKeyFromSeed(seed[:])
}

func pub(k ed25519.PrivateKey) ed25519.PublicKey { return k.Public().(ed25519.PublicKey) }

var (
	rootKey   = key("root")
	bundleKey = key("bundle")
)

func cert(t testing.TB) bundle.Certificate {
	t.Helper()
	c, err := bundle.IssueCert(rootKey, bundle.RootCert{
		V: bundle.CertVersion, KeyPublic: pub(bundleKey), Purpose: bundle.PurposeBundle,
		NotBefore: now.AddDate(-1, 0, 0), NotAfter: now.AddDate(1, 0, 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func ident(t testing.TB, n byte) *id.Identity {
	t.Helper()
	m, err := id.MnemonicFromEntropy(bytes.Repeat([]byte{n}, id.EntropyBytes))
	if err != nil {
		t.Fatal(err)
	}
	i, err := id.FromMnemonic(m)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func recipient(t testing.TB, label string) hpke.PrivateKey {
	t.Helper()
	ikm := sha256.Sum256([]byte("export test recipient " + label))
	k, err := KEM().DeriveKeyPair(ikm[:])
	if err != nil {
		t.Fatal(err)
	}
	return k
}

var plain = []byte(`{"v":1,"id":"example","buckets":[]}`)

func sealed(t *testing.T, who *id.Identity, to hpke.PrivateKey, at time.Time) []byte {
	t.Helper()
	raw, err := Seal(bundleKey, cert(t), who.ID(), to.PublicKey(), plain, at)
	if err != nil {
		t.Fatal(err)
	}
	return raw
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
		t.Fatalf("%s changed; run go test ./export -update if intended", name)
	}
}

func TestGolden(t *testing.T) {
	cryptotest.SetGlobalRandom(t, 7)
	alice := ident(t, 1)
	to := recipient(t, "alice")
	req, err := EncodeRequest(to.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "request.golden.json", append(req, '\n'))
	raw := sealed(t, alice, to, now)
	golden(t, "export.golden.json", append(raw, '\n'))

	stored, err := os.ReadFile(filepath.Join("testdata", "export.golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := Open(pub(rootKey), bytes.TrimSpace(stored), now.Add(time.Hour), alice.ID())
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decrypt(d, to)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("golden export does not decrypt: %v", err)
	}
	if len(d.Sealed) < encSize+16 {
		t.Fatal("sealed shorter than the encapsulation")
	}
}

func TestRoundTrip(t *testing.T) {
	alice := ident(t, 1)
	to := recipient(t, "alice")
	req, err := EncodeRequest(to.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	pk, err := DecodeRequest(req)
	if err != nil {
		t.Fatal(err)
	}
	if RecipientHash(pk) != RecipientHash(to.PublicKey()) {
		t.Fatal("request round trip changed the key")
	}
	big := bytes.Repeat([]byte(`{"metric":"screen.rotations","value":1234},`), 50000)
	raw, err := Seal(bundleKey, cert(t), alice.ID(), pk, big, now)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Open(pub(rootKey), raw, now, strings.ToUpper(alice.ID()))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decrypt(d, to)
	if err != nil || !bytes.Equal(got, big) {
		t.Fatalf("round trip: %v", err)
	}
	if !d.ExpiresAt.Equal(now.Add(Lifetime)) {
		t.Fatal("lifetime")
	}
}

func resealed(t *testing.T, raw []byte, mutate func(*Document)) []byte {
	t.Helper()
	env, err := bundle.DecodeEnvelope(raw)
	if err != nil {
		t.Fatal(err)
	}
	var d Document
	if err := json.Unmarshal(env.Payload, &d); err != nil {
		t.Fatal(err)
	}
	mutate(&d)
	payload, err := bundle.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return signedPayload(t, payload)
}

func signedPayload(t testing.TB, payload []byte) []byte {
	t.Helper()
	sig, err := sign.Sign(bundleKey, sign.ContextBundle, append([]byte("export\n"), payload...))
	if err != nil {
		t.Fatal(err)
	}
	e := bundle.Envelope{Kind: bundle.KindExport, Payload: payload, Signature: sig, Cert: cert(t)}
	out, err := e.Encode()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func payloadOf(t testing.TB, raw []byte) []byte {
	t.Helper()
	env, err := bundle.DecodeEnvelope(raw)
	if err != nil {
		t.Fatal(err)
	}
	return env.Payload
}

func TestOpenFutureExport(t *testing.T) {
	cryptotest.SetGlobalRandom(t, 11)
	alice, to := ident(t, 1), recipient(t, "alice")
	payload := payloadOf(t, sealed(t, alice, to, now))
	later := append([]byte(`{ "parts": [{"ratio": 0.5}, null], "Suite": "another", `), payload[1:]...)
	golden(t, "export.future.golden.json", append(signedPayload(t, later), '\n'))
	stored, err := os.ReadFile(filepath.Join("testdata", "export.future.golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := Open(pub(rootKey), stored, now, alice.ID())
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Decrypt(d, to); err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("future export does not decrypt: %v", err)
	}
}

func TestVerifyPayloads(t *testing.T) {
	alice, to := ident(t, 1), recipient(t, "alice")
	payload := payloadOf(t, sealed(t, alice, to, now))
	swap := func(from, into string) []byte {
		out := bytes.Replace(bytes.Clone(payload), []byte(from), []byte(into), 1)
		if bytes.Equal(out, payload) {
			t.Fatalf("payload has no %s", from)
		}
		return out
	}
	tests := []struct {
		name    string
		payload []byte
		err     error
	}{
		{"as sealed", payload, nil},
		{"unknown field", swap(`{`, `{"parts":[1.5],`), nil},
		{"duplicate id", swap(`{`, `{"id":"`+alice.ID()+`",`), ErrDocument},
		{"duplicate key in an unknown field", swap(`{`, `{"parts":{"a":1,"a":1},`), ErrDocument},
		{"another suite", swap(Suite, "mlkem1024-later"), ErrDocument},
		{"version 2", swap(`"v":1`, `"v":2`), ErrDocument},
		{"version as text", swap(`"v":1`, `"v":"1"`), ErrDocument},
		{"suite in another case only", swap(`"suite"`, `"Suite"`), ErrDocument},
		{"trailing data", append(bytes.Clone(payload), '1'), ErrDocument},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Verify(pub(rootKey), signedPayload(t, tt.payload), now); !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
		})
	}
}

func FuzzVerifyPayload(f *testing.F) {
	raw, err := os.ReadFile(filepath.Join("testdata", "export.golden.json"))
	if err != nil {
		f.Fatal(err)
	}
	payload := payloadOf(f, raw)
	f.Add(payload)
	f.Add(append([]byte(`{"parts":[1.5],`), payload[1:]...))
	f.Add(append([]byte(`{"v":2,`), payload[1:]...))
	f.Add([]byte(`{"v":1}`))
	f.Fuzz(func(t *testing.T, payload []byte) {
		d, err := Verify(pub(rootKey), signedPayload(t, payload), now)
		if err == nil && (d.Validate() != nil || !jsontext.Value(payload).IsValid()) {
			t.Fatal("verified an invalid document")
		}
	})
}

func TestAttacks(t *testing.T) {
	alice, bob := ident(t, 1), ident(t, 2)
	to := recipient(t, "alice")
	good := sealed(t, alice, to, now)
	otherRoot := key("other root")
	tests := []struct {
		name    string
		raw     func() []byte
		root    ed25519.PublicKey
		at      time.Time
		want    string
		priv    hpke.PrivateKey
		openErr error
		decErr  error
	}{
		{"other id", func() []byte { return good }, pub(rootKey), now, bob.ID(), to, ErrWrongID, nil},
		{"expired", func() []byte { return good }, pub(rootKey), now.Add(Lifetime), alice.ID(), to, ErrExpired, nil},
		{"wrong root", func() []byte { return good }, pub(otherRoot), now, alice.ID(), to, bundle.ErrCert, nil},
		{"flipped ciphertext byte", func() []byte {
			return resealed(t, good, func(d *Document) { d.Sealed[len(d.Sealed)-1] ^= 1 })
		}, pub(rootKey), now, alice.ID(), to, nil, ErrDecrypt},
		{"moved issue time", func() []byte {
			return resealed(t, good, func(d *Document) {
				d.IssuedAt = d.IssuedAt.Add(time.Hour)
				d.ExpiresAt = d.ExpiresAt.Add(time.Hour)
			})
		}, pub(rootKey), now, alice.ID(), to, nil, ErrDecrypt},
		{"relabelled for another id", func() []byte {
			return resealed(t, good, func(d *Document) { d.ID = bob.ID() })
		}, pub(rootKey), now, bob.ID(), to, nil, ErrDecrypt},
		{"another recipient", func() []byte { return good }, pub(rootKey), now, alice.ID(), recipient(t, "mallory"), nil, ErrRecipient},
		{"lifetime stretched", func() []byte {
			return resealed(t, good, func(d *Document) { d.ExpiresAt = d.ExpiresAt.Add(time.Hour) })
		}, pub(rootKey), now, alice.ID(), to, ErrDocument, nil},
		{"oversized", func() []byte { return append(bytes.Clone(good), bytes.Repeat([]byte(" "), MaxDocument)...) }, pub(rootKey), now, alice.ID(), to, ErrTooLarge, nil},
		{"state envelope", func() []byte {
			e, err := bundle.Seal(bundleKey, cert(t), bundle.State{V: bundle.FormatVersion, ID: alice.ID(), Revision: 1, IssuedAt: now})
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := e.Encode()
			return raw
		}, pub(rootKey), now, alice.ID(), to, ErrDocument, nil},
		{"tampered signature", func() []byte {
			env, _ := bundle.DecodeEnvelope(good)
			env.Signature[0] ^= 1
			raw, _ := env.Encode()
			return raw
		}, pub(rootKey), now, alice.ID(), to, bundle.ErrSignature, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := Open(tt.root, tt.raw(), tt.at, tt.want)
			if !errors.Is(err, tt.openErr) {
				t.Fatalf("open: %v, want %v", err, tt.openErr)
			}
			if err != nil {
				return
			}
			if _, err := Decrypt(d, tt.priv); !errors.Is(err, tt.decErr) {
				t.Fatalf("decrypt: %v, want %v", err, tt.decErr)
			}
		})
	}
}

func TestSealRefuses(t *testing.T) {
	alice := ident(t, 1)
	to := recipient(t, "alice")
	if _, err := Seal(bundleKey, cert(t), "pop1nope", to.PublicKey(), plain, now); !errors.Is(err, ErrWrongID) {
		t.Fatalf("bad id: %v", err)
	}
	if _, err := Seal(bundleKey, cert(t), alice.ID(), nil, plain, now); !errors.Is(err, ErrKey) {
		t.Fatalf("no key: %v", err)
	}
	x, err := hpke.DHKEM(ecdh.X25519()).GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Seal(bundleKey, cert(t), alice.ID(), x.PublicKey(), plain, now); !errors.Is(err, ErrKey) {
		t.Fatalf("other suite: %v", err)
	}
	if _, err := EncodeRequest(x.PublicKey()); !errors.Is(err, ErrKey) {
		t.Fatalf("other suite request: %v", err)
	}
	if _, err := Seal(bundleKey, cert(t), alice.ID(), to.PublicKey(), make([]byte, MaxPlaintext+1), now); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("huge plaintext: %v", err)
	}
	noise := make([]byte, MaxSealed)
	for i := range noise {
		noise[i] = byte(i*7919 + i>>3)
	}
	sum := sha256.New()
	for i := 0; i < len(noise); i += 32 {
		sum.Write(noise[i : i+1])
		copy(noise[i:], sum.Sum(nil))
	}
	if _, err := Seal(bundleKey, cert(t), alice.ID(), to.PublicKey(), noise, now); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("incompressible plaintext above the cap: %v", err)
	}
	if _, err := Seal(key("not the bundle key"), cert(t), alice.ID(), to.PublicKey(), plain, now); !errors.Is(err, bundle.ErrKey) {
		t.Fatalf("wrong signing key: %v", err)
	}
}

func TestDecodeRequestRefuses(t *testing.T) {
	to := recipient(t, "alice")
	good, err := EncodeRequest(to.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	var r Request
	if err := json.Unmarshal(good, &r); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		body string
		err  error
	}{
		{"empty", "", ErrRequest},
		{"not json", "recipient", ErrRequest},
		{"whitespace", strings.Replace(string(good), ",", ", ", 1), ErrRequest},
		{"unsorted", `{"v":1,"recipient":"` + r.Recipient + `"}`, ErrRequest},
		{"unknown field", `{"extra":1,"recipient":"` + r.Recipient + `","v":1}`, ErrRequest},
		{"version 2", `{"recipient":"` + r.Recipient + `","v":2}`, ErrRequest},
		{"padded base64", `{"recipient":"` + r.Recipient + `==","v":1}`, ErrKey},
		{"standard base64", `{"recipient":"` + strings.NewReplacer("-", "+", "_", "/").Replace(r.Recipient) + `x","v":1}`, ErrKey},
		{"short key", `{"recipient":"` + r.Recipient[:100] + `","v":1}`, ErrKey},
		{"x25519 only", `{"recipient":"` + r.Recipient[len(r.Recipient)-43:] + `","v":1}`, ErrKey},
		{"oversized", `{"recipient":"` + strings.Repeat("A", MaxRequest) + `","v":1}`, ErrRequest},
		{"trailing", string(good) + "{}", ErrRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := DecodeRequest([]byte(tt.body)); !errors.Is(err, tt.err) {
				t.Fatalf("got %v, want %v", err, tt.err)
			}
		})
	}
}

func TestSignedRead(t *testing.T) {
	alice, bob := ident(t, 1), ident(t, 2)
	mux := http.NewServeMux()
	var got string
	var gotErr error
	mux.HandleFunc("GET /v2/ids/{id}/export", func(w http.ResponseWriter, r *http.Request) {
		got, gotErr = VerifyRead(r, now, sign.Window)
	})
	tests := []struct {
		name   string
		path   string
		signer *id.Identity
		ingest bool
		err    error
	}{
		{"owner", Path(alice.ID()), alice, false, nil},
		{"owner, upper-case path", Path(strings.ToUpper(alice.ID())), alice, false, nil},
		{"other id reads", Path(alice.ID()), bob, false, sign.ErrSignature},
		{"ingest signature", Path(alice.ID()), alice, true, sign.ErrSignature},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, tt.path, nil)
			if tt.ingest {
				sign.SignRequest(r, tt.signer, nil, now)
			} else if err := SignRead(r, tt.signer, now); err != nil {
				t.Fatal(err)
			}
			mux.ServeHTTP(httptest.NewRecorder(), r)
			if !errors.Is(gotErr, tt.err) {
				t.Fatalf("got %v, want %v", gotErr, tt.err)
			}
			if gotErr == nil && got != alice.ID() {
				t.Fatal("signer")
			}
		})
	}
}

func FuzzDecodeRequest(f *testing.F) {
	to := recipient(f, "alice")
	good, _ := EncodeRequest(to.PublicKey())
	f.Add(good)
	f.Add([]byte(`{"recipient":"","v":1}`))
	f.Fuzz(func(t *testing.T, body []byte) {
		pk, err := DecodeRequest(body)
		if err != nil {
			return
		}
		again, err := EncodeRequest(pk)
		if err != nil || !bytes.Equal(again, body) {
			t.Fatal("decoded request does not re-encode to itself")
		}
	})
}

func FuzzVerify(f *testing.F) {
	raw, err := os.ReadFile(filepath.Join("testdata", "export.golden.json"))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(bytes.TrimSpace(raw))
	f.Add([]byte(`{"kind":"export"}`))
	c := cert(f)
	f.Fuzz(func(t *testing.T, raw []byte) {
		if d, err := Verify(pub(rootKey), raw, now); err == nil && d.Validate() != nil {
			t.Fatal("verified an invalid document")
		}
		var d Document
		if json.Unmarshal(raw, &d) != nil {
			return
		}
		e, err := bundle.Seal(bundleKey, c, d)
		if err != nil {
			return
		}
		signed, err := e.Encode()
		if err != nil {
			return
		}
		if got, err := Verify(pub(rootKey), signed, now); err == nil {
			_, _ = Decrypt(got, recipient(t, "alice"))
		}
	})
}
