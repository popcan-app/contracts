# contractstest

Test helpers both the product and the portal use: an in-process fake edge and fixed fixture keys. Tests only; never
import it from production code.

## Fixtures

`RootKey`, `BundleKey` and `CoreKey` are Ed25519 keys derived from fixed public seeds, and `Identity(n)` is a Popcan
ID from fixed entropy, with its words in `Mnemonic()`. Anyone can recompute them, so they are worthless outside tests and must never be pinned or
accepted anywhere real. `Cert` issues a fixture-root certificate valid 2026–2035, `Seal` seals a bundle or state with
the fixture keys, `Bundle`, `State` and `Batch` build minimal valid documents, `Models(version)` and `Advice()` build an
invented price list with one line of advice, `Provider` and `News(id, tag)` build a hosting provider with names, promo and plan names and a tagged news item, `Epoch` is the fixed time
(2026-12-05T10:00:00Z) and `BatchRequest` and `SignedGet` build signed requests. `SealExport` seals an export
with the fixture keys; `ExportRequest` and `ExportRead` build the signed export request and read. `Help(key)` is a help page in
the mode `open` with limits and two articles; `LetterRequest` and `BoxRequest` build the requests of `tickets`, `SealBox` a box with any
contents, for any ID and revision.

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
  404 before one is set. Every answer carries `ETag` (`bundle.ETag`), and `If-None-Match` with it gives 304.
- `GET`, `HEAD` and `OPTIONS /v1/models` (`publicapi.PathModels`) answer from the models of the bundle set with `SetBundle`, with
  `ETag`, 304, `Cache-Control` and the headers for browsers; 503 while there is no bundle sealed with the fixture keys or it has
  no models, 422 for a query. `FailNextRead` applies.
- `GET /v2/ids/{id}/state` serves the document set with `SetState`, only to a request signed by that ID (401
  otherwise, 409 with `into` or 410 for an ID set with `Merge` or `Delete`, 404 when none is set).
- `POST /v2/merges` checks both merge signatures (`sign.VerifyMerge`; a bad document is 422), answers 409/410 when the
  source is tombstoned, and records the merge once per nonce (a repeated nonce answers 202 and is not recorded again).
- `POST /v2/ids/{id}/delete` and `POST /v2/ids/{id}/export` need a request signed by the path's ID (401 otherwise),
  pass the tombstones and `FailNext`, and an export body must decode with `export.DecodeRequest` (422 otherwise).
  `Requests()` returns what was recorded (`Kind` `merge`, `delete` or `export`, the canonical ID, `Into` for merges,
  the recipient hash for exports, raw headers and body).
- `POST /v2/ids/{id}/statistics/delete` needs `ingest.SignErasure` by the path's ID (`StatisticsDeleteRequest` builds it;
  401 otherwise, 422 for a body), passes the tombstones and `FailNext`, is recorded with `Kind` `statistics-delete`,
  removes this ID's covered batches from `Batches()` and from then on answers 202 to a covered batch without storing it.
  A repeat, or an erasure signed before the last one, answers 202 and changes nothing. The state is not touched:
  set the newer one with `SetState`.
- `GET /v2/ids/{id}/export` serves the document set with `SetExport` (nil removes it) to a read signed with
  `export.SignRead` by that ID; an exact repeat of a read (same signer, time and signature) is 401, as are foreign,
  stale and ingest-context signatures; 409/410 for tombstoned IDs; 404 when none is set, or when the stored document
  no longer verifies at the edge's time (it expired). Answers are `Cache-Control: no-store`.
- `POST /v2/ids/{id}/tickets` takes a letter (`tickets.VerifyLetter`, 401; over 16 KiB 413), passes the tombstones and `FailNextLetter`,
  checks the form (`tickets.Check` and no `Content-Encoding`, 422) and answers 202. The same request again is one letter.
  `Letters()` returns every letter ever taken, still sealed. `DropLetters()` loses those the desk has not taken yet, after their 202.
- `GET /v2/ids/{id}/tickets` serves the box to a read of `tickets.SignRead`; 401, 409, 410, `FailNextBox`, 404 without a box; always
  `Cache-Control: no-store`. `SetBox(id, raw)` puts any bytes there and `nil` removes them, and nothing is checked, so that a test can serve an
  old, expired or foreign box as a bad edge would. `Box(id)` returns what is there.
- `GET /r/{provider}/{plan}` (`bundle.PathRedirect`) redirects (302, `Referrer-Policy: no-referrer`, no cookie) to the `https` URL set with
  `SetReferral` (other schemes are ignored); a `GET` is recorded in `Clicks()`, a `HEAD` is not; 404 otherwise.
- Failure knobs: `FailNext(kind, retryAfter, n)` refuses the next `n` writes (batches, merges, deletes, exports) and
  `FailNextRead(kind, retryAfter, n)` the next `n` reads (bundle, state, export, redirect), each with the error body
  and, when `retryAfter` is set, `Retry-After` (for example 429 or 503). Letters and boxes have knobs of their own, `FailNextLetter` and
  `FailNextBox`, and the two above leave them alone: a real edge limits them apart.

## Fake desk

`NewDesk(edge)` answers letters as the core and support do. It works only when it is called: a test decides when a letter arrives.

```go
desk, err := contractstest.NewDesk(edge)
b.Help = contractstest.Help(desk.Key()) // the key letters are sealed to
taken, err := desk.Take()               // open what the edge holds, put new boxes there
message, err := desk.Answer(id, ticket, "Which version is it?")
```

| Call | What it does |
| --- | --- |
| `Take()` | takes the letters in the order they came and says for each what was in it, `Why` it was refused, or `Err` when it did not open |
| `Answer(id, ticket, text)` | a message of support; also opens a closed talk again. Returns the id of the message |
| `Notice(id, topic, text)` | support begins a talk. Without a key of the server there is no box yet, only `Waiting` |
| `Close(id, ticket, by)`, `Delete(id, ticket, by)` | ends a talk; `by` is `tickets.ByUs`, `ByTime`, or `ByYou` as if another server of this ID had done it: a text written before does not open the talk again |
| `Refuse(why, n)` | refuses the next `n` new texts with this reason |
| `Forget(n)` | goes back to before the last `n` opened letters, with all that was said since, like a core restored from a backup |
| `ChangeKey()` | a new key; letters to the old one no longer open. Seal the bundle anew with `Key()` |
| `Waiting(id)` | what `waiting` in the state should say; set the state yourself with `SetState` |

- A box goes to the edge after every `Take` with a letter of this ID, and after every other change, once a `hello` has brought the
  server's key. Its revision only grows, also after `Forget`.
- The desk keeps the rules of `tickets/README.md` for repeated ids, late, old and early letters, deleted talks and what a box shows. A talk can be opened
  again for `bundle.ReopenFor`; letter ids and deleted talks are kept for 40 days.
- **It does not count.** Limits, the mode of the help page and blocks refuse nothing here: say so with `Refuse`. No talk is closed by time
  alone: `Close` with `ByTime`. Joining IDs moves no talks.
- Contents over `tickets.MaxContents` are an error (`tickets.ErrTooLarge`); the desk does not choose what to leave out.

## Guarantees

- Safe for concurrent use. Stored batches, recorded requests, clicks, the export-read replay set and the batch replay
  set, letters and the steps `Forget` can go back are each capped by `MaxBatches` (default 1024).
- No wall clock: `Config.Now` defaults to `Epoch`. No network of its own.
