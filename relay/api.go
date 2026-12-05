package relay

import (
	"bytes"
	"encoding/json"
	"io"
	"time"
)

const (
	PathTickets = "/v2/relay/tickets"
	MaxBody     = 1 << 10
)

type TicketRequest struct {
	Request string `json:"request"`
}

type TicketResponse struct {
	Ticket    string    `json:"ticket"`
	ExpiresAt time.Time `json:"expiresAt"`
	RenewAt   time.Time `json:"renewAt"`
}

func EncodeTicketRequest(req string) ([]byte, error) {
	if _, err := decodeText(req, requestSize); err != nil {
		return nil, err
	}
	return json.Marshal(TicketRequest{Request: req})
}

func DecodeTicketRequest(raw []byte) (string, error) {
	var r TicketRequest
	if err := strictJSON(raw, &r); err != nil {
		return "", err
	}
	if _, err := decodeText(r.Request, requestSize); err != nil {
		return "", err
	}
	if again, err := json.Marshal(r); err != nil || !bytes.Equal(again, raw) {
		return "", ErrMalformed
	}
	return r.Request, nil
}

func NewTicketResponse(token string) (TicketResponse, error) {
	iat, exp, err := ticketTimes(token)
	if err != nil {
		return TicketResponse{}, err
	}
	c := Claims{IssuedAt: iat, ExpiresAt: exp}
	return TicketResponse{Ticket: token, ExpiresAt: exp, RenewAt: c.RenewAt()}, nil
}

func EncodeTicketResponse(r TicketResponse) ([]byte, error) {
	if err := r.check(); err != nil {
		return nil, err
	}
	return json.Marshal(r)
}

func DecodeTicketResponse(raw []byte, want EndpointID) (TicketResponse, error) {
	var r TicketResponse
	if err := strictJSON(raw, &r); err != nil {
		return TicketResponse{}, err
	}
	if err := r.check(); err != nil {
		return TicketResponse{}, err
	}
	if again, err := json.Marshal(r); err != nil || !bytes.Equal(again, raw) {
		return TicketResponse{}, ErrMalformed
	}
	if subject, _ := ticketSubject(r.Ticket); subject != want {
		return TicketResponse{}, ErrSubject
	}
	return r, nil
}

func (r TicketResponse) check() error {
	want, err := NewTicketResponse(r.Ticket)
	if err != nil {
		return err
	}
	if !utcSecond(r.ExpiresAt) || !utcSecond(r.RenewAt) || !r.ExpiresAt.Equal(want.ExpiresAt) || !r.RenewAt.Equal(want.RenewAt) {
		return ErrMalformed
	}
	return nil
}

func ticketSubject(token string) (EndpointID, error) {
	raw, err := decodeText(token, ticketSize)
	if err != nil {
		return EndpointID{}, err
	}
	return EndpointID(raw[1 : 1+32]), nil
}

func ticketTimes(token string) (time.Time, time.Time, error) {
	raw, err := decodeText(token, ticketSize)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	p := raw[1+32:]
	iat, ok1 := getTime(p)
	exp, ok2 := getTime(p[timeSize:])
	if !ok1 || !ok2 {
		return time.Time{}, time.Time{}, ErrMalformed
	}
	if !validLifetime(iat, exp) {
		return time.Time{}, time.Time{}, ErrLifetime
	}
	return iat, exp, nil
}

func utcSecond(t time.Time) bool {
	_, off := t.Zone()
	return off == 0 && t.Location() == time.UTC && t.Nanosecond() == 0
}

func strictJSON(raw []byte, v any) error {
	if len(raw) > MaxBody {
		return ErrTooLarge
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return ErrMalformed
	}
	if _, err := dec.Token(); err != io.EOF {
		return ErrMalformed
	}
	return nil
}
