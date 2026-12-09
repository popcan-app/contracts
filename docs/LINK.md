# popcan-link: the iroh helper's command line and control socket, v3

`popcan-link` is the iroh endpoint the Popcan server runs beside itself; the server drives it over a unix socket. The
Popcan repository owns and ships the binary (inside `ghcr.io/popcan-app/popcan`). This document freezes the part the
portal's relay interop test (`portal/cmd/relay/interop_test.go`) runs against. A change to anything below is a wire
change: it bumps the version in every answer and updates both sides in the same piece of work (MOD-9).

Versions: the helper is built on iroh 1.6.0; the relay server it is used with is iroh-relay 1.6.0. The portal's relay
image pins the same iroh-relay version, and the two move together.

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
- The helper checks the `--relay-token` file once a second. When its contents change it uses the new ticket by
  rebinding its endpoint on the same UDP port as soon as no stream is open, at the latest 24 hours after the change, so
  the server renews tickets (at `renewAt`) by rewriting the file atomically (write, then rename). A missing or malformed
  file is no ticket.
- Without a valid ticket the helper still starts and serves its socket; the relay refuses it, and `STATUS` reports
  `"relay": null`.
- Exit codes: `0` on SIGTERM or SIGINT after closing the endpoint and removing the socket, `2` for bad flags or an
  unreadable key, `1` for any other fatal error. Logs go to stderr and never carry the seed, the ticket or payloads
  (SEC-3).
- The server keeps the key, the ticket and the socket in a directory of mode `0700`. The local channel is authenticated
  by the file modes alone: whoever can open the socket drives the endpoint.
- Port mapping (UPnP, NAT-PMP, PCP) is on, except when `--bind` is a loopback address.

## Control socket

A unix stream socket, mode `0600`. Line based: each request is one line of ASCII ending in `\n`, at most 1 KiB, words
separated by exactly one space; each answer is one line of canonical JSON (sorted keys, no whitespace) ending in `\n`.
After `STATUS` and `ALLOW` a client may send the next request on the same connection and gets the answers in order;
`ACCEPT` and `DIAL` turn the connection into one stream. At most 128 connections are open at once; one more is closed
without an answer. A connection that sends no request for 5 minutes is closed.

A refusal is `{"error":"<code>"}`, after which the connection is closed:

| Code      | Meaning                                                                                   |
| --------- | ----------------------------------------------------------------------------------------- |
| `unknown` | Unknown or over-long request, or bytes outside printable ASCII                            |
| `args`    | A known request with malformed arguments                                                  |
| `alpn`    | An ALPN outside the closed set, or `ACCEPT` on one that is not allowed (or no longer)     |
| `busy`    | A cap is reached: 64 dialed streams, 32 waiting `ACCEPT`s or 16 relays besides the home relay |
| `dial`    | The peer was not reached in 30 seconds, refused the ALPN, or did not prove the dialed key |
| `closed`  | The endpoint is rebinding; try again                                                      |

The ALPNs are a closed set: `popcan/join/1` and `popcan/mesh/1`.

### `STATUS`

    {"addrs":["192.0.2.1:7000"],"id":"<64 lower-case hex endpoint ID>","relay":"<home relay URL>"|null,"v":3}

- `addrs` are the endpoint's direct UDP addresses, sorted, at most 8; they are hints for `DIAL`.
- `id` is the endpoint ID derived from `--key` (`relay.EndpointID`'s text form).
- `relay` is the home relay URL while the helper holds an accepted connection to it, else `null`. The `--relay` URL is
  reported exactly as it was given.
- `v` is this document's version, `3`.

### `ALLOW [<alpn>[=<endpoint-id>[,<endpoint-id>...]]...]`

    {"alpns":["popcan/join/1","popcan/mesh/1=<64 lower-case hex endpoint ID>"],"v":3}

Replaces the set of ALPNs the endpoint accepts; `ALLOW` alone accepts nothing, which is how the helper starts. An ALPN
followed by `=` and 1 to 8 endpoint IDs is restricted: a connection on it from any other key is closed right after the
handshake and never holds a connection slot (below). Repeated items count once; the same ALPN twice with different IDs
is `args`. The answer lists each item with its IDs sorted and deduplicated, items sorted by ALPN. Waiting `ACCEPT`s of
an ALPN that left the set get `alpn`; open streams stay, but the next stream a connection opens is refused and the
connection closed once its remote is no longer allowed.

### `ACCEPT <alpn>`

Waits for one incoming stream and then answers with the stream header:

    {"alpn":"popcan/join/1","remote":"<64 lower-case hex endpoint ID>","v":3}

`remote` is the key the peer proved in the QUIC handshake. The client sends nothing before the header; bytes or a close
before it withdraw the request. An incoming stream with no waiting `ACCEPT` is held for 10 seconds and then reset.

Incoming caps: at most 64 handshakes at once, each finished within 10 seconds. A finished connection is then held only
if its ALPN is allowed and admits its key, the remote holds fewer than 4 connections, and, on an ALPN open to anyone,
fewer than 64 such connections are held; connections of a restricted ALPN's listed keys do not count against those 64.
A held connection carries at most 8 streams at once and is closed after 30 seconds without one. At most 64 incoming
streams are open at once, apart from the 64 dialed ones, so incoming traffic never makes a `DIAL` answer `busy`.

### `DIAL <endpoint-id> <alpn> [<relay-url>] [<ip:port>...]`

Connects to the endpoint, opens one bidirectional stream and answers with the same header, whose `remote` is the dialed
ID. At most one relay URL (the `--relay` rules apply) and 8 distinct address hints with a non-zero port. Each `DIAL` is
its own QUIC connection. The peer sees the stream only when the first byte is sent, so the dialing side speaks first.

The helper presents the relay ticket to every relay it is told to use. The server therefore passes only relays from the
signed bundle, never a relay URL taken from a sync token or a peer.

### Stream bytes

After the header's `\n` both directions carry raw bytes. Shutting down the write side of the unix connection finishes
that direction of the stream; closing it ends both, after what was written is delivered (at most 30 seconds). A clean
end, a reset and a lost connection all read as end of file, so protocols on top carry their own framing and completion.
