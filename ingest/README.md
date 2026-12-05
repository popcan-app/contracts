# ingest

The instance → edge contract, v2: the batch envelope, its closed counter and gauge registry, the plausibility bounds
per key and day, the edge's answers and the limits. Pure: no I/O, no clock (dates are checked against a `now` the
caller passes).

## Wire format

`POST /v2/batches`, signed by the ID's key with `sign.SignRequest` (context `popcan-ingest-v2`) over the bytes on the
wire, so an edge verifies before it inflates or parses. The body is JSON, optionally `Content-Encoding: gzip`:
`testdata/batch.golden.json` is the reference encoding.

| Field | Rule |
| --- | --- |
| `v` | `2` |
| `instance` | `in_` and 8 to 32 of `[a-z0-9]` |
| `seq` | at least 1; the edge drops a repeated `(id, instance, seq)` |
| `server.version` | 1 to 32 printable ASCII characters |
| `server.bundle` | the bundle version the instance holds, at least 0 |
| `server.channel` | 1 to 16 of `[a-z0-9-]` |
| `days` | 1 to `MaxDays` (90) days, each date `YYYY-MM-DD` once |
| `days[].counters` | known counter keys with values above 0 (deltas for that UTC day) |
| `days[].gauges` | known gauge keys with values of at least 0 (maxima for that UTC day) |

## Guarantees

- `Inflate` accepts identity and gzip only, refuses more than `MaxCompressed` (16 KiB) compressed and stops reading at
  `MaxBody` (64 KiB) decoded, so a gzip bomb costs at most 64 KiB. Bytes after the first gzip member are ignored.
- `Decode` refuses more than `MaxBody`, rejects unknown fields at every level of the envelope, trailing data, floats
  and out-of-range integers. Unknown counter or gauge keys, and keys in the wrong map, are removed and returned as
  `dropped` (sorted, unique, at most 64), never an error. Then it runs `Validate`.
- `Validate` returns a `*ShapeError` naming the field (matches `ErrShape`); `ValidateDates(now)` rejects a day more than
  one day ahead of `now` or more than 90 days behind it (`ErrDate`).
- `Clip` brings one day within the bounds below, in place, and returns the clipped keys sorted. Bounds are per
  instance and UTC day. Per-device bounds multiply by that day's `devices.count` (missing or 0 counts as 1, capped at
  256). `devices.shade_only` never exceeds `devices.count` (missing counts as 0); `screen.minutes_landscape` never
  exceeds `screen.minutes` when both are present. Negative values clip to 0. Unknown keys are left alone.
- Errors carry field names only, never values (SEC-3). Nothing here panics on any input (fuzzed: `FuzzDecode`,
  `FuzzInflate`, `FuzzDecodeAnswer`).
- Every output is deterministic: `dropped` and clipped keys are sorted, maps encode in key order.

## Answers

`202` with `Accepted{serverTime, accepted: true, dropped}`. Otherwise `ErrorResponse{serverTime, error, into,
retryAfter, dropped}` where `error` is an `ErrorKind` and `ErrorKind.Status()` its HTTP status: `signature` and
`clock` 401, `merged` 409 (with `into`), `deleted` 410, `too_large` 413, `shape` 422, `rate_limited` 429 and
`unavailable` 503 (with `retryAfter` in seconds). `DecodeAnswer` reads an edge's answer on the instance's side: at
most 8 KiB, strict, the kind must match the status, `retryAfter` within 0 to 7 days, and `into` must be a valid
ID, returned in its canonical `pop1…` form.

## Registry and bounds

The closed list of keys. A new key is a change here and in both consumers (MOD-9). `TestBoundsDocumented` keeps this
table equal to the code.

| Key | Kind | Bound per day |
| --- | --- | --- |
| `apps.installed` | counter | 1000 |
| `backups.exported` | counter | 100 |
| `backups.imported` | counter | 100 |
| `clients.paired` | counter | 100 |
| `clients.pwa_installs` | counter | 100 |
| `clipboard.syncs` | counter | 10000 |
| `dev.crashes_viewed` | counter | 10000 |
| `dev.frida_runs` | counter | 10000 |
| `dev.logcat_opens` | counter | 10000 |
| `dev.routes_simulated` | counter | 10000 |
| `dev.traffic_rules` | counter | 10000 |
| `dev.webview_sessions` | counter | 1000 |
| `devices.count` | gauge | 256 |
| `devices.created` | counter | 256 |
| `devices.deleted` | counter | 256 |
| `devices.eco_minutes` | counter | 1440 × devices.count |
| `devices.image_updates` | counter | 16 × devices.count |
| `devices.online_minutes` | counter | 1440 × devices.count |
| `devices.reconcile_recoveries` | counter | 288 × devices.count |
| `devices.shade_only` | gauge | 256 |
| `devices.update_rollbacks` | counter | 16 × devices.count |
| `devices.wakeups` | counter | 288 × devices.count |
| `input.keys` | counter | 1000000 |
| `input.scrolls` | counter | 1000000 |
| `input.taps` | counter | 1000000 |
| `mcp.actions` | counter | 500000 |
| `mcp.agent_minutes` | counter | 92160 |
| `mcp.calls` | counter | 500000 |
| `mcp.takeovers` | counter | 10000 |
| `notifications.captured` | counter | 100000 |
| `notifications.digests` | counter | 1440 |
| `notifications.dismissed` | counter | 100000 |
| `notifications.forwarded` | counter | 100000 |
| `notifications.replied` | counter | 10000 |
| `panel.dark_theme` | counter | 1000 |
| `panel.mascot_pokes` | counter | 10000 |
| `panel.minutes` | counter | 11520 |
| `panel.sessions` | counter | 10000 |
| `screen.minutes` | counter | 11520 |
| `screen.minutes_landscape` | counter | 11520 |
| `screen.rotations` | counter | 10000 |
| `screen.sessions` | counter | 1000 |
| `screen.sessions_night` | counter | 1000 |
| `server.restarts` | counter | 1440 |
| `skills.created` | counter | 1000 |
| `skills.repaired` | counter | 10000 |
| `skills.runs_failed` | counter | 100000 |
| `skills.runs_ok` | counter | 100000 |
| `snapshots.created` | counter | 1000 |
| `snapshots.restore_cancelled` | counter | 1000 |
| `snapshots.restored` | counter | 1000 |
| `storage.critical_events` | counter | 1440 |
| `uptime.longest_device_minutes` | gauge | 576000 |
