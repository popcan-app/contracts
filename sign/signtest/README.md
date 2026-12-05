# signtest

The conformance suite for `sign.Signer`. Any signer (the `id.Identity` a phrase derives, or a future key holder that
never exposes its key) passes `signtest.Run(t, newSigner)` in its tests.

## What a signer must do

- `ID()` returns its key as a canonical `pop1…` ID.
- `Sign(context, msg)` returns an Ed25519 signature over `context + "\n" + msg` that `sign.VerifyID` accepts under
  that context and under no other one, for empty, short and 64 KiB messages, and never for another message.
- It is safe for concurrent use.

## Guarantees

- The suite uses no clock, network or randomness; failures name contexts, never keys or messages.
