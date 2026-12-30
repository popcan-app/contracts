# suite

The one HPKE suite (RFC 9180, base mode) of this repository: `MLKEM768X25519`, `HKDF-SHA256`, `ChaCha20Poly1305`, called
`mlkem768x25519-hkdfsha256-chacha20poly1305` in every document. `export`, `tickets` and the ticket key of `bundle` use it.

- `Seal` and `Open` are one call per document: a fresh encapsulated key each time, so nobody handles a nonce. The result is the
  encapsulated key and the ciphertext, `Overhead` (1,136) bytes longer than the plaintext.
- Base mode does not prove who sealed. The caller signs the document, and binds it to its purpose and owner through `info`.
- Another suite gets another name; a name never changes its meaning.
