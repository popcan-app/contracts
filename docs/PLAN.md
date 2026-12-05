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
4. The join protocol (`popcan/join/1`, package `join`) between servers — done 2026-12-05; mesh control
   (`popcan/ctl/1`) — planned.
5. Relay tickets (`relay`, moved from the portal with its API, contexts and vectors) and the relay map in the bundle
   — done 2026-12-05; the portal and the Popcan server switch to them next.
6. The DNS contract for `cans.page` (`dns`): DNS key, names, claims, updates, address table, probes, address state —
   done 2026-12-05; the per-name status envelope (`dns.OpenStatus`) and the fake edge's DNS routes — done 2026-12-05;
   the rest of the signed DNS registry stays in the portal (`internal/dnsreg`).
7. The sealed data export (`export`: request body, HPKE-sealed document of kind `export`, the signed read), join test
   vectors for reject, framing, accept preimage and refused tokens, an optional `preview` asset on catalog entries and
   variants, and the fake edge's identity routes and failure knobs — done 2026-12-05.
