package contractstest

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/ingest"
	"github.com/popcan-app/contracts/sign"
)

func Epoch() time.Time { return time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC) }

func fixtureKey(label string) ed25519.PrivateKey {
	seed := sha256.Sum256([]byte("contractstest fixture key, never use outside tests: " + label))
	return ed25519.NewKeyFromSeed(seed[:])
}

func RootKey() ed25519.PrivateKey   { return fixtureKey("root") }
func BundleKey() ed25519.PrivateKey { return fixtureKey("bundle") }
func CoreKey() ed25519.PrivateKey   { return fixtureKey("core") }

func Public(k ed25519.PrivateKey) ed25519.PublicKey {
	if len(k) != ed25519.PrivateKeySize {
		return nil
	}
	pub, _ := k.Public().(ed25519.PublicKey)
	return pub
}

func Identity(n int) (*id.Identity, error) {
	seed := sha256.Sum256([]byte("contractstest identity " + strconv.Itoa(n)))
	m, err := id.MnemonicFromEntropy(seed[:id.EntropyBytes])
	if err != nil {
		return nil, err
	}
	return id.FromMnemonic(m)
}

func Cert(key ed25519.PrivateKey, purpose string) (bundle.Certificate, error) {
	return bundle.IssueCert(RootKey(), bundle.RootCert{
		V:         bundle.CertVersion,
		KeyPublic: Public(key),
		Purpose:   purpose,
		NotBefore: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:  time.Date(2036, 1, 1, 0, 0, 0, 0, time.UTC),
	})
}

func Seal(doc bundle.Document) ([]byte, error) {
	c, err := Cert(BundleKey(), bundle.PurposeBundle)
	if err != nil {
		return nil, err
	}
	e, err := bundle.Seal(BundleKey(), c, doc)
	if err != nil {
		return nil, err
	}
	return e.Encode()
}

func Bundle(version int64) bundle.Bundle {
	return bundle.Bundle{
		V:        bundle.FormatVersion,
		Version:  version,
		Channel:  "stable",
		IssuedAt: Epoch(),
		Support:  bundle.Support{SiteURL: "https://pay.example.test"},
		Edges:    []bundle.Edge{{URL: "https://edge.example.test", Weight: 1}},
	}
}

func State(popID string, revision int64) bundle.State {
	return bundle.State{
		V:        bundle.FormatVersion,
		ID:       popID,
		Revision: revision,
		IssuedAt: Epoch(),
	}
}

func Batch(seq int64, date string) ingest.Batch {
	return ingest.Batch{
		V:        ingest.Version,
		Instance: "in_contractstest1",
		Seq:      seq,
		Server:   ingest.Server{Version: "0.0.0-test", Bundle: 0, Channel: "stable"},
		Days: []ingest.Day{{
			Date:     date,
			Online:   true,
			Counters: map[string]int64{"devices.online_minutes": 60},
			Gauges:   map[string]int64{"devices.count": 1},
		}},
	}
}

func BatchRequest(ctx context.Context, s sign.Signer, b ingest.Batch, now time.Time, compress bool) (*http.Request, error) {
	body, err := json.Marshal(b)
	if err != nil {
		return nil, err
	}
	encoding := ""
	if compress {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		if _, err := zw.Write(body); err != nil {
			return nil, err
		}
		if err := zw.Close(); err != nil {
			return nil, err
		}
		body, encoding = buf.Bytes(), "gzip"
	}
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, ingest.PathBatches, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if encoding != "" {
		r.Header.Set("Content-Encoding", encoding)
	}
	sign.SignRequest(r, s, body, now)
	return r, nil
}

func SignedGet(ctx context.Context, s sign.Signer, target string, now time.Time) *http.Request {
	r := httptest.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	sign.SignRequest(r, s, nil, now)
	return r
}
