package dns

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/sign"
)

var (
	regRoot   = key(7)
	regBundle = key(8)
)

func regCert(t testing.TB, k ed25519.PrivateKey, purpose string) bundle.Certificate {
	t.Helper()
	c, err := bundle.IssueCert(regRoot, bundle.RootCert{
		V: bundle.CertVersion, KeyPublic: pubOf(k), Purpose: purpose,
		NotBefore: t0.Add(-24 * time.Hour), NotAfter: t0.Add(365 * 24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func statusDoc(t testing.TB) StatusDoc {
	st := status()
	return StatusDoc{V: Version, Key: keyText(t, dnsKey), Name: st.Name, Revision: 3, IssuedAt: t0, Status: &st}
}

func sealed(t testing.TB, d StatusDoc) []byte {
	t.Helper()
	raw, err := SealStatus(regBundle, regCert(t, regBundle, bundle.PurposeBundle), d)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestStatusEnvelopeGolden(t *testing.T) {
	released := StatusDoc{V: Version, Key: keyText(t, dnsKey), Name: "kitchen", Revision: 9, IssuedAt: t0, Released: true}
	got, err := json.MarshalIndent(map[string]string{
		"status":   string(sealed(t, statusDoc(t))),
		"released": string(sealed(t, released)),
	}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	path := filepath.Join("testdata", "status-envelopes.json")
	if *updateGolden {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("status envelopes differ from the golden file (go test ./dns -update if intended)")
	}
	d, err := OpenStatus(sealed(t, statusDoc(t)), pubOf(regRoot), t0)
	if err != nil || d.Status == nil || d.Status.Seq != 7 || d.Key != keyText(t, dnsKey) {
		t.Fatalf("open: %+v %v", d, err)
	}
}

func remarshal(t *testing.T, raw []byte, fn func(m map[string]any)) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	fn(m)
	out, err := bundle.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestOpenStatusAttacks(t *testing.T) {
	good := sealed(t, statusDoc(t))
	coreCert := regCert(t, regBundle, bundle.PurposeCore)
	coreCertJSON, _ := json.Marshal(coreCert)
	var coreCertMap map[string]any
	_ = json.Unmarshal(coreCertJSON, &coreCertMap)
	foreign := func() []byte {
		other := key(9)
		c, err := bundle.IssueCert(other, bundle.RootCert{V: bundle.CertVersion, KeyPublic: pubOf(regBundle), Purpose: bundle.PurposeBundle, NotBefore: t0.Add(-time.Hour), NotAfter: t0.Add(time.Hour)})
		if err != nil {
			t.Fatal(err)
		}
		raw, err := SealStatus(regBundle, c, statusDoc(t))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}()
	cases := []struct {
		name string
		raw  []byte
		now  time.Time
		want error
	}{
		{"foreign root", foreign, t0, ErrSignature},
		{"expired cert", good, t0.Add(400 * 24 * time.Hour), ErrSignature},
		{"core purpose", remarshal(t, good, func(m map[string]any) { m["cert"] = coreCertMap }), t0, ErrSignature},
		{"other kind", remarshal(t, good, func(m map[string]any) { m["kind"] = "dns-zone" }), t0, ErrMalformed},
		{"version", remarshal(t, good, func(m map[string]any) { m["v"] = 2 }), t0, ErrVersion},
		{"unknown field", remarshal(t, good, func(m map[string]any) { m["extra"] = 1 }), t0, ErrMalformed},
		{"tampered payload", remarshal(t, good, func(m map[string]any) {
			p, _ := json.Marshal(append([]byte(nil), []byte(`{"v":1}`)...))
			var s string
			_ = json.Unmarshal(p, &s)
			m["payload"] = s
		}), t0, ErrSignature},
		{"whitespace", append([]byte(" "), good...), t0, ErrMalformed},
		{"trailing", append(bytes.Clone(good), ' '), t0, ErrMalformed},
		{"oversized", bytes.Repeat([]byte("{"), MaxStatusEnvelope+1), t0, ErrTooLarge},
		{"empty", nil, t0, ErrMalformed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := OpenStatus(c.raw, pubOf(regRoot), c.now); !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
	if _, err := OpenStatus(good, nil, t0); !errors.Is(err, ErrKey) {
		t.Fatalf("no root: %v", err)
	}
}

func TestSealStatusRefusals(t *testing.T) {
	c := regCert(t, regBundle, bundle.PurposeBundle)
	if _, err := SealStatus(otherKey, c, statusDoc(t)); !errors.Is(err, ErrKey) {
		t.Fatalf("key not in cert: %v", err)
	}
	if _, err := SealStatus(regBundle, regCert(t, regBundle, bundle.PurposeCore), statusDoc(t)); !errors.Is(err, ErrKey) {
		t.Fatalf("core cert: %v", err)
	}
	both := statusDoc(t)
	both.Released = true
	if _, err := SealStatus(regBundle, c, both); err == nil {
		t.Fatal("released with status accepted")
	}
	mismatch := statusDoc(t)
	mismatch.Name = "kitchen"
	if _, err := SealStatus(regBundle, c, mismatch); err == nil {
		t.Fatal("status for another name accepted")
	}
	hostile := statusDoc(t)
	hostile.Name = "../etc"
	hostile.Status.Name = "../etc"
	if _, err := SealStatus(regBundle, c, hostile); err == nil {
		t.Fatal("hostile name accepted")
	}
}

func TestRegistrySignaturesNeverCross(t *testing.T) {
	for _, c := range sign.Contexts() {
		if strings.HasPrefix(c, ContextRegistry) || strings.HasPrefix(ContextRegistry, c) {
			t.Fatalf("%q and %q share a prefix", c, ContextRegistry)
		}
	}
	good := sealed(t, statusDoc(t))
	var env Envelope
	if err := json.Unmarshal(good, &env); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyUpdate(env.Payload, pubOf(regBundle)); err == nil {
		t.Fatal("status payload verified as an update")
	}
	u := mustUpdate(t, regBundle, update())
	forged := remarshal(t, good, func(m map[string]any) {
		var um map[string]any
		_ = json.Unmarshal(u, &um)
		m["signature"] = um["sig"]
	})
	if _, err := OpenStatus(forged, pubOf(regRoot), t0); err == nil {
		t.Fatal("update signature opened as a status")
	}
}

func TestSplitStatusList(t *testing.T) {
	good := sealed(t, statusDoc(t))
	two := []byte("[" + string(good) + "," + string(good) + "]")
	if l, err := SplitStatusList(two); err != nil || len(l) != 2 || !bytes.Equal(l[0], good) {
		t.Fatalf("two: %d %v", len(l), err)
	}
	if l, err := SplitStatusList([]byte("[]")); err != nil || len(l) != 0 {
		t.Fatalf("empty: %v", err)
	}
	for name, raw := range map[string][]byte{
		"three":    []byte("[" + string(good) + "," + string(good) + "," + string(good) + "]"),
		"object":   good,
		"scalar":   []byte(`[1]`),
		"trailing": []byte(`[] []`),
		"empty":    nil,
		"huge":     bytes.Repeat([]byte("["), MaxStatusAnswer+1),
	} {
		if _, err := SplitStatusList(raw); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}

func FuzzOpenStatus(f *testing.F) {
	f.Add(sealed(f, statusDoc(f)))
	f.Add([]byte(`{"v":1}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		d, err := OpenStatus(b, pubOf(regRoot), t0)
		if err != nil {
			return
		}
		if d.Validate() != nil {
			t.Fatal("opened an invalid status")
		}
	})
}

func FuzzSplitStatusList(f *testing.F) {
	f.Add([]byte("[" + string(sealed(f, statusDoc(f))) + "]"))
	f.Add([]byte(`[]`))
	f.Fuzz(func(t *testing.T, b []byte) {
		l, err := SplitStatusList(b)
		if err != nil {
			return
		}
		if len(l) > MaxStatusList {
			t.Fatal("list over the cap")
		}
	})
}
