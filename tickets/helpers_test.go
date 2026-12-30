package tickets

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hpke"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/internal/suite"
	"github.com/popcan-app/contracts/sign"
)

var update = flag.Bool("update", false, "rewrite golden files")

const (
	aliceWords = "legal winner thank year wave sausage worth useful legal winner thank yellow"
	bobWords   = "zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo wrong"
)

var (
	now       = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	rootKey   = signingKey("root")
	bundleKey = signingKey("bundle")
)

func signingKey(label string) ed25519.PrivateKey {
	seed := sha256.Sum256([]byte("tickets test key " + label))
	return ed25519.NewKeyFromSeed(seed[:])
}

var idents, serverKeys sync.Map

func once[T any](known *sync.Map, words string, make func() (T, error)) (T, error) {
	if v, ok := known.Load(words); ok {
		return v.(T), nil
	}
	v, err := make()
	if err == nil {
		known.Store(words, v)
	}
	return v, err
}

func pub(k ed25519.PrivateKey) ed25519.PublicKey { return k.Public().(ed25519.PublicKey) }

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

func ident(t testing.TB, words string) *id.Identity {
	t.Helper()
	i, err := once(&idents, words, func() (*id.Identity, error) { return id.FromMnemonic(words) })
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func serverKey(t testing.TB, words string) hpke.PrivateKey {
	t.Helper()
	k, err := once(&serverKeys, words, func() (hpke.PrivateKey, error) { return ServerKey(words) })
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func coreKey(t testing.TB, label string) hpke.PrivateKey {
	t.Helper()
	seed := sha256.Sum256([]byte("tickets test core " + label))
	k, err := suite.KEM().NewPrivateKey(seed[:])
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func fixedID(label string) string {
	sum := sha256.Sum256([]byte(label))
	return b32.EncodeToString(sum[:idBytes])
}

func textLetter() Letter {
	return Letter{
		V: Version, ID: fixedID("letter text"), Kind: KindText, At: now, Ticket: fixedID("ticket one"), Topic: bundle.TopicPhone,
		Text: "The phone stays black.\nI restarted it \"twice\".",
		About: &About{
			Version: "0.9.1", Articles: []string{"phone-does-not-start"},
			Checks: []CheckResult{{ID: "phone.running", Result: ResultFail}, {ID: "host.disk", Result: ResultOK}},
		},
	}
}

func letters(t testing.TB) []Letter {
	return []Letter{
		textLetter(),
		{V: Version, ID: fixedID("letter close"), Kind: KindClose, At: now.Add(-time.Minute), Ticket: fixedID("ticket one")},
		{V: Version, ID: fixedID("letter delete"), Kind: KindDelete, At: now.Add(-time.Minute), Ticket: fixedID("ticket one")},
		{V: Version, ID: fixedID("letter hello"), Kind: KindHello, At: now.Add(-time.Minute), Public: serverKey(t, aliceWords).PublicKey().Bytes()},
		{V: Version, ID: fixedID("letter receipt"), Kind: KindReceipt, At: now.Add(-time.Minute), Got: []string{fixedID("answer one"), fixedID("answer two")}},
	}
}

func contents() Contents {
	return Contents{
		V: Version,
		Got: []Got{
			{ID: fixedID("letter text")},
			{ID: fixedID("letter late"), Why: WhyDate},
		},
		Threads: []Thread{
			{Ticket: fixedID("ticket one"), Topic: bundle.TopicPhone, State: StateWaitsYou, Said: 7, Messages: []Message{
				{ID: fixedID("answer one"), At: now.Add(-2 * time.Hour), Text: "Which version is it?"},
				{ID: fixedID("answer two"), At: now.Add(-time.Hour), Text: "Please update.\nThen try again.", New: true},
			}},
			{Ticket: fixedID("ticket two"), Ours: true, Topic: bundle.TopicSecurity, State: StateWaitsUs, Said: 1},
			{Ticket: fixedID("ticket three"), Topic: bundle.TopicOther, State: StateClosed, ClosedBy: ByYou, ReopenUntil: now.AddDate(0, 0, 3)},
			{Ticket: fixedID("ticket four"), Topic: bundle.TopicApps, State: StateDeleted, ClosedBy: ByTime, Said: 2},
		},
	}
}

func sealedLetter(t testing.TB, l Letter) []byte {
	t.Helper()
	body, err := Seal(PublicKey(coreKey(t, "now")), ident(t, aliceWords).ID(), l)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func rawLetter(t testing.TB, plain []byte) []byte {
	t.Helper()
	key := PublicKey(coreKey(t, "now"))
	keyID := KeyID(key.Public)
	sealed, err := sealTo(key.Public, info(letterInfo, ident(t, aliceWords).ID(), keyID), bytes.Clone(plain), letterStep)
	if err != nil {
		t.Fatal(err)
	}
	body, err := bundle.Marshal(request{V: Version, Suite: Suite, Key: keyID, Sealed: sealed})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func post(t testing.TB, who *id.Identity, body []byte, at time.Time) *http.Request {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, Path(who.ID()), bytes.NewReader(body))
	if err := sign.SignRequestAs(r, who, sign.ContextTicketSend, body, at); err != nil {
		t.Fatal(err)
	}
	return r
}

func open(t testing.TB, r *http.Request, body []byte) (Letter, error) {
	t.Helper()
	_, _, l, err := Open([]hpke.PrivateKey{coreKey(t, "now")}, r.Method, sign.RequestTarget(r), r.Header, body, now)
	return l, err
}

func sealedBox(t testing.TB, c Contents) []byte {
	t.Helper()
	raw, err := SealBox(bundleKey, cert(t), ident(t, aliceWords).ID(), serverKey(t, aliceWords).PublicKey().Bytes(), 7, c, now)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func rawBox(t testing.TB, plain []byte, edit func(*Box)) []byte {
	t.Helper()
	b := Box{V: Version, ID: ident(t, aliceWords).ID(), Revision: 7, IssuedAt: now, ExpiresAt: now.Add(BoxLifetime), Suite: Suite}
	var err error
	if b.Sealed, err = sealTo(serverKey(t, aliceWords).PublicKey().Bytes(), b.info(), bytes.Clone(plain), boxStep); err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(&b)
	}
	payload, err := bundle.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	return signedAs(t, bundle.KindBox, payload)
}

func signedAs(t testing.TB, kind bundle.Kind, payload []byte) []byte {
	t.Helper()
	sig, err := sign.Sign(bundleKey, sign.ContextBundle, append([]byte(string(kind)+"\n"), payload...))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := bundle.Envelope{Kind: kind, Payload: payload, Signature: sig, Cert: cert(t)}.Encode()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func edited(t testing.TB, doc any, edit func(map[string]any)) []byte {
	t.Helper()
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	edit(m)
	if raw, err = json.MarshalIndent(m, "", "  "); err != nil {
		t.Fatal(err)
	}
	return append(raw, '\n')
}

func golden(t *testing.T, name string, got []byte) []byte {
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
		t.Fatalf("%s changed; run go test ./tickets -update if intended", name)
	}
	return want
}

func wantField(t *testing.T, err error, field string) {
	t.Helper()
	if field == "" {
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	var fe *FieldError
	if !errors.As(err, &fe) || fe.Field != field || !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want field %s", err, field)
	}
}

func silent(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		return
	}
	for _, secret := range []string{"pop1", fixedID("ticket one"), fixedID("letter text"), "phone stays"} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error %q names what it must not", err)
		}
	}
}
