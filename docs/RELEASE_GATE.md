# Launch Gate — CLOSED

No public production installation, commercial payment or AI spending is authorized by the current state.

## Required first private staging milestone
1. Trusted connected Linux builder: patched Go compatible with go.mod, C compiler/libzstd-dev, Node, Python. Resolve and review module graph; generate and commit go.sum; run scripts/verify-local.sh with no CI. Fix every failing test; run dependency vulnerability scans with current databases.
2. Dedicated clean staging PostgreSQL cluster, compatible Manticore with verified auth/roles, TLS and systemd. Apply 38+ uniquely numbered core migrations through scripts/migrate.py (see MIGRATION_NUMBER_REPAIR.md before using a manually migrated DB), provision roles and credentials separately, test all negative SQL permissions. PostGIS is optional.
3. Approve an explicitly permitted small source corpus and seed URLs via oly-seed. Run real fetch -> robots -> parsing -> storage -> writer -> publication -> search. Assert revocation, retries, expiry, budget, 304 behavior, noindex and failed-write recovery on actual processes. No public external listener.
4. Benchmark true corpus quality and performance: 10k+ lawful pages for lab; 1500 independently judged queries; 500k documents, 20 QPS, 2h load, 24h soak with crawler and other processes. Run external port/isolation checks, restore encrypted offsite backup on clean host, validate exclusion replay and payment/account recovery. No P0/P1.

## Product functions still incomplete
- S1: signed ZIP staging and atomic binary activation implemented and locally tested in temporary directories; full automatic installer and live systemd activation; crawler UID egress rules generated, fixed resolver wired, kernel/packet checks and full host firewall remain; TLS/WireGuard/admin setup, backup/check/isolated restore tooling implemented; real encrypted offsite backup, recovery and exclusion replay unverified.
- S2/S11: AIONET ID, session-scoped projects, team invitations/roles/revocation, DNS proof and initial dashboards implemented in code. Real SQL/SMTP/HTTP tests, edge rate limits, provider egress, invitation cancellation/retention, owner transfer, broader account audit and lifecycle remain (S2). S11 DNS-only profile implements property moderation, durable review history, explicit renewal, expiry, backlink reports; HTTP-file proof/continuous rechecks not enabled; live acceptance pending.
- S3–S6: source operator CLI and missing-outbox repair/replay implemented; source management UI; bounded same-origin sitemap tree scheduling and weekly rotation/limited lastmod hint implemented (live SQL, larger streaming files/raw gzip and confidence calibration pending); durable revision-bound validators/304 and origin cooldown implemented (SQL acceptance pending); paused queue lifecycle and coverage reporting implemented; S5 headings/CMS hints persisted in revisions and heading field forwarded to index (local subset tests only); structured entity extraction, bounded CMS/headings and JSON-LD page hints persisted in revisions (document package tests pass; actual HTML/SQL/engine composition remains unverified); graph extraction, engine reconciliation and stale row cleanup, resource benchmarks.
- S7–S10: correction/expansion, language/quality calibration, complete SiteRank, Coverage, product UI and safe cache.
- S12: Counter creation/key registration and scoped daily reports implemented in code. Counter/key state UI, per-key reports, installation snippet and edge configuration implemented; actual HTTPS activation, SQL/HTTP/retention integration and measurement quality acceptance remain.
- S13–S14: business import operations, Growth Engine, API runtime/key issuance/manual plans now in code; actual runtime/SQL tests, verified payment provider, webhook/idempotency/reconciliation remain.
- S15: Wordstat, generative answer quality beyond extractive mode, authenticated AI endpoint and per-user limits, provider billing caps and reconciliation.
- S16: map interface, licensed tile provider, organization source import and spatial load tests.
- S17–S19: capacity/security/fault/restore evidence, signed release, complete deployment rehearsal and production gate.

Status is not a percentage; IN_PROGRESS means code exists, not acceptance. Do not mark VERIFIED until evidence exists. No external credentials, personal data or secret keys in Git.

## Architecture modernization gate
[A1–A13](RESOURCE_EFFICIENT_SEARCH.md) is mandatory for the resource-efficient profile. A1 is the next architectural milestone and requires the existing private staging gate first. Engine/format changes require a measured comparison, negative policy/security tests, rollback and unchanged product contracts. A13 must record actual supported capacity and economics at each reached stage; 10–20m is not a release claim unless measured. No public release based on a documentation update or isolated tests. All existing acceptance conditions remain in force.
