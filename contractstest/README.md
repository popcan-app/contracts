# contractstest

Test helpers both the product and the portal use: an in-process fake edge and fixed fixture keys. Tests only; never
import it from production code.

## Fixtures

`RootKey`, `BundleKey` and `CoreKey` are Ed25519 keys derived from fixed public seeds, and `Identity(n)` is a Popcan
ID from fixed entropy. Anyone can recompute them, so they are worthless outside tests and must never be pinned or
accepted anywhere real. `Cert` issues a fixture-root certificate valid 2026–2035, `Seal` seals a bundle or state with
the fixture keys, `Bundle`, `State` and `Batch` build minimal valid documents, `Epoch` is the fixed time
(2026-12-05T10:00:00Z) and `BatchRequest` and `SignedGet` build signed requests.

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
  otherwise, 404 when none is set).

## Guarantees

- Safe for concurrent use. Stored batches and the replay set are capped by `MaxBatches` (default 1024).
- No wall clock: `Config.Now` defaults to `Epoch`. No network of its own.
