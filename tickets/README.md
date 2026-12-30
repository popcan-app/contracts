# tickets

Letters from a server to support, and the box with the answers. An edge carries both and reads neither.

1. A server writes a **letter**, seals it to the core's key from the bundle (`help.key`) and signs the request with its Popcan ID.
2. The core answers with one **box** per ID, sealed to the server's key and signed with the bundle key. It lists the letters it
   got, the state of the talks and the last messages of support. A newer box replaces the older one.
3. The server confirms the messages it has stored with a letter of its own, the receipt.

## Requests

| Request | Path (`Path`) | Signed with | Answer |
| --- | --- | --- | --- |
| Letter | `POST /v2/ids/{id}/tickets` | `popcan-ticket-send-v1` | 202, or an error of `ingest`, "Answers" |
| Box | `GET /v2/ids/{id}/tickets` | `popcan-ticket-read-v1` | 200 with the box, 404 without one, or an error as above |

- `{id}` is the signer, in any accepted form. Neither request takes a query. `VerifyLetter` and `VerifyRead` check this, the method,
  the context, the clock and the signature for an edge. `Popcan-Sent-At` must be in the one form `sign.FormatSentAt` writes.
- `SignLetter` and `SignRead` refuse to sign what would be refused: another method or path, a query, the path of another ID, and a body
  that `Check` does not take, such as a letter nobody has sealed (`ErrRequest`, `ErrTooLarge`).
- **202 means that an edge holds the letter.** Only the box says that the core has it.
- The body of a letter is `{"key":…,"sealed":…,"suite":…,"v":1}`, canonical JSON of at most 16 KiB (`MaxRequest`), without unknown fields and
  without `Content-Encoding`. `key` is `KeyID` of the core's key: the first 32 hex digits of its SHA-256. `Check` checks this form,
  also the size of `sealed`; an edge can check no more.

## Sealing

HPKE base mode with the suite of `export` (`Suite`), one call per document. It does not say who wrote: the ID signs every
request, the bundle key signs every box. `info`, the lines joined with `\n`:

    popcan-letter-v1 / <canonical ID> / <key id of the core>
    popcan-box-v1 / <canonical ID> / <revision>

- **A letter copied under another ID does not open,** nor does a box given to another ID or put under another revision (`ErrSealed`).
- **Padding:** spaces after the JSON up to the next 1,024 bytes for a letter and 4,096 for the contents of a box. Anything else after
  the JSON refuses it. An edge learns the size in these steps, who writes and when; the kind, the talk and the text are inside.
- **The server's key comes from the 12 words:** `ServerKey` takes `id.DeriveKey(words, "popcan-ticket-key/v1")` and gives its 32-byte seed to
  `DeriveKeyPair` of the KEM. Every server with the same words opens the same box. Whoever has the words can read each box he recorded.
- **The core's key** is the one in the bundle; `PublicKey` writes it for `help.key`. `Open` takes all keys the core still has. A letter to a
  key that is gone gives `ErrKey`; it never shows up in a box, so its server sends it again under the new one.

## Letters

`Letter`: `v` 1, `id`, `kind`, `at` (when it was written; a repeat keeps `id` and `at`), and the fields of its kind. The writer (`Seal`) refuses a
field of another kind, a reader leaves it out.

| Kind | Fields | Meaning |
| --- | --- | --- |
| `text` | `ticket`, `topic` (`bundle.Topics`), `text`, optional `about` | a text of the person. It opens the talk if the core does not know it, so no letter has to come first |
| `close` | `ticket` | closes the talk |
| `delete` | `ticket` | erases the talk at the core |
| `hello` | `public` | hands over the server's key and asks for a new box |
| `receipt` | `got`, 1 to 200 | these messages of support are stored at the server |

- **An id** (letter, ticket, message of support) is 16 random bytes in lower-case base32, 26 characters (`NewID`, `ValidID`). It counts per Popcan ID,
  never over all of them. `Number` is how a ticket is shown: `P-` and its first 8 characters in capitals. It is no proof of anything.
- **A text** takes at most 8,000 bytes as JSON (`Size`, `MaxText`), has a visible character, no space at its ends and no control or bidi
  characters. `Clean` makes one from what somebody typed; it is `""` when nothing is left. It does not shorten.
- **`about`** is what the person agreed to send along, at most 1,500 bytes: Popcan's `version`, up to 10 `articles` that did not help, up to 20 `checks`
  with `id` and `result` (`ok`, `warn`, `fail`). Every part can be left out. There is no place for free text.
- **Times** in letters and boxes are whole seconds, UTC, cut and not rounded; others are refused. The signed time is cut the same way, so a
  text sent in the second it was written is not later than its signature.

`Open` is for the core, also days later: it checks signature, context, path, ID, form and seal in one call, and returns the ID, the
signed time and the letter. `ErrAhead` means signed more than 10 minutes ahead of `now`. A letter that is too old, or whose `at` is later than the
signed time, is opened; what to do with it is the core's rule.

## What a server does

1. **`hello` first,** and again whenever it wants a box and has none, an expired one or one that does not open. Without it the core has no
   key to seal a box to.
2. **Store a letter, then send it.** A `text`, `close` or `delete` is done when a box lists its `id` in `got`. Until then the server sends it again,
   less and less often: same `id`, same `at`, same content, sealed anew with `Seal` to the key in the present bundle and signed anew. After
   `LetterLifetime` it gives up. A core that was restored may have lost what a box had listed before, so recent letters that a newer box
   no longer lists are sent again too.
3. **Listed with a `why`: refused for good,** never sent again. Writing it anew makes a new letter with a new `id`.
4. **Read the box** with `SignRead` and `OpenBox`, at once when the state says `waiting`. Refuse a revision below the last one. Keep messages by their
   `id`; one that a newer box leaves out is not withdrawn.
5. **Send a `receipt`** with the ids of all messages that are `new`, after storing them, and again until a box no longer says `new`. None for a box
   without `new`. `hello` and receipts are never listed in `got`.

`TestAProgramWrittenFromTheReadmes` in `contractstest/readme_test.go` does this from the bundle to the receipt.

## The box

`Box` is the payload of a `bundle.Envelope` of kind `box`: `v` 1, `id`, `revision` (only grows), `issuedAt`, `expiresAt` (7 days later), `suite`,
`sealed`. The envelope takes at most 512 KiB (`MaxBox`). `VerifyBox` checks all an edge can see; `OpenBox` also the ID and the seal. A reader
must itself refuse a revision below the last one it has seen.

`Contents`, at most 256 KiB:

- **`got`:** up to 200 letters the core got last, newest first. With `why` the letter was refused; without it, it was taken.
- **`threads`:** up to 50 talks: `ticket`, `ours` (support began it), `topic`, `state` (`waits-us`, `waits-you`, `closed`, `deleted`), `closedBy` (`you`, `us`, `time`;
  required for `closed` and `deleted`, else absent), `reopenUntil` (only for `closed`), `said` (how many messages of support the talk has) and `messages`.
- **`messages`:** at most 5 (`Recent`), oldest first, none in a deleted talk: `id`, `at`, `text` (as in a letter), `new` while no receipt named it. A text can be
  understood without the fields around it. When `said` is more than a server holds, it misses older ones.

| `why` | Meaning |
| --- | --- |
| `active`, `day`, `unanswered` | a limit of `help.limits` |
| `mode` | no new tickets at present; the bundle says why |
| `blocked` | this ID may not write at present |
| `closed`, `deleted` | the talk is closed for more than `bundle.ReopenFor`, or deleted |
| `date` | a text or `close` written more than 30 days ago (`LetterLifetime`), or later than it was signed |
| `kind` | the core does not know this kind of letter |

`SealBox` refuses contents over the cap (`ErrTooLarge`) and a server's key nothing can be sealed to (`ErrKey`); somebody can send such a key in a `hello`,
so one bad key must not stop the boxes of others.

## Growing the format

As in `bundle/README.md`, for the letter, the box and its contents: unknown fields are skipped, known ones are checked strictly, a key given twice
refuses the document, and an unknown word that is a slug costs only itself:

| Field | Unknown value | Why |
| --- | --- | --- |
| letter `kind` | `""`; only `v`, `id` and `at` are read | The core can answer with `kind` |
| `topic` | `other` | The text still helps |
| `about.checks[].result` | `""` | The rest is still right |
| `got[].why` | `unknown` (`WhyUnknown`) | The letter was refused; `""` would say it was taken |
| `threads[].state` | `""`; `closedBy` and `reopenUntil` are kept | A talk of a later kind is shown as a plain one with its text |
| `threads[].closedBy` | `""` | Closed all the same |
| `v`, `suite` | the document is refused | They say how to read it |

The request of a letter does not grow: an edge refuses unknown fields and suites.

## Guarantees

- Errors are those of `sign` and `bundle` and the ones in `tickets.go`. A `*FieldError` names a field (matches `ErrInvalid`). None names an ID, a
  talk or a text.
- No clock and no I/O. Randomness comes from `crypto/rand` (`NewID`, the encapsulated keys).
- `testdata/letters.golden.json` holds one signed request of each kind with its letter, and two of a later version. `box.golden.json` and
  `box.future.golden.json` are boxes with their contents beside them. The keys are in `helpers_test.go`.
- Hostile input never panics: `FuzzCheck`, `FuzzOpen` (arbitrary letters under a valid seal and signature), `FuzzOpenRequest`, `FuzzVerifyBox`,
  `FuzzOpenBox` (arbitrary contents under a valid seal and signature), `FuzzClean`.
