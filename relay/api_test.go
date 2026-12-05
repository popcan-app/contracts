package relay

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestTicketRequestJSON(t *testing.T) {
	req, err := SignRequest(endpointKey, t0)
	if err != nil {
		t.Fatal(err)
	}
	body, err := EncodeTicketRequest(req)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"request":"`+req+`"}` {
		t.Fatalf("body %s", body)
	}
	tests := []struct {
		name string
		body string
		want error
	}{
		{"valid", string(body), nil},
		{"unknown field", `{"request":"` + req + `","x":1}`, ErrMalformed},
		{"duplicate field", `{"request":"AQ","request":"` + req + `"}`, ErrMalformed},
		{"whitespace", `{ "request":"` + req + `"}`, ErrMalformed},
		{"trailing data", string(body) + `{}`, ErrMalformed},
		{"missing", `{}`, ErrMalformed},
		{"null", `null`, ErrMalformed},
		{"number", `{"request":1}`, ErrMalformed},
		{"ticket instead of request", `{"request":"` + mustIssue(t, edgeKey, claims()) + `"}`, ErrMalformed},
		{"escaped", "{\"request\":\"\\u0041" + req[1:] + `"}`, ErrMalformed},
		{"oversized", `{"request":"` + strings.Repeat("A", MaxBody) + `"}`, ErrTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := DecodeTicketRequest([]byte(tt.body))
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
			if err == nil && got != req {
				t.Fatal("request differs")
			}
		})
	}
	if _, err := EncodeTicketRequest("AQ"); err == nil {
		t.Fatal("encoded a malformed request")
	}
}

func TestTicketResponseJSON(t *testing.T) {
	tok := mustIssue(t, edgeKey, claims())
	r, err := NewTicketResponse(tok)
	if err != nil {
		t.Fatal(err)
	}
	if !r.ExpiresAt.Equal(t0.Add(Lifetime)) || !r.RenewAt.Equal(claims().RenewAt()) {
		t.Fatalf("response %+v", r)
	}
	body, err := EncodeTicketResponse(r)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"ticket":"` + tok + `","expiresAt":"2027-01-04T10:00:00Z","renewAt":"2026-12-25T10:00:00Z"}`
	if string(body) != want {
		t.Fatalf("body %s", body)
	}
	mod := func(f func(m map[string]any)) string {
		m := map[string]any{"ticket": tok, "expiresAt": "2027-01-04T10:00:00Z", "renewAt": "2026-12-25T10:00:00Z"}
		f(m)
		b, _ := json.Marshal(m)
		return string(b)
	}
	tests := []struct {
		name string
		body string
		want error
	}{
		{"valid", want, nil},
		{"reordered keys", mod(func(map[string]any) {}), ErrMalformed},
		{"expiry differs from ticket", strings.Replace(want, "2027-01-04T10:00:00Z", "2027-01-05T10:00:00Z", 1), ErrMalformed},
		{"renewal differs", strings.Replace(want, "2026-12-25T10:00:00Z", "2026-12-24T10:00:00Z", 1), ErrMalformed},
		{"offset time", strings.Replace(want, "2027-01-04T10:00:00Z", "2027-01-04T11:00:00+01:00", 1), ErrMalformed},
		{"fractional time", strings.Replace(want, "2027-01-04T10:00:00Z", "2027-01-04T10:00:00.5Z", 1), ErrMalformed},
		{"unknown field", strings.Replace(want, `{`, `{"x":1,`, 1), ErrMalformed},
		{"malformed ticket", strings.Replace(want, tok, "AQ", 1), ErrMalformed},
		{"missing times", `{"ticket":"` + tok + `"}`, ErrMalformed},
		{"oversized", strings.Repeat(" ", MaxBody+1), ErrTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := DecodeTicketResponse([]byte(tt.body), claims().EndpointID)
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
			if err == nil && got != r {
				t.Fatalf("response %+v", got)
			}
		})
	}
	other := claims()
	other.EndpointID = endpoint(9)
	if _, err := DecodeTicketResponse(mustResponse(t, mustIssue(t, edgeKey, other)), claims().EndpointID); !errors.Is(err, ErrSubject) {
		t.Fatalf("accepted a ticket for another endpoint: %v", err)
	}
	bad := r
	bad.RenewAt = bad.RenewAt.Add(time.Second)
	if _, err := EncodeTicketResponse(bad); !errors.Is(err, ErrMalformed) {
		t.Fatalf("encoded an inconsistent response: %v", err)
	}
}

func TestEndpointIDText(t *testing.T) {
	e := endpoint(7)
	b, err := e.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	var got EndpointID
	if err := got.UnmarshalText(b); err != nil || got != e || !got.PublicKey().Equal(pubOf(key(7))) {
		t.Fatalf("round trip: %v", err)
	}
	for _, s := range []string{"", strings.ToUpper(e.String()), e.String()[:62], e.String() + "00", "zz" + e.String()[2:]} {
		if _, err := ParseEndpointID(s); !errors.Is(err, ErrMalformed) {
			t.Fatalf("%q: %v", s, err)
		}
	}
}

func FuzzDecodeTicketRequest(f *testing.F) {
	req, _ := SignRequest(endpointKey, t0)
	body, _ := EncodeTicketRequest(req)
	f.Add(body)
	f.Add([]byte(`{"request":""}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		got, err := DecodeTicketRequest(b)
		if err != nil {
			return
		}
		if again, err := EncodeTicketRequest(got); err != nil || string(again) != string(b) {
			t.Fatal("accepted request body does not round-trip")
		}
	})
}

func FuzzDecodeTicketResponse(f *testing.F) {
	r, _ := NewTicketResponse(mustIssue(f, edgeKey, claims()))
	body, _ := EncodeTicketResponse(r)
	f.Add(body)
	f.Add([]byte(`{}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		got, err := DecodeTicketResponse(b, claims().EndpointID)
		if err != nil {
			return
		}
		if again, err := EncodeTicketResponse(got); err != nil || string(again) != string(b) {
			t.Fatal("accepted response body does not round-trip")
		}
	})
}

func mustResponse(t testing.TB, tok string) []byte {
	t.Helper()
	r, err := NewTicketResponse(tok)
	if err != nil {
		t.Fatal(err)
	}
	b, err := EncodeTicketResponse(r)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func FuzzParseEndpointID(f *testing.F) {
	f.Add(endpoint(7).String())
	f.Add("")
	f.Add(strings.ToUpper(endpoint(7).String()))
	f.Fuzz(func(t *testing.T, s string) {
		e, err := ParseEndpointID(s)
		if err != nil {
			return
		}
		if e.String() != s {
			t.Fatal("accepted endpoint ID does not round-trip")
		}
		var u EndpointID
		if err := u.UnmarshalText([]byte(s)); err != nil || u != e {
			t.Fatal("UnmarshalText disagrees with ParseEndpointID")
		}
	})
}
