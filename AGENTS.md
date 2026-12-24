# Agent guide

Read [docs/RULES.md](docs/RULES.md) first: the rules of every popcan-app repository, synced from formula. Then [docs/PLAN.md](docs/PLAN.md) and [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md). [docs/DECISIONS.md](docs/DECISIONS.md) records what was decided and why; [docs/QUESTIONS.md](docs/QUESTIONS.md) lists what the maintainer still has to decide, each with a recommended answer. [docs/LINK.md](docs/LINK.md) is the command line and control socket of the `popcan-link` iroh helper.

contracts holds the contracts Popcan's self-hosted server and the maintainer's portal (`portal`) share: the Popcan ID (BIP39 phrase, Ed25519 key, bech32m `pop1…`), context-bound signatures, the ingest batch envelope and its closed counter registry, the signed content bundle and per-ID state, the pay token an instance signs for the payment site, the join protocol between Popcan servers (`popcan/join/1`), the sealed data export of an ID, relay tickets for the hosted iroh relay fleet, the dynamic DNS contract for instance names under `cans.page`, and the widget snapshot a phone app reads from a Popcan server. It is public (Apache-2.0) because the product is public; it holds only types, signatures, pure validation and conformance helpers: no services, no network, no storage, no clock (MOD-1, MOD-3).

Status: see [docs/PLAN.md](docs/PLAN.md). Run `make check` before considering a change done.

## Layout

- `id`: phrase, key derivation, bech32m IDs
- `sign`: signing contexts and request signatures; `sign/signtest`: the conformance suite for `sign.Signer`
- `ingest`: batch envelope v2, counter and gauge registry, plausibility bounds
- `bundle`: the signed content bundle, the root certificate chain, per-ID state
- `paytoken`: the ownership token for the payment site
- `join`: the server-to-server join protocol: sync token, commit-reveal handshake, emoji SAS, signed accept
- `relay`: relay tickets, issuer certificates, ticket requests and the edge's ticket API bodies
- `dns`: the DNS key, names, claims, record updates, the public-unicast range table (`dns/ranges.txt`), probes and address state
- `export`: the export request body, the sealed export document (HPKE to a per-request recipient key) and the signed export read
- `phone`: the widget snapshot a phone app draws on its home screen, its links and the paths they open
- `contractstest`: an in-process fake edge and fixtures both sides use in tests
- `testdata/` beside each package: golden files and fuzz seeds

Go module `github.com/popcan-app/contracts`. No binaries.

## Commands

- `make check`: the gate (golangci-lint, vet, race tests, linux/amd64 and arm64 vet, build, `formula check`)
- `make fuzz`: every fuzz target, 60 s each; the CI fuzzes every target nightly in three shards (`scripts/fuzz-shard.sh`)

## Rules for this repository

- No dependency outside the Go standard library without a decision in `docs/DECISIONS.md`.
- Every decoder of bytes that come from another machine has a fuzz target (TEST-7) and never panics (SEC-10).
- Every signed output has a golden file (TEST-11); a change to a wire format is a version bump and a change to both consumers in the same piece of work (MOD-9).
- Every signature names its context string; two contexts never share a prefix (SEC-7).
