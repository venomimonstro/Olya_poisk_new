# S11 — property ownership foundation

Added cryptographically random 256-bit ownership challenge, SHA-256 verifier, constant-time comparison, 24-hour expiry, exact HTTPS-origin scope, DNS TXT and exact-file proof validation, property/challenge schema with tenant-scoped read policy. No automatic subdomain inheritance. DNS proof only authorizes the exact configured HTTPS origin. File proof must use a dedicated Safe Fetch gate, reject redirects and cap body size before buffering.

Remaining: secure service role and write policies, membership checks and challenge consumption in a transaction, Safe Fetch adapter, rate limits, DNS proof rechecks and expiry/revocation, moderation, UI and scheduler integration. No verified property may be marked solely from a crawler or analytics event. Local exact-blob DNS/file proof tests, race/vet passed. See docs/VERIFICATION_2026-12-06_INDEX_WEBMASTER.md. PostgreSQL migration not run.
