# Architecture

`id` → `sign` → (`bundle`, `paytoken`, `sign/signtest`) → `contractstest`. `ingest` uses only `id` (to check the `into`
of a merged answer) and `contractstest` uses it. `bundle` also uses `id` to compare IDs and derive cohorts.
`dns` uses `id` (key derivation, framing, weak keys), `sign` (its contexts) and `bundle` (canonical JSON).
`calls` and `phone` import no other package here.
Nothing imports outside the standard library.

Trust boundaries (SEC-2): every `Decode*`/`Parse*`/`Verify*`/`Open*` function, `ingest.Inflate` and
`dns.NormalizeName` read bytes from another machine. They cap input size before parsing, reject unknown versions and
unknown fields, never panic and return the package's own errors. Each has a fuzz target.

Signing contexts, one per message type, never sharing a prefix. Every signature covers `context + "\n" + message`:

| Context | Signed by | Message |
| --- | --- | --- |
| `popcan-ingest-v2` | ID key | HTTP requests to edges (batches, state, delete, export): `METHOD\ntarget\nsentAt\nhex(sha256(wire body))` |
| `popcan-merge-v1` | both ID keys | the merge request, same message as above, in `Popcan-Signature-From` and `-Into` |
| `popcan-pay-v1` | ID key | the pay token's JSON |
| `popcan-root-v1` | root key | canonical JSON of a certificate of a bundle or core key |
| `popcan-bundle-v1` | bundle key | `kind + "\n" + canonical JSON` of a bundle or per-ID state |
| `portal-core-v1` | core transport key | core → edge and core → pay calls, same message as ingest, in `Portal-Signature` |
| `popcan-dns-v1` | DNS key | `kind + "\n" + canonical JSON without sig`, kind `claim` or `records` |
| `popcan-dns-probe-v1` | DNS key | the 147-byte probe message: name, nonce, edge ID, family, address, port |

Headers: `Popcan-Id`, `Popcan-Sent-At` (RFC 3339, whole seconds), `Popcan-Signature: ed25519=<base64url>`. Edges check
the ±10 minute window once; the core re-verifies stored raw requests without a clock (`sign.VerifyStored`).

Wire formats and their versions: ingest batch `v: 2` (`ingest`), merge document `v: 1` (`sign`), bundle and state
`v: 1` and root certificate `v: 1` (`bundle`), pay token `v: 1` (`paytoken`), claims,
updates, probe replies and status `v: 1` (`dns`). Golden files: `ingest/testdata`, `bundle/testdata`,
`dns/testdata/vectors.json`.
