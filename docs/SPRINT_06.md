# S6 — initial index lifecycle

Added PostgreSQL content/document/revision schema, publication clock, durable publication events, fenced publication and revocation SQL contracts, bounded read-side revision registry with contiguous event handling and fail-closed freshness (30 seconds). Snapshot/confirmation times must originate from local monotonic timestamps at the start of authoritative reads.

Remaining: actual PostgreSQL adapter, atomic lease completion + revision persistence, production Zstd, Manticore writer and verification, event pump, origin-level revocation barrier, reconciliation, garbage collection and integration tests. No production guarantee until these are verified; SQL and new tests have not been executed in this iteration.
