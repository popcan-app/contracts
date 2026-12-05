# Plan

## Goals

- One place for every contract the product and the portal share, so neither copies the other (MOD-10).
- Stable, versioned, signed wire formats with fuzz targets and golden files (SEC-7, TEST-7, TEST-11).

## Non-goals

- Services, storage, networking, clocks. Those live in the product and in `cannery`.

## Phases

1. Scaffold from formula templates — done 2026-12-05.
2. `id` (prefix `pop`), `sign`, `ingest` v2, `bundle`, `paytoken`, `contractstest` — done 2026-12-05.
3. The Popcan server (popcan-app/popcan) and the portal use these contracts — in progress.
4. The join protocol (`popcan/join/1`, package `join`) between servers — done 2026-12-05; mesh control
   (`popcan/ctl/1`) — planned.
