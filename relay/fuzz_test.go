package relay

import (
	"testing"
	"time"
)

func FuzzVerify(f *testing.F) {
	cert := mustCert(f, coreKey, edgeIssuer())
	iss := mustIssuers(f, DefaultSkew, cert)
	f.Add(mustIssue(f, edgeKey, claims()))
	f.Add(cert)
	f.Add("")
	f.Add("AQ")
	f.Fuzz(func(t *testing.T, token string) {
		c, err := Verify(token, iss, t0)
		if err != nil {
			return
		}
		if again, err := Issue(edgeKey, c); err != nil || again != token {
			t.Fatal("accepted a token that is not the canonical form of its claims")
		}
	})
}

func FuzzParseIssuer(f *testing.F) {
	f.Add(mustCert(f, coreKey, edgeIssuer()))
	f.Add(mustIssue(f, edgeKey, claims()))
	f.Add("")
	f.Fuzz(func(t *testing.T, cert string) {
		i, err := ParseIssuer(cert, pubOf(coreKey))
		if err != nil {
			return
		}
		if again, err := CertifyIssuer(coreKey, i); err != nil || again != cert {
			t.Fatal("accepted a certificate that is not the canonical form of its issuer")
		}
	})
}

func FuzzVerifyRequest(f *testing.F) {
	req, err := SignRequest(endpointKey, t0)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(req)
	f.Add("")
	f.Add(mustIssue(f, edgeKey, claims()))
	f.Fuzz(func(t *testing.T, s string) {
		r, err := VerifyRequest(s, t0, time.Minute)
		if err != nil {
			return
		}
		if r.EndpointID != EndpointID(pubOf(endpointKey)) {
			return
		}
		if again, err := SignRequest(endpointKey, r.Time); err != nil || again != s {
			t.Fatal("accepted a request that is not the canonical form of its fields")
		}
	})
}

func FuzzNewIssuers(f *testing.F) {
	a := mustCert(f, coreKey, edgeIssuer())
	f.Add(a, a)
	f.Add(a, "")
	f.Fuzz(func(t *testing.T, x, y string) {
		s, err := NewIssuers(pubOf(coreKey), []string{x, y}, DefaultSkew)
		if err == nil && s.Len() != 2 {
			t.Fatal("accepted set lost an issuer")
		}
	})
}
