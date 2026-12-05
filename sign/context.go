package sign

import (
	"crypto/ed25519"
	"slices"

	"github.com/popcan-app/contracts/id"
)

const (
	ContextIngest = "popcan-ingest-v2"
	ContextMerge  = "popcan-merge-v1"
	ContextPay    = "popcan-pay-v1"
	ContextRoot   = "popcan-root-v1"
	ContextBundle = "popcan-bundle-v1"
	ContextCore   = "cannery-core-v1"

	ContextJoinAccept = "popcan-join-accept-v1"

	ContextRelayTicket  = "popcan-relay-ticket-v1"
	ContextRelayIssuer  = "popcan-relay-issuer-v1"
	ContextRelayRequest = "popcan-relay-ticket-request-v1"

	ContextDNS      = "popcan-dns-v1"
	ContextDNSProbe = "popcan-dns-probe-v1"

	ContextExportRead = "popcan-export-read-v1"
)

func Contexts() []string {
	return []string{
		ContextIngest, ContextMerge, ContextPay, ContextRoot, ContextBundle, ContextCore, ContextJoinAccept,
		ContextRelayTicket, ContextRelayIssuer, ContextRelayRequest, ContextDNS, ContextDNSProbe, ContextExportRead,
	}
}

func Known(context string) bool { return slices.Contains(Contexts(), context) }

type Signer interface {
	ID() string
	Sign(context string, msg []byte) []byte
}

func Sign(priv ed25519.PrivateKey, context string, msg []byte) ([]byte, error) {
	if !Known(context) {
		return nil, ErrContext
	}
	if len(priv) != ed25519.PrivateKeySize {
		return nil, ErrKey
	}
	return ed25519.Sign(priv, id.Framed(context, msg)), nil
}

func Verify(pub ed25519.PublicKey, context string, msg, sig []byte) error {
	if !Known(context) {
		return ErrContext
	}
	if len(pub) != ed25519.PublicKeySize || len(sig) != ed25519.SignatureSize {
		return ErrSignature
	}
	if !ed25519.Verify(pub, id.Framed(context, msg), sig) {
		return ErrSignature
	}
	return nil
}

func VerifyID(popID, context string, msg, sig []byte) error {
	pub, err := id.DecodeID(popID)
	if err != nil {
		return ErrID
	}
	return Verify(pub, context, msg, sig)
}
