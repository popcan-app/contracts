# contracts

The contracts between Popcan's self-hosted server and the maintainer's portal: identity, signatures, the ingest
batch, the content bundle, per-ID state, the pay token, the join protocol between servers, relay tickets and the
dynamic DNS contract for `cans.page`, and the snapshot a phone app draws its home-screen widgets from. Public,
Apache-2.0, standard library only.

| Package | What |
| --- | --- |
| `id` | 12-word BIP39 phrase → HKDF-SHA256 → Ed25519; the public key in bech32m is the ID (`pop1…`) |
| `sign` | Context-bound Ed25519 signatures and signed HTTP requests |
| `ingest` | Batch envelope v2, the closed counter and gauge registry, plausibility bounds |
| `bundle` | The signed bundle (catalog, news, providers, support, flags, banner, edges, relay map), the root certificate chain, per-ID state |
| `paytoken` | The short-lived token an instance signs to prove ownership on the payment site |
| `join` | The server-to-server join protocol `popcan/join/1`: sync token, commit-reveal handshake, emoji SAS, signed accept |
| `relay` | Relay tickets, edge ticket-key certificates and ticket requests (binary, signed), the `POST /v2/relay/tickets` bodies |
| `dns` | Dynamic DNS under `cans.page`: DNS key from the phrase, names, claims, record updates, public-unicast table, probes, address state |
| `phone` | The phone home-screen contract: the widget snapshot a phone app draws, its links and their paths |
| `contractstest` | A fake edge and fixtures for tests on both sides |

`make check` is the gate. See [AGENTS.md](AGENTS.md) and [docs/](docs/).
