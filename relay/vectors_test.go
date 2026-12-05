package relay

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite golden files")

type vectors struct {
	CoreSeed     string    `json:"coreSeed"`
	EdgeSeed     string    `json:"edgeSeed"`
	EndpointSeed string    `json:"endpointSeed"`
	Now          time.Time `json:"now"`
	Certificate  string    `json:"certificate"`
	KeyID        string    `json:"keyId"`
	Ticket       string    `json:"ticket"`
	Request      string    `json:"request"`
	OddTicket    string    `json:"oddLifetimeTicket"`
	OddResponse  string    `json:"oddLifetimeResponse"`
}

func oddClaims() Claims {
	c := claims()
	c.ExpiresAt = c.IssuedAt.Add(24*time.Hour + time.Second)
	return c
}

func buildVectors(t *testing.T) vectors {
	return vectors{
		CoreSeed:     hex.EncodeToString(coreKey.Seed()),
		EdgeSeed:     hex.EncodeToString(edgeKey.Seed()),
		EndpointSeed: hex.EncodeToString(endpointKey.Seed()),
		Now:          t0,
		Certificate:  mustCert(t, coreKey, edgeIssuer()),
		KeyID:        KeyIDOf(pubOf(edgeKey)).String(),
		Ticket:       mustIssue(t, edgeKey, claims()),
		Request: func() string {
			r, err := SignRequest(endpointKey, t0)
			if err != nil {
				t.Fatal(err)
			}
			return r
		}(),
		OddTicket:   mustIssue(t, edgeKey, oddClaims()),
		OddResponse: string(mustResponse(t, mustIssue(t, edgeKey, oddClaims()))),
	}
}

func TestGoldenVectors(t *testing.T) {
	path := filepath.Join("testdata", "vectors.json")
	got, err := json.MarshalIndent(buildVectors(t), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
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
		t.Fatal("vectors differ from testdata/vectors.json; the wire format changed")
	}
	var v vectors
	if err := json.Unmarshal(want, &v); err != nil {
		t.Fatal(err)
	}
	iss, err := NewIssuers(pubOf(coreKey), []string{v.Certificate}, DefaultSkew)
	if err != nil {
		t.Fatal(err)
	}
	c, err := Verify(v.Ticket, iss, v.Now)
	if err != nil || c.Issuer.String() != v.KeyID {
		t.Fatalf("relay: %v", err)
	}
	if _, err := VerifyRequest(v.Request, v.Now, time.Minute); err != nil {
		t.Fatalf("request: %v", err)
	}
	if _, err := Verify(v.OddTicket, iss, v.Now); err != nil {
		t.Fatalf("odd lifetime ticket: %v", err)
	}
	r, err := DecodeTicketResponse([]byte(v.OddResponse), EndpointID(pubOf(endpointKey)))
	if err != nil || r.Ticket != v.OddTicket || !r.RenewAt.Equal(t0.Add(16*time.Hour)) {
		t.Fatalf("odd lifetime response: %+v %v", r, err)
	}
}
