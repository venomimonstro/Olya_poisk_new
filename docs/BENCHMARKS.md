# Technology Lab

Run against an isolated Manticore instance bound to loopback. Record exact engine version, Go version, CPU/RAM, disk, OS, corpus provenance and SHA-256. Run both morphology profiles on the same corpus and queries. The JSON report includes corpus count, elapsed ingest time, query count, failures, p50/p95/p99 and nDCG@10/pooled recall@100. Sequential latency is not throughput. Smoke fixtures are synthetic and not a real quality benchmark.

Remaining S0 experiments: 10k+ lawful heterogeneous documents, exact forms/phrase/identifiers, English/mixed morphology, raw storage/TOAST and Zstd 1/3/6, physical Manticore bytes, RSS/cgroups, concurrent writes, cancellation, permissions, RT vs alternatives. Do not select production stack or mark S0 verified before running the relevant experiments. Record failures as failures, not zero-latency successes.

Storage lab measures independent frames, levels 1/3/6, compression/decompression time and verifies exact roundtrip. JSON includes input SHA-256 and libzstd version. It does not measure PostgreSQL TOAST, WAL, disk indexes or production CPU pressure. See docs/SPRINT_00.md.
