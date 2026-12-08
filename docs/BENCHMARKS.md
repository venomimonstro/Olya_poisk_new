# Technology Lab

Run against an isolated Manticore instance bound to loopback. Record exact engine version, Go version, CPU/RAM, disk, OS, corpus provenance and SHA-256. Run both morphology profiles on the same corpus and queries. The JSON report includes corpus count, elapsed ingest time, query count, failures, p50/p95/p99 and nDCG@10/pooled recall@100. Sequential latency is not throughput. Smoke fixtures are synthetic and not a real quality benchmark.

Remaining S0 experiments: 10k+ lawful heterogeneous documents, exact forms/phrase/identifiers, English/mixed morphology, raw storage/TOAST and Zstd 1/3/6, physical Manticore bytes, RSS/cgroups, concurrent writes, cancellation, permissions, RT vs alternatives. Do not select production stack or mark S0 verified before running the relevant experiments. Record failures as failures, not zero-latency successes.

Storage lab measures independent frames, levels 1/3/6, compression/decompression time and verifies exact roundtrip. JSON includes input SHA-256 and libzstd version. It does not measure PostgreSQL TOAST, WAL, disk indexes or production CPU pressure. See docs/SPRINT_00.md.

## A1–A13 capacity and quality programme
Follow [RESOURCE_EFFICIENT_SEARCH.md, sections 9–10](RESOURCE_EFFICIENT_SEARCH.md): 100k, 500k, 1m, 5m, 10m, 20m useful searchable documents, stop at a failed resource or quality gate. Same lawful corpus and independent holdout, physical total and peak storage, CPU/RAM/IO/network, concurrent query/ingestion, freshness, p50/p95/p99 and errors, NDCG@10 and pooled recall@100, restore and cost. Existing 500k/20 QPS/P95 <=300ms API S17 gate remains; experimental P95 <=500ms at agreed larger profiles does not weaken it. No extrapolation from smoke fixtures. Record failed and unrun scenarios explicitly.

A1 local footprint tool: [docs/A1_BASELINE.md](A1_BASELINE.md). Use scripts/storage_baseline.py only on explicitly selected quiescent staging paths with an independently reconciled useful-document count. It measures selected allocated bytes, not an engine benchmark or proof of total capacity.

S0 sequential morphology comparison: scripts/lab_compare.py validates a common immutable corpus and qrels, runs the three lab profiles, rejects incomplete metrics and reports corpus hashes. See docs/SPRINT_00.md. Synthetic tests are not real quality or throughput evidence.
