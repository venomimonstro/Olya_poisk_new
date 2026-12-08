# A6/A7/A11 — isolated architecture experiments

A1 live gate remains blocked. No production path, SQL, permissions, or new runtime dependency changed. Existing search.Backend.Retrieve and indexwriter.Index.WriteVerified are the baseline contracts; do not replace them until capability, write/delete/reconcile, policy and quality tests pass.

## A6
Canonical positive monotonic delta-uvarint postings payload, max 1m IDs per call, decoder validates count, ordering, canonical representation, overflow and trailing bytes. Not a durable segment format (no checksum/header/random-access index). Synthetic IDs at gap 3: 100000 IDs, 800000 bytes fixed-width uint64 vs 100000 encoded bytes (87.5% payload reduction), lossless roundtrip. Does not measure real postings, term dictionary, positions, metadata, index storage or CPU tradeoff. Next: compare real gap distributions, blocks, checksums, Elias–Fano and compression levels.

## A7
CompareTopK bounded comparison (<=100 revision IDs, unique positive IDs), reports common IDs and exact positions. It is not NDCG or a live comparison of Manticore/Tantivy/PISA. Next: versioned capabilities and engine adapters, same snapshot and query analyzer, independent judgments, update/delete/revoke and recovery experiments.

## A11
Shadow Governor recommends optional worker count 0..32. Illustrative, uncalibrated thresholds: invalid sample or disk free <15% => pause optional starts; CPU/memory >=85%, IO pressure >=20%, or search P95 >=400ms => halve; three consecutive healthy samples (CPU <=60%, memory <=65%, IO <=5%, disk free >=25%, search P95 <=250ms) => increase one. These thresholds and consecutive sample count are engineering choices for the experiment, not verified VPS policy. Upstream must supply complete fresh normalized telemetry; no runtime wiring, timestamp validation or actuator, no changes to critical revocation/recovery. Next: fixed sample period, actual telemetry adapter, hysteresis/cooldown calibration, fault/oscillation tests, staged control with ADR and rollback.

## Verification
Local Go 1.23.2, exact isolated new files: GO111MODULE=off go test -race -count=1 -v and GO111MODULE=off go vet passed, 3 tests. Postings synthetic result above; invalid data, duplicate IDs, comparison bounds, governor overload/recovery/disk/NaN tested. Full package/project build and live engine tests not run. Production gate CLOSED.
