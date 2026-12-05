# relay

Relay tickets for the hosted iroh relay fleet: a pure library, no clock, no randomness, no state beyond the issuer set the caller
builds. Three signed formats, each a compact binary record signed with Ed25519 over `context + "\n" + body`
(`id.Framed`) and written as base64url without padding, at most `MaxText` (256) bytes:

| Format                     | Body                                                                                                | Signed by               | Context                          |
| -------------------------- | --------------------------------------------------------------------------------------------------- | ----------------------- | -------------------------------- |
| Ticket (121 B, 162 chars)  | `v=1`, endpoint ID (32), issued at, expires at (uint64 Unix seconds, big endian), issuer key ID (8) | the edge's ticket key   | `popcan-relay-ticket-v1`         |
| Issuer certificate (121 B) | `v=1`, key ID (8), ticket public key (32), not before, not after                                    | the core                | `popcan-relay-issuer-v1`         |
| Ticket request (105 B)     | `v=1`, endpoint ID (32), time                                                                       | the endpoint key itself | `popcan-relay-ticket-request-v1` |

A key ID is the first 8 bytes of SHA-256 of the public key (`KeyIDOf`); a certificate whose key ID does not match its
key is refused. `testdata/vectors.json` pins the formats (`go test -update` rewrites it; a diff there is a wire change).

## API

- `CertifyIssuer(coreKey, Issuer)`, `ParseIssuer(cert, corePub)` (format and signature only),
  `VerifyIssuer(cert, corePub, now)` (also valid at `now` within `DefaultSkew`).
- `NewIssuers(corePub, certs, skew)`: the set a relay checks tickets against, built from the core-signed certificates
  in the relay state. At most `MaxIssuers` (1024); one bad certificate or a repeated key ID refuses the whole set;
  certificates outside their validity are kept and judged at verification time. `skew` is 0..`MaxSkew` (10 minutes).
- `Issue(edgeKey, Claims)`: `Claims.Issuer` is filled from the key (a different non-zero value is refused); times are
  whole seconds after 1970, lifetime above zero and at most `MaxLifetime` (31 days; `Lifetime` is the 30-day default).
  `Claims.RenewAt()` is two thirds of the lifetime, rounded down to a whole second.
- `Verify(token, issuers, now)` returns the claims.
- `SignRequest(endpointKey, now)` and `VerifyRequest(req, now, window)`, `window` 1 ns..`MaxSkew`.
- `EndpointID`: 32 bytes, text form lower-case hex (`ParseEndpointID`, `MarshalText`, `UnmarshalText`).

## Edge API

`POST /v2/relay/tickets` (`PathTickets`), JSON bodies of at most `MaxBody` (1 KiB):

    request  {"request":"<signed binary request, base64url>"}
    response {"ticket":"<ticket>","expiresAt":"<RFC 3339>","renewAt":"<RFC 3339>"}

- `EncodeTicketRequest(req)`, `DecodeTicketRequest(body)`: the request text must be well formed (alphabet, version,
  exact length); the signature and the clock are checked by `VerifyRequest` afterwards.
- `NewTicketResponse(ticket)`, `EncodeTicketResponse`, `DecodeTicketResponse(body, want)`: `expiresAt` and `renewAt`
  are whole seconds in UTC and must equal the ticket's own expiry and `RenewAt()`, read from the ticket body. The
  ticket must name `want`, the endpoint that asked (`ErrSubject` otherwise). The client cannot verify the ticket's
  signature (it does not hold the issuer set); the relay does.
- Decoding is strict: unknown, missing or duplicate fields, whitespace, escapes, other key orders and trailing data are
  refused, because an accepted body must re-encode to the same bytes (`ErrMalformed`).

## Guarantees

- Verification order: size, alphabet, base64, version, exact length, issuer lookup, signature, then field checks and
  time. Nothing about the content (expiry, subject) is reported for an input whose signature does not verify.
- Exactly one text form per record: only `[A-Za-z0-9_-]` (no padding, whitespace or newlines, which Go's decoder
  would otherwise skip), strict base64 (zero trailing bits), exact length (no trailing bytes), canonical signatures
  (Go's verifier refuses a malleated `S`). Fuzz targets check that every accepted input is the canonical encoding of
  what it decodes to.
- Small-order and non-canonical public keys (`id.WeakKey`) are refused everywhere a key
  appears: the core key, issuer keys, ticket subjects and request signers.
- A ticket is valid at `now` when its issuer is in the set and valid at `now`, its issue time lies within the
  issuer's validity, and `issuedAt - skew <= now < expiresAt + skew`, all with the set's skew. Dropping an issuer's
  certificate from the set revokes every ticket it issued.
- A ticket names its subject; holding it proves nothing. The relay must compare the subject with the key iroh-relay
  proves (it is iroh-relay's proven endpoint key).
- Requests are not bound to an edge and carry no nonce: a replay within the window only yields another ticket for the
  same endpoint, useless without its key. Edges rate-limit issuance.
- Errors are the sentinels in `errors.go` and carry no content (SEC-3).
- The three contexts are registered in `sign.Contexts()`, so the cross-context and prefix tests there cover them.
- Hostile input never panics: `FuzzVerify`, `FuzzParseIssuer`, `FuzzVerifyRequest`, `FuzzNewIssuers`,
  `FuzzDecodeTicketRequest`, `FuzzDecodeTicketResponse`, `FuzzParseEndpointID`.
