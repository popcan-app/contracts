package relay

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
	"time"
)

func requestBodyOf(e []byte, at uint64) []byte {
	b := append([]byte{Version}, e...)
	return binary.BigEndian.AppendUint64(b, at)
}

func TestRequest(t *testing.T) {
	good, err := SignRequest(endpointKey, t0.Add(500*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	ep := []byte(pubOf(endpointKey))
	at := uint64(t0.Unix())
	small := make([]byte, 32)
	small[0] = 1
	raw := decodeRaw(t, good)

	tests := []struct {
		name   string
		req    string
		now    time.Time
		window time.Duration
		want   error
	}{
		{"valid", good, t0, time.Minute, nil},
		{"edge of window late", good, t0.Add(time.Minute), time.Minute, nil},
		{"edge of window early", good, t0.Add(-time.Minute), time.Minute, nil},
		{"too old", good, t0.Add(time.Minute + time.Second), time.Minute, ErrClock},
		{"from the future", good, t0.Add(-time.Minute - time.Second), time.Minute, ErrClock},
		{"zero window", good, t0, 0, ErrInvalid},
		{"window too large", good, t0, MaxSkew + time.Second, ErrInvalid},
		{"signed by another key", rawSign(otherKey, ContextRequest, requestBodyOf(ep, at)), t0, time.Minute, ErrSignature},
		{"wrong context", rawSign(endpointKey, ContextTicket, requestBodyOf(ep, at)), t0, time.Minute, ErrSignature},
		{"small-order endpoint", rawSign(otherKey, ContextRequest, requestBodyOf(small, at)), t0, time.Minute, ErrKey},
		{"time out of range", rawSign(endpointKey, ContextRequest, requestBodyOf(ep, 1<<63)), t0, time.Minute, ErrMalformed},
		{"malleated signature", base64.RawURLEncoding.EncodeToString(append(raw[:requestBody:requestBody], addL(raw[requestBody:])...)), t0, time.Minute, ErrSignature},
		{"trailing byte", base64.RawURLEncoding.EncodeToString(append(append([]byte(nil), raw...), 0)), t0, time.Minute, ErrMalformed},
		{"truncated", good[:len(good)-4], t0, time.Minute, ErrMalformed},
		{"oversized", strings.Repeat("A", MaxText+1), t0, time.Minute, ErrTooLarge},
		{"ticket as request", mustIssue(t, endpointKey, claims()), t0, time.Minute, ErrMalformed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := VerifyRequest(tt.req, tt.now, tt.window)
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
			if err == nil && (r.EndpointID != EndpointID(ep) || !r.Time.Equal(t0)) {
				t.Fatalf("request differs: %+v", r)
			}
		})
	}
}

func TestSignRequestRefuses(t *testing.T) {
	if _, err := SignRequest(endpointKey[:3], t0); !errors.Is(err, ErrKey) {
		t.Fatal(err)
	}
	if _, err := SignRequest(endpointKey, time.Unix(-5, 0)); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}
