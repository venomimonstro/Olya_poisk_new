# AIONET — stabilization audit

Review base: c88169ad0c251d27e9baebda71112e7cfa9ea252. Production gate CLOSED. This is a bounded static source review, not a completed penetration test or a full repository build.

## Fixed defects

| Priority | Finding | Correction |
|---|---|---|
| High | Backup/recovery connection validation weaker than migration validation; a service profile could include hostaddr, options or other unsupported parameters. | Reuse strict single-host verified-TLS profile parser, reject ambient PG overrides and unsupported keys; preserve the separate empty restore target checks. |
| High | Startup error stopped the socket-activated fetch service before its socket, allowing reactivation; cleanup errors ignored. | Stop search/crawl/worker, then socket, then agent; keep egress boundary. Report failed stops and refuse successful cleanup claim. |
| Medium | Fresh install accepted any JSON object as successful stage result. | Validate seven stage-specific receipts, including reported flags and nonzero counts; refuse false success and stop subsequent steps. |
| Medium | Existing TLS certificate and private key checked separately, not for correspondence. | Check matching public keys via OpenSSL before TLS preparation success. |
| Medium | Private backup paths lacked owner check and canonical path protection. | Caller-owned private regular files/directories, no symlink components. Trusted immutable directories still required. |
| Medium | Backup wrote and fsynced files but did not fsync the new bundle and parent directories before returning success. | Sync directories before reporting success; propagate failure. |

Priorities are engineering assessments, not CVSS scores or confirmed exploitation. No new permissions, public endpoints, firewall changes or database schema modifications.

## Reviewed surface

Git tree: 825 entries including directories. 69 core migration names contiguous (filename check only, not SQL execution); 356 tracked release files under db/deploy/docs/scripts conform to archive path policy (not secret-content review). Selected source review: migration/provision/installer/bootstrap, signed ZIP and Ed25519 verification, Manticore/PostgreSQL setup, systemd/nginx, backup/exclusion recovery, URL normalization and fetch address/transport/RPC guards, search candidates/cache/pagination/template escaping, ID OTP/session/CSRF/SMTP, SQL role samples and selected SECURITY DEFINER functions, API authorization and billing/AI provider boundaries. No complete line-by-line review of every source file.

## Actual verification

Local Python: 7 tests PASS for exact helper source blobs in STATUS.md, including actual OpenSSL-generated valid and mismatched certificate/key tests, backup path and fsync failure, stage receipt and rollback order, DB profile restriction. py_compile PASS on these four exact helper/test files. Updated integration caller code and test_private_install regression were not executed as a full repository suite in this environment. Test fixtures are not server evidence.

## Remaining blockers

- Full Go build: Go 1.23.2 locally vs required 1.26; no reviewed go.sum; direct GitHub DNS failure, cannot clone exact repository to run whole suite. Do not fabricate lockfile or downgrade dependencies.
- No PostgreSQL/Manticore/Docker staging here; all 69 migrations, permissions, index publication, installer, systemd, firewall, TLS, real billing/AI, backup/restore and load need live integration and independent security verification.
- Existing remaining product features and experimental gates listed in RELEASE_GATE.md are unchanged. No live dependency vulnerability scan, external penetration test or proof of no P0/P1.

33 initial sprint implementations; 0 fully accepted; 33 require full verification. No new sprint numbering. No commercial or public launch.
