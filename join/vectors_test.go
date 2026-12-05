package join

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/sign"
)

type vector struct {
	Name        string   `json:"name"`
	MainSeed    string   `json:"mainSeed"`
	JoinerSeed  string   `json:"joinerSeed"`
	Secret      string   `json:"secret"`
	Expires     int64    `json:"expires"`
	Hints       []string `json:"hints"`
	JoinerNonce string   `json:"joinerNonce"`
	MainNonce   string   `json:"mainNonce"`
	JoinerName  string   `json:"joinerName"`
	MainName    string   `json:"mainName"`
	Epoch       int64    `json:"epoch"`

	Token       string   `json:"token"`
	TokenID     string   `json:"tokenId"`
	Commit      string   `json:"commit"`
	Proof       string   `json:"proof"`
	SAS         string   `json:"sas"`
	Emoji       [4]int   `json:"emoji"`
	EmojiNames  []string `json:"emojiNames"`
	Fingerprint string   `json:"fingerprint"`
	AcceptSig   string   `json:"acceptSignature"`
	AcceptPre   string   `json:"acceptPreimage"`
	Hello       string   `json:"hello"`
	Challenge   string   `json:"challenge"`
	Reveal      string   `json:"reveal"`
	Accept      string   `json:"accept"`
	Reason      string   `json:"rejectReason"`
	Reject      string   `json:"reject"`
	HelloFrame  string   `json:"helloFrame"`
}

type emojiEntry struct {
	CodePoint string `json:"codePoint"`
	Name      string `json:"name"`
}

func emojiEntries() []emojiEntry {
	var out []emojiEntry
	for _, e := range EmojiTable() {
		r, _ := utf8.DecodeRuneInString(e.Char)
		out = append(out, emojiEntry{CodePoint: fmt.Sprintf("U+%04X", r), Name: e.Name})
	}
	return out
}

type vectorInput struct {
	name                 string
	hints                []string
	joinerName, mainName string
	epoch                int64
	reason               Reason
}

func vectorInputs() []vectorInput {
	return []vectorInput{
		{"no hints", nil, "Basement box", "Living room", 1, "declined"},
		{"four hints", []string{"https://relay.example.net", "192.0.2.10:7842", "[2001:db8::10]:7842", "https://relay2.example.org/r"}, "Büro ✓", "Main <server> & co", 42, "busy"},
	}
}

func parseHints(t testing.TB, in []string) []Hint {
	t.Helper()
	var out []Hint
	for _, s := range in {
		if strings.HasPrefix(s, "https://") {
			out = append(out, Hint{Relay: s})
			continue
		}
		ap, err := netip.ParseAddrPort(s)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, Hint{Addr: ap})
	}
	return out
}

func unhex(t testing.TB, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func buildVector(t *testing.T, in vectorInput) vector {
	t.Helper()
	v := vector{
		Name:        in.name,
		MainSeed:    hex.EncodeToString(fill("vector main "+in.name, 32)),
		JoinerSeed:  hex.EncodeToString(fill("vector joiner "+in.name, 32)),
		Secret:      hex.EncodeToString(fill("vector secret "+in.name, SecretSize)),
		Expires:     now.Unix() + 600,
		Hints:       in.hints,
		JoinerNonce: hex.EncodeToString(fill("vector joiner nonce "+in.name, NonceSize)),
		MainNonce:   hex.EncodeToString(fill("vector main nonce "+in.name, NonceSize)),
		JoinerName:  in.joinerName,
		MainName:    in.mainName,
		Epoch:       in.epoch,
	}
	mainKey := ed25519.NewKeyFromSeed(unhex(t, v.MainSeed))
	joinerKey := ed25519.NewKeyFromSeed(unhex(t, v.JoinerSeed))
	tok, err := NewToken(pub(mainKey), bytes.NewReader(unhex(t, v.Secret)), now, 10*time.Minute, parseHints(t, in.hints))
	if err != nil {
		t.Fatal(err)
	}
	if v.Token, err = EncodeToken(tok); err != nil {
		t.Fatal(err)
	}
	tid := tok.ID()
	v.TokenID = hex.EncodeToString(tid[:])

	reg := NewRegistry(Config{})
	if err := reg.Add(tok, now); err != nil {
		t.Fatal(err)
	}
	m, err := NewMainSession(reg, mainKey, pub(joinerKey), bytes.NewReader(unhex(t, v.MainNonce)))
	if err != nil {
		t.Fatal(err)
	}
	j, hello, err := NewJoinerSession(tok, pub(mainKey), pub(joinerKey), in.joinerName, bytes.NewReader(unhex(t, v.JoinerNonce)), now)
	if err != nil {
		t.Fatal(err)
	}
	challenge, err := m.Hello(hello, now)
	if err != nil {
		t.Fatal(err)
	}
	reveal, err := j.Challenge(challenge)
	if err != nil {
		t.Fatal(err)
	}
	sas, err := m.Reveal(reveal, now)
	if err != nil {
		t.Fatal(err)
	}
	accept, err := m.Accept(in.epoch, in.mainName, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := j.Result(accept); err != nil {
		t.Fatal(err)
	}
	msg, err := decodeMessage(accept)
	if err != nil {
		t.Fatal(err)
	}
	_, sig, err := msg.accept()
	if err != nil {
		t.Fatal(err)
	}
	commit := commitOf([NonceSize]byte(unhex(t, v.JoinerNonce)))
	proof := proofOf(tok.Secret, pub(mainKey), pub(joinerKey), commit)
	v.Commit = hex.EncodeToString(commit[:])
	v.Proof = hex.EncodeToString(proof[:])
	v.SAS = hex.EncodeToString(sas[:])
	v.Emoji = sas.Indices()
	for _, e := range sas.Emoji() {
		v.EmojiNames = append(v.EmojiNames, e.Name)
	}
	v.Fingerprint = sas.Fingerprint()
	v.AcceptSig = hex.EncodeToString(sig)
	body := acceptBody{V: Version, Type: typeAccept, Epoch: in.epoch, Name: in.mainName}
	signed, err := acceptSigned(body, pub(mainKey), pub(joinerKey), sas)
	if err != nil {
		t.Fatal(err)
	}
	v.AcceptPre = hex.EncodeToString(id.Framed(sign.ContextJoinAccept, signed))
	reject, err := EncodeReject(in.reason)
	if err != nil {
		t.Fatal(err)
	}
	v.Reason, v.Reject = string(in.reason), string(reject)
	frame, err := EncodeFrame(hello)
	if err != nil {
		t.Fatal(err)
	}
	v.HelloFrame = hex.EncodeToString(frame)
	v.Hello, v.Challenge, v.Reveal, v.Accept = string(hello), string(challenge), string(reveal), string(accept)
	return v
}

func TestVectorsEncode(t *testing.T) {
	var vs []vector
	for _, in := range vectorInputs() {
		vs = append(vs, buildVector(t, in))
	}
	got, err := json.MarshalIndent(map[string]any{"emojiTable": emojiEntries(), "vectors": vs, "badTokens": badTokens(t)}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	path := filepath.Join("testdata", "vectors.json")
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
		t.Fatal("vectors changed; run go test ./join -update if intended")
	}
}

func TestVectorsDecode(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		EmojiTable []emojiEntry `json:"emojiTable"`
		Vectors    []vector     `json:"vectors"`
		BadTokens  []badToken   `json:"badTokens"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	table := EmojiTable()
	if len(file.EmojiTable) != len(table) {
		t.Fatal("emoji table size")
	}
	for i, e := range file.EmojiTable {
		cp, err := strconv.ParseUint(strings.TrimPrefix(e.CodePoint, "U+"), 16, 32)
		if err != nil || string(rune(cp)) != table[i].Char || e.Name != table[i].Name {
			t.Fatalf("emoji %d differs from the vector", i)
		}
	}
	if len(file.Vectors) != len(vectorInputs()) {
		t.Fatal("vector count")
	}
	for _, v := range file.Vectors {
		t.Run(v.Name, func(t *testing.T) { checkVector(t, v) })
	}
	if len(file.BadTokens) != len(badTokens(t)) {
		t.Fatal("bad token count")
	}
	for _, b := range file.BadTokens {
		t.Run(b.Name, func(t *testing.T) { checkBadToken(t, b) })
	}
}

func checkVector(t *testing.T, v vector) {
	mainKey := ed25519.NewKeyFromSeed(unhex(t, v.MainSeed))
	joinerKey := ed25519.NewKeyFromSeed(unhex(t, v.JoinerSeed))
	tok, err := ParseToken(v.Token)
	if err != nil {
		t.Fatal(err)
	}
	tid := tok.ID()
	if !bytes.Equal(tok.Main, pub(mainKey)) || !bytes.Equal(tok.Secret[:], unhex(t, v.Secret)) ||
		tok.Expires != v.Expires || hex.EncodeToString(tid[:]) != v.TokenID || len(tok.Hints) != len(v.Hints) {
		t.Fatal("token fields differ from the vector")
	}
	for i, h := range parseHints(t, v.Hints) {
		if tok.Hints[i] != h {
			t.Fatalf("hint %d differs", i)
		}
	}

	reg := NewRegistry(Config{})
	if err := reg.Add(tok, now); err != nil {
		t.Fatal(err)
	}
	m, err := NewMainSession(reg, mainKey, pub(joinerKey), bytes.NewReader(unhex(t, v.MainNonce)))
	if err != nil {
		t.Fatal(err)
	}
	hm, err := decodeMessage([]byte(v.Hello))
	if err != nil {
		t.Fatal(err)
	}
	h, err := hm.hello()
	if err != nil {
		t.Fatal(err)
	}
	if hex.EncodeToString(h.Commit[:]) != v.Commit || hex.EncodeToString(h.Proof[:]) != v.Proof || h.Name != v.JoinerName || h.TokenID != tid {
		t.Fatal("hello fields differ from the vector")
	}
	challenge, err := m.Hello([]byte(v.Hello), now)
	if err != nil || string(challenge) != v.Challenge {
		t.Fatalf("challenge: %v", err)
	}
	sas, err := m.Reveal([]byte(v.Reveal), now)
	if err != nil || hex.EncodeToString(sas[:]) != v.SAS {
		t.Fatalf("sas: %v", err)
	}
	if sas.Indices() != v.Emoji || sas.Fingerprint() != v.Fingerprint {
		t.Fatal("emoji or fingerprint differ")
	}
	for i, e := range sas.Emoji() {
		if e.Name != v.EmojiNames[i] {
			t.Fatalf("emoji name %d differs", i)
		}
	}

	j, hello, err := NewJoinerSession(tok, pub(mainKey), pub(joinerKey), v.JoinerName, bytes.NewReader(unhex(t, v.JoinerNonce)), now)
	if err != nil || string(hello) != v.Hello {
		t.Fatalf("hello: %v", err)
	}
	reveal, err := j.Challenge([]byte(v.Challenge))
	if err != nil || string(reveal) != v.Reveal {
		t.Fatalf("reveal: %v", err)
	}
	got, err := j.Result([]byte(v.Accept))
	if err != nil || got != (Accepted{Epoch: v.Epoch, MainName: v.MainName}) {
		t.Fatalf("accept: %v", err)
	}
	body := acceptBody{V: Version, Type: typeAccept, Epoch: v.Epoch, Name: v.MainName}
	signed, err := acceptSigned(body, pub(mainKey), pub(joinerKey), sas)
	if err != nil {
		t.Fatal(err)
	}
	if err := sign.Verify(pub(mainKey), sign.ContextJoinAccept, signed, unhex(t, v.AcceptSig)); err != nil {
		t.Fatal(err)
	}
	if hex.EncodeToString(id.Framed(sign.ContextJoinAccept, signed)) != v.AcceptPre {
		t.Fatal("accept preimage differs")
	}
	if !ed25519.Verify(pub(mainKey), unhex(t, v.AcceptPre), unhex(t, v.AcceptSig)) {
		t.Fatal("accept signature does not verify over the preimage")
	}
	if acc, err := m.Accept(v.Epoch, v.MainName, now); err != nil || string(acc) != v.Accept {
		t.Fatalf("main accept: %v", err)
	}
	if rej, err := EncodeReject(Reason(v.Reason)); err != nil || string(rej) != v.Reject {
		t.Fatalf("reject: %v", err)
	}
	rm, err := decodeMessage([]byte(v.Reject))
	if err != nil {
		t.Fatal(err)
	}
	if re, ok := errors.AsType[*RejectError](rm.reject()); !ok || string(re.Reason) != v.Reason {
		t.Fatal("reject reason differs")
	}
	msgBytes, rest, err := DecodeFrame(unhex(t, v.HelloFrame))
	if err != nil || len(rest) != 0 || string(msgBytes) != v.Hello {
		t.Fatalf("frame: %v", err)
	}
}
