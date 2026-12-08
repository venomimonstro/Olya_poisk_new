# S19 — production release preparation

Production gate CLOSED. Existing package_release.py builds an unsigned package only after the full verification gate; reviewed offline signer and independent olyctl verify remain mandatory. No production deployment or payment activation from this sprint.

## Release review
Run locally on a trusted private Linux review machine:
python3 scripts/release_review.py --bundle /private/review/bundle.json --artifact /private/review/aionet-1.0.0.zip --release-manifest /private/review/manifest.json --evidence-dir /private/review/evidence

All files must be caller-owned regular private files, no final symlink, JSON <=256KiB, report <=64MiB, artifact <=2GiB. Use trusted immutable private directories and synchronized clock. The script checks bytes, sizes, SHA-256, exact schema, commit and artifact identity, time window (30 days, maximum 5s future skew), failures and incidents. It never trusts missing evidence, never modifies a host, never opens production.

Bundle JSON schema 1 exact keys: schema, commit (40 lowercase hex source SHA), release_manifest_sha256 (64 lowercase hex), evidence (map gate name to SHA-256 of gate.json), month (below). Manifest format is the existing package_release.py schema 1. Each gate has a private gate.json envelope with schema=1, gate, commit, artifact_sha256, observed_at (timezone-aware ISO timestamp), passed (boolean), p0_p1 (nonnegative integer), report_sha256 (hash of gate.report). Each gate.report is the actual immutable reviewed evidence, not an empty file or assertion alone. The script checks report bytes, not its substantive claims; independent review of raw tests, artifact provenance and signatures is mandatory. Never use synthetic unit fixtures as evidence. Changed candidate requires fresh evidence for that candidate.

## Twelve gates
- build: reviewed Go dependency lock, full verification, dependency security audit, clean source.
- signature: signed manifest and independent trusted public key; olyctl verify, source-to-artifact provenance independently reviewed.
- install_upgrade_rollback: clean host, installation, upgrade, compatible rollback, migration proof.
- sql_roles: actual role denials, tenant boundaries and migration checksums.
- crawl_search: lawful crawl through publication, revocation and recovery, no policy leaks.
- product_contracts: account, Webmaster, metrics, business, API/billing, AI and maps; every enabled function accepted; disabled features documented, no commercial activation before approval.
- capacity_quality: A1/S0 baseline, S17/A13 actual corpus/load/soak/quality with >=500k documents and 20 QPS; no extrapolation as proof.
- security_faults: S18 ASVS, network, dependency, permission and fault tests.
- offsite_restore: independent encrypted offsite backup, clean host restore, verified RTO/RPO.
- exclusions: current authoritative exclusion replay and post-rebuild verification.
- operations: alerts, monitoring, staffing, DNS/TLS, maintenance, incident and stop/rollback runbooks.
- first_month: actual quote and cash budget review, no reliance on unconfirmed revenue.

Month exact keys (integer RUB): monthly_infra_rub (>0; compute, disk, network, backup, paid infrastructure/services), other_cash_cost_rub, one_time_rub, cash_available_rub, revenue_rub. Include all applicable launch cash expenses, tax/payment fees if applicable in scenario, avoid double-counting. Zero-revenue requirement = infrastructure + other cash costs + one-time costs. Scenario net = modeled revenue minus these costs. Conservative engineering decision: require <=5000 RUB recurring infrastructure and sufficient first-month cash with zero revenue. This is not a forecast or proof of profitability. Confirm operator inputs and any ongoing expenses independently.

Exit 0 means all supplied required gates are candidate-pass and budget/cash condition passes; not approval. Exit 1 missing/failed/stale evidence or budget shortfall. Exit 2 malformed or inconsistent artifact/evidence. Production authorization is always false; human release decision, all original gates and actual server tests are separate. Public launch, commerce and AI spend remain disabled.

## Tests
Python 3.13.5: 6 unit tests and py_compile PASS on exact Git blobs ac138af7f40f5861fa7d0b10fae9973bc1d269d2 (release_review.py) and 3c1f1e39db2cb66d23c82a659994b54f437735e8 (test_release_review.py). Tests use synthetic fixture bytes, no actual ZIP, signature, deployment or production proof. Full build and live environment not exercised. Initial S19 code handoff only.
