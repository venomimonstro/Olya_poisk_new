# Launch Gate — CLOSED

No public production installation, commercial payment or AI spending is authorized by the current state.

## Required first private staging milestone
1. Trusted connected Linux builder: patched Go compatible with go.mod, C compiler/libzstd-dev, Node, Python. Resolve and review module graph; generate and commit go.sum; run scripts/verify-local.sh with no CI. Fix every failing test; run dependency vulnerability scans with current databases.
2. Dedicated clean staging PostgreSQL cluster, compatible Manticore with verified auth/roles, TLS and systemd. Apply core migrations through scripts/migrate.py, provision roles and credentials separately, test all negative SQL permissions. PostGIS is optional.
3. Approve an explicitly permitted small source corpus and seed URLs via oly-seed. Run real fetch -> robots -> parsing -> storage -> writer -> publication -> search. Assert revocation, retries, expiry, budget, 304 behavior, noindex and failed-write recovery on actual processes. No public external listener.
4. Benchmark true corpus quality and performance: 10k+ lawful pages for lab; 1500 independently judged queries; 500k documents, 20 QPS, 2h load, 24h soak with crawler and other processes. Run external port/isolation checks, restore encrypted offsite backup on clean host, validate exclusion replay and payment/account recovery. No P0/P1.

## Product functions still incomplete
- S1: full signed automatic installer, firewall/egress enforcement, TLS/WireGuard/admin setup, backups and recovery.
- S2/S11: OLY ID OTP/session/SSR runtime added but needs real SQL/SMTP/HTTP tests, edge rate limits and provider egress configuration; project/account lifecycle, Webmaster challenge persistence, ownership moderation, dashboards and permission enforcement.
- S3–S6: source management UI, sitemap tree traversal, durable validators/304, graph extraction, index reconciliation and stale row cleanup, resource benchmarks.
- S7–S10: correction/expansion, language/quality calibration, complete SiteRank, Coverage, product UI and safe cache.
- S12: counter/key administration, verified ownership flow, dashboard reports, anti-abuse perimeter and retention integration.
- S13–S14: business import operations, Growth Engine, API runtime and key issuance, verified payment provider, webhook/idempotency/reconciliation.
- S15: Wordstat, generative answer quality beyond extractive mode, authenticated AI endpoint and per-user limits, provider billing caps and reconciliation.
- S16: map interface, licensed tile provider, organization source import and spatial load tests.
- S17–S19: capacity/security/fault/restore evidence, signed release, complete deployment rehearsal and production gate.

Status is not a percentage; IN_PROGRESS means code exists, not acceptance. Do not mark VERIFIED until evidence exists. No external credentials, personal data or secret keys in Git.
