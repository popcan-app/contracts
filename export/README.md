# export

The data export of one Popcan ID (portal PLAN 3.5): how an instance asks for it, how the core seals it so only the
asking instance can read it, and how an edge serves it for 24 hours without ever seeing the plaintext. A pure
library apart from the randomness `crypto/hpke` draws in `Seal` (DECISIONS.md 11).

## Flow

1. The instance generates a fresh recipient key pair for this request (`KEM().GenerateKey()`, or `DeriveKeyPair` from
   its own secret) and keeps the private key until it has read the export.
2. It sends `POST /v2/ids/{id}/export` signed by the ID (`sign.SignRequest`, context `popcan-ingest-v2`) with the
   body `EncodeRequest(recipient.PublicKey())`:

       {"recipient":"<base64url, no padding>","v":1}

   canonical JSON, at most `MaxRequest` (2 KiB). `DecodeRequest` accepts exactly that (strict, canonical, no unknown fields, `v` 1, a key
   `KEM().NewPublicKey` accepts) and refuses everything else with `ErrRequest` or `ErrKey`. The signature covers the
   body, so nobody but the ID chooses the recipient.
3. The core builds the export, compresses it (gzip), encrypts it to the recipient and seals the result with the
   bundle key (`Seal`), and pushes it to every edge with the state pushes.
4. The instance reads it from any edge with `GET /v2/ids/{id}/export` signed by the ID under its own context
   (`SignRead`, context `popcan-export-read-v1`, empty body), checks it with `Open(root, raw, now, id)` and decrypts
   it with `Decrypt(doc, recipientPrivate)`.

## Encryption

HPKE (RFC 9180) base mode with `MLKEM768X25519` (hybrid post-quantum and X25519), `HKDF-SHA256` and
`ChaCha20Poly1305`, named `mlkem768x25519-hkdfsha256-chacha20poly1305` in the document (`Suite`). The HPKE `info` is

    popcan-export-v1\n<canonical id>\n<recipient hash>\n<issuedAt, RFC 3339>

so a ciphertext moved to another ID, another recipient or another issue time does not decrypt (`ErrDecrypt`), even if
someone holding the bundle key re-signed it. The plaintext is the gzip stream of the core's export JSON; `Decrypt`
returns it inflated, at most `MaxPlaintext` (16 MiB). The ID's Ed25519 key is never used for encryption; the recipient
key exists for one request only.

## The document

A `bundle.Envelope` of kind `export`, signed by the bundle key under the root certificate exactly like bundles and
states (`popcan-bundle-v1` over `export\n` ‖ payload), whose payload is canonical JSON:

    {"expiresAt":"…","id":"pop1…","issuedAt":"…","recipient":"<hex sha256 of the recipient key>","sealed":"<base64>","suite":"…","v":1}

- `issuedAt` is whole seconds UTC, `expiresAt` exactly `issuedAt + 24 h` (`Lifetime`); `recipient` lets the instance
  pick the right private key; `sealed` is the HPKE encapsulated key followed by the ciphertext, at most `MaxSealed`
  (512 KiB). The whole envelope is at most `MaxDocument` (1 MiB), so it fits one envelope of a state push.
- `Seal` writes canonical JSON; a reader skips fields it does not know, in the envelope and in the payload
  (`bundle/README.md`, "Growing the format"). The signature covers the bytes received. A key given twice anywhere, a
  known field with a wrong value, another `v` or another `suite` refuses the document (`ErrDocument`): a reader that does
  not know the suite could not decrypt it.
- `Verify(root, raw, now)` checks the envelope, the certificate, the signature, the kind, the payload, the
  fields above, and that `now` is before `expiresAt` (`ErrExpired`). Edges call it before they store anything.
  `Open(root, raw, now, wantID)` adds that the document names `wantID` in any accepted form (`ErrWrongID`).
- `Seal` refuses a bad ID (`ErrWrongID`), a key of another suite (`ErrKey`), a plaintext above `MaxPlaintext` or a
  compressed one that would not fit `MaxSealed` (`ErrTooLarge`).

## The signed read

`SignRead(r, signer, now)` and `VerifyRead(r, now, window)` sign and check `GET /v2/ids/{id}/export` with
`sign.SignRequestAs`/`VerifyRequestAs` under `popcan-export-read-v1`, so no other signed request of the ID (a batch,
a state read) can be replayed as an export read. `VerifyRead` needs the route pattern to name the path value `id` and
requires it to be the signer (any accepted ID form). Ed25519 signatures are deterministic, so two reads signed in the
same second are identical; edges refuse an exact repeat within the window, and a reader waits one second before it
tries again.

## Edge answers

`200` with the envelope bytes; `401` (`ingest.ErrorResponse`, `signature` or `clock`) for a bad, foreign, stale or
repeated signature; `404` when the edge holds no export for the ID or it expired; `409`/`410` for merged and deleted
IDs, as for states.

## Guarantees

- One error set; messages carry no IDs, keys or content.
- `testdata/request.golden.json` and `testdata/export.golden.json` pin both encodings (deterministic randomness in the
  test through `testing/cryptotest`); the golden export decrypts with the fixture recipient key.
  `testdata/export.future.golden.json` is an export with fields of a later version; it opens and decrypts.
- Hostile input never panics: `FuzzDecodeRequest` (a decoded request re-encodes to itself), `FuzzVerify` (arbitrary
  documents, also under a valid signature), `FuzzVerifyPayload` (arbitrary payloads under a valid signature).
- Attack tests: another ID, expired, another root, a flipped ciphertext byte, a moved issue time, a document relabelled
  for another ID and re-signed, another recipient, a stretched lifetime, oversized input, a state envelope presented as
  an export, a tampered signature; for reads: another signer, an ingest signature, a stale one.
