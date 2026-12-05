# dns

The dynamic DNS contract for instance names under `cans.page` (`Domain`): the DNS key, names, claims, record updates,
the public-unicast address table, edge probes and the per-address state reported back. A pure library: no clock, no
I/O, randomness injected (`GenerateName`, `NewNonce` take a reader and refuse nil).

## DNS key

`DeriveKey(phrase)` is `id.DeriveKey(phrase, "popcan-dns/ed25519/v1")`: the same BIP39 seed and HKDF salt as the
Popcan ID with another info string, so the DNS public key cannot be linked to the ID. Its text form is base64url
without padding (43 characters, `EncodeKey`, `ParseKey`); small-order and non-canonical keys are refused (`ErrKey`).

## Names

- Generated: exactly 10 characters of `a–z2–7` (`GenerateName`, `IsGenerated`), assigned by the core.
  `GenerateName` draws again when a draw is reserved and returns `ErrReserved` after 8 reserved draws in a row.
- Chosen (with a voucher): `CheckChosen` accepts lower-case LDH labels of 3–63 characters with no leading or trailing
  hyphen and no `--` in positions 3–4 (so no `xn--`), that are not of the generated shape and not reserved.
  `NormalizeName` lower-cases ASCII first.
- Reserved (`IsReserved`, refused with `ErrReserved`): the words in `Reserved()` (the operator's own hosts, mail and
  autoconfiguration hostnames that clients query on their own such as `mta-sts`, `autodiscover`, `autoconfig`,
  `openpgpkey`, `wpad`, `isatap`, and `localhost`, `postmaster`, `hostmaster`), plus any `InfraPrefixes()` entry
  (`ns`, `dns`, `mx`, `ip`, `ipv`, `smtp`, `imap`, `pop`, `relay`, `edge`) followed only by digits and hyphens
  (`ns3`, `relay-12`, `ipv4`). Every entry passes the label syntax, so each one protects something. Other lookalikes
  are the core's confusable check.
- `CheckName` accepts either kind and refuses reserved names of both, including 10-letter ones of the generated shape.
- `NameFromHost(host)` reads the name from a TLS server name or `Host`: ASCII lower-cased, one trailing dot removed,
  `.cans.page` removed, exactly one label left, then `CheckName`.

## Signed documents

Claims and updates are canonical JSON (`bundle.Canonical`: sorted keys, no whitespace, integers only) with a `sig`
field: base64url of an Ed25519 signature by the DNS key over

    popcan-dns-v1 \n kind \n canonical JSON of the document without sig

with `kind` `claim` or `records`. A body is at most `MaxBody` (2 KiB) and must equal its own canonical encoding byte
for byte, so duplicate or unknown keys, whitespace, escapes, `null`, floats and trailing data are refused
(`ErrMalformed`); `v` other than 1 is `ErrVersion`. Times are RFC 3339 UTC in whole seconds. `CheckTime(t, now,
window)` is the edge's freshness check (`window` 1 ns to 10 minutes, otherwise `ErrInvalid`); the core re-verifies
stored bodies without a clock.

- **Claim**, `POST /v2/dns/claims` (`PathClaims`): `{dnsKey, name?, voucher?, time, sig, v}`, signed by the key it
  names (`SignClaim`, `VerifyClaim`). `name` and `voucher` come together or not at all; the voucher is opaque
  base64url-alphabet text of 16–512 characters. The edge answers `202` with a JSON array of the key's status
  envelopes (below; `[]` until the core assigned a name, so an instance learns its generated name by claiming again),
  or `200` with that array when the key already holds a generated name.
- **Update**, `PUT /v2/dns/records` (`PathRecords`): `{name, seq, time, mode, a?, aaaa?, txt?, sig, v}`
  (`SignUpdate`, `DecodeUpdate` for the shape before the registry lookup, `VerifyUpdate(body, key)`).
  - `mode` is `off`, `cert` or `ddns`. `off` carries no record lists at all; `cert` no addresses (absent or empty).
  - A family that is absent is left as it is; an empty list removes it; a list replaces it. At most 2 addresses per
    family, strictly ascending, canonical text; `a` holds only IPv4, `aaaa` only IPv6 that is not IPv4-mapped; every
    address must be public unicast (below). Zones are refused.
  - `txt` holds the values of `_acme-challenge.<name>` (`ACMELabel`) and nothing else: at most 2, strictly ascending,
    each a 43-character strict base64url SHA-256 digest (the ACME DNS-01 value).
  - `seq` is 1 to 2^53−1. `Accept(prev, next)` refuses an update not newer than the last one seen (`ErrReplay`).
  - A keepalive is an update with no record lists (`Keepalive()`).
  - An accepted update is answered `202` with the name's status envelope as the body (empty before the core pushed one).

## Public unicast

`ranges.txt` (embedded, parsed once) is the table: one line per prefix, tab-separated: prefix, public (`yes`/`no`),
source (`iana` or `extra`) and name. The question it answers is whether a user's host can own the address. It holds
every entry of the IANA IPv4 and IPv6 special-purpose address registries that is not globally reachable (including
`100.64.0.0/10`, `2001::/32` Teredo and `2002::/16` 6to4), and the extras IPv4 multicast and everything outside IPv6
`2000::/3`. Globally reachable IANA entries nested inside a non-global one are never public: the anycast service
addresses (PCP, TURN, DNS-SD SRP, AMT, AS112-v6) are shared infrastructure no single host owns, and ORCHIDv2 and DETs
are identifiers, not host addresses. Those are listed as `no` with source `extra`; the rest (such as the 6a44 relay
`192.88.99.2/32`) are left to their non-global parent. Globally reachable entries with no non-global parent (such as
AS112 `192.31.196.0/24` or `64:ff9b::/96`) change nothing and are left out; `64:ff9b::/96` is refused anyway as
outside `2000::/3`. The most specific matching entry decides
(`Special`); no match means public. `Public(addr)` also refuses invalid, zoned and IPv4-mapped addresses, and fails
closed if the table did not parse. `CheckAddress(addr, own)` adds the operator's own ranges. When IANA changes a
registry, the file changes with its tests.

## Probes

The edge connects to the address on port 443 (`ProbePort`, the only port a probe may name: any other is `ErrInvalid`
everywhere, so an edge cannot be turned into a port prober) and asks
`GET /.well-known/popcan/dns?addr=…&edge=…&nonce=…&port=443` (`PathProbe`, `EncodeProbeQuery`,
`ParseProbeQuery(name, rawQuery)` with the name from `NameFromHost(SNI)`; the query must be exactly the canonical
encoding, at most 512 bytes). The nonce is 32 random bytes (`NewNonce`), the edge ID 32 bytes, both
base64url. The instance answers `{"sig":"…","v":1}` (canonical, at most 4 KiB) where `sig` is the DNS key's signature
under `popcan-dns-probe-v1` over the 147-byte `ProbeMessage`:

| Bytes | Field |
| --- | --- |
| 1 | name length |
| 63 | name, zero padded |
| 32 | nonce |
| 32 | edge ID |
| 1 | family, 4 or 6 |
| 16 | probed address (IPv4 mapped for family 4) |
| 2 | port, big endian |

`SignProbe(key, probe)` returns the reply body; `VerifyProbe(reply, key, probe)` checks it against what the edge
asked. An instance must sign only addresses it declared for that name; the binding to address and port is what makes
a reply relayed from another address fail. Nonce freshness (single use, 30 seconds) is the edge's job.

## Address state

`Status{v, name, state, mode, seq, addresses}` reports each declared address back: `Address{address, state, reason}`
with state `pending`, `published` or `withdrawn`. `published` carries no reason and appears only while the name is
`active`; `pending` may carry the last probe outcome (`unreachable`, `misconfigured`, `budget`); `withdrawn` always
names one of `Reasons()`. Outside `ddns` every address is withdrawn. At most 2 addresses per family, strictly
ascending. `EncodeStatus`, `DecodeStatus` (strict, canonical).

## Status envelopes

The per-name status reaches only the key holder, inside the claim and update answers. It is the registry's
`dns-status` document: canonical JSON

    {"cert":{"payload":<b64>,"signature":<b64>},"kind":"dns-status","payload":<b64>,"signature":<b64>,"v":1}

where `cert` is the bundle key's root certificate (purpose `bundle`, the one bundles carry) and `signature` is Ed25519
by the bundle key over `id.Framed("popcan-dns-registry-v1", kind + "\n" + payload)` (`ContextRegistry`). The payload is
`StatusDoc{v, key, name, revision, issuedAt, released?, status?}`: exactly one of `released` and `status` (a `Status`
for the same name). `OpenStatus(raw, root, now)` checks size (`MaxStatusEnvelope`, 8 KiB), the strict canonical
envelope, version, kind, certificate chain, purpose and validity at `now`, signature, then the payload strictly;
`SealStatus(key, cert, doc)` is the core's side. `SplitStatusList` reads a claim answer: at most `MaxStatusList` (2)
objects. A reader must still check that `key` is its own DNS key and keep the highest `revision` per name. The portal's
`internal/dnsreg` seals the same bytes (its tests open them with `OpenStatus`).

## Guarantees

- The probe and update contexts share no prefix, and the fixed binary probe message never parses as a claim or an
  update nor the reverse; a probe signature never verifies as an update (`TestProbeAndUpdateNeverCross`).
- A claim verifies only under the key it names; an update only under the key the caller looks up for its name; a
  claim signature never verifies as an update.
- Errors are the sentinels in `errors.go` and carry no content (SEC-3).
- The registry context shares no prefix with any `sign` context, and an update signature never opens a status
  (`TestRegistrySignaturesNeverCross`).
- `testdata/vectors.json` and `testdata/status-envelopes.json` pin every format (`go test ./dns -update` rewrites it; a diff is a wire change).
- Hostile input never panics: `FuzzVerifyClaim`, `FuzzDecodeUpdate`, `FuzzOpenStatus`, `FuzzSplitStatusList`, `FuzzDecodeProbeReply`,
  `FuzzParseProbeMessage`, `FuzzParseProbeQuery`, `FuzzDecodeStatus`, `FuzzNames`, `FuzzNameFromHost`, `FuzzParseKeyAndNonce`,
  `FuzzPublic`; every accepted input re-encodes to the same bytes.
