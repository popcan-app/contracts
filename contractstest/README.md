# contractstest

Test helpers both the product and the portal use: an in-process fake edge and fixed fixture keys. Tests only; never
import it from production code.

## Fixtures

`RootKey`, `BundleKey` and `CoreKey` are Ed25519 keys derived from fixed public seeds, and `Identity(n)` is a Popcan
ID from fixed entropy. Anyone can recompute them, so they are worthless outside tests and must never be pinned or
accepted anywhere real. `Cert` issues a fixture-root certificate valid 2026–2035, `Seal` seals a bundle or state with
the fixture keys, `Bundle`, `State` and `Batch` build minimal valid documents, `Provider` and `News(id, tag)` build a hosting provider with names, promo and plan names and a tagged news item, `Epoch` is the fixed time
(2026-12-05T10:00:00Z) and `BatchRequest` and `SignedGet` build signed requests. `SealExport` seals an export
with the fixture keys; `ExportRequest` and `ExportRead` build the signed export request and read.

## Fake edge

`NewEdge(Config{Now, MaxBatches})` is an `http.Handler` (use it with `httptest.NewRecorder` or `httptest.NewServer`):

- `POST /v2/batches` follows the edge order: body and decompression caps (`ingest.Inflate`, 413; a corrupt encoding
  422), clock and signature over the wire bytes (`sign.VerifyRequest`, 401), tombstones set with `Merge` (409 with
  `into`) and `Delete` (410), injected failures from `FailNext(kind, retryAfter, n)` (for example 429 or 503 with
  `retryAfter`, for the next `n` batches), `ingest.Decode` and
  `ValidateDates` (422), the replay check on `(id, instance, seq)` (a repeat answers 202 and is not stored again), the
  store cap (503), then 202 with `serverTime` and `dropped`.
- `Batches()` returns what was stored, including the raw headers and wire body, which re-verify with
  `sign.VerifyStored`.
- `GET /v2/bundle?since=n` serves the document set with `SetBundle(version, raw)`: 200, 304 when `version ≤ since`,
  404 before one is set.
- `GET /v2/ids/{id}/state` serves the document set with `SetState`, only to a request signed by that ID (401
  otherwise, 409 with `into` or 410 for an ID set with `Merge` or `Delete`, 404 when none is set).
- `POST /v2/merges` checks both merge signatures (`sign.VerifyMerge`; a bad document is 422), answers 409/410 when the
  source is tombstoned, and records the merge once per nonce (a repeated nonce answers 202 and is not recorded again).
- `POST /v2/ids/{id}/delete` and `POST /v2/ids/{id}/export` need a request signed by the path's ID (401 otherwise),
  pass the tombstones and `FailNext`, and an export body must decode with `export.DecodeRequest` (422 otherwise).
  `Requests()` returns what was recorded (`Kind` `merge`, `delete` or `export`, the canonical ID, `Into` for merges,
  the recipient hash for exports, raw headers and body).
- `GET /v2/ids/{id}/export` serves the document set with `SetExport` (nil removes it) to a read signed with
  `export.SignRead` by that ID; an exact repeat of a read (same signer, time and signature) is 401, as are foreign,
  stale and ingest-context signatures; 409/410 for tombstoned IDs; 404 when none is set, or when the stored document
  no longer verifies at the edge's time (it expired). Answers are `Cache-Control: no-store`.
- `GET /r/{provider}/{plan}` (`bundle.PathRedirect`) redirects (302, `Referrer-Policy: no-referrer`, no cookie) to the `https` URL set with
  `SetReferral` (other schemes are ignored); a `GET` is recorded in `Clicks()`, a `HEAD` is not; 404 otherwise.
- DNS (`contracts/dns`): `POST /v2/dns/claims` (size, `VerifyClaim`, 10-minute clock; the first generated-name claim of
  a key assigns a deterministic generated name and answers `202 []`, later ones `200` with the key's status envelopes
  sealed by the fixture bundle key; a chosen name needs a voucher added with `AddDNSVoucher`, used once),
  `PUT /v2/dns/records` (size, `DecodeUpdate` (422 for a non-public address), clock, the name's key (401 for an
  unknown name or another key), `Accept` (409 replay), then `202` with the status envelope; absent families stay,
  empty ones are removed, `cert` and `off` drop addresses, `off` drops TXT, an undeclared address loses its
  verification), and the echo endpoints `GET /` for Host `ip4.cans.page` and `ip6.cans.page` (the address set with
  `SetDNSEcho`, else the caller's; `421` for the other family, 404 for other hosts). `ProbeDNS(ctx, name, addr, dial,
  roots)` probes like an edge: only a declared public address, the dial gets `<addr>:443`, TLS with SNI
  `<name>.cans.page` verified against `roots` at the edge's clock, no redirects, a 4 KiB `application/json` reply
  checked with `VerifyProbe` under a fresh nonce and `EdgeID()`; it returns `verified` (the address is then published
  while the name is active), `unreachable`, `misconfigured` or `wrong-answer`. `DNSName`, `LookupTXT`, `DNSClaims`,
  `DNSUpdates` show what was stored; `SetDNSState` changes a name's state and `RefuseDNS(n)` answers the next `n` DNS
  writes `503` with `Retry-After: 60`.
- Failure knobs: `FailNext(kind, retryAfter, n)` refuses the next `n` writes (batches, merges, deletes, exports) and
  `FailNextRead(kind, retryAfter, n)` the next `n` reads (bundle, state, export, redirect), each with the error body
  and, when `retryAfter` is set, `Retry-After` (for example 429 or 503).

## Guarantees

- Safe for concurrent use. Stored batches, recorded requests, clicks, the export-read replay set and the batch replay
  set are each capped by `MaxBatches` (default 1024).
- No wall clock: `Config.Now` defaults to `Epoch`. No network of its own.
