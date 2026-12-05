package contractstest

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/popcan-app/contracts/dns"
)

var (
	pubV4 = netip.MustParseAddr("1.2.3.4")
	pubV6 = netip.MustParseAddr("2a00::1")
)

func dnsKeyOf(t *testing.T, n int) ed25519.PrivateKey {
	t.Helper()
	k, err := dns.DeriveKey(ident(t, n).Mnemonic())
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func claimReq(t *testing.T, k ed25519.PrivateKey, c dns.Claim) *http.Request {
	t.Helper()
	body, err := dns.SignClaim(k, c)
	if err != nil {
		t.Fatal(err)
	}
	return httptest.NewRequest(http.MethodPost, dns.PathClaims, bytes.NewReader(body))
}

func updateReq(t *testing.T, k ed25519.PrivateKey, u dns.Update) *http.Request {
	t.Helper()
	body, err := dns.SignUpdate(k, u)
	if err != nil {
		t.Fatal(err)
	}
	return httptest.NewRequest(http.MethodPut, dns.PathRecords, bytes.NewReader(body))
}

func claimName(t *testing.T, e *Edge, k ed25519.PrivateKey) string {
	t.Helper()
	if w := serve(e, claimReq(t, k, dns.Claim{Time: Epoch()})); w.Code != http.StatusAccepted || w.Body.String() != "[]" {
		t.Fatalf("first claim: %d %s", w.Code, w.Body)
	}
	w := serve(e, claimReq(t, k, dns.Claim{Time: Epoch()}))
	if w.Code != http.StatusOK {
		t.Fatalf("second claim: %d", w.Code)
	}
	list, err := dns.SplitStatusList(w.Body.Bytes())
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v", err)
	}
	d, err := dns.OpenStatus(list[0], Public(RootKey()), Epoch())
	if err != nil || !dns.IsGenerated(d.Name) {
		t.Fatalf("status: %v", err)
	}
	return d.Name
}

func TestDNSClaimAndUpdate(t *testing.T) {
	e := NewEdge(Config{})
	k := dnsKeyOf(t, 1)
	name := claimName(t, e, k)
	if other := claimName(t, NewEdge(Config{}), k); other != name {
		t.Fatal("generated name is not deterministic")
	}
	w := serve(e, updateReq(t, k, dns.Update{Name: name, Seq: 1, Time: Epoch(), Mode: dns.ModeCert, TXT: dns.Values("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")}))
	if w.Code != http.StatusAccepted {
		t.Fatalf("update: %d", w.Code)
	}
	d, err := dns.OpenStatus(w.Body.Bytes(), Public(RootKey()), Epoch())
	if err != nil || d.Status.Mode != dns.ModeCert || d.Status.Seq != 1 {
		t.Fatalf("status: %+v %v", d, err)
	}
	if txt := e.LookupTXT(name); len(txt) != 1 {
		t.Fatalf("txt: %v", txt)
	}
	cases := []struct {
		name string
		req  *http.Request
		want int
	}{
		{"replay", updateReq(t, k, dns.Update{Name: name, Seq: 1, Time: Epoch(), Mode: dns.ModeCert}), http.StatusConflict},
		{"other key", updateReq(t, dnsKeyOf(t, 2), dns.Update{Name: name, Seq: 9, Time: Epoch(), Mode: dns.ModeCert}), http.StatusUnauthorized},
		{"unknown name", updateReq(t, k, dns.Update{Name: "kitchen", Seq: 9, Time: Epoch(), Mode: dns.ModeCert}), http.StatusUnauthorized},
		{"stale", updateReq(t, k, dns.Update{Name: name, Seq: 9, Time: Epoch().Add(-time.Hour), Mode: dns.ModeCert}), http.StatusUnauthorized},
		{"oversized", httptest.NewRequest(http.MethodPut, dns.PathRecords, bytes.NewReader(make([]byte, dns.MaxBody+1))), http.StatusRequestEntityTooLarge},
		{"malformed", httptest.NewRequest(http.MethodPut, dns.PathRecords, bytes.NewReader([]byte(`{}`))), http.StatusBadRequest},
		{"forged claim", httptest.NewRequest(http.MethodPost, dns.PathClaims, bytes.NewReader([]byte(`{"v":1}`))), http.StatusBadRequest},
	}
	for _, c := range cases {
		if w := serve(e, c.req); w.Code != c.want {
			t.Fatalf("%s: %d, want %d", c.name, w.Code, c.want)
		}
	}
	if w := serve(e, updateReq(t, k, dns.Update{Name: name, Seq: 2, Time: Epoch(), Mode: dns.ModeOff})); w.Code != http.StatusAccepted || len(e.LookupTXT(name)) != 0 {
		t.Fatalf("off: %d", w.Code)
	}
	if got := len(e.DNSUpdates()); got != 2 {
		t.Fatalf("recorded %d updates", got)
	}
}

func TestDNSChosenNameNeedsVoucher(t *testing.T) {
	e := NewEdge(Config{})
	k := dnsKeyOf(t, 1)
	serve(e, claimReq(t, k, dns.Claim{Name: "kitchen", Voucher: "dm91Y2hlci0wMDAwMDAwMQ", Time: Epoch()}))
	if _, ok := e.DNSName("kitchen"); ok {
		t.Fatal("chosen name without a voucher")
	}
	e.AddDNSVoucher("dm91Y2hlci0wMDAwMDAwMQ")
	serve(e, claimReq(t, k, dns.Claim{Name: "kitchen", Voucher: "dm91Y2hlci0wMDAwMDAwMQ", Time: Epoch()}))
	if n, ok := e.DNSName("kitchen"); !ok || n.State != dns.NameActive {
		t.Fatal("voucher claim not assigned")
	}
}

func TestDNSEcho(t *testing.T) {
	e := NewEdge(Config{})
	get := func(host string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Host = host
		return serve(e, r)
	}
	if w := get("ip4.cans.page"); w.Code != http.StatusOK || !bytes.Contains(w.Body.Bytes(), []byte("192.0.2.1")) {
		t.Fatalf("caller address: %d %s", w.Code, w.Body)
	}
	if w := get("ip6.cans.page"); w.Code != http.StatusMisdirectedRequest {
		t.Fatalf("v4 caller over ip6: %d", w.Code)
	}
	e.SetDNSEcho(pubV4, pubV6)
	if w := get("ip4.cans.page"); w.Code != http.StatusOK || !bytes.Contains(w.Body.Bytes(), []byte(pubV4.String())) {
		t.Fatalf("ip4: %d %s", w.Code, w.Body)
	}
	if w := get("ip6.cans.page:443"); w.Code != http.StatusOK || !bytes.Contains(w.Body.Bytes(), []byte(pubV6.String())) {
		t.Fatalf("ip6: %d %s", w.Code, w.Body)
	}
	if w := get("example.test"); w.Code != http.StatusNotFound {
		t.Fatalf("other host: %d", w.Code)
	}
}

type probeTarget struct {
	roots *x509.CertPool
	addr  string
}

func startProbeTarget(t *testing.T, certName string, handler http.Handler) probeTarget {
	t.Helper()
	caKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test ca"}, NotBefore: Epoch().Add(-time.Hour), NotAfter: Epoch().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caCert, _ := x509.ParseCertificate(caDER)
	leafKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), DNSNames: []string{certName}, NotBefore: Epoch().Add(-time.Hour), NotAfter: Epoch().Add(time.Hour), ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, caCert, &leafKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(handler)
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{leafDER}, PrivateKey: leafKey}}}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	roots := x509.NewCertPool()
	roots.AddCert(caCert)
	return probeTarget{roots: roots, addr: srv.Listener.Addr().String()}
}

func (p probeTarget) dial(ctx context.Context, network, _ string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, network, p.addr)
}

func signer(k ed25519.PrivateKey, name string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, err := dns.ParseProbeQuery(name, r.URL.RawQuery)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		body, err := dns.SignProbe(k, p)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})
}

func TestDNSProbe(t *testing.T) {
	e := NewEdge(Config{})
	k := dnsKeyOf(t, 1)
	name := claimName(t, e, k)
	host := name + "." + dns.Domain
	if w := serve(e, updateReq(t, k, dns.Update{Name: name, Seq: 1, Time: Epoch(), Mode: dns.ModeDDNS, A: dns.Addrs(pubV4)})); w.Code != http.StatusAccepted {
		t.Fatalf("update: %d", w.Code)
	}
	good := startProbeTarget(t, host, signer(k, name))
	if got := e.ProbeDNS(t.Context(), name, pubV6, good.dial, good.roots); got != ProbeUnreachable {
		t.Fatalf("undeclared address probed: %s", got)
	}
	cases := []struct {
		name string
		tgt  probeTarget
		want string
	}{
		{"other key", startProbeTarget(t, host, signer(dnsKeyOf(t, 2), name)), ProbeWrong},
		{"other cert name", startProbeTarget(t, "other.cans.page", signer(k, name)), ProbeWrong},
		{"redirect", startProbeTarget(t, host, http.RedirectHandler("https://example.test/", http.StatusFound)), ProbeMisconfig},
		{"login", startProbeTarget(t, host, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) })), ProbeMisconfig},
		{"good", good, ProbeVerified},
	}
	for _, c := range cases {
		if got := e.ProbeDNS(t.Context(), name, pubV4, c.tgt.dial, c.tgt.roots); got != c.want {
			t.Fatalf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	w := serve(e, updateReq(t, k, dns.Update{Name: name, Seq: 2, Time: Epoch(), Mode: dns.ModeDDNS}))
	d, err := dns.OpenStatus(w.Body.Bytes(), Public(RootKey()), Epoch())
	if err != nil || len(d.Status.Addresses) != 1 || d.Status.Addresses[0].State != dns.AddressPublished {
		t.Fatalf("published: %+v %v", d.Status, err)
	}
	serve(e, updateReq(t, k, dns.Update{Name: name, Seq: 3, Time: Epoch(), Mode: dns.ModeDDNS, A: dns.Addrs()}))
	if n, _ := e.DNSName(name); len(n.A) != 0 || len(n.Verified) != 0 {
		t.Fatal("emptied family kept")
	}
}
