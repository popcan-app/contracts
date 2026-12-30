package tickets

import (
	"crypto/hpke"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/sign"
)

func TestOnlyTheOwnContextSigns(t *testing.T) {
	alice := ident(t, aliceWords)
	body := sealedLetter(t, textLetter())
	path, sentAt := Path(alice.ID()), sign.FormatSentAt(now)
	signed := func(method, context string, body []byte) *http.Request {
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set(sign.HeaderID, alice.ID())
		r.Header.Set(sign.HeaderSentAt, sentAt)
		r.Header.Set(sign.HeaderSignature, sign.EncodeSignature(alice.Sign(context, sign.Message(method, path, sentAt, body))))
		return r
	}
	want := func(context, own string) error {
		if context == own {
			return nil
		}
		return sign.ErrSignature
	}
	for _, context := range sign.Contexts() {
		r := signed(http.MethodPost, context, body)
		if _, err := open(t, r, body); !errors.Is(err, want(context, sign.ContextTicketSend)) {
			t.Errorf("letter under %s at the core: %v", context, err)
		}
		if _, err := VerifyLetter(r, body, now, sign.Window); !errors.Is(err, want(context, sign.ContextTicketSend)) {
			t.Errorf("letter under %s at an edge: %v", context, err)
		}
		if _, err := VerifyRead(signed(http.MethodGet, context, nil), now, sign.Window); !errors.Is(err, want(context, sign.ContextTicketRead)) {
			t.Errorf("read under %s: %v", context, err)
		}
	}
}

func TestNothingIsSignedThatNobodyTakes(t *testing.T) {
	alice, bob := ident(t, aliceWords), ident(t, bobWords)
	body, plain := sealedLetter(t, textLetter()), encoded(t, textLetter())
	path := Path(alice.ID())
	for _, tt := range []struct {
		name   string
		method string
		target string
		body   []byte
		letter error
		read   error
	}{
		{"a letter", http.MethodPost, path, body, nil, ErrRequest},
		{"a read", http.MethodGet, path, body, ErrRequest, nil},
		{"a letter nobody sealed", http.MethodPost, path, plain, ErrRequest, ErrRequest},
		{"no body", http.MethodPost, path, nil, ErrRequest, ErrRequest},
		{"with a query", http.MethodGet, path + "?after=1", body, ErrRequest, ErrRequest},
		{"path of another ID", http.MethodPost, Path(bob.ID()), body, ErrRequest, ErrRequest},
		{"read of another ID", http.MethodGet, Path(bob.ID()), body, ErrRequest, ErrRequest},
		{"another path", http.MethodPost, "/v2/ids/" + alice.ID() + "/delete", body, ErrRequest, ErrRequest},
	} {
		for kind, sig := range map[string]struct {
			sign func(*http.Request) error
			want error
		}{
			"letter": {func(r *http.Request) error { return SignLetter(r, alice, tt.body, now) }, tt.letter},
			"read":   {func(r *http.Request) error { return SignRead(r, alice, now) }, tt.read},
		} {
			r := httptest.NewRequest(tt.method, tt.target, nil)
			err := sig.sign(r)
			if !errors.Is(err, sig.want) || (err != nil) != (r.Header.Get(sign.HeaderSignature) == "") {
				t.Errorf("%s signed as a %s: %v", tt.name, kind, err)
			}
			silent(t, err)
		}
	}
}

func TestEmptyKeys(t *testing.T) {
	alice := ident(t, aliceWords)
	body := sealedLetter(t, textLetter())
	r := post(t, alice, body, now)
	for name, keys := range map[string][]hpke.PrivateKey{"no list": nil, "empty list": {}, "only nil": {nil, nil}} {
		if _, _, _, err := Open(keys, r.Method, sign.RequestTarget(r), r.Header, body, now); !errors.Is(err, ErrKey) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, _, _, err := Open(nil, http.MethodPost, "", nil, nil, now); !errors.Is(err, sign.ErrUnsigned) {
		t.Errorf("nothing at all: %v", err)
	}
	if k := PublicKey(nil); k.Suite != "" || k.Public != nil {
		t.Errorf("a public key from nothing: %+v", k)
	}
	foreign, err := hpke.MLKEM768().GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	if k := PublicKey(foreign); k.Suite != "" || k.Public != nil {
		t.Error("a key of another suite is named as one of ours")
	}
	raw := sealedBox(t, contents())
	for _, root := range [][]byte{nil, {}, make([]byte, 31)} {
		if _, err := VerifyBox(root, raw, now); !errors.Is(err, bundle.ErrCert) {
			t.Errorf("root of %d bytes: %v", len(root), err)
		}
	}
	to := serverKey(t, aliceWords).PublicKey().Bytes()
	if _, err := SealBox(nil, cert(t), alice.ID(), to, 7, contents(), now); !errors.Is(err, bundle.ErrKey) {
		t.Errorf("no bundle key: %v", err)
	}
	if _, err := SealBox(bundleKey, bundle.Certificate{}, alice.ID(), to, 7, contents(), now); !errors.Is(err, bundle.ErrKey) {
		t.Errorf("no certificate: %v", err)
	}
}
