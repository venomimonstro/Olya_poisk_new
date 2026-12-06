# S3/S4 incremental implementation

Added initial PostgreSQL frontier schema, bounded admission SQL, origin-first lease query, fenced completion and bounded expired-job recovery. Added conservative IP policy with mixed DNS answer rejection and tests.

Important limitations: SQL contracts not executed against PostgreSQL. Admission count scans are a correctness-first prototype and must be replaced with transactionally maintained counters if benchmarks show contention. One origin is conservatively reserved for 31 seconds per lease; optimize with fenced early release and per-request pacing before production. Missing: DB adapter, domain/IP budgets, robots gate, atomic result storage, requeue/retention, worker loop and HTTP transport. Address validation alone does not prevent SSRF; transport pinning and independent egress firewall remain mandatory.

No new test execution evidence. Production gate CLOSED.
