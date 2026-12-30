package sign

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/popcan-app/contracts/id"
)

const (
	HeaderID            = "Popcan-Id"
	HeaderSentAt        = "Popcan-Sent-At"
	HeaderSignature     = "Popcan-Signature"
	HeaderSignatureFrom = "Popcan-Signature-From"
	HeaderSignatureInto = "Popcan-Signature-Into"
	HeaderCoreSignature = "Portal-Signature"

	SignatureScheme = "ed25519="
	Window          = 10 * time.Minute

	maxHeader = 128
)

func RequestTarget(r *http.Request) string {
	if r.URL.RawQuery == "" {
		return r.URL.EscapedPath()
	}
	return r.URL.EscapedPath() + "?" + r.URL.RawQuery
}

func Message(method, target, sentAt string, body []byte) []byte {
	sum := sha256.Sum256(body)
	return []byte(strings.Join([]string{strings.ToUpper(method), target, sentAt, hex.EncodeToString(sum[:])}, "\n"))
}

func StringToSign(context, method, target, sentAt string, body []byte) []byte {
	return id.Framed(context, Message(method, target, sentAt, body))
}

func FormatSentAt(t time.Time) string { return t.UTC().Truncate(time.Second).Format(time.RFC3339) }

func EncodeSignature(sig []byte) string {
	return SignatureScheme + base64.RawURLEncoding.EncodeToString(sig)
}

func DecodeSignature(v string) ([]byte, error) {
	if v == "" {
		return nil, ErrUnsigned
	}
	if len(v) > maxHeader {
		return nil, ErrSignature
	}
	raw, ok := strings.CutPrefix(v, SignatureScheme)
	if !ok {
		return nil, ErrSignature
	}
	sig, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, ErrSignature
	}
	return sig, nil
}

func SignRequest(r *http.Request, s Signer, body []byte, now time.Time) {
	signRequest(r, s, ContextIngest, body, now)
}

func SignRequestAs(r *http.Request, s Signer, context string, body []byte, now time.Time) error {
	if !idRequestContext(context) {
		return ErrContext
	}
	signRequest(r, s, context, body, now)
	return nil
}

func signRequest(r *http.Request, s Signer, context string, body []byte, now time.Time) {
	sentAt := FormatSentAt(now)
	r.Header.Set(HeaderID, s.ID())
	r.Header.Set(HeaderSentAt, sentAt)
	r.Header.Set(HeaderSignature, EncodeSignature(s.Sign(context, Message(r.Method, RequestTarget(r), sentAt, body))))
}

func VerifyRequest(r *http.Request, body []byte, now time.Time, window time.Duration) (string, error) {
	return VerifyRequestAs(r, ContextIngest, body, now, window)
}

func VerifyRequestAs(r *http.Request, context string, body []byte, now time.Time, window time.Duration) (string, error) {
	if !idRequestContext(context) {
		return "", ErrContext
	}
	if err := checkClock(r.Header, now, window); err != nil {
		return "", err
	}
	return verifyStored(r.Method, RequestTarget(r), r.Header, context, body)
}

func idRequestContext(context string) bool {
	switch context {
	case ContextIngest, ContextExportRead, ContextStatisticsDelete, ContextTicketSend, ContextTicketRead:
		return true
	}
	return false
}

func VerifyStored(method, target string, h http.Header, body []byte) (string, error) {
	return verifyStored(method, target, h, ContextIngest, body)
}

func VerifyStoredAs(method, target string, h http.Header, context string, body []byte) (string, error) {
	if !idRequestContext(context) {
		return "", ErrContext
	}
	return verifyStored(method, target, h, context, body)
}

func SentAt(h http.Header) (time.Time, error) {
	v := h.Get(HeaderSentAt)
	if v == "" {
		return time.Time{}, ErrUnsigned
	}
	return parseSentAt(v)
}

func verifyStored(method, target string, h http.Header, context string, body []byte) (string, error) {
	popID := h.Get(HeaderID)
	sentAt := h.Get(HeaderSentAt)
	if popID == "" || sentAt == "" {
		return "", ErrUnsigned
	}
	if _, err := parseSentAt(sentAt); err != nil {
		return "", err
	}
	pub, err := id.DecodeID(popID)
	if err != nil {
		return "", ErrID
	}
	if err := verifyHeader(h, HeaderSignature, pub, context, Message(method, target, sentAt, body)); err != nil {
		return "", err
	}
	return id.EncodeID(pub)
}

func SignCoreRequest(r *http.Request, priv ed25519.PrivateKey, body []byte, now time.Time) error {
	sentAt := FormatSentAt(now)
	sig, err := Sign(priv, ContextCore, Message(r.Method, RequestTarget(r), sentAt, body))
	if err != nil {
		return err
	}
	r.Header.Set(HeaderSentAt, sentAt)
	r.Header.Set(HeaderCoreSignature, EncodeSignature(sig))
	return nil
}

func VerifyCoreRequest(r *http.Request, body []byte, pub ed25519.PublicKey, now time.Time, window time.Duration) error {
	if err := checkClock(r.Header, now, window); err != nil {
		return err
	}
	return verifyHeader(r.Header, HeaderCoreSignature, pub, ContextCore, Message(r.Method, RequestTarget(r), r.Header.Get(HeaderSentAt), body))
}

func parseSentAt(v string) (time.Time, error) {
	if len(v) > maxHeader {
		return time.Time{}, ErrClock
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return time.Time{}, ErrClock
	}
	return t, nil
}

func checkClock(h http.Header, now time.Time, window time.Duration) error {
	t, err := SentAt(h)
	if err != nil {
		return err
	}
	if window <= 0 || window > Window {
		window = Window
	}
	if d := now.Sub(t); d > window || d < -window {
		return ErrClock
	}
	return nil
}

func verifyHeader(h http.Header, name string, pub ed25519.PublicKey, context string, msg []byte) error {
	sig, err := DecodeSignature(h.Get(name))
	if err != nil {
		return err
	}
	return Verify(pub, context, msg, sig)
}
