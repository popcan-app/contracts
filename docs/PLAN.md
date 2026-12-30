# Plan

## Goals

- One place for every contract the product and the portal share, so neither copies the other (MOD-10).
- Stable, versioned, signed wire formats with fuzz targets and golden files (SEC-7, TEST-7, TEST-11).

## Non-goals

- Services, storage, networking, clocks. Those live in the product and in `portal`.

## Phases

1. Scaffold from formula templates — done 2026-12-05.
2. `id` (prefix `pop`), `sign`, `ingest` v2, `bundle`, `paytoken`, `contractstest` — done 2026-12-05.
3. The Popcan server (popcan-app/popcan) and the portal use these contracts — in progress.
4. The join protocol between servers — done 2026-12-05, removed 2026-12-24 (DECISIONS 23).
5. Relay tickets and the relay map in the bundle — done 2026-12-05, removed 2026-12-24 (DECISIONS 23).
6. The dynamic DNS contract (`dns`) — done 2026-12-05, removed 2026-12-30 (DECISIONS 25).
7. The sealed data export (`export`: request body, HPKE-sealed document of kind `export`, the signed read), an optional
   `preview` asset on catalog entries and variants, and the fake edge's identity routes and failure knobs — done 2026-12-05.
8. Bundle, state and export that can grow; flags, cohorts, edges, minimum version and audience removed from the bundle —
   done 2026-12-30 (DECISIONS 26, 27).
9. The new list of counters, labels of the server and models of a day in `ingest` — done 2026-12-30 (DECISIONS 28).
10. The signed erasure of statistics that keeps the ID — done 2026-12-30 (DECISIONS 29).
11. Models with prices, and advice, in the bundle — done 2026-12-30 (DECISIONS 30).
12. The public API: the list of models, with an OpenAPI document (`publicapi`) — done 2026-12-30 (DECISIONS 31).
13. `channel` removed from the bundle; locales with script and region, an odd one dropped by readers — done 2026-12-30
   (DECISIONS 32).
14. Help in the bundle and `waiting` in the state — done 2026-12-30 (DECISIONS 34).
15. `tickets`: letters to support and the box with the answers — done 2026-12-30 (DECISIONS 35).
16. Letters and boxes at the fake edge, and a fake desk that answers — done 2026-12-30 (DECISIONS 36).
17. `speech`: messages, offer and cuts for speech on a device; `captions` in `calls` — done 2026-12-30 (DECISIONS 37).
