# Decisions

Numbered and dated; a later decision supersedes an earlier one by number, never by silent edit (docs/RULES.md WORK-6).

## 1. Contracts only, public (2026-12-05)

The maintainer decided: every service of the portal lives in the private `cannery` monorepo; only the contracts the
public product shares with it live here, public under Apache-2.0, so the product never depends on a private module.

## 2. The ID prefix is `pop` (2026-12-05)

The maintainer chose `pop1…`. Derivation keeps BIP39 and HKDF-SHA256 with info `popcan-id/ed25519/v1` and salt
`popcan`; nothing had launched, so no `molo1…` compatibility is kept beyond decoding an old ID to its key.

## 3. Wire details settled while building phase 2 (2026-12-05)

Taken without the maintainer, within the portal plan; each can be revisited by a later decision.

- Request signatures cover the body bytes as sent (compressed when gzip-encoded), so an edge verifies before it
  inflates and the core re-verifies the stored bytes without re-encoding.
- Signed documents are canonical JSON (sorted keys, integers only) inside an envelope whose signature also covers the
  document kind (`bundle` or `state`); rarity and texture offsets are integer basis points.
- Feature-flag cohorts hash the public key, not the ID string, so `pop1…` and legacy `molo1…` forms agree.
- Plausibility bounds per key and day are the values in `ingest/README.md`; generous on purpose, they clip outliers
  for rarity and never reject a batch.
- `id.Generate` takes its entropy reader from the caller and refuses nil (MOD-3).

## 4. Weak keys are not IDs (2026-12-05)

Taken without the maintainer during review. `id.DecodeID` and `id.EncodeID` refuse the eight small-order Ed25519
points and non-canonical encodings: Go's `ed25519.Verify` accepts signatures under such keys that anyone can forge, so
an ID made from one would prove no ownership. No phrase derives such a key, so no real ID is affected.
