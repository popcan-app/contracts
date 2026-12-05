package dns

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/popcan-app/contracts/id"
)

var updateGolden = flag.Bool("update", false, "rewrite golden files")

type vectors struct {
	Phrase       string    `json:"phrase"`
	ID           string    `json:"id"`
	DNSKey       string    `json:"dnsKey"`
	Now          time.Time `json:"now"`
	NameEntropy  string    `json:"nameEntropy"`
	Name         string    `json:"name"`
	Claim        string    `json:"claim"`
	ChosenClaim  string    `json:"chosenClaim"`
	Update       string    `json:"update"`
	Keepalive    string    `json:"keepalive"`
	ProbeQuery   string    `json:"probeQuery"`
	ProbeMessage string    `json:"probeMessage"`
	ProbeReply   string    `json:"probeReply"`
	Status       string    `json:"status"`
}

func buildVectors(t *testing.T) vectors {
	k, err := DeriveKey(phrase)
	if err != nil {
		t.Fatal(err)
	}
	ident, err := id.FromMnemonic(phrase)
	if err != nil {
		t.Fatal(err)
	}
	entropy := []byte{0, 1, 2, 31, 32, 255, 26, 27, 30, 7}
	name, err := GenerateName(bytes.NewReader(entropy))
	if err != nil {
		t.Fatal(err)
	}
	u := update()
	u.Name = name
	p := probe()
	p.Name = name
	q, err := EncodeProbeQuery(p)
	if err != nil {
		t.Fatal(err)
	}
	msg, err := ProbeMessage(p)
	if err != nil {
		t.Fatal(err)
	}
	st := status()
	st.Name = name
	statusRaw, err := EncodeStatus(st)
	if err != nil {
		t.Fatal(err)
	}
	return vectors{
		Phrase:       phrase,
		ID:           ident.ID(),
		DNSKey:       keyText(t, k),
		Now:          t0,
		NameEntropy:  hex.EncodeToString(entropy),
		Name:         name,
		Claim:        string(mustClaim(t, k, claim())),
		ChosenClaim:  string(mustClaim(t, k, Claim{Name: "kitchen", Voucher: "dm91Y2hlci0wMDAwMDAwMQ", Time: t0})),
		Update:       string(mustUpdate(t, k, u)),
		Keepalive:    string(mustUpdate(t, k, Update{Name: name, Seq: 8, Time: t0.Add(24 * time.Hour), Mode: ModeDDNS})),
		ProbeQuery:   q,
		ProbeMessage: hex.EncodeToString(msg),
		ProbeReply:   string(mustProbe(t, k, p)),
		Status:       string(statusRaw),
	}
}

func TestGoldenVectors(t *testing.T) {
	path := filepath.Join("testdata", "vectors.json")
	got, err := json.MarshalIndent(buildVectors(t), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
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
		t.Fatal("vectors differ from testdata/vectors.json; the wire format changed (go test ./dns -update if intended)")
	}
	var v vectors
	if err := json.Unmarshal(want, &v); err != nil {
		t.Fatal(err)
	}
	pub, err := ParseKey(v.DNSKey)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := VerifyClaim([]byte(v.Claim)); err != nil || c.DNSKey != v.DNSKey {
		t.Fatalf("claim: %v", err)
	}
	if _, err := VerifyClaim([]byte(v.ChosenClaim)); err != nil {
		t.Fatalf("chosen claim: %v", err)
	}
	if _, err := VerifyUpdate([]byte(v.Update), pub); err != nil {
		t.Fatalf("update: %v", err)
	}
	if u, err := VerifyUpdate([]byte(v.Keepalive), pub); err != nil || !u.Keepalive() {
		t.Fatalf("keepalive: %v", err)
	}
	p, err := ParseProbeQuery(v.Name, v.ProbeQuery)
	if err != nil {
		t.Fatal(err)
	}
	msg, _ := hex.DecodeString(v.ProbeMessage)
	if back, err := ParseProbeMessage(msg); err != nil || back != p {
		t.Fatalf("probe message: %v", err)
	}
	if err := VerifyProbe([]byte(v.ProbeReply), pub, p); err != nil {
		t.Fatalf("probe reply: %v", err)
	}
	if _, err := DecodeStatus([]byte(v.Status)); err != nil {
		t.Fatalf("status: %v", err)
	}
}
