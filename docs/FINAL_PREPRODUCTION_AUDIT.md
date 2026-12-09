# Final pre-production review — 2026-12-09

Decision: NO-GO. Private staging only after a complete trusted build. Review base: 02033397b3650e629af1c798debd88442e52a1a4. Static review of selected release, deployment, search, AI, SQL privilege and edge contracts; not exhaustive code review, penetration test or a running-server acceptance. The tree contains 776 files, including 387 Go files, 159 Go test files, 26 Python test files and 70 consecutively numbered core migration files. Test file counts are not test execution results.

## Corrected in this increment

- Fresh installer inherits umask 077; mkdir(0755) under /opt/aionet and /etc/oly could produce 0700, blocking unprivileged runtime binaries, config and TLS CA access. Explicitly set intended modes only on newly created runtime directories; secrets remain 0700. Existing unexpected modes are refused, not silently widened. Review partial installations manually.
- Signed but incomplete packages could pass initial archive validation and become active. The install path now additionally checks all 11 binaries, minimum private installer scripts and their helpers, core templates, service units, role scripts, index schema and nonempty contiguous core migrations through 0070 before changing the active symlink. The check is deliberately a minimum package contract, not proof of SQL validity or executable behavior. Current installer requires baseline 0070 or newer; older already installed releases retain separate identical-schema rollback rules.
- The dedicated Manticore service was omitted from the release activation/rollback stopped-unit list. Added it.
- Core startup could report success even if an earlier service stopped while the final HTTP probes were running. Recheck all core service states before successful receipt.

## Actual test evidence

Isolated Go 1.23.2: four new helper tests passed under -race; go vet passed for the isolated helper package. Python 3.13.5: three new helper tests passed; py_compile passed. Exact helper and test source SHA-1 Git blobs are in STATUS.md. These tests cover modes with umask 077, refusing existing private directory widening and links, missing/empty install assets and migration gaps/duplicate ordinals. Updated caller wiring, signed release integration, systemd, actual PostgreSQL SQL and Manticore were not executed. All 70 migration names are contiguous in the Git tree. Attempt to bulk fetch and lexically inspect every SQL body hit connector call limit; no complete SQL lexical pass is claimed.

## Release-blocking evidence

| Priority | Gate | Current result |
|---|---|---|
| P0 launch blocker | Reproducible build and dependency integrity | go.sum absent, module requires Go 1.26.0, local Go 1.23.2; direct GitHub clone DNS failure. No full build/race/vet or current dependency vulnerability scan. |
| P0 launch blocker | Signed artifact and clean-host install | No generated verified signed ZIP or successful VPS install/upgrade/reboot/rollback evidence. |
| P0 launch blocker | Security and isolation | No independent live retest of operator-reported findings, no actual runtime SQL negative grants/tenant isolation/SSRF/CSRF/XSS/edge/firewall acceptance. AI migration 0070 unexecuted. |
| P0 launch blocker | Correct publication and recovery | No actual approved crawl-to-search end-to-end, revocation, reverse reconciliation, encrypted offsite restore or exclusion replay with observed RTO/RPO. |
| P1 launch blocker | Search quality and performance | No independently judged 1500-query dataset, actual 500k document corpus, 20 QPS 2h run or 24h soak. Existing local microbenchmarks do not prove end-to-end latency or 10–20m capacity. |
| P1 optional feature blocker | Commercial / AI / account / maps | No real payments, SMTP, legal dataset/tiles, provider-side spend cap or live AI accounting; keep disabled. Model management and multistep AI chat incomplete. |
| P1 launch blocker | Operations and privacy | Actual alerts, logs, reboot, incident response and release/rollback rehearsal, policies and legal review not evidenced. |

Priorities describe release blockers, not CVSS scores or confirmed exploited vulnerabilities. The production gate remains closed. No public services, commercial payments or AI spending authorized. 33 sprint rows have initial code; 0 fully VERIFIED, 33 await full acceptance. The number of undiscovered bugs is unknown.

## Execution order on trusted connected builder and private VPS

1. Resolve dependencies, review and commit go.sum, run scripts/verify-local.sh with compatible patched Go and all toolchain dependencies; run independent dependency/secret/security scans and fix failures.
2. Build and independently sign the release; verify package/source provenance. Install on a dedicated private VPS via docs/INSTALL_SERVER.md, verify nonroot runtime access, all 70 migrations and role assertions, admin auth and search smoke, actual network/firewall rules, restart/reboot/rollback.
3. Run permitted corpus and policy lifecycle end-to-end; independent quality, capacity and fault acceptance from RELEASE_GATE.md. Verify encrypted offsite restore on a separate clean host.
4. Reproduce and fix operator's redacted pentest findings, retest on the exact signed candidate. Collect all release evidence via scripts/release_review.py and independently review it; explicit launch approval only after all required gates pass. Keep optional paid or unfinished services disabled until separate acceptance. No public launch on the basis of this document.

The operator should not publish a previous vulnerable installation. If compromise is suspected, isolate that host, preserve evidence, revoke and rotate exposed credentials using a trusted system, then rebuild from a verified release.

## Follow-up startup and integration fixes (2026-12-09)

Review base: 5664ce8d81002bde12aba2b0f4e78d34e74befdc. Decision remains NO-GO for public production; private staging requires complete trusted build.

- Before activating a fresh release, check availability of the four fixed core loopback TCP ports (8080, 8090, 9308, 55432). No process is killed, no port reassignment. This is a point-in-time check, not reservation or firewall proof. Stage diagnostics expose only fixed stage names and redact subprocess errors/credentials. Signed package completeness now requires the new helper.
- ID home resumes an existing valid session using bounded backend authentication, clears an invalid/expired token, preserves a session cookie during transient backend errors, and does not show OTP login form to a verified active user. CSRF is generated before verification; if previous session revocation fails, best-effort bounded cleanup of the newly issued session is attempted. Repeated Content-Type is rejected. Actual SMTP, DB session and HTTPS browser tests remain required.
- Admin: authenticated /status overview, responsive CSS, fixed local policy-readiness probe with one-second timeout and no redirect/proxy, service/corpus data from existing trusted snapshot, explicit missing/stale state. Import reloads the registry; seed/review use POST-redirect-GET to reduce unintended resubmission. Installer requires dashboard and CSS to render. Snapshot directory creation now respects umask 077 and intended 0755 read access; collector includes source-admin, fetch socket and egress. Snapshot collection remains manual, with operator-reviewed actual budget parameters; no privileged action added to the web UI.
- Candidate cache copies bounded result strings outside its global mutex; insertion order, TTL, byte budget, and live publication checks remain. No end-to-end latency improvement claimed. Full cache regression and load test remain outstanding.

Actual isolated tests: 3 Python unittest tests passed (busy real local socket, safe diagnostics, semantic receipt failure); 2 Go race-tested helper test functions passed (session resume with exact existing credentials.go, and fixed readiness probe), go vet passed for both isolated helper packages. New integrated HTTP and archive regression tests were added but not executed. Exact helper blob identities are recorded in STATUS.md. Local Go 1.23.2, no psql/searchd, git clone DNS failure; go.sum absent. No live SQL, installer, full build, SMTP, load, reboot or security acceptance; 0/33 fully accepted. Do not treat this as completion of all admin features: AI model/budget controls, payments, user management and automatic infrastructure collection are not completed.
