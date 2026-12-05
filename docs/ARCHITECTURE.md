# Architecture

`id` → `sign` → (`bundle`, `paytoken`, `sign/signtest`) → `contractstest`. `ingest` uses only `id` (to check the `into`
of a merged answer) and `contractstest` uses it. `bundle` also uses `id` to compare IDs and derive cohorts.
`join` uses `id` (signature framing), `sign` (its accept context) and `bundle` (canonical JSON).
`relay` uses `id` (framing, weak keys) and `sign` (its contexts). `dns` uses `id` (key derivation, framing, weak keys),
`sign` (its contexts) and `bundle` (canonical JSON).
Nothing imports outside the standard library.

Trust boundaries (SEC-2): every `Decode*`/`Parse*`/`Verify*`/`Open*` function, `ingest.Inflate`, the message
methods of `join`'s sessions, `relay.NewIssuers` and `dns.NormalizeName` read bytes from another machine. They cap input size before parsing, reject unknown versions and unknown fields, never panic and
return the package's own errors. Each has a fuzz target.

Signing contexts, one per message type, never sharing a prefix. Every signature covers `context + "\n" + message`:

| Context | Signed by | Message |
| --- | --- | --- |
| `popcan-ingest-v2` | ID key | HTTP requests to edges (batches, state, delete, export): `METHOD\ntarget\nsentAt\nhex(sha256(wire body))` |
| `popcan-merge-v1` | both ID keys | the merge request, same message as above, in `Popcan-Signature-From` and `-Into` |
| `popcan-pay-v1` | ID key | the pay token's JSON |
| `popcan-root-v1` | root key | canonical JSON of a certificate of a bundle or core key |
| `popcan-bundle-v1` | bundle key | `kind + "\n" + canonical JSON` of a bundle or per-ID state |
| `cannery-core-v1` | core transport key | core → edge and core → pay calls, same message as ingest, in `Cannery-Signature` |
| `popcan-join-accept-v1` | main server endpoint key | canonical JSON of a join accept without `sig`, then both endpoint keys and the SAS |
| `popcan-relay-ticket-v1` | an edge's ticket key | the 57-byte ticket body (`relay`) |
| `popcan-relay-issuer-v1` | core key | the 57-byte certificate of an edge's ticket key |
| `popcan-relay-ticket-request-v1` | the endpoint key | the 41-byte ticket request body |
| `popcan-dns-v1` | DNS key | `kind + "\n" + canonical JSON without sig`, kind `claim` or `records` |
| `popcan-dns-probe-v1` | DNS key | the 147-byte probe message: name, nonce, edge ID, family, address, port |

Headers: `Popcan-Id`, `Popcan-Sent-At` (RFC 3339, whole seconds), `Popcan-Signature: ed25519=<base64url>`. Edges check
the ±10 minute window once; the core re-verifies stored raw requests without a clock (`sign.VerifyStored`).

Wire formats and their versions: ingest batch `v: 2` (`ingest`), merge document `v: 1` (`sign`), bundle and state
`v: 1` and root certificate `v: 1` (`bundle`), pay token `v: 1` (`paytoken`), join messages `v: 1` and sync token version 1 (`join`), tickets, certificates and requests version 1 (`relay`), claims,
updates, probe replies and status `v: 1` (`dns`). Golden files: `ingest/testdata`, `bundle/testdata`,
`join/testdata/vectors.json`, `relay/testdata/vectors.json`, `dns/testdata/vectors.json`.
