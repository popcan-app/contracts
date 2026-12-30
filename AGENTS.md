# Agent guide

Read [docs/RULES.md](docs/RULES.md) first: the rules of every popcan-app repository, synced from formula. Then [docs/PLAN.md](docs/PLAN.md) and [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md). [docs/DECISIONS.md](docs/DECISIONS.md) records what was decided and why; [docs/QUESTIONS.md](docs/QUESTIONS.md) lists what the maintainer still has to decide, each with a recommended answer.

contracts holds the contracts Popcan's self-hosted server and the maintainer's portal (`portal`) share: the Popcan ID (BIP39 phrase, Ed25519 key, bech32m `pop1…`), context-bound signatures, the ingest batch envelope and its closed counter registry, the signed content bundle and per-ID state, the pay token an instance signs for the payment site, the sealed data export of an ID, sealed letters to support and their answers, the messages for calls and for speech on a device, and the widget snapshot a phone app reads from a Popcan server. It is public (Apache-2.0) because the product is public; it holds only types, signatures, pure validation and conformance helpers: no services, no network, no storage, no clock (MOD-1, MOD-3).

Status: see [docs/PLAN.md](docs/PLAN.md). Run `make check` before considering a change done.

## Layout

- `id`: phrase, key derivation, bech32m IDs
- `sign`: signing contexts and request signatures; `sign/signtest`: the conformance suite for `sign.Signer`
- `ingest`: batch envelope v2, labels of the server, the closed list of counters and gauges with bounds and rounding, models of a day
- `bundle`: the signed content bundle with models, prices and advice, the root certificate chain, per-ID state
- `paytoken`: the ownership token for the payment site
- `export`: the export request body, the sealed export document (HPKE to a per-request recipient key) and the signed export read
- `tickets`: letters to support, sealed to the core and signed by the ID, and the sealed box with the answers
- `phone`: the widget snapshot a phone app draws on its home screen, its links and the paths they open
- `calls`: the messages, states and rules between the server and a device that takes calls
- `speech`: the messages of the listening connection, the offer to a device that writes speech down itself, and made sounds with the
  phrases in them; `speech/speech.ts` is made from the schemas with `go test ./speech -update`
- `publicapi`: the open answers of the public API and `openapi.json`
- `internal/jsonschema`: the small schema checker the tests of `calls`, `speech` and `publicapi` share
- `internal/check`: the checks of single values that `bundle` and `tickets` share; `internal/suite`: the one HPKE suite
- `internal/reader`: decoding that skips unknown fields and refuses a missing required one
- `contractstest`: an in-process fake edge, a fake support desk and fixtures both sides use in tests
- `testdata/` beside each package: golden files and fuzz seeds

Go module `github.com/popcan-app/contracts`. No binaries.

## Commands

- `make check`: the gate (golangci-lint, vet, race tests, linux/amd64 and arm64 vet, build, `formula check`)
- `make fuzz`: every fuzz target, 60 s each; the CI fuzzes every target nightly in three shards (`scripts/fuzz-shard.sh`)

## Rules for this repository

- No dependency outside the Go standard library without a decision in `docs/DECISIONS.md`.
- Every decoder of bytes that come from another machine has a fuzz target (TEST-7) and never panics (SEC-10).
- Every signed output has a golden file (TEST-11); a change to a wire format is a version bump and a change to both consumers in the same piece of work (MOD-9). Bundle, state, export, letters and boxes grow without a bump by the rules in `bundle/README.md`, "Growing the format"; a new closed list there needs its answer to an unknown value in the table there or in `tickets/README.md` and in the future documents of the tests. A phone snapshot grows by the table in `phone/README.md`; a new field there needs its row.
- Every signature names its context string; two contexts never share a prefix (SEC-7).
