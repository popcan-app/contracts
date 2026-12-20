# phone

The phone home-screen contract: what a Popcan server answers a phone app that draws its widgets on the home screen,
and the links such a widget opens. No native app exists yet; this is the contract it will read (popcan DECISIONS,
"phone contract").

## Snapshot

`GET /api/v1/widgets/{id}/render?platform=android|ios&size=s|m|l` answers a `Snapshot`:

`{"v":1,"id":…,"rev":…,"version":…,"ttl":…,"platform":…,"size":…,"frame":{w,h,tap,pill,paged},"tree":{…},"taps":{…},"links":[…]}`

- `tree` is the widget in the label kit's widget schema version 1, as the panel draws it, without secrets. It is at
  most 512 KiB; the whole answer at most 1 MiB.
- `rev` is opaque (`[A-Za-z0-9._-]{1,64}`) and changes whenever the tree does; a phone compares it for equality only.
- `version` is the widget's `updatedAt`; a press sends it back as its `version`, with the `size` it was drawn in.
- `ttl` is how many seconds the phone may keep the snapshot before it asks again, 60 to 86400.
- `size` is the size the tree was drawn in. A widget drawn by a view in fixed sizes answers the size it has when the
  one asked for is not among them.
- `frame` is the box of that size on that platform, the label kit's `facePlatforms` (`FrameOf`).
- `taps` names the action id of everything that can be pressed, by its place in the tree: a dotted path with list
  indexes as numbers (`face.buttons.0`, `blocks.3`), and `#<item id>` for an item of a list, a gallery or a choice
  (printable ASCII, at most 256 characters). At most 256 places; a server answers no snapshot for a widget with more.
  A press without a page goes to `POST /api/v1/widgets/{id}/tap` (`{action, version, key, size}`) with the owner's
  session.
- `links` are the presses that open a page: `{actionId, kind: page|route, path}`. The phone opens `path` under the
  origin of the server it is paired with, as an Android App Link or iOS Universal Link; never another host.

`Decode` skips fields it does not know, so the server may add optional ones without a new `v`; anything else that
changes is a new `v`. The answer is exactly one JSON value: anything after it but white space is refused, as it is by
`DecodeResolved`.

## Paths

`ParsePath` reads a link's path, or the path of an App Link the phone was opened with: one of `Routes`, or
`/pages/<module>/<page>` with at most 8 params as a query, keys sorted and each once, values `[A-Za-z0-9._-]{1,64}`.
A scheme, a host, a fragment, percent escapes and anything else are refused (`ErrPath`).

`GET /api/v1/open/resolve?t=<open: action>` answers `Resolved` (`{kind, path, params}`): the path without the
params, and the params apart. `DecodeResolved` checks that the two together are a path `ParsePath` takes.

## Guarantees

- Hostile input never panics: `FuzzDecode`, `FuzzParsePath`, `FuzzDecodeResolved`.
- `Example()` (`testdata/snapshot.json`) is a valid snapshot of a widget whose face has one button that opens a page.
  The popcan server's tests define the same widget, draw it and compare its places and links with it.
- No clock, no I/O.
