package dns

import (
	"net/netip"
	"slices"
)

const MaxAddresses = 2 * MaxPerFamily

type AddressState string

const (
	AddressPending   AddressState = "pending"
	AddressPublished AddressState = "published"
	AddressWithdrawn AddressState = "withdrawn"
)

func AddressStates() []AddressState {
	return []AddressState{AddressPending, AddressPublished, AddressWithdrawn}
}

type Reason string

const (
	ReasonUnreachable   Reason = "unreachable"
	ReasonMisconfigured Reason = "misconfigured"
	ReasonWrongAnswer   Reason = "wrong-answer"
	ReasonLeaseExpired  Reason = "lease-expired"
	ReasonReplaced      Reason = "replaced"
	ReasonBudget        Reason = "budget"
	ReasonHold          Reason = "hold"
	ReasonTakedown      Reason = "takedown"
	ReasonMode          Reason = "mode"
)

func Reasons() []Reason {
	return []Reason{
		ReasonUnreachable, ReasonMisconfigured, ReasonWrongAnswer, ReasonLeaseExpired, ReasonReplaced,
		ReasonBudget, ReasonHold, ReasonTakedown, ReasonMode,
	}
}

type Address struct {
	Address netip.Addr   `json:"address"`
	State   AddressState `json:"state"`
	Reason  Reason       `json:"reason,omitempty"`
}

type Status struct {
	V         int       `json:"v"`
	Name      string    `json:"name"`
	State     NameState `json:"state"`
	Mode      Mode      `json:"mode"`
	Seq       uint64    `json:"seq"`
	Addresses []Address `json:"addresses"`
}

func (a Address) Validate() error {
	if !Public(a.Address) {
		return ErrAddress
	}
	switch a.State {
	case AddressPublished:
		if a.Reason != "" {
			return ErrMalformed
		}
	case AddressPending:
		if a.Reason != "" && a.Reason != ReasonUnreachable && a.Reason != ReasonMisconfigured && a.Reason != ReasonBudget {
			return ErrMalformed
		}
	case AddressWithdrawn:
		if !slices.Contains(Reasons(), a.Reason) {
			return ErrMalformed
		}
	default:
		return ErrMalformed
	}
	return nil
}

func (s Status) Validate() error {
	switch {
	case s.V != Version:
		return ErrVersion
	case CheckName(s.Name) != nil:
		return ErrName
	case !nameStateOK(s.State), !slices.Contains(Modes(), s.Mode), s.Seq > MaxSeq:
		return ErrMalformed
	case s.Addresses == nil, len(s.Addresses) > MaxAddresses:
		return ErrMalformed
	}
	v4 := 0
	for i, a := range s.Addresses {
		if err := a.Validate(); err != nil {
			return err
		}
		if a.Address.Is4() {
			v4++
		}
		if a.State == AddressPublished && s.State != NameActive {
			return ErrMalformed
		}
		if i > 0 && s.Addresses[i-1].Address.Compare(a.Address) >= 0 {
			return ErrMalformed
		}
		if s.Mode != ModeDDNS && a.State != AddressWithdrawn {
			return ErrMode
		}
	}
	if v4 > MaxPerFamily || len(s.Addresses)-v4 > MaxPerFamily {
		return ErrMalformed
	}
	return nil
}

func EncodeStatus(s Status) ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return encode(s)
}

func DecodeStatus(raw []byte) (Status, error) {
	var s Status
	if err := decodeCanonical(raw, MaxBody, &s); err != nil {
		return Status{}, err
	}
	if err := s.Validate(); err != nil {
		return Status{}, err
	}
	if err := sameEncoding(raw, s); err != nil {
		return Status{}, err
	}
	return s, nil
}
