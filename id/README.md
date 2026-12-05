# id

The Popcan ID: a 12-word BIP39 English phrase → BIP39 seed (PBKDF2-SHA512, empty passphrase) → HKDF-SHA256 (salt
`popcan`, info `popcan-id/ed25519/v1`) → Ed25519 seed. The public key in bech32m with the prefix `pop` is the ID
(`pop1…`, 62 characters).

## API

- `Generate(r io.Reader)` reads 16 bytes of entropy from `r` (the caller passes `crypto/rand.Reader`; nil is refused)
  and returns an `*Identity`. `FromMnemonic(phrase)` derives the same identity from its phrase.
- `Identity.ID`, `Mnemonic`, `PublicKey`, and `Sign(context, msg)`, which signs `context + "\n" + msg` (`Framed`).
  Contexts are the constants in `sign`; never sign raw bytes with the ID key.
- `EncodeID(pub)`, `DecodeID(id)`, `Canonical(id)`, `Short(id)` (`pop1l0pu…s6cv`, what panels show).
- `DeriveKey(phrase, info)`: the same derivation with another HKDF info string, for keys that must not be linkable to
  the ID (the DNS key, `popcan-dns/ed25519/v1`, in `dns`). An empty info is refused (`ErrDerive`).
- `ParseMnemonic`, `NewMnemonic`, `MnemonicFromEntropy`, `Seed`, and the bech32m codec (`EncodeBech32m`,
  `DecodeBech32m`, `DecodeBech32mBytes`).

## Guarantees

- The phrase, seed and BIP39 wordlist follow BIP39 exactly; tests run the official vectors (TREZOR passphrase) and
  the official bech32m vectors (BIP350).
- Keys derived with different info strings are independent: knowing one public key says nothing about another
  (HKDF-SHA256), tested in `dns` against the ID.
- The same phrase always gives the same key and ID; derivation never changes (a new derivation would be a new info
  string and a new ID).
- `DecodeID` accepts only the `pop` prefix (decision 6), in either case; any other prefix is `ErrInvalidID`.
  `Canonical` rewrites an accepted ID to lower-case `pop1…`. Encoding always writes `pop1…`.
- `DecodeID` and `EncodeID` refuse the eight small-order Ed25519 points (in either sign) and non-canonical
  encodings: anyone can forge signatures under a small-order key, so such an ID could prove nothing (`ErrInvalidID`).
  A key derived from a phrase is never one of them. `WeakKey(pub)` is the same check for other packages.
- An `Identity` formats as its ID only, with every `fmt` verb and as a value or pointer, so logging one never prints
  the phrase or the key (SEC-3).
- `ParseMnemonic` returns the phrase normalized (lower case, single spaces), refuses phrases over 1 KiB and reports an
  unknown word by position only, never by content (SEC-3).
- No package state other than the embedded wordlist and its one-time parse; no I/O, no clock, no global randomness.
- Hostile input never panics: `FuzzParseMnemonic` and `FuzzDecodeID`.
