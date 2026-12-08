# A1 — Baseline and audit (initial tooling implemented; acceptance blocked)

## Actual blockers
Repository parent e0be8817c6b657106cec9166f8165ed2770e85d9 has go.mod with Go 1.26.0, pgx v5.13.0 and x/net v0.63.0 but no go.sum in the Git tree. Local environment: Linux, Go 1.23.2, Python 3.13.5, Node 22.16.0; psql/searchd unavailable. Direct git ls-remote failed with DNS resolution error. Do not change dependency versions or invent go.sum to circumvent this gate. Trusted connected Linux builder must review and resolve the graph, commit go.sum, then execute scripts/verify-local.sh. No live DB, Manticore, 100k/500k baseline or clean-install acceptance in this iteration. Production gate CLOSED.

## Physical storage audit
New scripts/storage_baseline.py is a local, read-only Linux staging instrument; no runtime service, database role, network, or schema changes. Select canonical, non-overlapping, quiescent component directories explicitly and supply the independently verified useful searchable document count. Example (paths and denominator are placeholders, not actual deployment values):

    python3 scripts/storage_baseline.py --confirm QUIESCENT_STAGING --component postgres=/srv/staging/postgres --component manticore=/srv/staging/manticore --documents 100000

Use a trusted stopped or immutable snapshot of staging paths; concurrent file mutation is outside the contract. Do not use on untrusted writable directories. Reports allocated bytes (st_blocks * 512, includes directories), apparent bytes, hardlink-deduplicated file count, filesystem size/free space and bytes per supplied document. Hardlinks across selected components are attributed to the first sorted label. Filesystem capacity and free space are per component and must not be summed across shared filesystems. It does not account for physical sharing of reflink extents, snapshots, filesystem metadata outside selected paths, unselected external backups or OS. Include each relevant persistent component once; PGDATA includes its own WAL unless separately mounted, so do not add overlapping subdirectories. Symlinks and cross-device traversal fail closed; account for external tablespaces and mounts in a separately reviewed layout. Separate permanent storage from WAL, temporary files, merge peaks and backups in the subsequent full audit. Count eligible searchable documents through reconciled registry/index evidence independently. No zero denominator, no partial success on errors. Bound 16 roots, 500k entries/30s default, configurable up to 2m/120s; elapsed checks between entries, not a hard kernel I/O deadline. No file content read, no path names in JSON.

## Verification
Local Python 3.13.5: python3 -m unittest -v (3 tests PASS; 4 named subtest cases in bounds test), python3 -m py_compile storage_baseline.py test_storage_baseline.py PASS. Isolated temporary fixtures for sparse files, hardlinks, overlapping roots, invalid denominator, entry exhaustion, root rejection, symlink and FIFO. Exact tested Git blobs 1c1711a653f51fb43e420c629f8bb05e3c0c2255 and fffd924f43cf8751148b89a652ef68cb8742849a. Existing verify-local.sh discovers test_*.py, so no change to build or install scripts is required. No live storage measurement or real performance claim.

## Next A1 work
1. Complete exact source build, dependency review, migration/role and HTTP integration audit; repair failures including pending S11 regressions before real corpus measurements.
2. Add scoped registry/index count reconciliation and per-relation PostgreSQL measurements, engine segment footprint, process/cgroup CPU/RAM/IO and bounded network/queue metrics. Keep snapshots consistent and privacy safe.
3. Run real staging baseline at 100k then 500k useful documents under concurrent search and ingestion, record corpus provenance, quality, disk peak, load and soak. Compare actual cost with budget. Only then accept A1 or allow dependent changes to pass their gates.

## Resource snapshot tool
Implemented bounded cgroup v2 diagnostics; see [A1_RESOURCE_BASELINE.md](A1_RESOURCE_BASELINE.md). No actual AIONET service workload measured; count reconciliation and staging remain pending.

## Index count evidence
Existing reconciliation now reports classified fully processed candidate counts; see [A1_INDEX_COUNTS.md](A1_INDEX_COUNTS.md). No live index denominator confirmed.

## Integrated staging evidence
See [A1_STAGING_RUNBOOK.md](A1_STAGING_RUNBOOK.md) for SQL snapshot, role, count/footprint consistency report, static frontier findings and remaining gates.

## Final initial implementation update
Streaming baseline report and obsolete-index detection added; see A1_STAGING_RUNBOOK.md. All 33 sprint rows now have initial source implementations. None VERIFIED. Remaining development gaps and all live gates are still mandatory; no claim of final completion. The source lockfile and full build remain blocked, and no actual 100k/500k run was conducted.
