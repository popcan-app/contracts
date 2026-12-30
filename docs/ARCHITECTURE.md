# Architecture

`id` → `sign` → (`bundle`, `paytoken`, `sign/signtest`) → `contractstest`. `ingest` uses `id` (to check the `into`
of a merged answer) and `sign` (for the erasure), and `contractstest` uses it. `bundle` also uses `id` to compare IDs and `ingest`
for the form of a model's name.
`tickets` uses `bundle`, `id` and `sign`, and `contractstest` uses it.
`publicapi` uses `bundle`, and `contractstest` uses it.
`calls`, `phone` and `speech` import no other public package here. `internal/jsonschema` is for tests only; `internal/reader`
decodes what an edge serves for `bundle` and `publicapi`, what a server is about to send for `phone.Check`, and everything for `speech`, and refuses a
document without a required field. `internal/check` holds the checks of single values, `internal/suite` the one HPKE suite.
Nothing imports outside the standard library.

Trust boundaries (SEC-2): every `Decode*`/`Parse*`/`Verify*`/`Open*` function, and `ingest.Inflate`
read bytes from another machine. They cap input size before parsing, reject unknown versions, never panic and return the
package's own errors. Each has a fuzz target. Requests to an edge, certificates and the pay token refuse unknown fields;
readers of what an edge serves (bundle, state, export, box, the public API) and of an opened letter skip them, see `bundle/README.md`, "Growing the format". So does the reader of a phone snapshot, by the table in `phone/README.md`.

Signing contexts, one per message type, never sharing a prefix. Every signature covers `context + "\n" + message`:

| Context | Signed by | Message |
| --- | --- | --- |
| `popcan-ingest-v2` | ID key | HTTP requests to edges (batches, state, delete, export): `METHOD\ntarget\nsentAt\nhex(sha256(wire body))` |
| `popcan-merge-v1` | both ID keys | the merge request, same message as above, in `Popcan-Signature-From` and `-Into` |
| `popcan-export-read-v1` | ID key | the export read, same message as above |
| `popcan-statistics-delete-v1` | ID key | erasing the statistics of an ID, same message as above |
| `popcan-ticket-send-v1`, `popcan-ticket-read-v1` | ID key | a letter to support, reading the box with the answers; same message as above |
| `popcan-pay-v1` | ID key | the pay token's JSON |
| `popcan-root-v1` | root key | canonical JSON of a certificate of a bundle or core key |
| `popcan-bundle-v1` | bundle key | `kind + "\n" + canonical JSON` of a bundle, per-ID state, export or box |
| `portal-core-v1` | core transport key | core → edge and core → pay calls, same message as ingest, in `Portal-Signature` |

Headers: `Popcan-Id`, `Popcan-Sent-At` (RFC 3339, whole seconds), `Popcan-Signature: ed25519=<base64url>`. Edges check
the ±10 minute window once; the core re-verifies stored raw requests without a clock (`sign.VerifyStored`).

Wire formats and their versions: ingest batch `v: 2` (`ingest`), merge document `v: 1` (`sign`), bundle and state
`v: 1` and root certificate `v: 1` (`bundle`), pay token `v: 1` (`paytoken`), export
document `v: 1` (`export`), letter, its request and the box `v: 1` (`tickets`). Golden files: `ingest/testdata`, `bundle/testdata`,
`export/testdata`, `tickets/testdata`.
