# Multi-perspective resource and stability review

Base bcf9a7764600b7554f2dfe72e832d5b8074a64f8. Six review perspectives simulated in one source review; no claim of external experts or independent certification.

## Fixed defects

1. SRE: a required supervised service returning nil before cancellation was treated as successful process shutdown; Restart=on-failure could then leave it stopped. Return an explicit failure, cancel peers, retain child errors, reject empty/nil service groups. Normal parent cancellation remains clean.
2. Database/architecture: full publication snapshot previously retained the invalid registry allocation and copied a freshly constructed PostgreSQL map. Release invalidated map immediately while preserving version fence, and transfer only the concrete PostgreSQL adapter's private map. Public Replace and other Source implementations still copy defensively. Validate all entries, capacity and freshness, including after validation. No relaxation of revocation, publication gap or clock rollback checks. No forced garbage collection or changed registry capacity.

## Remaining findings by discipline

| Perspective | Finding and next verification |
|---|---|
| Search architecture | Default registry_limit 500000, hard cap 3000000. No evidence for 10–20 million on one VPS. Full snapshot on backlog >1024 must be measured; evaluate bounded catch-up with fail-closed serving before any change. |
| Relevance/performance | Optional spelling probes and quality reranking can multiply work; preserve 500 ms total deadline and exact API semantics. Measure per-stage P95 under mixed unique/repeated queries before tuning. |
| Crawler | Existing bounded transport, DNS checks, adaptive control and robots cache are useful; actual leases, retries, refresh and CPU/disk contention need integration tests. Do not increase concurrency blindly. |
| Database | Snapshot query and publication event batch path inspected, no EXPLAIN ANALYZE available. Measure DB transaction time, WAL, vacuum and index bloat under real corpus before adding indexes. |
| Security | Preserve fail-closed publication and prior strict JSON/identity/egress protections. No live penetration test or dependency scan in this increment. |
| SRE | Validate process exit and restart on host; retain bounded queues and existing resource limits. Need actual fault/reboot/restore tests and P95/P99/RSS measurements. |

## Measured evidence

Go 1.23.2 isolated tests: 9 test functions PASS with race detector; vet PASS. Registry/synchronizer tests include actual PostgreSQL adapter source (not a live database). Exact tested blob hashes in STATUS.md. Three benchmark runs on local Xeon Platinum 8573C, 500000 entries, map allocated outside measurement: copy median 61.10 ms, transfer 6.72 ms, additional allocations 20102360 B vs 0 and 17 vs 0 allocs/op. This is one replacement stage, not whole index ingestion, peak RSS, or search end-to-end performance. No extra server or service expense. Benefits depend on garbage collection and workload. Full Go 1.26, go.sum and real staging remain unavailable. No public release approval.
