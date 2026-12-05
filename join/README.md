# join

The server-to-server join protocol `popcan/join/1`: how a second Popcan server joins the owner's main server. The main
server shows a sync token; the joining server dials the main server with it; both show the same four emoji and a
short fingerprint; the owner compares them and approves on the main server only. A pure library: no I/O, no clock,
randomness injected (MOD-3).

## Transport

An iroh QUIC connection on ALPN `popcan/join/1` (`ALPN`) from the joiner to the main server's endpoint. iroh's TLS
authenticates both endpoint keys (Ed25519, 32 bytes); the caller passes them in. This package never sees a socket.

Each message is a frame: a u32 big-endian length, then that many bytes of canonical JSON (sorted keys, no whitespace,
integers only, `v` and `type` always present). A length of 0 or above 64 KiB (`MaxMessage`) is refused.
`FrameSize(header)` checks a 4-byte header before the caller reads the body; `DecodeFrame` splits a buffer
(`ErrIncomplete` asks for more bytes); `EncodeFrame` writes one.

Decoding is strict: a message must equal its own canonical form byte for byte, so duplicate keys, unsorted keys,
whitespace, needless escapes, floats and trailing data are refused (`ErrMessage`). Keys match exactly (no case
folding); unknown and missing fields are refused; `v` other than `1` is `ErrVersion`; an unknown `type` is `ErrType`;
a known type at the wrong step is `ErrOrder`. Binary fields are base64url without padding, strict, of exact length.

## Sync token

    popcan-join:<lowercase base32 (RFC 4648, no padding) of the payload>

The payload, all integers big-endian:

| Bytes | Field |
| --- | --- |
| 1 | version, `1` |
| 32 | main endpoint key |
| 16 | secret (random) |
| 8 | `expires`, unix seconds, 1 to 253402300799 |
| 1 | hint count, 0 to 4 |
| … | hints: `1` + length (1 byte) + relay URL, `2` + IPv4 (4) + port (2), or `3` + IPv6 (16) + port (2) |
| 4 | check: first 4 bytes of SHA-256(`popcan-join-token-v1` ‖ everything before) |

- The whole text is at most 512 characters (`MaxTokenText`), so it fits a QR code; that leaves room for about 240
  bytes of hints.
- The main key is a valid Ed25519 point: the small-order points and non-canonical encodings `id.WeakKey` names are
  refused on encode (`ErrKey`) and parse (`ErrToken`), and both sessions refuse them for either endpoint key (`ErrKey`).
- A relay URL is `https`, printable ASCII, at most 255 bytes, with a host and no user info, query or fragment, a port
  (if any) from 1 to 65535 without leading zeros, a path with no `.`, `..` or empty segments, and equal to its own
  `net/url` serialization. An address has a non-zero port, no zone, and is not unspecified, loopback, multicast,
  `255.255.255.255` or an IPv4-mapped IPv6 address (IPv4 uses kind `2`). The two servers are different machines, so a
  loopback hint could only make the joiner dial its own services.
- `ParseToken` accepts exactly the text `EncodeToken` writes: lowercase only, canonical base32, a matching check, no
  trailing bytes. The check catches typos and truncation; it is not authentication.
- Hints are routing advice only. The joiner must check that the endpoint it reached is the token's main key
  (`NewJoinerSession` refuses another authenticated key with `ErrPeer`), so a forged hint leads nowhere useful.
- `NewToken(mainKey, rand, now, ttl, hints)` draws the secret from `rand` and sets `expires = now + ttl`, with `ttl`
  whole seconds between 1 minute and 1 hour; 10 minutes is the expected default.
- The token id, used for logs and rate limits, is the first 8 bytes of SHA-256(secret), printed as hex. `Token`,
  `MainSession` and `JoinerSession` implement `fmt.Formatter`, `String`, `GoString` and `slog.LogValuer` on the value,
  so every `fmt` verb and `slog` print only that id, for a value or a pointer; the secret is never in an error message.
  `json.Marshal` and `MarshalText` of a `Token` fail with `ErrSecret`: only `EncodeToken` writes one.

## Handshake

`M` is the main endpoint key, `J` the joiner's, `s` the secret, `‖` concatenation (every part has a fixed length).

1. Joiner → main, `hello`: `token` (token id), `commit` = SHA-256(`popcan-join-commit-v1` ‖ nJ), `proof` =
   HMAC-SHA256(s, `popcan-join-proof-v1` ‖ M ‖ J ‖ commit), `name` (the joiner's display name). nJ is 32 random bytes.
2. Main → joiner, `challenge`: `nonce` = nM, 32 random bytes, sent only after the token id is live for this main key
   and the proof checks.
3. Joiner → main, `reveal`: `nonce` = nJ; the main server checks it against `commit`.
4. Both compute SAS = HKDF-SHA256(ikm = s, salt = `popcan-join-sas-v1`, info = M ‖ J ‖ nM ‖ nJ), 8 bytes. The first 24
   bits, most significant first, are four 6-bit indices into `EmojiTable()`; the last 40 bits are the fingerprint,
   8 Crockford base32 characters as `ABCD-EFGH`, for people who cannot compare emoji.
5. The owner compares both screens and decides on the main server. Main → joiner, either `accept` with `epoch`
   (roster epoch, 1 to 2^53−1), `name` (the main server's display name) and `sig`, or `reject` with `reason`, one of
   `declined`, `expired`, `invalid`, `busy`, `timeout`.

`sig` is Ed25519 by the main endpoint key over `popcan-join-accept-v1\n` ‖ canonical JSON of the accept without `sig`
‖ M ‖ J ‖ SAS. The context is registered in `sign` (`sign.ContextJoinAccept`). The joiner verifies it with the token's
main key, which must be the authenticated peer, and the SAS it computed itself.

Messages, exactly:

    {"commit":"…","name":"…","proof":"…","token":"…","type":"hello","v":1}
    {"nonce":"…","type":"challenge","v":1}
    {"nonce":"…","type":"reveal","v":1}
    {"epoch":7,"name":"…","sig":"…","type":"accept","v":1}
    {"reason":"declined","type":"reject","v":1}

Display names are 1 to 64 bytes of UTF-8 (`CheckName`) with:

- no control characters (C0, DEL, C1), no U+2028 or U+2029, and no leading or trailing space;
- no format characters (category Cf: bidi controls, U+200B, U+2060, U+00AD, U+180E, U+FEFF and the rest), except
  U+200D (ZWJ) between two other characters, and tag characters U+E0020–U+E007F only as a flag sequence after U+1F3F4
  that ends with U+E007F;
- no blank letters (U+115F, U+1160, U+3164, U+FFA0, U+2800) and no combining mark first;
- at least one letter, number or symbol, so a name is never invisible.

Names are display text only and are not covered by the proof; iroh's TLS protects them in transit. Anyone holding the
token can pick any name, including the real joiner's, so the owner compares the emoji, not the name.

## Sessions

`MainSession` and `JoinerSession` take each received message and return the next one, so a step cannot be skipped:

- Main: `NewMainSession(registry, signer, joinerKey, rand)`, then `Hello(raw, now)` → challenge, `Reveal(raw, now)` →
  SAS (show it with `JoinerName()`), then `Accept(epoch, mainName, now)` → accept, or `Reject(reason)` → reject.
  The signer is a `crypto.Signer` holding the main endpoint key (an `ed25519.PrivateKey` works). `Close()` ends the
  session; call it when the connection drops or times out (it is safe to call after any other end).
- Joiner: `NewJoinerSession(token, authenticatedMainKey, joinerKey, name, rand, now)` → hello, `Challenge(raw)` →
  reveal (then `SAS()` is ready to show), `Result(raw)` → `Accepted{Epoch, MainName}`. A reject at either step returns
  a `*RejectError` that matches `ErrRejected`.
- A message out of order, repeated or after the end is `ErrOrder`, as is any call on a zero `MainSession` or
  `JoinerSession`. Any error on a received message ends the session; every later call is `ErrOrder`. Owner input
  refused by `Accept` or `Reject` (`ErrEpoch`, `ErrName`, `ErrReason`) does not end it.
- After a `Hello` error the session has ended and `Reject` returns `ErrOrder`; the caller answers with
  `EncodeReject(reason)` and closes the stream. Errors before the proof checks (`ErrUnknownToken`, `ErrProof` and
  malformed messages) must all map to `invalid`, so a peer without the secret cannot tell a live token id from a dead
  one. Errors after it (`ErrExpired`, `ErrUsed`, `ErrAttempts`, `ErrBusy`) reach only a peer that holds the secret and
  may map to `expired`, `invalid` or `busy`.
- Expiry is checked by the main server against its own copy of the token at `Hello`, `Reveal` and `Accept`, so a
  joiner cannot extend a token by editing it. The joiner refuses an expired token at the start.
- A session is not safe for concurrent use; use one per connection.

`Registry` holds the live tokens of one main server in memory, safe for concurrent use:

- `NewRegistry(Config{MaxAttempts, MaxTokens})`; zero means 5 attempts per token and 4 live tokens. `Add` refuses an
  expired token, any token id it still holds (live, used or revoked) with `ErrToken`, a token whose text would exceed
  512 characters, and `ErrFull` beyond the cap; expired tokens are pruned. `Revoke` ends a token: it stays held, so
  it cannot be added again, until it expires; sessions on it fail with `ErrUnknownToken`.
- A `hello` counts as an attempt only after its proof checks, so knowing a token id (it is in logs) is not enough to
  lock the token out; past the cap the token answers `ErrAttempts`. Forging a proof means guessing a 128-bit secret,
  so failed proofs are not capped.
- One token has at most one handshake in flight. From a checked proof until `Accept`, `Reject`, `Close` or an error
  on that session, every other `hello` with a valid proof gets `ErrBusy`. Two servers holding one token means it
  leaked: the UI should tell the owner and suggest revoking it.
- `Accept` marks the token used, after every check and the signature; every later `hello` gets `ErrUsed`. A reject
  leaves the token usable.
- Tokens do not survive a restart of the process that holds the registry; the owner shows a new one.

## Security notes

- Neither side can choose the SAS: the joiner commits to nJ before it sees nM, and the main server picks nM after the
  commitment. An attacker who learned the token and joins with its own key gets a different SAS, since the SAS covers
  both keys, and gets one 24-bit guess per attempt (40 bits more if the owner checks the fingerprint).
- The proof binds the token to both authenticated keys, so a hello replayed on another connection, or for another
  joiner key, fails (`ErrProof`).
- Only the owner's approval on the main server admits a joiner; the joiner never decides anything.
- Someone who stole the token cannot run several handshakes at once to flood the owner with approvals: a second one
  is `ErrBusy` until the first ends, and each one spends an attempt.
- Endpoint keys anyone could forge signatures for (small-order or non-canonical) are refused, so such a key never
  reaches the roster.

## Emoji table

`EmojiTable()` holds 64 entries, so one emoji encodes 6 bits. Selection: take the first 3 bytes of the 8-byte SAS as a
24-bit big-endian number `v`; the four emoji are `table[v >> 18 & 63]`, `table[v >> 12 & 63]`, `table[v >> 6 & 63]`
and `table[v & 63]`, shown left to right in that order. The fingerprint is bytes 3 to 7 as a 40-bit big-endian
number, read 5 bits at a time from the most significant end into the Crockford alphabet
`0123456789ABCDEFGHJKMNPQRSTVWXYZ`, with a `-` after the fourth character. Every entry is one code point with no
variation selector; the names are the English labels apps show beside each emoji for screen readers and for owners
who compare by name. `testdata/vectors.json` pins this table; changing it is a protocol version bump.

| Index | Code point | Emoji | Name |
| --- | --- | --- | --- |
| 0 | U+1F436 | 🐶 | dog |
| 1 | U+1F431 | 🐱 | cat |
| 2 | U+1F981 | 🦁 | lion |
| 3 | U+1F434 | 🐴 | horse |
| 4 | U+1F984 | 🦄 | unicorn |
| 5 | U+1F437 | 🐷 | pig |
| 6 | U+1F418 | 🐘 | elephant |
| 7 | U+1F430 | 🐰 | rabbit |
| 8 | U+1F43C | 🐼 | panda |
| 9 | U+1F414 | 🐔 | chicken |
| 10 | U+1F427 | 🐧 | penguin |
| 11 | U+1F422 | 🐢 | turtle |
| 12 | U+1F41F | 🐟 | fish |
| 13 | U+1F419 | 🐙 | octopus |
| 14 | U+1F98B | 🦋 | butterfly |
| 15 | U+1F41D | 🐝 | bee |
| 16 | U+1F337 | 🌷 | tulip |
| 17 | U+1F333 | 🌳 | tree |
| 18 | U+1F335 | 🌵 | cactus |
| 19 | U+1F344 | 🍄 | mushroom |
| 20 | U+1F340 | 🍀 | clover |
| 21 | U+1F30F | 🌏 | globe |
| 22 | U+1F319 | 🌙 | moon |
| 23 | U+2B50 | ⭐ | star |
| 24 | U+1F308 | 🌈 | rainbow |
| 25 | U+1F525 | 🔥 | fire |
| 26 | U+1F30A | 🌊 | wave |
| 27 | U+1F302 | 🌂 | umbrella |
| 28 | U+1F34E | 🍎 | apple |
| 29 | U+1F34C | 🍌 | banana |
| 30 | U+1F347 | 🍇 | grapes |
| 31 | U+1F353 | 🍓 | strawberry |
| 32 | U+1F349 | 🍉 | watermelon |
| 33 | U+1F955 | 🥕 | carrot |
| 34 | U+1F33D | 🌽 | corn |
| 35 | U+1F355 | 🍕 | pizza |
| 36 | U+1F354 | 🍔 | hamburger |
| 37 | U+1F382 | 🎂 | cake |
| 38 | U+1F369 | 🍩 | doughnut |
| 39 | U+2615 | ☕ | coffee |
| 40 | U+1F388 | 🎈 | balloon |
| 41 | U+1F381 | 🎁 | gift |
| 42 | U+1F3B8 | 🎸 | guitar |
| 43 | U+1F3BA | 🎺 | trumpet |
| 44 | U+1F941 | 🥁 | drum |
| 45 | U+1F514 | 🔔 | bell |
| 46 | U+26BD | ⚽ | soccer ball |
| 47 | U+1F3C0 | 🏀 | basketball |
| 48 | U+1F3B2 | 🎲 | dice |
| 49 | U+1F697 | 🚗 | car |
| 50 | U+1F6B2 | 🚲 | bicycle |
| 51 | U+1F680 | 🚀 | rocket |
| 52 | U+26F5 | ⛵ | sailboat |
| 53 | U+1F682 | 🚂 | train |
| 54 | U+1F3E0 | 🏠 | house |
| 55 | U+1F511 | 🔑 | key |
| 56 | U+1F528 | 🔨 | hammer |
| 57 | U+1F4CE | 📎 | paperclip |
| 58 | U+1F4DA | 📚 | books |
| 59 | U+1F4A1 | 💡 | light bulb |
| 60 | U+23F0 | ⏰ | alarm clock |
| 61 | U+1F3A9 | 🎩 | top hat |
| 62 | U+1F453 | 👓 | glasses |
| 63 | U+1F9E6 | 🧦 | socks |

## Test vectors

`testdata/vectors.json` has three parts, all generated by `go test ./join -update` and checked byte for byte:

- `emojiTable`: the table above.
- `vectors`: for fixed seeds, secret and nonces, every input and output of one full handshake: token text and id,
  commit, proof, SAS, emoji indices and names, fingerprint, the exact accept-signature preimage
  (`acceptPreimage`, hex of `popcan-join-accept-v1\n` ‖ canonical accept without `sig` ‖ M ‖ J ‖ SAS), the
  signature, the four handshake messages, one `reject` message with its `rejectReason`, and `helloFrame`, the hex
  bytes of `EncodeFrame(hello)` (length prefix included).
- `badTokens`: texts `ParseToken` must refuse, each with the error it must return (`ErrToken` for all of them): a bad
  check, upper case (body or prefix), trailing bytes inside the checked payload and trailing text, padding,
  truncation, another version, small-order, zero and non-canonical main keys, expiry 0 and beyond year 9999, five
  hints, a count above the hints present, hint kinds 0 and 4, loopback, unspecified, broadcast, multicast, port 0 and
  IPv4-mapped hints, `http`, query and dot-segment relay URLs, a relay length beyond the data, text over 512
  characters, an empty body and a wrong prefix. Every malformed payload except the check case carries a correct
  check, so each case fails for exactly its own reason.

## Guarantees

- One error set; messages carry no names, keys, tokens or secrets.
- Equal input gives equal output; `testdata/vectors.json` pins the emoji table, the handshake vectors and the bad
  tokens (above). The five BMP emoji in the table have Emoji_Presentation, so none needs U+FE0F. Both encoder and decoder are
  checked against it; `go test ./join -update` rewrites it.
- Hostile input never panics: `FuzzParseToken`, `FuzzEncodeToken`, `FuzzDecodeFrame`, `FuzzDecodeMessage`,
  `FuzzCheckName`, `FuzzMainSession`, `FuzzMainReveal`, `FuzzJoinerSession`. Attack
  tests are in `attack_test.go`.
