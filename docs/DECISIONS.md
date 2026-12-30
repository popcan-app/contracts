# Decisions

Numbered and dated; a later decision supersedes an earlier one by number, never by silent edit (docs/RULES.md WORK-6).

## 1. Contracts only, public (2026-12-05)

The maintainer decided: every service of the portal lives in the private `portal` monorepo; only the contracts the
public product shares with it live here, public under Apache-2.0, so the product never depends on a private module.

## 2. The ID prefix is `pop` (2026-12-05)

The maintainer chose `pop1…`. Derivation keeps BIP39 and HKDF-SHA256 with info `popcan-id/ed25519/v1` and salt
`popcan`; nothing had launched, so no compatibility with the previous prefix is kept beyond decoding an old ID to its key.

## 3. Wire details settled while building phase 2 (2026-12-05)

Taken without the maintainer; each can be revisited by a later decision.

- Request signatures cover the body bytes as sent (compressed when gzip-encoded), so an edge verifies before it
  inflates and the core re-verifies the stored bytes without re-encoding.
- Signed documents are canonical JSON (sorted keys, integers only) inside an envelope whose signature also covers the
  document kind (`bundle` or `state`); rarity and texture offsets are integer basis points.
- Feature-flag cohorts hash the public key, not the ID string, so every accepted form of one ID agrees.
- Plausibility bounds per key and day are the values in `ingest/README.md`; generous on purpose, they clip outliers
  for rarity and never reject a batch.
- `id.Generate` takes its entropy reader from the caller and refuses nil (MOD-3).

## 4. Weak keys are not IDs (2026-12-05)

Taken without the maintainer during review. `id.DecodeID` and `id.EncodeID` refuse the eight small-order Ed25519
points and non-canonical encodings: Go's `ed25519.Verify` accepts signatures under such keys that anyone can forge, so
an ID made from one would prove no ownership. No phrase derives such a key, so no real ID is affected.

## 5. The repository is `contracts` (2026-12-05)

The maintainer renamed `seam` to `contracts`. The Go module is `github.com/popcan-app/contracts`; the fake edge
package is `contractstest`. Signing contexts never carried the old name, so no wire format changed.

## 6. No legacy ID prefix (2026-12-05)

The maintainer asked for no trace of the product's previous name in popcan repositories. `id.DecodeID` accepts only
`pop1…`; the legacy prefix of decision 2 is dropped (supersedes its compatibility clause and the cohort note in
decision 3). Nothing had launched, so no stored ID is affected.

## 7. Signed JSON stays; no protobuf (2026-12-05)

The maintainer left the choice to us. Weighed per contract:

| Contract | Shape | Choice |
| --- | --- | --- |
| Instance ↔ portal (ingest batch, bundle, state, news, achievements, pay token, merges, delete, export) | Signed documents over HTTPS, kilobytes, a few per day per instance; read by Go, the browser (pay site, admin) and later phone apps | Canonical JSON in a signed envelope (as today) |
| Relay tickets, issuer certificates, DNS probe replies | Tiny, in headers or one-shot replies, size matters | Fixed-layout binary inside `id.Framed`, base64url |
| Relay state, DNS registry | Signed documents the core pushes to its own nodes | Canonical JSON in a signed envelope |
| Server ↔ server join and mesh control (`popcan/join/1`, `popcan/ctl/1`) | A handful of messages per join, then small control messages over iroh streams | Length-prefixed canonical JSON, signed where it crosses trust |
| Device protocol | Local socket inside one host, owned by the `device` repository | Stays there as JSON lines; not a contract here |

Reasons:

- **Signatures need exact bytes.** Protobuf has no canonical encoding across languages, so a signed protobuf message
  must be signed and verified over the bytes as sent, then parsed: the same discipline canonical JSON already gives,
  with no gain, and our verifiers already refuse non-canonical input (fuzzed).
- **Every consumer reads JSON natively:** Go, the browser, the device's Kotlin system app, Swift and Kotlin phone apps.
  Protobuf adds buf, generated code in three or four languages committed and kept fresh (GEN-1), and runtime
  dependencies in each, for messages that are small and rare.
- **Debuggability and caps.** Edges cap and strictly decode JSON before anything else; a human can read a stored
  envelope during an incident.
- **Where size matters we already go binary** (tickets, certificates, probe replies) without a schema compiler.

Revisit when a contract becomes a high-rate RPC between machines (a phone control channel streaming many messages a
second, say): that one service may then use Connect with protobuf, with its own decision.

## 8. The join protocol `popcan/join/1` (2026-12-05)

Withdrawn by 23.

The maintainer set the flow: the main server shows a sync token, the joining server dials it through the relay, both
show the same four emoji and a short fingerprint derived from both keys, and the owner confirms by hand on the main
server. Details taken without the maintainer, specified in `join/README.md`:

- The token is lowercase base32 of a fixed binary layout behind `popcan-join:`, at most 512 characters so it fits a QR
  code. It carries a 4-byte SHA-256 check against typos; it is not signed, because the main key in it is checked
  against iroh's authenticated peer and the main server keeps its own copy of the secret and expiry.
- Commit-reveal before the SAS so neither side can grind it; HMAC proof of the secret bound to both keys before the
  main server spends a nonce; SAS from HKDF over the secret, both keys and both nonces; 24 bits of emoji from a fixed
  table of 64 single-code-point emoji, 40 bits of Crockford fingerprint.
- Messages are length-prefixed canonical JSON (decision 7), refused unless byte-identical to their canonical form.
  Only the accept crosses a trust decision, so only it is signed, under the new context `popcan-join-accept-v1`
  registered in `sign`.
- Attempts are counted per token only after the proof checks (default 5), so a token id read from logs cannot lock the
  token out; a 128-bit secret makes failed proofs harmless, so they are not capped.
- One token has at most one handshake in flight; another hello with a valid proof gets `ErrBusy` until the first
  session ends, so a stolen token cannot put several pending approvals in front of the owner.
- Tokens are single use after an accept; a revoked or used token stays in the registry until it expires, so it cannot
  be added again with fresh attempts. The live-token registry is in memory and capped (default 4); a restart drops
  pending tokens.
- Small-order and non-canonical Ed25519 keys are refused for the main and the joiner key (`id.WeakKey`, the check
  `id` already applies to IDs).
- `join` reuses `bundle.Canonical` for canonical JSON instead of a second copy (MOD-10).

## 9. Relay tickets and the DNS contract live here (2026-12-05)

The parts about the relay are withdrawn by 23, the parts about DNS by 25.

The maintainer asked for the relay ticket format and the `cans.page` DNS contract in `contracts`, because the Popcan
server and the portal both speak them. Details taken without the maintainer, specified in `relay/README.md` and
`dns/README.md`:

- **Relay tickets move unchanged.** Same layouts, contexts and vectors as the portal's first copy, so tickets already
  issued in tests stay valid; the three contexts join `sign.Contexts()`. Tickets, certificates and requests are binary
  (decision 7): they ride in an `Authorization` header on every relay connection and must stay under 256 bytes. The
  edge API around them (`POST /v2/relay/tickets`) is plain JSON carrying the binary texts; it is not signed itself,
  since the request inside is. The response repeats the ticket's expiry and renewal time so the server need not parse
  the ticket, and the decoder requires them to match it.
- **DNS claims and updates are signed canonical JSON** (decision 7): a few per instance per day, logged and forwarded
  by edges to the core and to other edges, and read by the browser panel. The signature is inside the body, over
  `kind + "\n" + canonical JSON without sig` under `popcan-dns-v1`, so the exact bytes can be forwarded and re-checked
  anywhere without headers; `kind` (`claim`, `records`) keeps a claim from verifying as an update. Bodies must equal
  their canonical form. Absent and empty record lists differ (untouched vs removed), so the lists are optional JSON
  arrays and `null` is refused.
- **Probe replies are binary-signed:** the signed message is a fixed 147-byte layout (name padded to 63 bytes, nonce,
  edge ID, family, 16-byte address, port) under `popcan-dns-probe-v1`, because the probe path signs for anyone who
  asks: a fixed binary layout under a context that shares no prefix with `popcan-dns-v1` can never be read as a
  document (tested both ways). The edge passes the address, port, edge ID and nonce in the probe query; the instance
  signs only addresses it declared itself.
- **Names.** Generated names are 10 characters of lower-case RFC 4648 base32 (50 bits). Chosen names are LDH labels of
  3–63 characters without leading or trailing hyphen, never `??--` (so no `xn--` and no other ACE form), never in the
  reserved list, and never of the generated shape, so the two namespaces cannot collide. A chosen name travels in the
  claim with its voucher (`name` and `voucher` together or neither); confusable checks stay in the core.
- **Public unicast.** The table in `dns/ranges.txt` lists every IANA special-purpose entry not globally reachable,
  the globally reachable entries nested inside those, plus IPv4 multicast and everything outside IPv6 `2000::/3`.
  The most specific entry decides. 6to4 (`2002::/16`) and Teredo (`2001::/32`) are refused whatever IPv4 they embed,
  so a separate embedded-address check adds nothing. The operator's own edge, decoy and synthesized ranges are passed
  in by the caller (`CheckAddress`), since they are deployment data.
- **Per-name status** (`dns.Status`) is a canonical JSON document keyed by the name, never by the Popcan ID, so it
  cannot be carried in the per-ID state; the envelope that signs it is left to the DNS registry work.

## 10. Review of the relay and DNS contracts (2026-12-05)

The parts about the relay are withdrawn by 23, the parts about DNS by 25.

Taken without the maintainer after review; refines decision 9 (the range-table and name clauses) and the relay map in
the bundle.

- `relay.Claims.RenewAt()` rounds down to a whole second, so every ticket `Issue` accepts has a response the edge can
  encode. `DecodeTicketResponse` takes the endpoint that asked and refuses a ticket for another one (`ErrSubject`).
- A probe names port 443 only: the edge must never be steered to another port of an address a user picked.
- The range table answers whether a user's host can own an address: shared anycast service addresses (PCP, TURN,
  DNS-SD SRP, AMT, AS112-v6) and the ORCHIDv2 and DET identifier prefixes are refused, though IANA calls them globally
  reachable. Other nested global entries (the 6a44 relay) stay refused by their parent.
- Reserved names grow to mail and autoconfiguration hostnames clients query on their own, plus infrastructure
  prefixes (`ns`, `relay`, `edge`, …) followed by digits or hyphens; `CheckName` applies them to generated names too
  and `GenerateName` draws again. `_psl` is dropped: the label syntax already refuses it.
- `dns.CheckTime` refuses a window outside 1 ns to 10 minutes instead of widening it, as `relay.VerifyRequest` does.
- `dns.Status` caps each family at 2 addresses and allows `published` only while the name is active.
- Bundle relay URLs are `https` origins with lower-case DNS hosts, deduplicated by host and port; an explicit empty
  or `null` `relays` in a signed payload is refused so one bundle has one signed encoding.

## 11. The data export is sealed with HPKE to a key the request carries (2026-12-05)

Taken without the maintainer while building the portal's export results (portal PLAN 3.5).

- **Recipient key in the request, not the ID key.** The ID key is Ed25519 and signs. Converting it to X25519 would
  reuse one key for signing and encryption and would make every export ever produced readable by whoever later learns
  the phrase. Instead `POST /v2/ids/{id}/export` carries a fresh recipient public key in its signed body
  (`{"recipient","v":1}`): only the ID chooses it, it lives for one request, and an export stored on an edge stays
  unreadable once the instance drops that key.
- **Suite.** HPKE base mode (RFC 9180, Go's `crypto/hpke`), `MLKEM768X25519` + `HKDF-SHA256` + `ChaCha20Poly1305`.
  The hybrid KEM costs about 1.2 KiB per request and per document and keeps exports, which sit on public edges for a
  day and may be recorded in transit, safe against a later quantum attacker as long as either half holds. The `info`
  binds the canonical ID, the recipient hash and the issue time, so a re-signed document cannot move a ciphertext.
- **Signed like a state.** The sealed document is a `bundle.Envelope` of the new kind `export`, signed by the bundle
  key under the root certificate. The product already pins the root; an edge cannot forge an export (it knows the
  recipient key from the request) and cannot extend its 24-hour lifetime.
- **Compression before encryption.** The plaintext is gzip of the export JSON: the content is the ID's own data with
  nothing attacker-chosen mixed in, so length leaks of the CRIME kind do not apply, and compression keeps most exports
  under `MaxSealed` (512 KiB), chosen so the envelope fits one 1 MiB envelope of a state push.
- **Randomness.** `crypto/hpke` takes no reader; `Seal` therefore draws from `crypto/rand`, the one departure from
  MOD-3 here (EXC-3). Tests make it deterministic with `testing/cryptotest.SetGlobalRandom`, which keeps the golden
  file byte-exact.
- **A context for the read.** `GET /v2/ids/{id}/export` is signed under `popcan-export-read-v1` with the new
  `sign.SignRequestAs`/`VerifyRequestAs`, so a captured batch or state read cannot be replayed as an export read.

## 12. The popcan-link command line and control socket are frozen in docs/LINK.md (2026-12-05)

Withdrawn by 23.

The portal's relay interop test runs a real iroh helper, and the Popcan server builds that helper. Freezing the part
both sides touch (flags, key and ticket files, the `STATUS` answer) in contracts lets each side build without waiting
for the other. The Popcan repository owns the binary; connection requests over the socket are left to its design and
are added to the same document when they exist.

## 13. The portal repository is `portal`, and its core transport says so (2026-12-05)

The maintainer renamed the private portal repository from `cannery` to `portal`. Nothing was deployed yet, so the core
transport context became `portal-core-v1` and its header `Portal-Signature` in the same change, rather than keeping
the old name on the wire. `cannery` stays a reserved DNS label next to the new `portal`.

## 14. Hosting names, promo texts and news tags in the bundle (2026-12-05)

What it says about readers refusing unknown tags, unknown fields and a second encoding is superseded by 27.

The Popcan panel's Hosting and News designs need a provider name, plan names, a promo title and text, and a news
category filter (popcan docs/QUESTIONS.md 13).

- **Shapes follow the existing per-locale maps.** `ProviderText` gains optional `name` (80 characters, one line, the
  catalog title cap), `promoTitle` (120, one line, the news title cap) and `promoText` (500, multi-line, the provider
  description cap). A field set in any locale must be set in English, so a client can always fall back to `en`.
  `Plan` gains an optional `texts` map of `PlanText{name}` (80, one line, non-empty); when present it needs `en`
  like every other texts map. The promo code stays a bare `promoCode` on the provider: it is the same in every
  language.
- **News tag is a closed list.** `tag` is optional and one of `release`, `image`, `tip`, `product`; anything else is
  refused by `Validate`, so a panel filter never meets a value it cannot label. Adding a tag is a contracts change.
- **All optional, one encoding.** Every new field is omitted when empty, so bundles sealed before them open unchanged
  and their payloads stay byte-identical. `OpenBundle` now also refuses a payload that does not re-encode to the same
  bytes (field `encoding`), which generalises decision 10's rule for `relays` to every optional field.

## 15. Shown names are visible and trimmed; the new fields are a one-way break for older readers (2026-12-05)

What it says about readers refusing unknown tags, unknown fields and a second encoding is superseded by 27.

Review of decision 14 found that a name could be blank to the eye (`" "`, `"\u200b"`, `"\ufeff"`) or carry U+2028 /
U+2029 in a one-line field, which the portal already refused.

- **Text never carries U+2028 or U+2029.** Every text field refuses them, like control and bidi characters; `\n` is
  the only line break and only in multi-line fields.
- **Shown names are visible and trimmed.** A provider `name`, `promoTitle`, `promoText` and a plan `name`, when set,
  must not start or end with whitespace, a format character (Cf: zero-width space, BOM, word joiner) or a variation
  selector, and must hold at least one other character. The portal store and its admin apply the same rule, so a
  value the admin accepts always seals.
- **Older readers refuse bundles with the new fields.** Bundles decode with unknown fields refused and `v` stays 1,
  so a reader built before decision 14 refuses the whole bundle (news, achievements, support) once one provider has a
  `name` or one news item a `tag`. Nothing was deployed when the fields landed, so this costs nothing now; from the
  first release on, a new optional field either ships to every reader before the portal sets it or bumps `v`.

## 16. The DNS status envelope moves here; the claim answer is the status list (2026-12-05)

Withdrawn by 25.

Taken without the maintainer while building Popcan's DDNS client. The portal's edge answers claims with a JSON array of
core-signed `dns-status` envelopes and updates with one envelope, so Popcan has to open them; the format lived only in
the private portal. `dns.OpenStatus`, `SealStatus` and `SplitStatusList` now hold it byte for byte (context
`popcan-dns-registry-v1`, bundle-key certificate), with a golden file, fuzz targets and attack tests, and the portal's
tests open its own sealed status with `OpenStatus`. `ClaimAnswer` (`{name, state}`), which no edge ever sent, is
removed. The fake edge gains the claim, records and echo routes and an edge-side probe so both products test against
the same behaviour.

## 17. popcan-link v2: streams over the control socket (2026-12-09)

Withdrawn by 23.

Taken without the maintainer while building the helper. `ALLOW`, `ACCEPT` and `DIAL` join `STATUS`, and every answer
says `"v":2`; `STATUS` gains `addrs`. Each QUIC stream is its own unix connection carrying one authenticated header line
and then raw bytes: the server needs no multiplexer, half-close works, and a slow stream blocks only itself. The server
opens the connection in both directions (`ACCEPT` waits), so the helper never needs a socket of the server's and the
file mode of one socket authenticates everything. ALPNs are a closed set in the helper and none is accepted until the
server allows it. The helper cannot change the ticket of a relay connection iroh already manages, so it rebinds the
endpoint when the ticket changes and no stream is open. The helper uses iroh 1.6.0 with iroh-relay 1.6.0.

## 18. Still Apache-2.0, with a contributor agreement (2026-12-09)

popcan, device, label and translations moved to the PolyForm Shield License (formula DECISIONS.md 29). contracts stays
under Apache-2.0: anyone may build on the wire contracts. Outside contributors accept `CLA.md` like everywhere else
(formula DECISIONS.md 30), and the `cla` job checks it. The workflow is copied again from formula's repaired template
(formula DECISIONS.md 31): the `make check` step and the `vuln` job were missing, and fuzzing ran on every push.

## 19. popcan-link v3: restricted ALPNs and per-remote caps (2026-12-09)

Withdrawn by 23.

A review showed that anyone with a relay ticket could fill the helper's 64 incoming connection slots, which were taken
before the remote was known, and lock a joined server's main server out of `popcan/mesh/1`; incoming streams also
shared their 64 slots with `DIAL`. `ALLOW` now takes `<alpn>=<id>,...`: the server lists the only keys a restricted
ALPN takes, and the helper closes other connections right after the handshake, before they hold a slot. Handshakes,
held connections, connections per remote (4) and incoming and dialed streams have caps of their own, and connections
of listed keys do not count against the slots of ALPNs open to anyone. A separate `PEERS` request was rejected: one
request keeps the ALPN set and its keys changing together. Handshakes stay anonymous until they finish, so a flood of
stalled handshakes can still delay a connection by at most 10 seconds at a time. The answer keeps its shape, so the
version moves to 3 for both sides at once.


## 20. The phone home-screen contract lives here, read leniently (2026-12-20)

A phone app that draws Popcan widgets on the home screen is a third reader of the server's answers, so the snapshot it
reads (`GET /api/v1/widgets/{id}/render`) and the paths its links open get a package of their own, `phone`, next to
the server-to-portal contracts. The widget tree inside stays raw JSON checked only for its schema version: its schema
is the label kit's and popcan's `widgetdef`, and copying it here would give it two owners. Unlike the signed
documents, `Decode` skips unknown fields: a phone app stays installed for months while the server updates every week,
so optional fields come without a new `v`. Links carry a path, never a URL: the server cannot know the origin a phone
reaches it by (LAN, relay, a DDNS name), and a host taken from the request would let whoever answers name another
one. `ParsePath` is the one check of an App Link or a link's path, fuzzed with the snapshot and resolve decoders.

## 21. The phone snapshot is one JSON value, and its example is shared (2026-12-20, amends 20)

`Decode` and `DecodeResolved` checked for data after the value with `Decoder.More`, which says nothing more is coming
when the next byte is `]` or `}`, so `{…}]` was taken. Both now decode a second value and accept only the end of the
input, and the fuzz targets check that whatever they take is valid JSON. The example snapshot named a face button
`face.buttons[0]`, a form the server never writes (it writes `face.buttons.0`), and no server test read it; it is now
exported as `Example()`, its tree holds the button its place names, and popcan's tests draw the same widget and compare
places and links with it. `MaxTaps` stays 256: no home-screen frame shows more presses, and the server answers no
snapshot (422) for a widget with more rather than one a phone refuses.

## 22. The nightly fuzzing runs in three shards (2026-12-24)

45 targets at 300 s each take 3 h 45 min, and the job may take 2 h, so every nightly run was cancelled and the later
targets were never fuzzed in CI. Three jobs now share the targets, each with a fixed total of 90 minutes divided among
its own (`scripts/fuzz-shard.sh`, as in popcan), at most 300 s per target. A new target makes the others shorter, not the
job longer.

## 23. No join protocol and no relay (2026-12-24)

The maintainer decided: Popcan servers do not join each other, and there is no hosted relay. The packages `join` and
`relay`, their four signing contexts, `docs/LINK.md` and the bundle's `relays` map are removed; this withdraws 8, 12,
17 and 19 and the relay parts of 9 and 10. The withdrawn context strings are not used again for another message. `v`
of the bundle stays 1: `relays` was optional, so a bundle without it keeps its bytes, and one that carries it is now
refused like any unknown field. Nothing had launched.

## 24. The call contract: full states, JSON Schemas beside the types (2026-12-25)

The panel and later apps speak one protocol for calls, so it lives here as `calls`. The server owns a record per call
and sends the whole state each time: a device that missed something is right again after the next message, and coming
back, moving a call and taking over need no messages of their own beyond new sound. A request that brings sound is
answered only when the sound works, so nothing changes for the caller when it does not.

Its readers are not all written in Go, so this package has JSON Schemas; no schema library is needed, because a small
checker in the tests knows the keywords used and refuses others. The rules between fields stay in `Validate`. As with the
phone contract, unknown fields are skipped; end reasons, codes, rights and actions are open lists for the reader and
closed ones for the writer, because an installed app is older than its server.

A call that belongs to a wait for a code carries neither number nor name, whatever the mode of the wait: the code may be
the number, and one rule that can be checked on the record itself is safer than one that depends on the wait.

## 25. No dynamic DNS contract (2026-12-30)

The maintainer decided that the free-name design this contract served is dropped before launch. The package `dns`, its
range table, the contexts `popcan-dns-v1`, `popcan-dns-probe-v1` and `popcan-dns-registry-v1`, and the DNS routes of the
fake edge are removed; this withdraws 16 and the DNS parts of 9 and 10. The withdrawn context strings are not used again
for another message. `id.DeriveKey` stays, with its tests in `id`. Nothing had launched.

## 26. The bundle holds only what Popcan reads (2026-12-30)

`flags` with their cohorts, `edges`, `minVersion` and the `audience` of a news item are removed: Popcan reads none of
them (of the audience only a fixed channel), and a document that can grow (27) takes such a field back on the day a reader
needs it. `banner` and `channel` stay. `v` stays 1, since nothing had launched. The ingest batch and its registry, and
`instances`, `progress` and `rarity` of the state are unchanged.

## 27. Bundle, state and export can grow without a new version (2026-12-30)

An installed server is older than what the core publishes. Until now one new optional field, or one new news tag, made
every older reader refuse the whole document (14, 15), so the format could not change after the first release.

- **Unknown fields are skipped**, at every level of the payload and in the envelope around it. The signature covers the
  bytes received; nothing is encoded again and compared, so whitespace, key order and numbers in unknown fields do not
  matter. This supersedes the one-encoding rule of 10 and 14 for readers. Writers stay canonical and deterministic.
- **Ambiguity is refused.** Two parsers that disagree on a document are the danger of leniency, so a key given twice,
  anywhere, also inside an unknown field, invalid UTF-8 and data after the document refuse it, and names match in exact
  case only. `encoding/json/v2` from the standard library does all of this; version 1 takes the last duplicate and
  matches `Version` as `version`.
- **An unknown value of a closed list costs at most its item.** The answer per field is a table in `bundle/README.md`.
  Most values become neutral. A plan with an unknown billing period is dropped, because its price would be read wrongly.
  An achievement with an unknown rule and an unlock with an unknown source are kept: somebody may have earned them.
  Only a value that looks like a name (a slug) counts as one from a later version; anything else is malformed.
- **Everything else stays strict:** types, caps, shapes and required fields. A missing number would otherwise read as 0, and a
  price of 0 is free, so readers check that every required field is there. Caps and shapes therefore cannot widen, and a
  field an old reader must not ignore cannot be added, without a new `v`.
- **Certificates stay closed.** A new field in a certificate would most likely limit what its key may sign, and an old
  reader must not skip a limit. Requests to an edge stay strict too: the edge decides what it stores and forwards.

## 28. The ingest list answers questions, in coarse numbers (2026-12-30)

The maintainer decided what an installation counts and sends. The old registry counted things the product no longer has,
or that answer nothing; `ingest` has a new closed list of 87 keys (`ingest/README.md`) and no reader of the old one.
Supersedes the bounds of 3. `v` stays 2: nothing had launched.

- **Most keys are flags,** yes or no for a day; no key says at what hour something happened. Calls and SMS are flags.
- **The rounding is part of the contract.** Each key has a step, and a value finer than its step is refused. A mistake in
  a sender then shows in its first test instead of sending exact numbers for months. Clipping it silently was rejected for
  that reason.
- **Labels of the server** (`arch`, `kind`, `apps`) replace `bundle` and `channel`, which nobody read. `arch` and `kind` are
  closed; an edge is updated before a sender uses a new word.
- **Models and apps are checked by form only,** because their lists grow without a release here. What is not on the
  published list travels as `other`.
- **20 days per batch** instead of 90: more full days do not fit into 64 KiB. Days up to 90 back are still taken.
- The bounds per phone and `devices.count` go: there is one phone. Two relations stay in `Clip`.
- `Decode` now uses `encoding/json/v2`, so a key given twice and names in another case are refused, as everywhere else.

## 29. Erasing statistics is a request of its own, ordered by the signed time (2026-12-30)

The maintainer decided that a person can erase what was sent and keep the ID with its payments. Details taken without the
maintainer, specified in `ingest/README.md`:

- **A context of its own** next to its own path. The path is signed anyway, but every other write of an ID shares
  `popcan-ingest-v2`; an erasure cannot be undone, so it does not rest on the path alone.
- **The signed time is the border,** not the time of arrival. Edges receive in any order and hold batches back, so only the
  sender's own clock says what came before. It also makes a replay harmless: it covers nothing newer.
- **The same second goes.** Times are whole seconds; keeping a batch somebody wanted erased is worse than losing one, and
  the sender can sign the next batch a second later.
- **No body.** There is nothing to choose, and a refused body leaves no field that somebody expects to work.

## 30. Models, prices and advice are fields of the bundle (2026-12-30)

The maintainer decided that a server gets prices and advice for models from the portal. Details taken without the
maintainer, specified in `bundle/README.md`:

- **Two optional fields, no document of their own.** A list of some fifty models takes about 20 KB; a second document would
  need its own kind, version, guard against going back, and reader.
- **Whole micro-dollars per million tokens.** No floating point in a signed document, and every price the makers publish is a
  whole number of them.
- **A tier prices the whole request.** Checked on the pages of Anthropic, OpenAI and Google on 2026-12-30 (addresses and words
  in the README). They agree, so the format has one rule and no field for it.
- **The reading rules are code** (`PriceAt`, `RatesFor`, `Cost`), because two readers that differ by a tier or a missing cache
  price would show two costs for one request.
- **Coming prices are listed ahead** with their first day, so that they start on time without a connection.
- **A name belongs to one model,** and `other` to none, since `ingest` uses it for everything not on the list.
- **Every list names its sources** with licence and notice, so that whoever passes the data on has them at hand. The
  examples in this repository are invented.
- **An advice with an unknown word is dropped whole;** an unknown ability or level only leaves the model's list.
- `GET /v2/bundle` gets an `ETag`, so a reader can ask again without the whole download.

## 31. The public API has a package and an OpenAPI document (2026-12-30)

The maintainer decided that the list of models is open to everybody. Its answer lives here as `publicapi`, because an edge
writes it and strangers read it. Details taken without the maintainer:

- **The list is the bundle's,** same types and same rules, unsigned: a reader outside has no root key to check it with, and
  TLS is what such readers expect. Popcan itself takes the signed bundle.
- **The `ETag` is a hash of the body,** so all edges agree without talking to each other.
- **OpenAPI 3.1,** since its schemas are JSON Schema and the small checker of `calls` can read them; it moved to
  `internal/jsonschema`. No dependency was added.
- **No advice in it:** advice is written for the connections of Popcan.

## 32. No channel, and a locale may name a script and a region (2026-12-30)

- **`channel` leaves the bundle.** Every bundle said the same word and no reader decided anything by it. This supersedes
  "`banner` and `channel` stay" of 26. A document that still carries the field is read as one with an unknown field. `v` stays 1:
  nothing had launched.
- **A locale is language, script, region,** in one spelling, so `zh-Hant-HK` can be written. The old form allowed one subtag of
  two to eight letters or digits in any case, so `pt-BR` and `pt-br` were two texts for one reader. Folding the case in
  readers was rejected: two keys that become one need a rule for which wins, and one spelling needs none.
- **A reader drops a key that is no locale** instead of refusing the document, so a later form of locale needs no new `v`. This
  extends 27 to the keys of maps. Caps are checked before dropping, a dropped text must still be well-formed, and a text without `en`
  stays an error: showing nothing, or a language picked by chance, hides a mistake of the writer.
- **Writers stay strict,** so a mistyped locale fails before it is signed instead of vanishing from every screen.

## 33. An unknown value in a phone snapshot costs only itself (2026-12-30, amends 20 and 21)

The maintainer decided that an unknown route must not take the widget with it. `Decode` skipped unknown fields but refused
the whole snapshot for one unknown route, size or frame, so a server that learned one page would have emptied widgets of
every app not yet updated. The rule of each field is the table in `phone/README.md`. Details taken without the maintainer:

- **A link goes with its places.** Leaving out the link alone would leave a place in `taps` without one, which means "a press
  for the server". So the places go too, and the reader sees no action at all.
- **So do the places around it.** No widget has a pressable place inside another today, but a later one may; the outer place would
  take the press and do something else.
- **Hostile links are treated like unknown ones.** A reader cannot tell a later form from a trick, and neither is opened.
- **Two links of one press lose both.** Taking the first or the only readable one could open the wrong page.
- **Strict remain `v`, `id` and `tree`,** without which nothing true can be drawn, the caps, and JSON itself. Without a readable
  `version` or `size` a press for the server is left out, because it would claim that the owner looked at something else.
- **The app's own frame wins.** The numbers are a table both sides hold; a later kit may change them, and the app draws in
  the box it has.
- **Reading and writing are two functions.** `Check` and `Validate` are for the server and as strict as before; until now
  `Decode` served both, which only works while they agree.
- **`resolve` stays strict:** it is one link, so there is nothing to keep when it is wrong. Its params are compared with what
  `ParsePath` reads: a name such as `a=1&b` made a valid path when joined, and was handed on as one param.
- **`Decode` and `DecodeResolved` use `encoding/json/v2`** as every other reader here: a key given twice and names in another
  case were still taken in this package.
- `v` stays 1: no phone app exists.

## 34. The bundle carries help, and the state says that something waits (2026-12-30)

The maintainer decided that people can get help and write to support from their panel, that he can close the page to new
tickets with a line that says why, and set the limits himself. Details taken without the maintainer:

- **Articles, mode, limits and key are one field of the bundle,** so all of it changes without a release of Popcan and is signed
  like the rest.
- **`Shows` and `MayOpen` are code here,** because a server that decides otherwise than the core shows a form whose letter is refused.
- **`security` and `payment` pass every mode,** but not the limits, or they would be the way around them.
- **An unknown mode reads as `open`.** The worst case is a letter that the core refuses with a reason.
- **A key of an unknown suite stays as a key without a suite.** Dropping it whole would make "update to write to us" look like
  "nobody takes letters now".
- **The state has a yes or no, not a number:** an edge serves it, and how many messages somebody has is not its business. It is
  called `waiting`, because `support` is the payment status.
- **An envelope can be a `box`,** the sealed answers of support to one ID. `v` stays 1 everywhere: nothing had launched.
- **The checks of single values and the HPKE suite moved to `internal/check` and `internal/suite`,** with no rule changed, so that two
  packages cannot drift apart over what a text or a sealed document is.

## 35. Letters to support, and one box with the answers (2026-12-30)

The maintainer decided that people write to support from their panel with the Popcan ID they already have, without a mail address, and
that nobody on the way can read it. The package is `tickets`. Details taken without the maintainer:

- **Letters are not numbered; each has a random id,** and the box lists the ids that arrived. Numbers would need one writer, and two
  servers with one ID, or one restored from a backup, would use the same number twice. What is missing in the box is sent again, whoever lost it.
- **Every text carries its ticket and topic,** so letters may arrive in any order and none opens the talk for the others.
- **One box with everything instead of single answers.** A lost one is repaired by the next, and an edge holds one document per ID.
- **Kind, ticket and topic are inside the seal.** Outside they would tell an edge what somebody writes about, and could be exchanged. Padding
  hides the length in steps; a receipt looks like a short text.
- **The server's key comes from the 12 words,** so no key has to be stored, handed over or fought about after a restore. The price is that
  the words also open recorded boxes. Whoever has them can already sign as this ID and ask for its export.
- **The ID and the core's key id, or the revision, are in `info`** and not only beside the ciphertext, so a copy under another ID fails to open
  instead of relying on somebody comparing.
- **`Open` does it all in one call,** signature to letter, so that no caller can forget a step. `VerifyLetter` is the part an edge can do.
- **`SignLetter` and `SignRead` check method, path, ID and form before they sign.** A letter nobody sealed, passed by mistake, would otherwise reach an edge
  in clear text, and a wrong path would only show as a refused signature.
- **Too old, or written later than signed, is no error of `Open`:** the core has to answer such a letter with a reason, and needs its id.
- **An unknown `why` reads as `unknown`, not as nothing.** Nothing means "taken", and the person would believe that his text had arrived.
- **An unknown kind of letter opens with its id,** so an older core can refuse it by name and the server stops sending it.
- **The signed time has one spelling here.** Other forms of the same second verify as signatures but would let times of letters and of signatures
  be compared in different precision.
- **`about` has no free text,** so nothing goes along that the person did not see.

## 36. A fake desk answers letters in tests (2026-12-30)

A server can only be tested against losses, repeats and restores if something on the other side behaves like the core. The fake edge
serves letters and boxes, and `contractstest.Desk` reads and answers them. Details taken without the maintainer:

- **The desk acts only when called.** With a clock or a goroutine of its own a test could not say "lost before it was read".
- **It keeps the rules for order, repeats and age, but counts no limits.** Those come from the bundle and from what one ID did in a day; a test
  that needs a refusal names it, instead of building up to it.
- **`Forget` goes back to a state, not only over a list of letters,** because a restored core has also lost its own answers. The revision still
  grows, as it must for servers to take the box.
- **The edge serves whatever box a test gives it.** A checking fake could not play the edge that serves an old one, which servers have to notice.
- **Letters and boxes have their own failure knobs,** so that a test can show that a refused letter does not stop news, and the other way round.

## 37. Speech on a device: phrases, an offer and made sounds (2026-12-30)

The maintainer decided that a device may write speech down itself when the server leaves it to it, and that the server does it otherwise. The
package is `speech`; `calls` gains `captions`. Details taken without the maintainer:

- **The device cuts the phrases for both places,** so the listening connection has no mode that finds them on the server. Each phrase has the
  device's number, so an answer that comes late or twice is recognised without a memory on the server.
- **`captions` is one word, `device`, in the messages that bring sound.** The server decides at the start of the sound whether it listens. Without
  the field it does, so a device that knows nothing of it keeps its captions.
- **Reasons have an order.** The owner can overrule `here` but neither `consent` nor `key`, so a device must not see `here` when one of those
  is true as well.
- **`needs` is a list of words and not a yes or no about relaxed SIMD.** A later build that needs something else is then left out by an older device
  instead of being started and failing.
- **A clip names the code the program gets with it.** Several languages share a model, and the text would differ with another one.
- **Languages carry the codes of the program** beside the code of the settings, because the two differ for nine languages.
- **The cuts are made sounds in whole numbers,** each with its checksum. Recordings would be large, and a sine differs in the last digit between
  languages. The phrases in them come from the server's code. They do not change when every loudness is 0.1 % off, except in the case that tests the limit of
  exactly 300.
- **TypeScript is made from the schemas.** This repository has no TypeScript tools; a test keeps the file fresh, and who uses it checks its types.
