# sign

Context-bound Ed25519 signatures and the signed HTTP requests between instances, edges, the core and the pay site.

## Contexts

Every signature covers `context + "\n" + message`. The contexts, one per message type, are `Contexts()`:
`popcan-ingest-v2`, `popcan-merge-v1`, `popcan-pay-v1`, `popcan-root-v1`, `popcan-bundle-v1`, `cannery-core-v1`,
`popcan-join-accept-v1` (used by `join`), `popcan-relay-ticket-v1`, `popcan-relay-issuer-v1`,
`popcan-relay-ticket-request-v1` (used by `relay`), `popcan-dns-v1` and `popcan-dns-probe-v1` (used by `dns`), and
`popcan-export-read-v1` (used by `export` for the signed export read).
No context is a prefix of another and none contains a newline, so a signature made for one message type never
verifies as another (tested for every pair). `Sign` and `Verify` refuse unknown contexts (`ErrContext`).

## Signed requests

`SignRequest(r, signer, body, now)` sets `Popcan-Id`, `Popcan-Sent-At` (RFC 3339, whole seconds, UTC) and
`Popcan-Signature: ed25519=<base64url, no padding>` over

    popcan-ingest-v2\nMETHOD\ntarget\nsentAt\nhex(sha256(body))

where `target` is the escaped path plus `?query` when present, and `body` is the exact bytes on the wire (compressed
bytes when the request is gzip-encoded), so an edge verifies before it inflates or parses.

- `VerifyRequest(r, body, now, window)` checks the clock first (`|now − sentAt| ≤ window`; a window of 0 or above
  `Window`, 10 minutes, means `Window`), then the signature, and returns the signer's canonical `pop1…` ID. An ID with
  any other prefix is refused.
- `SignRequestAs(r, signer, context, body, now)` and `VerifyRequestAs(r, context, body, now, window)` do the same
  under another single-key request context; only `popcan-ingest-v2` and `popcan-export-read-v1` are allowed
  (`ErrContext` otherwise), so an export read never verifies as a batch or the other way round.
- `VerifyStored(method, target, header, body)` checks the same signature without a clock, for the core re-verifying a
  raw request an edge stored days earlier. Freshness is the edge's job; replay protection (`(id, instance, seq)`) is
  the receiver's job.
- Merges: `SignMerge` signs with both keys under `popcan-merge-v1` into `Popcan-Signature-From` and
  `Popcan-Signature-Into`; `Popcan-Id` names the source. `VerifyMerge` and `VerifyStoredMerge` decode the merge
  document from the body (at most 1 KiB, strict, `v` 1, distinct IDs, a 16–128 character URL-safe nonce), check that
  `Popcan-Id` is `from`, and verify both signatures. Nonce uniqueness is the receiver's job.
- Core transport: `SignCoreRequest(r, coreKey, body, now)` sets `Popcan-Sent-At` and `Cannery-Signature` over the
  same string with `cannery-core-v1`; `VerifyCoreRequest(r, body, pinnedCorePub, now, window)` accepts only the pinned
  key.

## Guarantees

- One error set: `ErrContext`, `ErrKey`, `ErrUnsigned`, `ErrSignature`, `ErrClock`, `ErrID`, `ErrMerge`. Messages name
  no header values, IDs or keys.
- Header values are length-capped before parsing; signatures must decode to exactly 64 bytes with strict base64url.
- No clock and no I/O: the caller passes `now` and the body bytes.
- Hostile input never panics: `FuzzVerifyStored`, `FuzzDecodeMerge`.
- `Signer` implementations pass the conformance suite in `sign/signtest` (`signtest.Run(t, newSigner)`); `id.Identity`
  does.
