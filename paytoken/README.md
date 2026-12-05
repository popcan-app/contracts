# paytoken

The short-lived token an instance signs with its ID key so the payment site can show history, start a checkout or
cancel a subscription for that ID (portal plan 6.4).

## Format

`base64url(json) + "." + base64url(signature)`, no padding, at most 2 KiB. The JSON is
`{"v":1,"aud":…,"id":"pop1…","scope":[…],"iat":…,"exp":…,"nonce":…}` and the signature covers
`popcan-pay-v1\n` + those exact JSON bytes.

## Guarantees

- `Issue(signer, aud, scope, now, ttl, nonce)` refuses a ttl that is not whole seconds between 1 s and `MaxTTL`
  (10 minutes), an empty or non-hostname audience, unknown or repeated scopes (`history`, `cancel`, `checkout`) and a
  nonce outside 16–64 URL-safe characters. `iat` is `now` truncated to the second. Equal input gives equal tokens.
- `Verify(token, wantAud, now, maxTTL)` decodes strictly (unknown claims, padding, a second dot and trailing data are
  rejected), verifies the signature against the key inside `id` under `popcan-pay-v1` only (so a batch, merge or any
  other signature never verifies as a token), then checks the claims: `aud` equals `wantAud`, scopes known and
  unique, `exp − iat` at most `maxTTL` (capped at 10 minutes), `iat` no more than `Skew` (1 minute) ahead of `now`,
  and `now` before `exp`. It returns the claims with the canonical `pop1…` ID.
- Single use of `nonce` is the verifier's job: the pay backend records each nonce until its token's `exp` and refuses
  a repeat. This package holds no state.
- One error set; messages carry no claim values. No clock, no I/O.
- Hostile input never panics: `FuzzVerify`.
