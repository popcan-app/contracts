# ingest

The instance → edge contract, v2: the batch envelope, its closed list of counters and gauges with the bounds and
roundings per key and day, the edge's answers and the limits. Pure: no I/O, no clock (dates are checked against a `now` the
caller passes).

## Wire format

`POST /v2/batches`, signed by the ID's key with `sign.SignRequest` (context `popcan-ingest-v2`) over the bytes on the
wire, so an edge verifies before it inflates or parses. The body is JSON, optionally `Content-Encoding: gzip`:
`testdata/batch.golden.json` is the reference encoding.

| Field | Rule |
| --- | --- |
| `v` | `2` |
| `instance` | `in_` and 8 to 32 of `[a-z0-9]`, a random name of the installation |
| `seq` | at least 1, one more for each new batch; the edge answers 202 to a repeated `(id, instance, seq)` and drops it |
| `server.version` | 1 to 32 printable ASCII characters |
| `server.arch` | `amd64` or `arm64` |
| `server.kind` | `mac`, `pc`, `server` or `unknown` |
| `server.apps` | optional; at most 13 names of 1 to 32 of `[a-z0-9-]`, ascending, each once |
| `days` | 1 to `MaxDays` (20) days, each date `YYYY-MM-DD` (UTC) once |
| `days[].counters` | known counters and flags with values above 0: what was added to that UTC day since the batch before |
| `days[].models` | tokens per model, added since the batch before like counters; at most 8 models, values above 0 |
| `days[].gauges` | known gauges with values of at least 0: the highest of that UTC day |

A server that was away longer than 20 days sends the days in several batches, oldest first. A batch with 20 days, every
key and the longest names stays within `MaxBody`.

**Sending again.** A batch that got no answer, 429 or 503 goes out again with the same `seq` and content, signed anew. `seq` never
goes back: a sender keeps `instance`, `seq` and the totals already sent outside its backups, and an installation that starts from
the backup of another takes a new `instance`. Otherwise new batches are dropped as repeated, or days count twice.

**Kinds.** A `flag` says "on this day, yes": its value is 1. A `counter` adds up during the day. A `gauge` is the highest
value of the day. "Once ever" flags are sent on one day in the life of an installation. Flags and counters both stand in
`counters`.

**Rounding** happens on the sender, on the total of the day: `Key.Round(total)`, and `RoundTokens` for a model. A second
batch for the same day carries the difference between the two rounded totals, and leaves a key out when it is 0. So every
value is a multiple of its step, and a batch with a finer one is refused: an exact number cannot leave by mistake.

**Names of models and apps** are not a closed list here, because the lists grow without a release of this module. A model
is 1 to 80 of `[A-Za-z0-9._:@-]`, starting with a letter or digit (`ValidModel`), as in the price list of the bundle. The
sender puts everything that is not on the published list, an own or private name above all, under `other` (`Other`); the
receiver does the same with names it does not know. `other` counts as one of the 8 models and one of the 13 apps. The sender
keeps to 8 models over all batches of a day: the largest seven and `other`. An app is named only if Popcan itself tests it.

**Never in a batch:** addresses, host names, names of people, phones, skills, tasks, files or phone apps, texts, prompts,
error texts, hours and minutes of events.

## Guarantees

- `Inflate` accepts identity and gzip only, refuses more than `MaxCompressed` (16 KiB) compressed and stops reading at
  `MaxBody` (64 KiB) decoded, so a gzip bomb costs at most 64 KiB. Bytes after the first gzip member are ignored.
- `Decode` refuses more than `MaxBody`, unknown fields at every level of the envelope, field names in another case, a key
  given twice, invalid UTF-8, trailing data, floats and out-of-range integers. Unknown counters and gauges, and keys in
  the wrong map, are removed and returned as `dropped` (sorted, unique, at most 64), never an error. Then it runs
  `Validate`.
- `Validate` returns a `*ShapeError` naming the field (matches `ErrShape`); `ValidateDates(now)` rejects a day more than
  one day ahead of `now` or more than `MaxPastDays` (90) behind it (`ErrDate`).
- `Clip` brings one day within the bounds below, in place, and returns the clipped names sorted. Bounds are per
  instance and UTC day, so a receiver clips the day it has added up, not only each batch. `Relations`: `skills.runs_ok`
  never exceeds `skills.runs` and `repairs.fixed` never exceeds `repairs.done` (a missing whole counts as 0). A counter or
  model that comes to 0 is removed. Unknown keys are left alone.
- Errors carry field names only, never values (SEC-3). Nothing here panics on any input (fuzzed: `FuzzDecode`,
  `FuzzInflate`, `FuzzDecodeAnswer`, `FuzzVerifyStoredErasure`).
- Every output is deterministic: `dropped` and clipped keys are sorted, maps encode in key order.

## Erasing statistics

`POST /v2/ids/{id}/statistics/delete` (`PathStatisticsDelete`) erases what an ID has sent and keeps the ID. The body is
empty. It is signed under a context of its own, `popcan-statistics-delete-v1` (`SignErasure`), so no captured batch,
export or delete request can stand in for it, and it stands in for none of them. `VerifyErasure` checks the clock, the
signature, the method, that the path names the signer and that the body is empty; `VerifyStoredErasure` checks the same
without a clock. Both return `Erasure{ID, At}`, `At` being the signed `Popcan-Sent-At`. The edge answers like for the
other signed writes (`202`, or an error of the table below).

- **What goes:** every batch of the ID signed at or before `At` (`Erasure.Covers`), raw or counted, and all that came from
  it: counters, installations, unlocks and progress. A batch signed at the same second goes too.
- **What stays:** the ID, its payments, subscriptions, tickets and links for payment. Rewards that follow from what stays
  (support, joining IDs) are counted again from it.
- **Nothing comes back.** The receiver remembers the latest `At` of an ID and drops every batch it covers, whenever it
  arrives: one that waited on an edge, was sent again or is replayed. The sender gets `202`, so that it stops sending it.
- **Later batches count as new.** An erasure repeated, or arriving after a later one, changes nothing: its `At` covers
  nothing that is still there.
- **Merges:** the erasure of an ID covers its own batches and those of every ID merged into it by then. An erasure of the
  source from before the merge goes on covering the source's batches, not those of the target.
- **The sender** drops what it has not sent yet, signs its next batch at a later second than the erasure, also after its
  clock was set back, and goes on with `seq`. Switching statistics off sends nothing and erases nothing.

## Answers

`202` with `Accepted{serverTime, accepted: true, dropped}`. Otherwise `ErrorResponse{serverTime, error, into,
retryAfter, dropped}` where `error` is an `ErrorKind` and `ErrorKind.Status()` its HTTP status: `signature` and
`clock` 401, `merged` 409 (with `into`), `deleted` 410, `too_large` 413, `shape` 422, `rate_limited` 429 and
`unavailable` 503 (with `retryAfter` in seconds). `DecodeAnswer` reads an edge's answer on the instance's side: at
most 8 KiB, strict, the kind must match the status, `retryAfter` within 0 to 7 days, and `into` must be a valid
ID, returned in its canonical `pop1…` form.

## Registry and bounds

The closed list of keys. A new key is a change here and in both consumers (MOD-9). `TestBoundsDocumented` keeps the first
four columns equal to the code. `KeySection`, `KeyPhoneFault`, `KeyAgentFault` and `KeyAgentTokens` give the key of a
member of a family and refuse any other word. Tokens, in `agent.tokens.*` and in `models`, are those that went in and came
out, without those read from a cache; the same tokens stand in both. The bound of a model is that of `agent.tokens.*`.

| Key | Kind | Bound per day | Rounded | What |
| --- | --- | --- | --- | --- |
| `agent.day` | flag | 1 | - | An agent finished an answer in a chat a person began; not a task, a repair, a failed or a stopped chat |
| `agent.tokens.anthropic` | counter | 500000000 | up to 10000 | Tokens with a key of this maker |
| `agent.tokens.antigravity` | counter | 500000000 | up to 10000 | Tokens through this agent with its plan |
| `agent.tokens.claude` | counter | 500000000 | up to 10000 | Tokens through this agent with its plan |
| `agent.tokens.codex` | counter | 500000000 | up to 10000 | Tokens through this agent with its plan |
| `agent.tokens.compatible` | counter | 500000000 | up to 10000 | Tokens with a key for any other server of the same interface |
| `agent.tokens.copilot` | counter | 500000000 | up to 10000 | Tokens through this agent with its plan |
| `agent.tokens.gemini` | counter | 500000000 | up to 10000 | Tokens with a key of this maker |
| `agent.tokens.openai` | counter | 500000000 | up to 10000 | Tokens with a key of this maker |
| `agent.tokens.other` | counter | 500000000 | up to 10000 | Tokens through anything else |
| `backups.away` | flag | 1 | - | A finished backup lies outside this server |
| `backups.failed` | flag | 1 | - | A planned backup failed |
| `backups.made` | flag | 1 | - | A backup of Popcan or of the phone was finished |
| `backups.moved_in` | flag, once ever | 1 | - | This server began from a backup of another one |
| `backups.moved_out` | flag | 1 | - | A file for another server was made |
| `backups.restore_dropped` | flag | 1 | - | A restore that waited for the restart was cancelled |
| `backups.restored` | counter | 4 | exact | A backup was put back and is in use |
| `chats.started` | counter | 200 | up to 5 | Chats a person began |
| `fail.agent.key-refused` | flag | 1 | - | Connecting a model with a key failed: the maker refused the key |
| `fail.agent.model-needed` | flag | 1 | - | Connecting a model with a key failed: the maker lists no model to start with |
| `fail.agent.provider-busy` | flag | 1 | - | Connecting a model with a key failed: the maker was busy |
| `fail.agent.provider-failed` | flag | 1 | - | Connecting a model with a key failed: the maker did not answer or failed |
| `fail.phone.download` | flag | 1 | - | The phone should be on and is down: its image could not be downloaded |
| `fail.phone.engine` | flag | 1 | - | The phone should be on and is down: the container engine did not start it or does not answer |
| `fail.phone.exited` | flag | 1 | - | The phone should be on and is down: it stopped by itself |
| `fail.phone.host` | flag | 1 | - | The phone should be on and is down: the machine lacks what Android needs (`binder`) |
| `fail.phone.memory` | flag | 1 | - | The phone should be on and is down: its memory ran out |
| `fail.phone.refused` | flag | 1 | - | The phone should be on and is down: the container engine refused to start it |
| `fail.phone.silent` | flag | 1 | - | The phone should be on and is down: it runs but has not answered for 15 minutes |
| `fail.phone.space` | flag | 1 | - | The phone should be on and is down: the disk is too full for its image |
| `inbox.app_notes` | flag | 1 | - | A notification of the phone reached the Inbox |
| `inbox.replies` | flag | 1 | - | A notification was answered from the Inbox |
| `look.changed` | flag | 1 | - | Another look was chosen |
| `machines.count` | gauge | 16 | exact | Machines of this Popcan, the one with the panel among them |
| `net.rules` | flag | 1 | - | Rules for the phone's internet were saved and at least one exists |
| `panel.small` | flag | 1 | - | The panel was opened in a narrow window |
| `panel.wide` | flag | 1 | - | The panel was opened in a wide window |
| `phone.apps` | gauge | 500 | up to 5 | Apps on the phone without Android's own |
| `phone.comebacks` | counter | 4 | exact | The phone was up again by itself after the machine restarted |
| `phone.log_opened` | flag | 1 | - | The phone's log was opened |
| `phone.ready_minutes` | counter | 1440 | down to 60 | Minutes the phone was up and answered |
| `phone.rollbacks` | counter | 4 | exact | A new image failed and the old one came back |
| `phone.takeovers` | flag | 1 | - | The owner took over a screen an agent or a skill held |
| `phone.updates` | counter | 4 | exact | The phone runs on a new image and kept its data |
| `phone.watch_minutes` | counter | 1440 | up to 10 | Minutes somebody had the picture or sound open, a guest with a link too; two viewers count once |
| `repairs.done` | counter | 100 | exact | Repairs of skills that ended |
| `repairs.fixed` | counter | 100 | exact | Repairs after which the run passed |
| `section.achievements` | flag | 1 | - | The owner opened this section |
| `section.agentdata` | flag | 1 | - | The owner opened this section |
| `section.apps` | flag | 1 | - | The owner opened this section |
| `section.backups` | flag | 1 | - | The owner opened this section |
| `section.browsersessions` | flag | 1 | - | The owner opened this section |
| `section.calendar` | flag | 1 | - | The owner opened this section |
| `section.calls` | flag | 1 | - | The owner opened this section |
| `section.contacts` | flag | 1 | - | The owner opened this section |
| `section.data` | flag | 1 | - | The owner opened this section |
| `section.files` | flag | 1 | - | The owner opened this section |
| `section.home` | flag | 1 | - | The owner opened this section |
| `section.hosting` | flag | 1 | - | The owner opened this section |
| `section.inbox` | flag | 1 | - | The owner opened this section |
| `section.mail` | flag | 1 | - | The owner opened this section |
| `section.network` | flag | 1 | - | The owner opened this section |
| `section.news` | flag | 1 | - | The owner opened this section |
| `section.pages` | flag | 1 | - | The owner opened this section |
| `section.phone` | flag | 1 | - | The owner opened this section |
| `section.settings` | flag | 1 | - | The owner opened this section |
| `section.skills` | flag | 1 | - | The owner opened this section |
| `section.support` | flag | 1 | - | The owner opened this section |
| `section.tasks` | flag | 1 | - | The owner opened this section |
| `section.usage` | flag | 1 | - | The owner opened this section |
| `section.vault` | flag | 1 | - | The owner opened this section |
| `section.wallet` | flag | 1 | - | The owner opened this section |
| `server_apps.count` | gauge | 100 | exact | Server apps installed |
| `setup.step.access` | flag, once ever | 1 | - | The owner answered this step for the first time |
| `setup.step.agent` | flag, once ever | 1 | - | The owner answered this step for the first time |
| `setup.step.allow` | flag, once ever | 1 | - | The owner answered this step for the first time |
| `setup.step.backups` | flag, once ever | 1 | - | The owner answered this step for the first time |
| `setup.step.power` | flag, once ever | 1 | - | The phone answered for the first time |
| `setup.step.services` | flag, once ever | 1 | - | The owner answered this step for the first time |
| `setup.step.stash` | flag, once ever | 1 | - | The owner answered this step for the first time |
| `skills.count` | gauge | 500 | up to 5 | Skills without the examples Popcan brings |
| `skills.runs` | counter | 10000 | exact | Runs of skills that ended well or failed; not cancelled ones or those that never began |
| `skills.runs_ok` | counter | 10000 | exact | Those of them that ended well |
| `tasks.runs` | counter | 5000 | up to 10 | Tasks that started by themselves, by time or by a hook; not those started by hand |
| `used.calls` | flag | 1 | - | A call went through a connected number |
| `used.device_speech` | flag | 1 | - | Speech was written down on a device of the owner and not on the server; no reward counts it |
| `used.mcp` | flag | 1 | - | A program outside Popcan used its tools |
| `used.sms` | flag | 1 | - | An SMS went through a connected number |
