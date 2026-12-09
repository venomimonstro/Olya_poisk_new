# Bug bounty review — 2026-12-09

Base 1807a2c7bd2dd843a2550470dae936a57bbbb0cd. Targeted authorized static review and local defensive tests; no live attacks, no complete penetration test, no proof that all vulnerabilities are eliminated.

## Corrections
- Reject ambiguous JSON duplicate keys (including Unicode case-fold aliases), non-object roots, malformed/trailing data, excessive nesting and token counts. Preserve strict unknown-field validation at internal/public request boundaries; external provider response shapes retain permitted extension fields.
- Apply to private crawler RPC requests/responses, commercial search requests, native/IndexNow sync JSON, extractive AI selection and Polza/payment responses.
- Require exactly one content-type header and no content-encoding headers on the relevant form/JSON routes; preserve previously existing auth, consent, quota and body limits.
- Reject inconsistent business search grants carrying a site origin.
- Move AI concurrency admission ahead of session database check, bounding concurrent GET and POST DB work. Saturation returns 429 with Retry-After. This may limit draft availability during paid requests; deliberate resource protection on small VPS.

## Evidence
Actual local Go 1.23.2 strictjson tests: race PASS, vet PASS, fuzz 10,380 executions PASS. Exact Git blobs listed in STATUS.md. Regression source added for RPC and sync duplicate fields, model selection and admission-before-DB. These full caller packages were not built or tested. No claim of exploited vulnerability, no CVSS score.

## Remaining acceptance
Full dependency-locked Go 1.26 build, SQL grants and migration integration, tenant boundaries, live session/OTP/SMTP tests, SSRF/DNS/network perimeter, independent signed installer/recovery, dependency scans and load/fault testing. No approved public launch. Existing 33 initial sprint implementations, 0 fully accepted. Request redacted independent bug bounty findings to verify specific reported defects against exact candidate.
