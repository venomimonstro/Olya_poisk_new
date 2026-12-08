# Security hardening and interface update

Base commit: c1d92a0648cf5921c3312d34ce7fc83d9ac17182. Production gate CLOSED. Operator reports vulnerabilities in prior project version but has not supplied reproduction steps, affected endpoints or a redacted audit report. This is a targeted static source review and corrective increment, not independent penetration testing or proof that all vulnerabilities are fixed.

## Confirmed defects / risks addressed

- Private installer waited for HTTP 200 from /readyz although the search service actually returns 204 on readiness. Corrected contract.
- AI runtime had direct SELECT and column mutation privileges on budget and request ledger. New immutable migration 0070 introduces narrow SECURITY DEFINER reserve/finish functions, with fixed pg_catalog search path, validated inputs, serialized budget/ledger locking and fail-closed unknown-charge pause. Revokes the previous direct runtime privileges on fresh installs and upgrades. A compromised process can still lie about charges for requests it creates or misuse a stolen provider credential: independent provider-side hard spend cap, isolation of AI service and key, and reconciliation are mandatory. No claim of a provider-independent financial cap.
- Secret/config reading used a separate lstat/open sequence; hardened using one nonblocking no-follow file descriptor, regular-file and owner checks, strict permissions and no hardlinked secrets. Parent directories remain operator-managed; this is not a general untrusted filesystem sandbox.
- PostgreSQL startup verifies explicit CA, exact port/database aionet, role identity and lack of direct role membership; dedicated roles must not inherit privileges. Existing non-default database setups or group-readable credential files need review before upgrade.
- Private admin rejects non-loopback peers, mismatched Host, proxy forwarding headers, cross-site browser navigation and repeated Authorization. Do not publish it via Nginx; headers alone cannot prove traffic is not proxied. SSH forwarding remains intended. Existing CSRF/credential checks preserved.
- Fetch RPC rejects unexpected host, absolute-form or noncanonical empty-query requests, repeated Authorization/Content-Type and encoded bodies. Existing exact URL and network policy checks preserved.
- All prior security release gates remain in force. No network policy, auth or billing bypass added.

## UI and performance

Blue/cyan brand with small inline vector infinity mark, restrained CSS animation, reduced-motion support, desktop/mobile results with generated letter icon, domain/path and escaped title/snippet. No external favicon requests, heavy graphics or scripts. Real server-side retrieval timing displayed, not invented total corpus count. AI action is shown only when configured, transfers query to authenticated draft; GET makes no provider call. Explicit consent and POST still required. Current assistant is extractive single-turn, not an unrestricted multi-turn chat. Full Polza model administration, per-model accounting, configurable daily quotas and general conversation are still outstanding. 
Wordstat writes moved off response path into supervised 64-entry best-effort queue. No disk history added; same SQL allowlist remains. Overload can drop observations, not search results. Dropped count kept in memory, not yet exposed in ops report. Removes synchronous SQL wait up to its existing 100 ms deadline when Wordstat enabled, not an actual measured end-to-end speedup.

## Verification

Go 1.23.2 isolated race tests: 2 presentation helpers, 2 Wordstat observer tests (exact Phrase body extracted), 2 protected-file tests pass. The exact tested source hashes are recorded in STATUS.md. Chromium fixture: 20 viewport/theme cases, 320/375/768/1280/1920, light/dark, home/results, no overflow and reduced motion passed. This is not live Go template rendering.
Added regression source for RPC, admin, AI draft route and SQL budget probe. Full packages, actual migration, DB privilege checks and real installation not executed here. On a fresh isolated disabled/empty AI database after migration/provision, operator may run deploy/db/ai_budget_probe.sql using trusted admin psql with ON_ERROR_STOP=1; the script checks privilege denial and transaction accounting and rolls back. Never run on a live budget. Stop AI runtime before migration and deploy matching binary; do not edit old migration checksums.
Full Go 1.26 build and reviewed go.sum, database/search engine, independent security scan and load test remain missing. Need actual redacted pentest findings to reproduce operator-reported defects. No public launch, commercial activation or automatic spend enabled. 33 initial sprint implementations; 0 fully accepted.
