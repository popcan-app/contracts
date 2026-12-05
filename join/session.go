package join

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/subtle"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"time"

	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/sign"
)

type step int

const (
	stepHello step = iota
	stepReveal
	stepDecision
	stepChallenge
	stepResult
	stepDone
)

type MainSession struct {
	reg        *Registry
	signer     crypto.Signer
	main       ed25519.PublicKey
	joiner     ed25519.PublicKey
	rand       io.Reader
	step       step
	tokenID    TokenID
	secret     [SecretSize]byte
	commit     [32]byte
	nonce      [NonceSize]byte
	sas        SAS
	joinerName string
}

func NewMainSession(reg *Registry, signer crypto.Signer, joiner ed25519.PublicKey, rand io.Reader) (*MainSession, error) {
	if reg == nil || signer == nil {
		return nil, ErrKey
	}
	main, ok := signer.Public().(ed25519.PublicKey)
	if !ok || id.WeakKey(main) || id.WeakKey(joiner) || bytes.Equal(main, joiner) {
		return nil, ErrKey
	}
	if rand == nil {
		return nil, ErrRandom
	}
	return &MainSession{reg: reg, signer: signer, main: bytes.Clone(main), joiner: bytes.Clone(joiner), rand: rand}, nil
}

func (s *MainSession) TokenID() TokenID { return s.tokenID }

func (s *MainSession) JoinerName() string { return s.joinerName }

func (s *MainSession) Hello(raw []byte, now time.Time) ([]byte, error) {
	out, err := s.hello(raw, now)
	if err != nil {
		s.Close()
	}
	return out, err
}

func (s *MainSession) hello(raw []byte, now time.Time) ([]byte, error) {
	m, err := expect(raw, s.step == stepHello && s.reg != nil, typeHello)
	if err != nil {
		return nil, err
	}
	h, err := m.hello()
	if err != nil {
		return nil, err
	}
	secret, err := s.reg.begin(s, h, now)
	if err != nil {
		return nil, err
	}
	s.tokenID, s.secret, s.commit, s.joinerName = h.TokenID, secret, h.Commit, h.Name
	s.step = stepReveal
	if err := readRandom(s.rand, s.nonce[:]); err != nil {
		return nil, err
	}
	return encodeNonce(typeChallenge, s.nonce)
}

func (s *MainSession) Close() {
	if s.step != stepHello && s.step != stepDone && s.reg != nil {
		s.reg.release(s.tokenID, s)
	}
	s.step = stepDone
}

func (s *MainSession) Reveal(raw []byte, now time.Time) (SAS, error) {
	sas, err := s.reveal(raw, now)
	if err != nil {
		s.Close()
	}
	return sas, err
}

func (s *MainSession) reveal(raw []byte, now time.Time) (SAS, error) {
	m, err := expect(raw, s.step == stepReveal, typeReveal)
	if err != nil {
		return SAS{}, err
	}
	joinerNonce, err := m.nonce()
	if err != nil {
		return SAS{}, err
	}
	if c := commitOf(joinerNonce); subtle.ConstantTimeCompare(c[:], s.commit[:]) != 1 {
		return SAS{}, ErrCommit
	}
	if err := s.reg.live(s.tokenID, now); err != nil {
		return SAS{}, err
	}
	sas, err := deriveSAS(s.secret, s.main, s.joiner, s.nonce, joinerNonce)
	if err != nil {
		return SAS{}, err
	}
	s.sas = sas
	s.step = stepDecision
	return sas, nil
}

func (s *MainSession) Accept(epoch int64, mainName string, now time.Time) ([]byte, error) {
	if s.step != stepDecision {
		return nil, ErrOrder
	}
	if epoch < 1 || epoch > MaxEpoch {
		return nil, ErrEpoch
	}
	if err := CheckName(mainName); err != nil {
		return nil, err
	}
	body := acceptBody{V: Version, Type: typeAccept, Epoch: epoch, Name: mainName}
	msg, err := acceptSigned(body, s.main, s.joiner, s.sas)
	if err != nil {
		return nil, err
	}
	framed := id.Framed(sign.ContextJoinAccept, msg)
	sig, err := s.signer.Sign(s.rand, framed, crypto.Hash(0))
	if err != nil || sign.Verify(s.main, sign.ContextJoinAccept, msg, sig) != nil {
		return nil, ErrKey
	}
	out, err := encodeAccept(body, sig)
	if err != nil {
		return nil, err
	}
	err = s.reg.consume(s.tokenID, now)
	s.Close()
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *MainSession) Reject(reason Reason) ([]byte, error) {
	if s.step != stepReveal && s.step != stepDecision {
		return nil, ErrOrder
	}
	out, err := EncodeReject(reason)
	if err != nil {
		return nil, err
	}
	s.Close()
	return out, nil
}

type JoinerSession struct {
	token  Token
	joiner ed25519.PublicKey
	step   step
	nonce  [NonceSize]byte
	sas    SAS
	hasSAS bool
}

type Accepted struct {
	Epoch    int64
	MainName string
}

func NewJoinerSession(t Token, mainKey, joinerKey ed25519.PublicKey, name string, rand io.Reader, now time.Time) (*JoinerSession, []byte, error) {
	if _, err := EncodeToken(t); err != nil {
		return nil, nil, err
	}
	if len(mainKey) != ed25519.PublicKeySize || !bytes.Equal(mainKey, t.Main) {
		return nil, nil, ErrPeer
	}
	if id.WeakKey(joinerKey) || bytes.Equal(joinerKey, t.Main) {
		return nil, nil, ErrKey
	}
	if now.Unix() >= t.Expires {
		return nil, nil, ErrExpired
	}
	if err := CheckName(name); err != nil {
		return nil, nil, err
	}
	j := &JoinerSession{token: t, joiner: bytes.Clone(joinerKey), step: stepChallenge}
	j.token.Main = bytes.Clone(t.Main)
	if err := readRandom(rand, j.nonce[:]); err != nil {
		return nil, nil, err
	}
	commit := commitOf(j.nonce)
	out, err := encodeHello(hello{
		TokenID: t.ID(),
		Commit:  commit,
		Proof:   proofOf(t.Secret, t.Main, joinerKey, commit),
		Name:    name,
	})
	if err != nil {
		return nil, nil, err
	}
	return j, out, nil
}

func (j *JoinerSession) SAS() (SAS, bool) { return j.sas, j.hasSAS }

func (j *JoinerSession) Challenge(raw []byte) ([]byte, error) {
	out, err := j.challenge(raw)
	if err != nil {
		j.step = stepDone
	}
	return out, err
}

func (j *JoinerSession) challenge(raw []byte) ([]byte, error) {
	m, err := expect(raw, j.step == stepChallenge, typeChallenge, typeReject)
	if err != nil {
		return nil, err
	}
	if m.typ == typeReject {
		return nil, m.reject()
	}
	mainNonce, err := m.nonce()
	if err != nil {
		return nil, err
	}
	sas, err := deriveSAS(j.token.Secret, j.token.Main, j.joiner, mainNonce, j.nonce)
	if err != nil {
		return nil, err
	}
	out, err := encodeNonce(typeReveal, j.nonce)
	if err != nil {
		return nil, err
	}
	j.sas, j.hasSAS = sas, true
	j.step = stepResult
	return out, nil
}

func (j *JoinerSession) Result(raw []byte) (Accepted, error) {
	if j.step != stepResult {
		j.step = stepDone
		return Accepted{}, ErrOrder
	}
	j.step = stepDone
	m, err := expect(raw, true, typeAccept, typeReject)
	if err != nil {
		return Accepted{}, err
	}
	if m.typ == typeReject {
		return Accepted{}, m.reject()
	}
	body, sig, err := m.accept()
	if err != nil {
		return Accepted{}, err
	}
	msg, err := acceptSigned(body, j.token.Main, j.joiner, j.sas)
	if err != nil {
		return Accepted{}, err
	}
	if sign.Verify(j.token.Main, sign.ContextJoinAccept, msg, sig) != nil {
		return Accepted{}, ErrSignature
	}
	return Accepted{Epoch: body.Epoch, MainName: body.Name}, nil
}

func expect(raw []byte, inOrder bool, types ...string) (message, error) {
	if !inOrder {
		return message{}, ErrOrder
	}
	m, err := decodeMessage(raw)
	if err != nil {
		return message{}, err
	}
	if !slices.Contains(types, m.typ) {
		return message{}, ErrOrder
	}
	return m, nil
}

func (s MainSession) String() string { return "join-main-session:" + s.tokenID.String() }

func (j JoinerSession) String() string { return "join-joiner-session:" + j.token.ID().String() }

func (s MainSession) GoString() string { return s.String() }

func (j JoinerSession) GoString() string { return j.String() }

func (s MainSession) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, s.String()) }

func (j JoinerSession) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, j.String()) }

func (s MainSession) LogValue() slog.Value { return slog.StringValue(s.String()) }

func (j JoinerSession) LogValue() slog.Value { return slog.StringValue(j.String()) }
