package dns

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"net/netip"
	"strings"
	"testing"

	"github.com/popcan-app/contracts/id"
)

func TestProbe(t *testing.T) {
	for _, addr := range []netip.Addr{v4a, v6a} {
		p := probe()
		p.Addr = addr
		msg, err := ProbeMessage(p)
		if err != nil || len(msg) != ProbeMsgSize {
			t.Fatalf("message: %v", err)
		}
		back, err := ParseProbeMessage(msg)
		if err != nil || back != p {
			t.Fatalf("parse: %+v %v", back, err)
		}
		reply := mustProbe(t, dnsKey, p)
		if !bytes.HasPrefix(reply, []byte(`{"sig":"`)) || !bytes.HasSuffix(reply, []byte(`","v":1}`)) {
			t.Fatalf("reply %s", reply)
		}
		if err := VerifyProbe(reply, pubOf(dnsKey), p); err != nil {
			t.Fatal(err)
		}
	}
}

func TestProbeAttacks(t *testing.T) {
	p := probe()
	reply := mustProbe(t, dnsKey, p)
	small := make(ed25519.PublicKey, 32)
	small[0] = 1
	mod := func(f func(*Probe)) Probe {
		q := probe()
		f(&q)
		return q
	}
	tests := []struct {
		name  string
		reply string
		key   ed25519.PublicKey
		probe Probe
		want  error
	}{
		{"valid", string(reply), pubOf(dnsKey), p, nil},
		{"forwarded from another address", string(reply), pubOf(dnsKey), mod(func(q *Probe) { q.Addr = v4b }), ErrSignature},
		{"same address as IPv6 family", string(reply), pubOf(dnsKey), mod(func(q *Probe) { q.Addr = netip.MustParseAddr("2a00::102:304") }), ErrSignature},
		{"another port", string(reply), pubOf(dnsKey), mod(func(q *Probe) { q.Port = 8443 }), ErrInvalid},
		{"another edge", string(reply), pubOf(dnsKey), mod(func(q *Probe) { q.Edge[0] ^= 1 }), ErrSignature},
		{"replayed for another nonce", string(reply), pubOf(dnsKey), mod(func(q *Probe) { q.Nonce[31] ^= 1 }), ErrSignature},
		{"another name", string(reply), pubOf(dnsKey), mod(func(q *Probe) { q.Name = "kitchen" }), ErrSignature},
		{"signed by another key", string(mustProbe(t, otherKey, p)), pubOf(dnsKey), p, ErrSignature},
		{"small-order key", string(reply), small, p, ErrKey},
		{"private address", string(reply), pubOf(dnsKey), mod(func(q *Probe) { q.Addr = netip.MustParseAddr("10.0.0.1") }), ErrAddress},
		{"unknown version", strings.Replace(string(reply), `"v":1`, `"v":2`, 1), pubOf(dnsKey), p, ErrVersion},
		{"reordered keys", `{"v":1,"sig":"` + string(reply[8:94]) + `"}`, pubOf(dnsKey), p, ErrMalformed},
		{"extra field", strings.Replace(string(reply), `{`, `{"name":"x",`, 1), pubOf(dnsKey), p, ErrMalformed},
		{"short signature", `{"sig":"AAAA","v":1}`, pubOf(dnsKey), p, ErrMalformed},
		{"html", `<html>ok</html>`, pubOf(dnsKey), p, ErrMalformed},
		{"oversized", string(reply) + strings.Repeat(" ", MaxProbeReply), pubOf(dnsKey), p, ErrTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := VerifyProbe([]byte(tt.reply), tt.key, tt.probe); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestParseProbeMessageRefuses(t *testing.T) {
	msg, err := ProbeMessage(probe())
	if err != nil {
		t.Fatal(err)
	}
	flip := func(i int, v byte) []byte {
		b := append([]byte(nil), msg...)
		b[i] = v
		return b
	}
	familyAt := 1 + MaxChosenLen + NonceSize + EdgeIDSize
	for name, b := range map[string][]byte{
		"short":               msg[:len(msg)-1],
		"long":                append(append([]byte(nil), msg...), 0),
		"name too long":       flip(0, 64),
		"padding not zero":    flip(1+10, 'x'),
		"family 6 for mapped": flip(familyAt, familyV6),
		"unknown family":      flip(familyAt, 5),
		"zero port":           append(append([]byte(nil), msg[:len(msg)-2]...), 0, 0),
		"port 25":             append(append([]byte(nil), msg[:len(msg)-2]...), 0, 25),
	} {
		if _, err := ParseProbeMessage(b); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}

func TestProbeAndUpdateNeverCross(t *testing.T) {
	updates := [][]byte{mustUpdate(t, dnsKey, update()), mustClaim(t, dnsKey, claim())}
	for _, raw := range updates {
		if _, err := ParseProbeMessage(raw); err == nil {
			t.Fatal("a signed document parses as a probe message")
		}
		u, _ := DecodeUpdate(raw)
		payload, _ := encode(Update{Name: u.Name, Seq: u.Seq, Time: u.Time, Mode: u.Mode, A: u.A, AAAA: u.AAAA, TXT: u.TXT, V: u.V})
		if _, err := ParseProbeMessage(payload); err == nil {
			t.Fatal("an update payload parses as a probe message")
		}
	}
	for _, addr := range []netip.Addr{v4a, v6a, v6b} {
		p := probe()
		p.Addr = addr
		p.Name = "kitchen"
		msg, err := ProbeMessage(p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := DecodeUpdate(msg); err == nil {
			t.Fatal("a probe message parses as an update")
		}
		if _, err := VerifyClaim(msg); err == nil {
			t.Fatal("a probe message parses as a claim")
		}
		framed := id.Framed(ContextDNSProbe, msg)
		for _, kind := range []string{kindClaim, kindRecords} {
			if bytes.HasPrefix(framed, signedBytes(kind, nil)) {
				t.Fatal("a framed probe message starts like a signed document")
			}
		}
		reply := mustProbe(t, dnsKey, p)
		sig, err := DecodeProbeReply(reply)
		if err != nil {
			t.Fatal(err)
		}
		forged := update()
		forged.V = Version
		forged.Sig = b64.EncodeToString(sig)
		raw, _ := encode(forged)
		if _, err := VerifyUpdate(raw, pubOf(dnsKey)); !errors.Is(err, ErrSignature) {
			t.Fatalf("a probe signature verifies as an update: %v", err)
		}
	}
	for _, kind := range []string{kindClaim, kindRecords} {
		if bytes.HasPrefix(signedBytes(kind, nil), []byte(ContextDNSProbe+"\n")) {
			t.Fatal("a signed document starts like a framed probe message")
		}
	}
}

func TestProbeQuery(t *testing.T) {
	p := probe()
	p.Addr = v6a
	q, err := EncodeProbeQuery(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(q, "addr=2a00%3A%3A1&edge=") || !strings.HasSuffix(q, "&port=443") {
		t.Fatalf("query %s", q)
	}
	got, err := ParseProbeQuery(p.Name, q)
	if err != nil || got != p {
		t.Fatalf("parse: %+v %v", got, err)
	}
	for name, bad := range map[string]string{
		"reordered":     q[strings.Index(q, "&")+1:] + "&addr=2a00%3A%3A1",
		"repeated":      q + "&port=443",
		"extra":         q + "&x=1",
		"missing port":  q[:strings.LastIndex(q, "&")],
		"literal colon": strings.Replace(q, "%3A%3A", "::", 1),
		"private":       strings.Replace(q, "2a00%3A%3A1", "fd00%3A%3A1", 1),
		"port zero":     strings.Replace(q, "port=443", "port=0", 1),
		"port padded":   strings.Replace(q, "port=443", "port=0443", 1),
		"port too big":  strings.Replace(q, "port=443", "port=65536", 1),
		"port 25":       strings.Replace(q, "port=443", "port=25", 1),
		"bad nonce":     strings.Replace(q, "nonce=", "nonce=A", 1),
		"oversized":     q + strings.Repeat("a", MaxProbeQuery),
	} {
		if _, err := ParseProbeQuery(p.Name, bad); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	if _, err := ParseProbeQuery("www", q); !errors.Is(err, ErrReserved) {
		t.Fatalf("reserved name: %v", err)
	}
}

func TestNonce(t *testing.T) {
	n, err := NewNonce(bytes.NewReader(bytes.Repeat([]byte{7}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	s := EncodeNonce(n)
	if back, err := ParseNonce(s); err != nil || back != n || len(s) != 43 {
		t.Fatalf("round trip: %v", err)
	}
	if _, err := NewNonce(bytes.NewReader([]byte{1})); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := NewNonce(nil); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}

func TestProbePortIsFixed(t *testing.T) {
	p := probe()
	p.Port = 25
	if _, err := SignProbe(dnsKey, p); !errors.Is(err, ErrInvalid) {
		t.Fatalf("signed a probe for port 25: %v", err)
	}
	if _, err := EncodeProbeQuery(p); !errors.Is(err, ErrInvalid) {
		t.Fatalf("encoded a query for port 25: %v", err)
	}
}
