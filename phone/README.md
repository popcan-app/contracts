# phone

The phone home-screen contract: what a Popcan server answers a phone app that draws its widgets on the home screen,
and the links such a widget opens. No native app exists yet; this is the contract it will read (popcan DECISIONS,
"phone contract").

## Snapshot

`GET /api/v1/widgets/{id}/render?platform=android|ios&size=s|m|l` answers a `Snapshot`:

`{"v":1,"id":…,"rev":…,"version":…,"ttl":…,"platform":…,"size":…,"frame":{w,h,tap,pill,paged},"tree":{…},"taps":{…},"links":[…]}`

- `tree` is the widget in the label kit's widget schema version 1, as the panel draws it, without secrets. It is at
  most 512 KiB; the whole answer at most 1 MiB.
- `rev` is opaque (`[A-Za-z0-9._-]{1,64}`) and changes whenever the tree does; a phone compares it for equality only
  (`SameTree`).
- `version` is the widget's `updatedAt`; a press sends it back as its `version`, with the `size` it was drawn in.
- `ttl` is how many seconds the phone may keep the snapshot before it asks again, 60 to 86400.
- `size` is the size the tree was drawn in. A widget drawn by a view in fixed sizes answers the size it has when the
  one asked for is not among them.
- `frame` is the box of that size on that platform, the label kit's `facePlatforms` (`FrameOf`).
- `taps` names the action id of everything that can be pressed, by its place in the tree: a dotted path with list
  indexes as numbers (`face.buttons.0`, `blocks.3`), and `#<item id>` for an item of a list, a gallery or a choice
  (printable ASCII, at most 256 characters). At most 256 places; a server answers no snapshot for a widget with more.
  Only a place in `taps` can be pressed: a phone never takes an action out of the tree.
  A press without a page goes to `POST /api/v1/widgets/{id}/tap` (`{action, version, key, size}`) with the owner's
  session.
- `links` are the presses that open a page: `{actionId, kind: page|route, path}`. The phone opens `path` under the
  origin of the server it is paired with, as an Android App Link or iOS Universal Link; never another host.

## A phone older than its server

An installed app is often older than the server it reads. So `Decode` skips fields it does not know, and a value it does
not know or cannot read costs only itself, never the widget, unless the widget would then show something false or a press
would do something else.

| Field | Unknown or malformed value | What the reader does | What the owner sees |
| --- | --- | --- | --- |
| `v` | anything but 1, missing | refuses the snapshot (`ErrVersion`): `v` says how to read the rest | what the app shows for a widget it cannot read: the last good one, or a request to update |
| `id` | no widget id, missing | refuses: nobody could say whose widget this is, and presses are sent under this id | the same |
| `tree` | missing, no object, over 512 KiB, `version` not 1 | refuses: there is nothing to draw. What is inside belongs to the label kit's schema and is not checked here | the same |
| `rev` | malformed, missing | `""`, which `SameTree` never takes for the same tree, not even as another `""` | the widget; it is drawn again each time |
| `version` | negative, no whole number, missing | 0, and only presses that open a page stay: another press could not say what the owner looked at | the widget; its links open, other places do nothing |
| `ttl` | under 60, unreadable, missing | 60: asking early shows nothing old | the widget |
| `ttl` | over 86400 | 86400 | the widget |
| `platform` | unknown, missing | `""`, empty `frame` | the widget, in the box of the platform the app asked for |
| `size` | unknown, missing | `""`, empty `frame`, and only presses that open a page stay, since a press sends the size back | the widget, in the box of the size the app asked for; its links open, other places do nothing |
| `frame` | other numbers than `FrameOf`, malformed, missing | the reader's own `FrameOf(platform, size)` | the widget, laid out for the box this app knows |
| `taps` | no object, missing | none | the widget; nothing can be pressed |
| `taps`, one place | the place or its action id malformed | the place is left out | the widget; that place does nothing |
| `taps`, places around one left out | `face` around `face.buttons.0`, `blocks.3` around `blocks.3#a` | they are left out too: they would take the press meant for the inner place and do something else | the widget; neither place does anything |
| `links` | no list, missing | an empty list | the widget; a press on a link asks the server, see below |
| `links[]`, one link | unknown `kind`, a `path` that `ParsePath` refuses (a page of a later version, or a hostile one), a `kind` that is not the path's | the link is left out **together with every place in `taps` that has its `actionId`** | the widget; that place does nothing |
| `links[]` | two with one `actionId`, even if only one is good | both are left out with their places: either could be the wrong page | the widget; that place does nothing |
| `links[]` | no object, or no readable `actionId` | the link is left out; no place can be tied to it | the widget; a press there asks the server, see below |
| any other field | | skipped, at every level | the widget |

- **A link left out is no action, never an empty address.** Its places are gone from `taps` too, so nothing is left that
  could open the start page or be sent to the server as another press. An app that reads the JSON itself does the same.
- **Places that hold others end at `#`.** What follows is an item's id and may hold any character, so `blocks.3#a` is not around
  `blocks.3#a.b`. An item with a pressable place inside it needs a new `v`.
- **A press the server answers with a page** (a place in `taps` without a link): the app opens the answered path only if
  `ParsePath` takes it, else it does nothing.
- **An empty `frame` is not a box of 0 by 0.** The app takes `FrameOf` of the platform and size it asked for.
- An app that gets another `id` than it asked for does not draw it.
- **Caps count before anything is left out:** a snapshot over 1 MiB (`ErrTooLarge`), more than 256 places or more than 64
  links refuse it, also when all of them are unknown. A path, place or id that is too long is a malformed one.
- **Not JSON is refused whole** (`ErrMalformed`): a key given twice at any level, also inside the tree, invalid UTF-8, or
  anything but white space after the value. Names match in exact case.
- What `Decode` returns can fail `Validate`; it is for drawing, not for sending on.

**The server is strict.** `Check` reads the bytes about to be sent and refuses everything in the table, a missing field and
a field this contract does not have; `Validate` does the same for a `Snapshot`. `Decode` is no check for a server.

A new `v` is needed to change what a field means, to widen a cap, to stop sending a field, or to add one an older app must
not ignore. A new route, kind of link, size or platform needs none.

`testdata/snapshot.future.json` is a snapshot of an invented later version, `snapshot.future.read.golden.json` what a
reader of today keeps of it. An app in another language can test its reader with the two.

## Paths

`ParsePath` reads a link's path, or the path of an App Link the phone was opened with: one of `Routes`, or
`/pages/<module>/<page>` with at most 8 params as a query, keys sorted and each once, values `[A-Za-z0-9._-]{1,64}`.
A scheme, a host, a fragment, percent escapes, dots as a segment, control characters and anything else are refused
(`ErrPath`). The patterns cover the whole text: where `$` of a language also matches before a final line break, `/wallet`
with one must still be refused.

`GET /api/v1/open/resolve?t=<open: action>` answers `Resolved` (`{kind, path, params}`): the path without the
params, and the params apart. `DecodeResolved` checks that the two together are a path `ParsePath` takes, and that it reads the same params out of it: a param
whose name or value holds `&` or `=` is refused.

It stays strict where `Decode` is not: the answer is one link and nothing else. Without a param, or with a kind it does not
know, it would open another page than the one meant. On an error the app opens nothing; it never opens an empty path. Only
unknown fields are skipped; one that an app must not ignore needs a new endpoint.

## Guarantees

- Hostile input never panics: `FuzzDecode`, `FuzzParsePath`, `FuzzDecodeResolved`.
- `Example()` (`testdata/snapshot.json`) is a valid snapshot of a widget whose face has one button that opens a page.
  The popcan server's tests define the same widget, draw it and compare its places and links with it.
- A hostile link never reaches the caller of `Decode`; the fuzz target holds that every value is good or left out.
- No clock, no I/O.
