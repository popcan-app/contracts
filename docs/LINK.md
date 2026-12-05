# popcan-link: the iroh helper's command line and control socket, v1

`popcan-link` is the iroh endpoint the Popcan server runs beside itself; the server drives it over a unix socket. The
Popcan repository owns and ships the binary (inside `ghcr.io/popcan-app/popcan`). This document freezes the part the
portal's relay interop test (`cannery/cmd/relay/interop_test.go`) runs against. A change to anything below is a wire
change: it bumps the version in `STATUS` and updates both sides in the same piece of work (MOD-9).

## Command line

    popcan-link --key <file> --socket <path> --bind <addr:port> --relay <url> [--relay-token <file>]

| Flag            | Required | Meaning                                                                                                                                                                    |
| --------------- | -------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--key`         | yes      | File holding the endpoint's Ed25519 seed: 64 lower-case hex characters and one `\n`. Mode `0600` or stricter; anything else (other length, case, trailing bytes) is refused |
| `--socket`      | yes      | Path of the control socket to create (section below). An existing socket file is replaced; a non-socket file at the path is an error                                     |
| `--bind`        | yes      | UDP address for QUIC, `host:port`; port `0` picks one                                                                                                                      |
| `--relay`       | yes      | The home relay URL from the bundle's relay map. `https` in production; `http` only for a loopback host (tests)                                                            |
| `--relay-token` | no       | File holding a relay ticket (`contracts/relay`): the ticket text and one `\n`. Sent as `Authorization: Bearer <ticket>` on the relay connection                           |

- `--help` prints usage that names every flag above, including `--relay-token`, and exits 0.
- The helper re-reads the `--relay-token` file when its contents change and uses the new ticket on the next relay
  (re)connection, so the server renews tickets (at `renewAt`) by rewriting the file atomically (write, then rename).
- Without a valid ticket the helper still starts and serves its socket; the relay refuses it, and `STATUS` reports
  `"relay": null`.
- Exit codes: `0` on SIGTERM or SIGINT after closing the endpoint and removing the socket, `2` for bad flags or an
  unreadable key, `1` for any other fatal error. Logs go to stderr and never carry the seed, the ticket or payloads
  (SEC-3).

## Control socket

A unix stream socket, mode `0600`. Line based: each request is one line of ASCII ending in `\n`, at most 1 KiB; each
answer is one line of canonical JSON (sorted keys, no whitespace) ending in `\n`. One request per connection is
enough; a client may send several in a row and gets the answers in order. An unknown or over-long request gets
`{"error":"unknown"}` and the connection is closed.

### `STATUS`

    {"id":"<64 lower-case hex endpoint ID>","relay":"<home relay URL>"|null,"v":1}

- `id` is the endpoint ID derived from `--key` (`relay.EndpointID`'s text form).
- `relay` is the home relay URL while the helper holds an accepted connection to it, else `null`.
- `v` is this document's version, `1`.

## Not frozen yet

Opening and accepting connections for `popcan/join/1` and the mesh ALPNs over the socket is the Popcan server's
design. When it exists it is added here as new requests under the same line protocol, with `v` raised if any answer
above changes.
