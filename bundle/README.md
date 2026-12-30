# bundle

The signed documents the core publishes and edges serve: the content bundle (`GET /v2/bundle`) and the per-ID state
(`GET /v2/ids/{id}/state`), plus the root certificate chain that lets the product pin one offline root key.

## Trust chain

- The product pins the root public key. The root signs `RootCert{v, keyPublic, purpose, notBefore, notAfter}` with
  context `popcan-root-v1` (`IssueCert`); `purpose` is `bundle` or `core`. Rotating the bundle key is a new
  certificate, not a product release.
- The bundle key signs `kind + "\n" + payload` with context `popcan-bundle-v1` (`Seal`), where `kind` is `bundle`,
  `state`, `export` (the sealed data export, package `export`) or `box` (sealed answers of support), so no document can be presented as another kind.
- `Envelope{kind, payload, signature, cert{payload, signature}}` is JSON with the byte fields in standard base64;
  `Encode` writes it canonically. `DecodeEnvelope` caps input at `MaxEnvelope` (4 MiB), refuses unknown kinds and
  duplicate keys and skips unknown fields. Fields beside `payload` are not signed: a reader never trusts one it skips.
- `Open(root, env, now)` checks, in order: the certificate's root signature, its shape, its purpose (`bundle`), its
  validity at `now`, the kind, the envelope signature with the certified key over the bytes received, and that the
  payload is one JSON value with unique keys (`ErrPayload`). `OpenInto(…, want, v)` adds the kind and decodes into `v`.
  `OpenBundle` and `OpenState(…, wantID)` then check every known field and settle unknown values ("Growing the
  format"); `OpenState` also requires the state's ID to be the key of `wantID` (any accepted ID form). `VerifyCert` checks a
  certificate for any purpose (edges and pay use it for the core key when they do not pin it directly).

## Canonical JSON

Writers seal canonical payloads (`Canonical`, `Marshal`): object keys sorted bytewise, no insignificant whitespace,
strings escaped by `encoding/json` without HTML escaping, integers only (no fractions, exponents, `-0`, leading zeros
or more than 19 digits). Times are RFC 3339 UTC strings in whole seconds. Rarity is integer basis points (0–10000);
the texture offset `offsetU` is basis points of the circumference (0–9999). Equal documents seal to equal bytes
(ed25519 is deterministic); `testdata/*.golden.json` pin both envelopes and their payloads. Readers do not require the
canonical form of a payload; only a certificate must be canonical.

## Growing the format

A reader is often older than the core. These rules hold for the envelope and the payload of a bundle, a state and an
export, and let the core add to them without a new `v`:

- **Unknown fields are skipped** at every level, whatever they hold. Names match in exact case: `Version` is an unknown
  field, not `version`.
- **The signature covers the bytes received.** Nothing is encoded again and compared.
- **Known fields are checked as strictly as before:** type, shape, cap, required or not. A missing required field is
  never read as 0: a price without `input` is no free model. `null` counts as absent; only a required list may be `null`, which is
  an empty list. One bad known field refuses the document (`*FieldError`; field `json` for a wrong type).
- **A key given twice**, anywhere, also inside an unknown field, refuses the document, as do invalid UTF-8, data after
  the document and nesting deeper than 10,000 levels.
- **An unknown value of a closed list never refuses the document** if it looks like a name of a later version, which is a
  slug (lower-case letters, digits, `.`, `_`, `-`, at most 64). A value that is no slug, or a missing required one, is
  malformed and refuses the document. Per field:

  | Field | Unknown value | Why |
  | --- | --- | --- |
  | `catalog[].rule.kind` | `""`; `metric` may be missing | The achievement, its target and its unlock can still be shown; the state carries the progress |
  | `catalog[].colors.tab` | `metal` | Only a look |
  | `news[].severity`, `banner.severity` | `info` | The text matters, no alarm is invented |
  | `news[].tag` | `""`, untagged | Shown without a tag, found under "all" |
  | `providers[].plans[].diskKind` | `""` | The size is still right |
  | `providers[].plans[].period` | the plan is dropped, its provider stays | A price for an unknown period would be read wrongly |
  | `models.list[].can[]`, `.levels[]` | the word is left out | The rest of the model is still right |
  | `advice[].for`, `.connection`, `.level` | the line is dropped | Half of an advice would be another advice |
  | `help.mode` | `open` | Nobody is locked out by a word he does not know; the core decides anyway |
  | `help.key.suite` | `""`, and `public` is left out | Nothing can be sealed to it. The key is still there, so a reader can say "update to write to us" |
  | `help.articles[].topic` | `other` | The text still helps |
  | state `unlocks[].source` | `""` | An unlock is never taken away |
  | state `support.subscription` | `""`, nothing said | Neither active nor inactive is claimed |
  | `v`, `kind`, export `suite`, certificate `purpose` | the document is refused | They say how to read or trust all of it |

- **An odd locale costs only itself.** A key of a map of texts that is no locale ("Locales" below) is dropped with its text,
  the rest of the document stays.
- `models.list[].maker` is an open list: an unknown maker is kept.
- A dropped plan or line of advice still counts towards the caps and must be valid in its other known fields.
- `Validate` and `Seal` are for writers and refuse unknown values, and `""` where a value is required. An opened document
  can therefore fail `Validate`; pass on the envelope as received, never seal an opened document again.
- **A new `v` is needed** to widen a cap or a shape (a longer text, more locales), to stop writing a required
  field, or to add a field that an old reader must not ignore.
- **Certificates do not grow:** canonical JSON, no unknown fields, because a new field could limit what a key may sign.

`testdata/bundle.future.*` and `state.future.*` are documents of an invented later version with unknown fields at every
level and an unknown value in every list; the tests pin what a reader of today makes of them.

## Locales

The keys of `texts` (achievements, news, providers, plans, banner, articles), of `why` (advice) and of `line` (help) are locales: a language of two or
three small letters, then optionally a script (`Hant`) and a region (`HK` or `419`), as in `en`, `pt-BR`, `es-419`, `zh-Hant`,
`zh-Hant-HK`. Every map must hold `en`, to which a client falls back; a map holds at most `MaxLocales` (32) keys.

- **There is one spelling:** `pt-BR`. `pt-br`, `pt_BR` and `EN` are no locales, so two spellings of one locale never meet: the
  proper one stays, the others are dropped and never merged into it or read in its place. `zh-HK` and `zh-Hant-HK` are two
  locales; the format does not know that they mean the same.
- **The language itself is not checked against a list.** A well-formed locale nobody knows is kept; no client asks for it.
- **Writers are strict:** `Validate` and `Seal` refuse a key that is no locale, so none is ever signed.
- **Readers drop** a key that is no locale, whatever its form: a later form (`zh-Hant-HK-x-later`), another spelling, an empty
  key. What they keep is what `Validate` would take.
- **Caps count before anything is dropped.** More than 32 keys, or a key longer than 64 bytes, refuse the document.
- **A dropped text must still be a text** of that map in type, shape and length, like a dropped plan; else the document is
  refused. It asks for nothing in English: a promo title only under a dropped key is no promo title.
- **A text nobody can read is an error.** When `en` is missing, also because it came as `EN` or `en-US`, or because nothing is left
  after dropping, the document is refused with the field `….en`. This holds for the optional `texts` of a plan too, once the map is
  there.
- **A key given twice** refuses the document, also a key that would be dropped (`ErrPayload`).

## Documents

- `Bundle`: `v` 1, `version` (≥ 1, only grows), `issuedAt`, `catalog` (achievement definitions: slug, version, category, series,
  tier, hidden, retired, per-locale texts with English required and descriptions up to 80 characters, rule
  kind/metric/target/unit, colours with base/ink contrast at least 3:1, can and lettering textures, an optional
  `preview` asset (a small flat rendering of the can texture for lists, also optional on each variant), tab icon,
  variants), `news` (per-locale title and body, severity, publish and expiry times, image, and an optional
  `tag`: `release`, `image`, `tip` or `product`), `providers` (per-locale
  description plus optional `name` (80 characters), `promoTitle` (120) and multi-line `promoText` (500), each of
  which, once set in any locale, must be set in English; logo, badges, sort, promo code, referral URL, plans with
  prices in minor units and an optional per-plan `texts` map of `name` (80 characters, English required when the map
  is present)),
  `support` (amounts in minor units per region and currency, ascending), `banner`, and optional `models`, `advice` and `help` (below).
- `GET /v2/bundle` carries a strong `ETag`, `ETag(bytes)`: the first 32 hex digits of the SHA-256 of the answer. `ETagMatches`
  reads `If-None-Match`; a match is answered 304.
- `PathRedirect(provider, plan)` is the edge's referral redirect path `/r/{provider}/{plan}` for a provider slug and
  plan id; anything that is not a slug is refused (`false`), so the path never carries other segments or a query.
- Assets are referenced by `sha256` (lower-case hex), `size` (1 byte to 32 MiB) and an `https` URL; consumers must
  check the hash and size of what they download against the signed reference.
- `State`: `v` 1, canonical `pop1…` `id`, `revision`, `bundle`, `issuedAt`, `unlocks` (date and source: stats,
  support, merge, retro, manual), `progress`, `rarity` (basis points, or `new` while too few IDs are active),
  `instances`, `support` status, which is about payments, and `waiting`: a message of support that the server has not
  confirmed yet lies in its box. It is left out when nothing waits. Every list is sorted by slug with no duplicates.
- Tab icons (`ValidTabIcon`): one SVG path `d` of at most 2 KiB made only of path commands, numbers (at most 1000,
  six decimals) and separators, starting with a move and ending closed. Geometry inside the 24×24 box is the editor's
  check.

## Models and their prices

`models` is optional; without it nothing is known and a reader uses its own table.

| Field | Rule |
| --- | --- |
| `version`, `changedAt` | of the list, not of the bundle; `version` only grows |
| `list` | 1 to 200 models, ascending by `maker`, then `id` |
| `list[].maker` | a slug of at most 32, for example `anthropic` |
| `list[].id`, `.aliases[]` | names as in `ingest.ValidModel`, never `other`; at most 8 aliases, ascending; each name once in the whole list |
| `list[].name` | shown, 1 to 80 characters |
| `list[].context` | tokens, 1 to 10,000,000 |
| `list[].can` | of `Abilities()`: `audio`, `images`, `pdf`, `thinking`, `tools`, `vectors`, in this order |
| `list[].levels` | of `Levels()`: `none`, `minimal`, `low`, `medium`, `high`, `xhigh`, `max`, in this order |
| `list[].retired` | withdrawn by its maker; the price stays for a while |
| `list[].prices` | 1 to 4, ascending by `from`, the first UTC day the price holds |
| `prices[].tiers` | at most 2, ascending by `above` |
| `sources` | 1 to 4: where the prices come from, with licence, copyright and the full text of the notice (at most 2,048 bytes) |

All of `models` takes at most 256 KiB as canonical JSON. Money is a whole number of **micro-dollars per million tokens**,
0 to 10,000,000,000: $2.50 per million is `2500000`.

**Reading a price** (`Models.Find`, `Model.PriceAt`, `Price.RatesFor`, `Price.Cost`):

- A model is found by its exact `id`, then by an alias; nothing is guessed from similar spelling.
- The last price whose `from` is not after the present UTC day holds. If there is none, the model has no price yet.
- **A tier applies to the whole request.** When a request has more input tokens than `above`, the highest such tier prices
  all of its tokens, input and output, and not only those over the limit. Tokens read from and written to a cache count as
  input; output does not count. Exactly `above` is still the lower price.
- `cacheWrite` is the short lifetime of a cache, `cacheWrite1h` the one of an hour. A missing cache price is the input price of
  the same tier (a missing `cacheWrite1h` is `cacheWrite`, if that is there), never free; `0` is free. A tier takes nothing from
  the price around it.
- `Cost` takes the tokens of one request, `Tokens.Input` with the cached parts included, and rounds down to whole micro-dollars.
  It answers false for a negative number, for cached parts that exceed the input, and when the result does not fit.
- The prices are those of the makers' standard global service: no priority, batch, region, storage or search.

The rule for tiers is what the makers say. Read on 2026-12-30:

| Maker | Page | Words |
| --- | --- | --- |
| Anthropic | `https://platform.claude.com/docs/en/about-claude/pricing`, "Long context pricing" | "a request whose prompt is over 100,000 tokens pays higher prices. A request’s prompt length counts all of its input tokens, including cache reads and cache writes. Each request is priced on its own" (Claude Haiku 5.5; the other current models have one price) |
| OpenAI | `https://developers.openai.com/api/docs/models/gpt-6.2-sol`; GPT-5.6, 6 and 6.1 say the same in other words | "For requests with more than 272K input tokens, input and cache rates double and output costs 1.5 times the short-context rate for the full request." |
| Google | `https://cloud.google.com/model-garden/pricing` | "If a query input context is longer than 200K tokens, all tokens (input and output) are charged at long context rates." |

The pages of GPT-5.4, GPT-5.4 Pro and GPT-5.5 say "for the full session" instead of "for the full request"; whether later
short requests of a session cost more too is not explained there, and this format does not express it. The pages of GPT-5.5
Pro and GPT-6.3 Astra did not state the rule. Google's page for the
Gemini API (`https://ai.google.dev/gemini-api/docs/pricing`) only lists "prompts > 200k tokens" without the rule. A maker who
charged the higher price only for the part above the limit could not be written as a tier: a reader of today would price it
wrongly, so that needs a new `v`.

## Advice

`advice` is optional: at most 64 lines, each the model somebody recommends for one purpose over one kind of connection.

| Field | Rule |
| --- | --- |
| `for` | of `AdviceFor()`: `quick`, `everyday`, `hard` (one line per connection), `pictures`, `listen`, `speak` (up to three, best first) |
| `connection` | of `Connections()`: the keys `anthropic`, `openai`, `gemini` and the plans `claude`, `codex`, `copilot`, `antigravity` |
| `model` | what that connection is given, which may be a name only it knows; once per pair |
| `ref` | optional: the `id` (no alias) of the model in `models`, not a retired one |
| `level` | optional: the level of thinking; with `ref` one of that model's levels |
| `why` | one line of at most 200 characters per locale, English required |
| `task` | optional: the tokens of a usual task, for working out its cost. `input` counts all input, `cacheRead` the cached part of it |
| `checkedOn` | the day somebody last checked the line |

## Help

`help` is optional; without it there is no help page. It takes at most 256 KiB as canonical JSON.

| Field | Rule |
| --- | --- |
| `mode` | of `HelpModes()`: `open`, everybody may write; `running`, only who has something going on sees the page; `help`, everybody reads the articles, no new tickets |
| `line` | one line of at most 200 characters per locale, English required; optional, but required for `help`, where it says why |
| `limits` | `active` (1 to 10): open tickets of one ID; `unanswered` (1 to 10): texts in a row without an answer; `perDay` (1 to 20): new tickets in 24 hours |
| `key` | optional: `suite` and the `public` key letters are sealed to. Without it the articles stay, but nobody can write |
| `articles` | at most 200, in the order to show: `id` (a slug, once), `topic`, `texts` with `title` (1 to 120 characters, visible) and `body` (1 to 4,000, line breaks allowed) |

A topic is one of `Topics()`: `phone`, `sign-in`, `address`, `agents`, `calls`, `apps`, `payment`, `security`, `other`. All
texts are plain text.

**Who sees it and who may write** is code, `Help.Shows` and `Help.MayOpen`, so that a server and the core decide alike. Both take
the `Standing` of an ID: `Active` and `Today` count its own tickets, `Open` and `Unread` are about any talk, also one that
support began, `LastClosed` is the time the last talk was closed.

- `Shows`: always in `open` and `help`; in `running` with an open talk, an unread message, or a talk closed within the last
  `ReopenFor` (7 days).
- `MayOpen` answers with a reason when it is no: `mode`, then `active`, then `day`. In `running` only those who see the page may
  open a ticket. `security` and `payment` pass every mode, never the numbers; a page has to lead to them also where `Shows` is false.
- `unanswered` is not asked there: it is about one talk, and the core counts it.
- Without `help` (nil) `Shows` is false and `MayOpen` says `mode`, for every topic. `MayOpen` does not look at `key`: without one nobody can write yet.
- The answer at a server is a courtesy that saves a letter. The core decides again.

## Guarantees

- Every list, string and number has a cap (see the `Max*` constants); text rejects control and bidi-override
  characters, U+2028 and U+2029 (`\n` is the only line break, and only where a field is multi-line) and invalid
  UTF-8. A provider `name`, `promoTitle`, `promoText` and a plan `name`, when set, start and end with a visible
  character and hold at least one: no blank, whitespace-only or zero-width-only values, no untrimmed ones. `Validate` returns a `*FieldError` naming the field (matches `ErrInvalid`), never a
  value.
- One error set (`errors.go`). No clock (callers pass `now`), no I/O, no package state.
- Hostile input never panics: `FuzzDecodeEnvelope`, `FuzzOpenPayload` (arbitrary payloads under a valid signature,
  documents of a later version among the seeds),
  `FuzzCanonical`, `FuzzValidTabIcon`, `FuzzVerifyCert` (arbitrary certificate payloads under a valid root
  signature).
