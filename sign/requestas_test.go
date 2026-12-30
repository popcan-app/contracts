package sign

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRequestAsBindsTheContext(t *testing.T) {
	a := ident(t, phraseA)
	b := ident(t, phraseB)
	target := "/v2/ids/" + a.ID() + "/export"
	newReq := func() *http.Request { return httptest.NewRequest(http.MethodGet, target, nil) }
	tests := []struct {
		name   string
		build  func() *http.Request
		verify string
		at     time.Time
		err    error
	}{
		{"export read verifies as export read", func() *http.Request {
			r := newReq()
			if err := SignRequestAs(r, a, ContextExportRead, nil, now); err != nil {
				t.Fatal(err)
			}
			return r
		}, ContextExportRead, now, nil},
		{"ingest signature refused as export read", func() *http.Request {
			r := newReq()
			SignRequest(r, a, nil, now)
			return r
		}, ContextExportRead, now, ErrSignature},
		{"export read refused as ingest", func() *http.Request {
			r := newReq()
			_ = SignRequestAs(r, a, ContextExportRead, nil, now)
			return r
		}, ContextIngest, now, ErrSignature},
		{"export read signed by another id", func() *http.Request {
			r := newReq()
			_ = SignRequestAs(r, b, ContextExportRead, nil, now)
			r.Header.Set(HeaderID, a.ID())
			return r
		}, ContextExportRead, now, ErrSignature},
		{"export read outside the window", func() *http.Request {
			r := newReq()
			_ = SignRequestAs(r, a, ContextExportRead, nil, now)
			return r
		}, ContextExportRead, now.Add(Window + time.Second), ErrClock},
		{"core context refused for id requests", newReq, ContextCore, now, ErrContext},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := VerifyRequestAs(tt.build(), tt.verify, nil, tt.at, Window)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if err == nil && got != a.ID() {
				t.Fatalf("id = %s", got)
			}
		})
	}
	single := []string{ContextIngest, ContextExportRead, ContextStatisticsDelete, ContextTicketSend, ContextTicketRead}
	for _, signed := range single {
		r := newReq()
		if err := SignRequestAs(r, a, signed, nil, now); err != nil {
			t.Fatal(err)
		}
		for _, read := range single {
			if _, err := VerifyRequestAs(r, read, nil, now, Window); (err == nil) != (signed == read) {
				t.Errorf("signed as %s, read as %s: %v", signed, read, err)
			}
		}
	}
	if err := SignRequestAs(newReq(), a, ContextMerge, nil, now); !errors.Is(err, ErrContext) {
		t.Fatalf("merge context accepted for a single-key request: %v", err)
	}
}
