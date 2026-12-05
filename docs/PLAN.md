# Plan

## Goals

- One place for every contract the product and the portal share, so neither copies the other (MOD-10).
- Stable, versioned, signed wire formats with fuzz targets and golden files (SEC-7, TEST-7, TEST-11).

## Non-goals

- Services, storage, networking, clocks. Those live in the product and in `cannery`.

## Phases

1. Scaffold from formula templates — done 2026-12-05.
2. `id` (moved from Molo's `moloid`, prefix `pop`), `sign`, `ingest` v2, `bundle`, `paytoken`, `seamtest` — done 2026-12-05.
3. Molo/Popcan replaces `moloid` and `hubapi` with seam — planned (the portal plan's P7).
