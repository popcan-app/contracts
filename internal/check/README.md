# check

The checks of single values that `bundle` and `tickets` share, so that a text one of them takes is not refused by the other.

- `Slug`: lower-case letters, digits, and `.`, `_`, `-` after the first character, 1 to 64.
- `Text`: valid UTF-8 of at most so many characters, without control and bidi characters, U+2028 and U+2029; `\n` only where several
  lines are allowed. `Shown`: also starts and ends with a visible character, or is empty. `Blank` and `BidiControl` are the
  character classes behind them.
- `Printable`: ASCII without spaces. `HTTPS`: an `https` address without user and fragment, at most 512 bytes.
- `Time`: whole seconds, UTC, the years 2000 to 9999. `Date`: a day as `2026-12-30`.
- `Settle` handles a word of a closed list as "Growing the format" in `bundle/README.md` says: a known one stays, an unknown slug
  becomes the neutral value, anything else is malformed (`false`).

Pure functions without errors of their own: the caller names the field.
