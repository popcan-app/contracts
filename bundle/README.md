# bundle

The signed documents the core publishes and edges serve: the content bundle (`GET /v2/bundle`) and the per-ID state
(`GET /v2/ids/{id}/state`), plus the root certificate chain that lets the product pin one offline root key.

## Trust chain

- The product pins the root public key. The root signs `RootCert{v, keyPublic, purpose, notBefore, notAfter}` with
  context `popcan-root-v1` (`IssueCert`); `purpose` is `bundle` or `core`. Rotating the bundle key is a new
  certificate, not a product release.
- The bundle key signs `kind + "\n" + payload` with context `popcan-bundle-v1` (`Seal`), where `kind` is `bundle`,
  `state` or `export` (the sealed data export, package `export`), so no document can be presented as another kind.
- `Envelope{kind, payload, signature, cert{payload, signature}}` is JSON with the byte fields in standard base64;
  `Encode` writes it canonically. `DecodeEnvelope` caps input at `MaxEnvelope` (4 MiB) and is strict.
- `Open(root, env, now)` checks, in order: the certificate's root signature, its shape, its purpose (`bundle`), its
  validity at `now`, the kind, the envelope signature with the certified key, and that the payload is canonical JSON.
  `OpenBundle` and `OpenState(…, wantID)` then decode strictly (unknown fields rejected) and run `Validate`;
  `OpenState` also requires the state's ID to be the key of `wantID` (any accepted ID form). `VerifyCert` checks a
  certificate for any purpose (edges and pay use it for the core key when they do not pin it directly).

## Canonical JSON

Signed payloads are canonical (`Canonical`, `Marshal`): object keys sorted bytewise, no insignificant whitespace,
strings escaped by `encoding/json` without HTML escaping, integers only (no fractions, exponents, `-0`, leading zeros
or more than 19 digits). Times are RFC 3339 UTC strings in whole seconds. Rarity is integer basis points (0–10000);
the texture offset `offsetU` is basis points of the circumference (0–9999). Equal documents seal to equal bytes
(ed25519 is deterministic); `testdata/*.golden.json` pin both envelopes and their payloads.

## Documents

- `Bundle`: `v` 1, `version` (≥ 1, the number instances send back as `server.bundle`), `channel`, `issuedAt`,
  `minVersion`, `catalog` (achievement definitions with every field of the portal plan 7.1: slug, version, category,
  series, tier, hidden, retired, per-locale texts with English required and descriptions up to 80 characters, rule
  kind/metric/target/unit, colours with base/ink contrast at least 3:1, can and lettering textures, an optional
  `preview` asset (a small flat rendering of the can texture for lists, also optional on each variant; absent from
  the payload when not set, so bundles sealed before it existed open unchanged), tab icon, variants), `news` (per-locale title and body, severity, publish and expiry times, audience, image, and an optional `tag`
  from the closed list `release`, `image`, `tip`, `product`; any other value is refused), `providers` (per-locale
  description plus optional `name` (80 characters), `promoTitle` (120) and multi-line `promoText` (500), each of
  which, once set in any locale, must be set in English; logo, badges, sort, promo code, referral URL, plans with
  prices in minor units and an optional per-plan `texts` map of `name` (80 characters, English required when the map
  is present)),
  `support` (amounts in minor units per region and currency, ascending), `flags` (rollout percent and hash-cohort
  ranges), `banner`, `edges`, and `relays`, the relay map of the hosted iroh relay fleet: at most `MaxRelays` (256)
  entries of `url`, `region` (a slug of at most 32 characters) and `qadPort` (1–65535, the UDP port of QUIC address
  discovery). A relay `url` is an `https` origin: a lower-case DNS host name (no IP literal, no `localhost`), an
  optional port without leading zeros, path empty or `/`, no query; two entries with the same host and port (443 when
  absent) are refused. The field is optional: an empty map is omitted from the payload, so bundles sealed before it
  existed open unchanged (`testdata/bundle-without-relays.json`), and `OpenBundle` refuses a payload that spells
  `relays` out as `[]` or `null`, so one bundle has one signed encoding.
- `OpenBundle` refuses a payload that does not re-encode to the same bytes (field `encoding`): an optional field
  spelled out empty (`"tag":""`, `"name":""`, `"texts":null`) is dropped on encoding, so it would give one bundle
  two signed encodings. Bundles sealed before the hosting names, promo texts and news tags existed open unchanged.
- `PathRedirect(provider, plan)` is the edge's referral redirect path `/r/{provider}/{plan}` for a provider slug and
  plan id; anything that is not a slug is refused (`false`), so the path never carries other segments or a query.
- Assets are referenced by `sha256` (lower-case hex), `size` (1 byte to 32 MiB) and an `https` URL; consumers must
  check the hash and size of what they download against the signed reference.
- `State`: `v` 1, canonical `pop1…` `id`, `revision`, `bundle`, `issuedAt`, `unlocks` (date and source: stats,
  support, merge, retro, manual), `progress`, `rarity` (basis points, or `new` while too few IDs are active),
  `instances`, `support` status. Every list is sorted by slug with no duplicates.
- Tab icons (`ValidTabIcon`): one SVG path `d` of at most 2 KiB made only of path commands, numbers (at most 1000,
  six decimals) and separators, starting with a move and ending closed. Geometry inside the 24×24 box is the editor's
  check.

## Guarantees

- Every list, string and number has a cap (see the `Max*` constants); text rejects control and bidi-override
  characters, U+2028 and U+2029 (`\n` is the only line break, and only where a field is multi-line) and invalid
  UTF-8. A provider `name`, `promoTitle`, `promoText` and a plan `name`, when set, start and end with a visible
  character and hold at least one: no blank, whitespace-only or zero-width-only values, no untrimmed ones. `Validate` returns a `*FieldError` naming the field (matches `ErrInvalid`), never a
  value.
- `Cohort(id, flagKey)` is `uint64(sha256(publicKey ‖ "\n" ‖ flagKey)[:8]) mod 10000`, so the lower- and upper-case
  forms of one ID share cohorts; `Flag.Enabled` is on when the cohort is below `rollout × 100` or inside a range.
- One error set (`errors.go`). No clock (callers pass `now`), no I/O, no package state.
- Hostile input never panics: `FuzzDecodeEnvelope`, `FuzzOpenPayload` (arbitrary payloads under a valid signature),
  `FuzzCanonical`, `FuzzValidTabIcon`, `FuzzVerifyCert` (arbitrary certificate payloads under a valid root
  signature).
