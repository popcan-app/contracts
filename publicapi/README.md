# publicapi

What anybody may ask `https://api.popcan.app` for, without a key: today the list of models with their prices. The types, the
reader and writer of the answer, the values of its headers, and the OpenAPI 3.1 document (`openapi.json`, `OpenAPI()`).
Pure: no I/O, no clock.

## `GET /v1/models`

`PathModels`, also `HEAD`. The body is `Models{version, changedAt, currency, unit, models, sources}` as canonical JSON:
`models` and `sources` are the types, rules and reading rules of the bundle (`bundle/README.md`, "Models and their prices"),
`currency` is always `USD` and `unit` always `micro-dollars per million tokens`. Advice is not part of it.
`testdata/models.golden.json` is the reference.

- `EncodeModels(bundle.Models)` validates and writes; equal lists give equal bytes on every edge.
- `ETag` is `bundle.ETag(body)`, so it changes with the list only, not with other news in the bundle; `If-None-Match`
  (`bundle.ETagMatches`) gives 304 without a body. `Cache-Control` is `CacheControl`.
- `DecodeModels(raw)` reads an answer of at most `MaxModelsBytes` (512 KiB) and returns a `bundle.Models`. It skips unknown fields,
  leaves out unknown abilities and levels, and refuses a key given twice, a missing required field, another currency or unit (`ErrAnswer`) and every
  known field with a bad value (`bundle.ErrInvalid`).
- Whoever passes the list on passes the notices in `sources` on too.

| Status | When |
| --- | --- |
| 200, 304 | the list, or the caller holds it |
| 405 | another method, with `Allow` |
| 422 `shape` | any query |
| 429 `rate_limited`, 503 `unavailable` | too often; busy or no list yet. With `Retry-After` |

Errors have the shape of every answer of an edge, `ingest.ErrorResponse`.

**From a browser:** every answer has `Access-Control-Allow-Origin: *` and `Access-Control-Expose-Headers` (`ExposeHeaders`), never
credentials. `OPTIONS` answers 204 with `AllowMethods`, `AllowHeaders` and `MaxAge`. No other route of an edge is open to other
sites.

## Growing

Fields and words of `can` and `levels` may be added. Removing or changing one needs a new path. The tests hold the document
against the Go types, the words, the limits, the golden answer and its own example, so none of them moves alone.

Hostile input never panics: `FuzzDecodeModels`.
