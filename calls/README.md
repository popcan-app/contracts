# calls

The messages between a Popcan server and a device that takes calls: the panel first, mobile and desktop apps later.
The server keeps one record per call. A device attaches its sound to that record, can lose it and can come back; coming
back, moving to another device and taking over from an agent are the same step. This package holds the messages, their
checks and the rules below; the server and the devices keep them. No clock, no I/O.

- `schema/device.json`, `schema/server.json`, `schema/push.json`: JSON Schemas (`DeviceSchema`, `ServerSchema`,
  `PushSchema`). Rules between fields are not in them; `Validate` checks those too.
- `testdata/messages.json` (`Examples`): valid messages of every type. `testdata/flows.json` (`Flows`): whole
  conversations, `send` from a device, `receive` by it, `close` with the code its connection ended with. Tests of the
  server and of every device read both.

## Connection

One WebSocket per device, one JSON object per text message with its `type`. At most 64 KiB from a device and 256 KiB
from the server. Times are milliseconds since 1970 on the server's clock, which `welcome` tells.

1. The device sends `hello` within 5 seconds: `v` and a random `id` of this tab or app (16 to 64 of `A-Za-z0-9_-`). A
   tab keeps its id over a reload. The id names a device inside its sign-in and proves nothing; the server never tells
   it to anybody else.
2. The server answers `welcome` and then `state`, and sends a new `state` whenever something changed.
3. Every other message of a device carries `req`, a number it uses once per connection. The server answers each with
   exactly one `ok` or `error`.

A state is always complete and replaces the one before. Only the newest unsent state is kept, so a slow device skips
some and must accept any jump between two states. It lists at most 32 calls and 16 waits; when there are more calls, the
oldest ended ones are left out first. If any other message does not fit, the server closes the connection.

| Close code | Constant | When | The device |
| --- | --- | --- | --- |
| 4000 | `CloseInvalid` | no hello in time, another message before it, a second hello, or a message without a readable `req` | stops |
| 4001 | `CloseVersion` | unknown version | stops, asks for a reload or an update |
| 4002 | `CloseReplaced` | the same id connected again | stops and offers "Use here" |
| 4003 | `CloseSignedOut` | the sign-in ended | stops |
| 4004 | `CloseSlow` | messages did not fit | connects again |
| 4005 | `CloseFull` | too many connections | connects again, later |

After any other code a device connects again by itself (`Returns`).

## From the device

| Type | Fields | Does |
| --- | --- | --- |
| `hello` | `v`, `id` | Opens the conversation |
| `dial` | `key`, `line`, `to`, `sdp`, `confirmed`?, `captions`? | Calls a number |
| `answer` | `call`, `sdp`, `end`?, `captions`? | Takes a ringing call; `end` names the own call that ends for it |
| `decline` | `call` | Refuses a ringing call for all devices: voicemail if it is on, otherwise busy |
| `hangup` | `call` | Ends a call |
| `listen` | `call`, `sdp` | Hears a call an agent or a wait has, without a voice in it |
| `take` | `call`, `sdp`, `captions`? | Takes a call from an agent, a wait or another device |
| `media` | `call`, `sdp`, `captions`? | Connects new sound to a call this device has |
| `hold`, `mute`, `record` | `call`, `on` | Turns it on or off |
| `keys` | `call`, `keys` | Up to 32 of `0-9*#A-D` |
| `say` | `call`, `text` | Speaks typed text, at most 1000 characters |

Silencing the ringing on one device is that device's own business and has no message. Opening and closing a wait goes
through the server's HTTP API, for the owner's own session only.

## From the server

| Type | Fields | Contains |
| --- | --- | --- |
| `welcome` | `v`, `time`, `limits`, `rights` | `rights` are `dial` and `listen`, given at sign-in; the panel has both |
| `state` | `calls`, `waits` | All calls and all open waits |
| `media` | `req`, `call`, `sdp` | The answer to the offer of that request |
| `ok` | `req` | Done |
| `error` | `req`, `code`, `reason`? | Not done, and nothing changed |
| `caption` | `call`, `text` or `code` | Live text of the other side, only to devices that have or hear the call |

Error codes: `invalid` (the message makes no sense), `gone` (no such call, or it ended), `taken` (somebody else has it),
`busy` (this device already has a call), `full` (4 calls already), `sound` (no sound within 8 seconds), `novoice` (the
line cannot call), `paused` (the line is paused), `emergency` (use a real phone), `confirm` (ask the owner, `reason`
says why), `refused` (not allowed for this device or call), `unset` (nothing can speak the text), `consent` (the text
would leave the server and the owner did not allow that), `failed` (anything else). Caption codes: `consent`, `unset`,
`failed`.

## Sound

`dial`, `answer`, `listen`, `take` and `media` bring a complete SDP offer with its candidates; nothing trickles.

- The server answers with its own `media` and then waits up to 8 seconds until sound goes both ways, for `listen` until
  it reaches the device. Then comes `ok`; otherwise `error` `sound`, and everything is as before the request.
- An incoming call is answered, and a number dialled, only after that. Voicemail, waits and agents answer at once.
- While an incoming call is `connecting` nobody has answered it yet. `hangup` then refuses it like `decline`; if the
  device goes away or is signed out, the call is `ringing` again for the others.
- `take` and `media` replace the old sound only when the new one works. An agent loses voice and keypad first, then the
  device is connected; the other side stays on the line all the time.
- A device stops listening by closing its sound. What a listening device sends is thrown away.
- `mute` counts on the server, so it holds over new sound. A device also stops sending.

## Captions

The server writes down the other side for a device that has the call. `captions` with the only word `device` says that this
device does it itself: the server does not listen for it and sends it no `caption`.

- It counts for the sound of this message. New sound without it puts the server back to work.
- A device asks for it only when the server allows it for calls (package `speech`). Whether a call may be written down does
  not depend on who writes, so the server decides that and plays its notice in both cases.
- A device that writes the captions itself ignores a `caption` that comes all the same.
- When the device can no longer do it, it sends the phrases to the server until the call ends (package `speech`). It does not
  change the call for that, or words would come twice or be lost.

## A call

`id`, `source` (`line` with its id, or `app` with the app's package and real name), `direction` (`in`, `out`), `number`
and `name` when known, `wait`, `state`, `by`, `held`, `muted`, `started`, `answered`, `until`, `ended`, `reason`,
`recording`, `notice` and `may`. Names, numbers and captions come from strangers: they are shown, never followed.

| State | Leads to | Meaning |
| --- | --- | --- |
| `ringing` | `connecting`, `active`, `ended` | Comes in and nobody has it |
| `connecting` | `ringing`, `active`, `ended` | A device's sound is being set up, or the number is being dialled |
| `active` | `reconnecting`, `ended` | Both sides are on the line |
| `reconnecting` | `active`, `ended` | The device lost its sound; `until` says when the call ends |
| `ended` | nothing | Listed for 30 seconds with its `reason` |

`by` is who has the call: a `device` (with `you` when it is the one that reads this), an `agent` (with its task and
site), a `wait` that answered and nobody took over, or `voicemail`.

`may` is what this device can ask for right now, and the only thing it draws buttons from. An app call simply offers
fewer actions.

| State | The device that has it | Another device |
| --- | --- | --- |
| `ringing` | | `answer`, `decline` |
| `connecting` | `hangup`, `mute` | `hangup` for an agent's call |
| `active` | `hangup`, `media`, `hold`, `mute`, `record`, `keys`, `say` | `take`; also `hangup` and `listen` for a call of an agent or a wait; only `hangup` for voicemail |
| `reconnecting` | `hangup`, `media` | `take` |

`recording`: `off`, `waiting` (until the notice was played), `on`, `paused` (while held). `notice`: `none`, `playing`,
`played`, `failed`.

| End reason | When |
| --- | --- |
| `hangup` | Your side ended it after it was answered |
| `remote` | The other side ended it |
| `declined` | You declined it, and no voicemail was left |
| `missed` | It came in and nobody answered |
| `voicemail` | The caller left a voicemail |
| `cancelled` | You gave up before the other side answered |
| `busy`, `rejected`, `unanswered` | The other side was busy, refused, or did not answer |
| `lost` | The sound was lost and did not come back |
| `silent` | One side sent no sound at all for minutes |
| `limit` | The longest time was reached |
| `signedout` | The device that had it was signed out |
| `failed` | Anything else |

The call history keeps the same reason.

## Rules

- **One call per device** in the first release, had or heard, and 4 on the owner's lines in total. With a call of its
  own a device gets `busy` for another one, unless `answer` names it in `end`: the old call ends when the new one has
  sound. Holding one call to answer another can come later without a new version.
- **The call lives on its own.** Losing the connection changes nothing while the sound still goes. When the sound is
  lost the call is `reconnecting` for 20 seconds, the server sends silence to the other side, and then it ends as
  `lost`. A number still being dialled is given up at once.
- **Coming back** is a new `hello` with the same id and `media` for the call in the state.
- **Nobody fights for a call.** `media` for a call that somebody else has is `taken`. Only a person's press sends `take`.
  A device that lost its call to another one stops its sound and offers "Use here", which is `take`.
- **One id, one connection.** A second connection with the same id, such as a copied tab, closes the older one.
- **Nobody answers:** voicemail after 25 seconds. A call that is `connecting` when they are over gets its 8 seconds to
  the end first; a call that returns to `ringing` does not start the 25 seconds anew.
- **The same `dial` never calls twice.** The server stores `key` before it dials and knows it for an hour, over a
  restart too. A repeat of a live call works like `media`, of an ended one it is `gone`. A device repeats a dial only
  within a minute and only by itself after a lost connection; a person's new press is a new key. A refused dial leaves
  the key free.
- **Numbers.** The server checks a number before it takes the sound. An emergency number, however it is written, is
  always `emergency`. `premium`, `shared` cost, `satellite` and, at a provider, `short` numbers get `confirm` with that
  reason; the device asks and sends the dial again with the reason in `confirmed`, every time. What an agent may dial is
  the server's own matter.
- **Longest call:** 2 hours.
- **Signing out** ends the connection, its sound and its call at once, as `signedout`. An incoming call it was only
  about to answer rings on.
- **Waits.** A wait has a mode: `number` (the code is in the caller's number, never answered), `voice` (answered at
  once) or `unknown` (rings 8 seconds, then answered). It is open for at most 10 minutes; a call it answered lasts at most
  2 minutes until a device takes it; at most 10 calls a day on one line. `for` says whether it is the `owner`'s or an
  `agent`'s.
- **Codes** go only to the task that waits, never into a state, a log or a push. The caller's number may be the code, so
  a call that belongs to a wait has no `number` and no `name`; `Validate` refuses it otherwise. A caption of such a call
  can contain the code and goes only to a device that hears it.

## Later apps

Defined now, not built:

- An app signs in with a key of its own, made by pairing. That opens this connection and nothing else: no history,
  recordings, SMS or settings. `dial` and `listen` are separate rights and off at first.
- A push says only that there is a call: `{"v":1,"call":…,"until":…}` (`Push`). No name, number, line or site. An app
  drops it after `until` and reads the rest from the state.

## Versions

Fields a side does not know are skipped. A device also skips message types, rights and actions it does not know, and
reads an unknown error code, caption code or end reason as `failed`, so new ones need no new version. A new value
anywhere else, or a new meaning, does. `Encode` writes only what this package knows.

## Guarantees

- Hostile input never panics: `FuzzDecodeDevice`, `FuzzDecodeServer`, `FuzzDecodePush`. What a decoder takes can be
  written again and passes the schema.
- `RequestOf` finds the request number of a refused message, so it gets an `error`.
- The tests keep this document, the schemas and the lists in the package the same.
