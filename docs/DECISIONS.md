# Decisions

Numbered and dated; a later decision supersedes an earlier one by number, never by silent edit (docs/RULES.md WORK-6).

## 1. Contracts only, public (2026-12-05)

The maintainer decided: every service of the portal lives in the private `cannery` monorepo; only the contracts the
public product shares with it live here, public under Apache-2.0, so the product never depends on a private module.

## 2. The ID prefix is `pop` (2026-12-05)

The maintainer chose `pop1…`. Derivation keeps BIP39 and HKDF-SHA256 with info `popcan-id/ed25519/v1` and salt
`popcan`; nothing had launched, so no compatibility with the previous prefix is kept beyond decoding an old ID to its key.

## 3. Wire details settled while building phase 2 (2026-12-05)

Taken without the maintainer, within the portal plan; each can be revisited by a later decision.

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
