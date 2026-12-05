package contractstest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/popcan-app/contracts/dns"
)

const (
	DNSWindow        = 10 * time.Minute
	ProbeVerified    = "verified"
	ProbeUnreachable = "unreachable"
	ProbeMisconfig   = "misconfigured"
	ProbeWrong       = "wrong-answer"
)

type DNSName struct {
	Name     string
	Key      string
	State    dns.NameState
	Mode     dns.Mode
	Seq      uint64
	A        []netip.Addr
	AAAA     []netip.Addr
	TXT      []string
	Verified []netip.Addr
	Revision uint64
}

type dnsState struct {
	names    map[string]*DNSName
	vouchers map[string]bool
	echo4    netip.Addr
	echo6    netip.Addr
	updates  [][]byte
	claims   [][]byte
	nonces   uint64
	refuse   int
}

func newDNSState() *dnsState {
	return &dnsState{names: map[string]*DNSName{}, vouchers: map[string]bool{}}
}

func (e *Edge) SetDNSEcho(v4, v6 netip.Addr) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.dns.echo4, e.dns.echo6 = v4, v6
}

func (e *Edge) AddDNSVoucher(v string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.dns.vouchers[v] = true
}

func (e *Edge) SetDNSState(name string, state dns.NameState) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if n := e.dns.names[name]; n != nil {
		n.State = state
		n.Revision++
	}
}

func (e *Edge) RefuseDNS(n int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.dns.refuse = n
}

func (e *Edge) DNSName(name string) (DNSName, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := e.dns.names[name]
	if n == nil {
		return DNSName{}, false
	}
	c := *n
	c.A, c.AAAA, c.TXT, c.Verified = slices.Clone(n.A), slices.Clone(n.AAAA), slices.Clone(n.TXT), slices.Clone(n.Verified)
	return c, true
}

func (e *Edge) DNSUpdates() [][]byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.dns.updates)
}

func (e *Edge) DNSClaims() [][]byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.dns.claims)
}

func (e *Edge) LookupTXT(name string) []string {
	n, ok := e.DNSName(name)
	if !ok {
		return nil
	}
	return n.TXT
}

func (e *Edge) dnsRefused(w http.ResponseWriter) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.dns.refuse > 0 {
		e.dns.refuse--
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusServiceUnavailable)
		return true
	}
	return false
}

func dnsBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, dns.MaxBody))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
		} else {
			w.WriteHeader(http.StatusBadRequest)
		}
		return nil, false
	}
	return body, true
}

func generatedName(key string) string {
	a := sha512.Sum512([]byte("contractstest-dns-name\x00" + key))
	b := sha512.Sum512(a[:])
	name, err := dns.GenerateName(bytes.NewReader(append(a[:], b[:]...)))
	if err != nil {
		return ""
	}
	return name
}

func (e *Edge) postDNSClaim(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	body, ok := dnsBody(w, r)
	if !ok || e.dnsRefused(w) {
		return
	}
	c, err := dns.VerifyClaim(body)
	switch {
	case errors.Is(err, dns.ErrSignature):
		w.WriteHeader(http.StatusUnauthorized)
		return
	case err != nil:
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	now := e.now()
	if dns.CheckTime(c.Time, now, DNSWindow) != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	e.mu.Lock()
	if len(e.dns.claims) < e.maxBatches {
		e.dns.claims = append(e.dns.claims, body)
	}
	status := http.StatusAccepted
	if c.Name == "" {
		if e.ownedGenerated(c.DNSKey) {
			status = http.StatusOK
		} else if gen := generatedName(c.DNSKey); gen != "" && e.dns.names[gen] == nil {
			e.dns.names[gen] = &DNSName{Name: gen, Key: c.DNSKey, State: dns.NameActive, Mode: dns.ModeOff, Revision: 1}
		}
	} else if e.dns.vouchers[c.Voucher] && e.dns.names[c.Name] == nil {
		delete(e.dns.vouchers, c.Voucher)
		e.dns.names[c.Name] = &DNSName{Name: c.Name, Key: c.DNSKey, State: dns.NameActive, Mode: dns.ModeOff, Revision: 1}
	}
	var list [][]byte
	if status == http.StatusOK {
		list = e.envelopesOf(c.DNSKey, now)
	}
	e.mu.Unlock()
	out := []byte("[" + string(bytes.Join(list, []byte(","))) + "]")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(out)
}

func (e *Edge) ownedGenerated(key string) bool {
	for _, n := range e.dns.names {
		if n.Key == key && dns.IsGenerated(n.Name) {
			return true
		}
	}
	return false
}

func (e *Edge) envelopesOf(key string, now time.Time) [][]byte {
	var names []string
	for _, n := range e.dns.names {
		if n.Key == key {
			names = append(names, n.Name)
		}
	}
	slices.Sort(names)
	var out [][]byte
	for _, name := range names {
		if raw, err := e.sealDNS(e.dns.names[name], now); err == nil && len(out) < dns.MaxStatusList {
			out = append(out, raw)
		}
	}
	return out
}

func (e *Edge) sealDNS(n *DNSName, now time.Time) ([]byte, error) {
	cert, err := Cert(BundleKey(), "bundle")
	if err != nil {
		return nil, err
	}
	st := dns.Status{V: dns.Version, Name: n.Name, State: n.State, Mode: n.Mode, Seq: n.Seq, Addresses: []dns.Address{}}
	if n.Mode == dns.ModeDDNS {
		all := append(slices.Clone(n.A), n.AAAA...)
		slices.SortFunc(all, func(a, b netip.Addr) int { return a.Compare(b) })
		for _, a := range all {
			state := dns.AddressPending
			if n.State == dns.NameActive && slices.Contains(n.Verified, a) {
				state = dns.AddressPublished
			}
			st.Addresses = append(st.Addresses, dns.Address{Address: a, State: state})
		}
	}
	return dns.SealStatus(BundleKey(), cert, dns.StatusDoc{
		V: dns.Version, Key: n.Key, Name: n.Name, Revision: n.Revision,
		IssuedAt: now.UTC().Truncate(time.Second), Status: &st,
	})
}

func (e *Edge) putDNSRecords(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	body, ok := dnsBody(w, r)
	if !ok || e.dnsRefused(w) {
		return
	}
	u, err := dns.DecodeUpdate(body)
	switch {
	case errors.Is(err, dns.ErrAddress):
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	case err != nil:
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	now := e.now()
	if dns.CheckTime(u.Time, now, DNSWindow) != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	n := e.dns.names[u.Name]
	if n == nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	pub, err := dns.ParseKey(n.Key)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if _, err := dns.VerifyUpdate(body, pub); err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if dns.Accept(n.Seq, u.Seq) != nil {
		w.WriteHeader(http.StatusConflict)
		return
	}
	if len(e.dns.updates) < e.maxBatches {
		e.dns.updates = append(e.dns.updates, body)
	}
	apply(n, u)
	raw, err := e.sealDNS(n, now)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_, _ = w.Write(raw)
}

func apply(n *DNSName, u dns.Update) {
	n.Seq = u.Seq
	n.Revision++
	n.Mode = u.Mode
	if u.TXT != nil {
		n.TXT = slices.Clone(*u.TXT)
	}
	if u.Mode == dns.ModeOff {
		n.TXT = nil
	}
	if u.Mode != dns.ModeDDNS {
		n.A, n.AAAA, n.Verified = nil, nil, nil
		return
	}
	if u.A != nil {
		n.A = slices.Clone(*u.A)
	}
	if u.AAAA != nil {
		n.AAAA = slices.Clone(*u.AAAA)
	}
	n.Verified = slices.DeleteFunc(n.Verified, func(a netip.Addr) bool {
		return !slices.Contains(n.A, a) && !slices.Contains(n.AAAA, a)
	})
}

func (e *Edge) getEcho(w http.ResponseWriter, r *http.Request) {
	host := strings.ToLower(r.Host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	var want4 bool
	switch host {
	case "ip4." + dns.Domain:
		want4 = true
	case "ip6." + dns.Domain:
	default:
		http.NotFound(w, r)
		return
	}
	e.mu.Lock()
	addr := e.dns.echo6
	if want4 {
		addr = e.dns.echo4
	}
	e.mu.Unlock()
	if !addr.IsValid() {
		if ap, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
			addr = ap.Addr().Unmap()
		}
	}
	if !addr.IsValid() || addr.Is4() != want4 {
		w.WriteHeader(http.StatusMisdirectedRequest)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"address": addr.String()})
}

func EdgeID() [dns.EdgeIDSize]byte { return sha256.Sum256([]byte("contractstest-dns-edge")) }

func (e *Edge) ProbeDNS(ctx context.Context, name string, addr netip.Addr, dial func(ctx context.Context, network, address string) (net.Conn, error), roots *x509.CertPool) string {
	e.mu.Lock()
	n := e.dns.names[name]
	if n == nil || (!slices.Contains(n.A, addr) && !slices.Contains(n.AAAA, addr)) || !dns.Public(addr) {
		e.mu.Unlock()
		return ProbeUnreachable
	}
	key := n.Key
	e.dns.nonces++
	var nonce [dns.NonceSize]byte
	binary.BigEndian.PutUint64(nonce[:], e.dns.nonces)
	nonce = sha256.Sum256(append([]byte("contractstest-dns-nonce\x00"), nonce[:8]...))
	e.mu.Unlock()
	outcome := e.probe(ctx, dns.Probe{Name: name, Nonce: nonce, Edge: EdgeID(), Addr: addr, Port: dns.ProbePort}, key, dial, roots)
	if outcome == ProbeVerified {
		e.mu.Lock()
		if n := e.dns.names[name]; n != nil && !slices.Contains(n.Verified, addr) {
			n.Verified = append(n.Verified, addr)
			n.Revision++
		}
		e.mu.Unlock()
	}
	return outcome
}

func (e *Edge) probe(ctx context.Context, p dns.Probe, keyText string, dial func(ctx context.Context, network, address string) (net.Conn, error), roots *x509.CertPool) string {
	pub, err := dns.ParseKey(keyText)
	if err != nil {
		return ProbeWrong
	}
	query, err := dns.EncodeProbeQuery(p)
	if err != nil {
		return ProbeUnreachable
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	host := p.Name + "." + dns.Domain
	sawCert := false
	certOK := true
	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return dial(ctx, "tcp", netip.AddrPortFrom(p.Addr, dns.ProbePort).String())
			},
			TLSClientConfig: &tls.Config{
				ServerName: host, MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"},
				InsecureSkipVerify: true,
				VerifyConnection: func(cs tls.ConnectionState) error {
					sawCert = len(cs.PeerCertificates) > 0
					if !sawCert {
						return errors.New("no certificate")
					}
					inter := x509.NewCertPool()
					for _, c := range cs.PeerCertificates[1:] {
						inter.AddCert(c)
					}
					_, err := cs.PeerCertificates[0].Verify(x509.VerifyOptions{DNSName: host, Roots: roots, Intermediates: inter, CurrentTime: e.now()})
					certOK = err == nil
					return nil
				},
			},
			ForceAttemptHTTP2: false,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+host+dns.PathProbe+"?"+query, nil)
	if err != nil {
		return ProbeUnreachable
	}
	resp, err := client.Do(req)
	if err != nil {
		if sawCert && !certOK {
			return ProbeWrong
		}
		return ProbeUnreachable
	}
	defer resp.Body.Close()
	if !certOK {
		return ProbeWrong
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, dns.MaxProbeReply+1))
	if err != nil || resp.StatusCode != http.StatusOK || len(body) > dns.MaxProbeReply ||
		!strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		return ProbeMisconfig
	}
	if _, err := dns.DecodeProbeReply(body); err != nil {
		return ProbeMisconfig
	}
	if dns.VerifyProbe(body, pub, p) != nil {
		return ProbeWrong
	}
	return ProbeVerified
}
