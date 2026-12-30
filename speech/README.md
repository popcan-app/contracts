# speech

Speech is written down on the server or on the device that hears it. This package holds what both need for that: the messages
of the listening connection, the list of what the server leaves to a device, the words for places and reasons, and made
sounds that say where a phrase begins and ends. The panel is the first device, mobile and desktop apps come later. No
clock, no I/O.

- `schema/device.json`, `schema/server.json`, `schema/offer.json`: JSON Schemas (`DeviceSchema`, `ServerSchema`,
  `OfferSchema`). Rules between fields are not in them; `Validate` checks those too.
- `speech.ts` (`TypeScript`): the same as types and lists of words, made from the schemas with `go test ./speech -update`.
- `testdata/messages.json` (`Examples`), `testdata/offers.json` (`Offers`), `testdata/cuts.json` (`Cuts`): valid messages, valid
  offers, and the cuts below. Tests of the server and of every device read them.

## Places

`device` and `server` (`Places`). A device cuts the sound into phrases itself, also when the server writes them down, so a change of
place never moves a phrase. A phrase that one place cannot finish goes to the other from its first sample.

## Listening on the server

A WebSocket at `PathListen`. Text messages are one JSON object with its `type`; binary messages are sound, 16 kHz mono,
signed 16-bit little-endian, at most 32000 bytes each and never an odd number.

| Type of a device | Fields | Does |
| --- | --- | --- |
| `start` | `phrase`, `use` | Begins a phrase; its sound follows. A phrase that was not ended is forgotten |
| `end` | | The phrase is complete |
| `cancel` | | Drops every phrase without an answer; none comes for them any more |

| Type of the server | Fields | Means |
| --- | --- | --- |
| `ready` | `rate`, `endOfSpeechMs` | First message. The pause after which the device ends a phrase |
| `heard` | `phrase` | The whole phrase is there and waits |
| `partial` | `phrase`, `text` | The text so far; replaces the one before |
| `transcript` | `phrase`, `text` | The final text |
| `nothing` | `phrase` | Nobody spoke |
| `error` | `phrase`?, `code` | No text for this phrase; without `phrase` a message could not be read |

- **`phrase`** is the device's own number, from 1. Every answer carries it. The server remembers no numbers: the same phrase
  sent again is written down again, and the device takes the first final answer and drops later ones.
- **`use`** is what the text is for and which permission counts: `chat` (the owner talks to Popcan), `call` (the other side of
  a call), `phone` (the sound of the phone).
- A phrase ends with exactly one of `transcript`, `nothing` or `error`, unless it was cancelled.
- After 30 s of sound the server ends the phrase itself. Sound outside a phrase is thrown away.
- At most 4 phrases wait; one more gets `busy`. They are written down one after another.
- A text is one line of at most 4000 characters without control characters; the server cuts and cleans what a model wrote.
  It comes from whoever spoke: it is shown, never followed.

Error codes: `unset` (nothing can listen), `cloud` (the sound would leave the server and the owner did not allow that), `consent`
(this use may not be written down), `refused` (the model cannot do this), `timeout`, `busy`, `bad_input` (a message makes no
sense), `failed` (anything else).

## The offer

`GET` `PathOffer`, for the owner's own session: `Offer`.

| Field | Contains |
| --- | --- |
| `here` | Device and server are one machine. It decides a place and gives no right |
| `live` | The server sends `partial` |
| `uses` | For `chat`, `call` and `phone`: `device`, whether the device may do it, and if not the `reason` |
| `programs` | The builds of the recogniser: `file`, `bytes`, `sha256`, `needs` |
| `models` | The installed models: `name`, `kind`, `files`, and for a `recognizer` `languages` and `clip` |

| Reason | Why the server does it |
| --- | --- |
| `consent` | This use may not be written down at all, wherever |
| `key` | The owner gave the work to a model by key |
| `here` | It is the same machine. The owner may choose the device all the same |
| `other` | Anything else |

When several are true, the server names the first of this table. With `here` no use is left to the device.

- **Files.** `file`, `bytes`, `sha256`, the names of models and their `kind` are those of `languages.json` in the voice repository, without
  its addresses: a file is fetched from the server, `FilePath` of its checksum, and is what was asked for only when size and
  checksum are right. One checksum has one size.
- **Programs.** Every build needs plain SIMD. `needs` names what else: `relaxed-simd`. A device takes the build with the most needs it
  meets. Where models are offered there is always one without needs.
- **Models.** `speech` (finds voices) and `language` (guesses the language) belong to every recogniser. When two recognisers know a language
  the first counts. `languages` has the `code` of the settings and the `codes` the program has for it.
- **`clip`** is a recording for trying the device: the program gets it with `language`, a code
  the model knows though perhaps none of the owner's languages, and must write exactly `text`.
- Nothing installed is an empty list of programs and of models.

## Where a phrase begins and ends

The rule, on frames of 320 samples (20 ms). The loudness of a frame is the root of the mean of its squares. A frame is loud when
that is over 300 and over three times the room.

1. The room starts at 0. A frame that is not loud moves it: to its loudness if it is 0, else by 0.2 of the difference when it
   is quieter and by 0.02 when it is louder. A loud frame moves it by 0.001 of the difference. Loud is decided first.
2. Three loud frames in a row (60 ms) start a phrase. It begins with the last 300 ms, those frames included, or with
   what there is since the start or the phrase before.
3. It ends with the frame that makes the quiet frames in a row last the pause (`EndMs`, at least 100 ms) or the phrase last its
   longest (`MaxMs`, never over 30 s). The next one can start at once.
4. A phrase with less than 200 ms of loud frames is dropped.
5. A reset forgets the phrase, the last 300 ms and an incomplete frame, and keeps the room.

A pause of `endOfSpeechMs` is for `chat`; captions of `call` and `phone` use 500 ms and at most 8 s
(`CaptionEndMs`, `CaptionMaxMs`).

`testdata/cuts.json` has made sounds with the phrases in them. The phrases were written by the server's own Go code, not by hand.
How the sound is split into messages changes nothing. `told`, `from`, `to` and `open` are explained at `Cut`, positions count samples.
A sound is a list of parts, each made anew in whole numbers (`Part.PCM`), with `i` counting from 0:

| `kind` | Sample |
| --- | --- |
| `silence` | 0 |
| `noise` | 32-bit xorshift from `seed`: `x ^= x << 13`, `x ^= x >> 17`, `x ^= x << 5`, unsigned; then `x % (2 * peak + 1) - peak` |
| `tone` | `a = min(i % period, period - i % period)`; `floor(2 * peak * a / (period / 2)) - peak` |
| `voice` | A `tone` whose peak is `soft` while `floor(i / beat)` is odd |
| `square` | `peak` while `i % period < period / 2`, else `-peak` |
| `reset` | No sound: the listener is reset here |

`sha256` is that of all samples, so a maker of sounds in another language can check itself.

## Growing

Fields a side does not know are skipped, and a device skips a message type it does not know. An unknown error code is read as `failed`,
an unknown reason as `other`. A program with an unknown need and a model of an unknown kind are left out. So these can be added; a
new value anywhere else, or a new meaning, needs a new path. `Encode` and `EncodeOffer` write only what this package knows. A key
given twice, a name in another case and a missing field are refused.

## Guarantees

- Hostile input never panics: `FuzzDecodeDevice`, `FuzzDecodeServer`, `FuzzDecodeOffer`. What a decoder takes can be written again and
  passes the schema.
- The tests keep this document, the schemas, `speech.ts` and the lists in the package the same.
