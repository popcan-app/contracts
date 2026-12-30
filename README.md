# contracts

The contracts between Popcan's self-hosted server and the maintainer's portal: identity, signatures, the ingest
batch, the content bundle, per-ID state, the pay token, and the snapshot a phone app draws its home-screen widgets from. Public,
Apache-2.0, standard library only.

| Package | What |
| --- | --- |
| `id` | 12-word BIP39 phrase → HKDF-SHA256 → Ed25519; the public key in bech32m is the ID (`pop1…`) |
| `sign` | Context-bound Ed25519 signatures and signed HTTP requests |
| `ingest` | Batch envelope v2, the closed list of counters and gauges with bounds and rounding, models of a day |
| `bundle` | The signed bundle (catalog, news, providers, support, banner, models with prices, advice), the root certificate chain, per-ID state |
| `paytoken` | The short-lived token an instance signs to prove ownership on the payment site |
| `tickets` | Letters to support and the box with the answers, sealed both ways |
| `phone` | The phone home-screen contract: the widget snapshot a phone app draws, its links and their paths |
| `calls` | Calls on a device: messages, states and rules between the server and the panel or an app, with JSON Schemas and examples |
| `speech` | Speech written down on the server or on a device: messages, what the server leaves to a device, and where a phrase is cut, with JSON Schemas, TypeScript and examples |
| `publicapi` | What anybody may read from the public API: models with their prices, and its OpenAPI document |
| `contractstest` | A fake edge, a fake support desk and fixtures for tests on both sides |

`make check` is the gate. See [AGENTS.md](AGENTS.md) and [docs/](docs/).
