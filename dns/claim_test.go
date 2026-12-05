package dns

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestClaim(t *testing.T) {
	raw := mustClaim(t, dnsKey, claim())
	want := `{"dnsKey":"` + keyText(t, dnsKey) + `","sig":"`
	if !strings.HasPrefix(string(raw), want) || !strings.HasSuffix(string(raw), `","time":"2026-12-05T10:00:00Z","v":1}`) {
		t.Fatalf("claim %s", raw)
	}
	c, err := VerifyClaim(raw)
	if err != nil {
		t.Fatal(err)
	}
	if k, err := c.Key(); err != nil || !k.Equal(pubOf(dnsKey)) || !c.Time.Equal(t0) {
		t.Fatalf("claim %+v", c)
	}
	for _, w := range []time.Duration{0, -time.Second, MaxWindow + time.Second} {
		if err := CheckTime(c.Time, t0, w); !errors.Is(err, ErrInvalid) {
			t.Fatalf("window %v: %v", w, err)
		}
	}
	if err := CheckTime(c.Time, t0.Add(9*time.Minute), MaxWindow); err != nil {
		t.Fatal(err)
	}
	if err := CheckTime(c.Time, t0.Add(11*time.Minute), MaxWindow); !errors.Is(err, ErrClock) {
		t.Fatal(err)
	}
	if err := CheckTime(c.Time, t0.Add(-2*time.Minute), time.Minute); !errors.Is(err, ErrClock) {
		t.Fatal(err)
	}
	chosen := mustClaim(t, dnsKey, Claim{Name: "kitchen", Voucher: strings.Repeat("v", 32), Time: t0})
	if c, err := VerifyClaim(chosen); err != nil || c.Name != "kitchen" {
		t.Fatalf("chosen: %v", err)
	}
}

func TestClaimAttacks(t *testing.T) {
	good := string(mustClaim(t, dnsKey, claim()))
	victim := keyText(t, otherKey)
	forged := func(c Claim, signer string) string {
		u := c
		u.V, u.Sig = Version, ""
		sig, err := signDoc(dnsKey, signer, u)
		if err != nil {
			t.Fatal(err)
		}
		u.Sig = sig
		b, err := encode(u)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	tests := []struct {
		name string
		raw  string
		want error
	}{
		{"valid", good, nil},
		{"someone else's key", forged(Claim{DNSKey: victim, Time: t0}, kindClaim), ErrSignature},
		{"signed as records", forged(Claim{DNSKey: keyText(t, dnsKey), Time: t0}, kindRecords), ErrSignature},
		{"tampered time", strings.Replace(good, "10:00:00Z", "10:00:01Z", 1), ErrSignature},
		{"no signature", strings.Replace(good, good[strings.Index(good, `"sig"`):strings.Index(good, `"time"`)], "", 1), ErrSignature},
		{"name without voucher", forged(Claim{DNSKey: keyText(t, dnsKey), Name: "kitchen", Time: t0}, kindClaim), ErrInvalid},
		{"voucher without name", forged(Claim{DNSKey: keyText(t, dnsKey), Voucher: strings.Repeat("v", 32), Time: t0}, kindClaim), ErrInvalid},
		{"reserved name", forged(Claim{DNSKey: keyText(t, dnsKey), Name: "admin", Voucher: strings.Repeat("v", 32), Time: t0}, kindClaim), ErrReserved},
		{"short voucher", forged(Claim{DNSKey: keyText(t, dnsKey), Name: "kitchen", Voucher: "v", Time: t0}, kindClaim), ErrMalformed},
		{"unknown version", strings.Replace(good, `"v":1`, `"v":2`, 1), ErrVersion},
		{"unknown field", strings.Replace(good, `{`, `{"a":1,`, 1), ErrMalformed},
		{"whitespace", strings.Replace(good, `,`, `, `, 1), ErrMalformed},
		{"duplicate key", strings.Replace(good, `"v":1`, `"v":1,"v":1`, 1), ErrMalformed},
		{"trailing data", good + " ", ErrMalformed},
		{"array", "[" + good + "]", ErrMalformed},
		{"offset time", strings.Replace(good, "10:00:00Z", "11:00:00+01:00", 1), ErrMalformed},
		{"small-order key", strings.Replace(good, keyText(t, dnsKey), "AQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", 1), ErrKey},
		{"oversized", good + strings.Repeat(" ", MaxBody), ErrTooLarge},
		{"empty", "", ErrMalformed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := VerifyClaim([]byte(tt.raw)); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestSignClaimRefuses(t *testing.T) {
	if _, err := SignClaim(dnsKey, Claim{DNSKey: keyText(t, otherKey), Time: t0}); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := SignClaim(dnsKey[:5], claim()); !errors.Is(err, ErrKey) {
		t.Fatal(err)
	}
	if _, err := SignClaim(dnsKey, Claim{Time: t0.Add(time.Millisecond)}); !errors.Is(err, ErrMalformed) {
		t.Fatal(err)
	}
}

func TestClaimAnswer(t *testing.T) {
	raw, err := EncodeClaimAnswer(ClaimAnswer{Name: "k7f3q7abcd", State: NameActive})
	if err != nil || string(raw) != `{"name":"k7f3q7abcd","state":"active"}` {
		t.Fatalf("%s %v", raw, err)
	}
	if a, err := DecodeClaimAnswer(raw); err != nil || a.State != NameActive {
		t.Fatal(err)
	}
	for _, bad := range []string{
		`{"name":"k7f3q7abcd","state":"gone"}`,
		`{"name":"www","state":"active"}`,
		`{"state":"active","name":"k7f3q7abcd"}`,
		`{"name":"k7f3q7abcd","state":"active","x":1}`,
		`{"name":"k7f3q7abcd"}`,
	} {
		if _, err := DecodeClaimAnswer([]byte(bad)); err == nil {
			t.Fatalf("%s accepted", bad)
		}
	}
}
