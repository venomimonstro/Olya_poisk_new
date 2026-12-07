# S8 — publication-aware reciprocal rank and quality regression

Retrieve at most three distinct branches, at most 100 raw rows per branch, in the existing 500 ms overall context. Validate safe hits and exact scopes, collect unique revision references, reject inconsistent metadata even within the same branch, and check the publication registry before scoring. Only the distinct, authorized rows consume RRF positions within a branch. Keep the final registry check after selection. This is snapshot-based; no synchronous source-of-truth transaction is added, and rows filtered by the registry still consume the underlying retrieval limit. No extra network requests, no new dependencies or schema changes, no change to the lexical coefficients.

Local Go 1.23.2 temporary module with search, websearch, and the actual in-memory publication Registry and batch check: go test -race -count=1 -v ./... and go vet ./... PASS (21 top-level tests, 14 named subtests). Manticore adapter is tested against httptest, not a running engine. Existing correction files locally formatted differently from main. New engine and quality-test exact blob IDs:
- internal/search/engine.go e282332fea8f654a45d91ab9a05cbff449cbe2a9
- internal/search/quality_test.go f0982dcc9aab6477ac254b972813562be443f199

Two regression tests fail on the preceding engine (fc8127e4325288e1923e6eae58ef1f2a72e50aaa) and pass on the new one: noisy forbidden/stale/duplicate rows changed ranking, and inconsistent same-branch duplicate metadata was silently accepted. A third test verifies revocation between ranking and final output using the actual Registry.

Four synthetic judged queries (repair, laptop purchase, quoted flower delivery, model number) compare fixed mock retrieval order against the current lexical reranker. Each NDCG@3 goes from 0.5413 to 1.0000. These intentionally constructed fixtures are regression tests of the existing lexical features, not independent evidence of quality improvement versus the preceding engine or actual Manticore relevance.

Benchmark: go test -run '^$' -bench '^BenchmarkRanking300Candidates$' -benchtime=300ms -count=3 ./internal/search. On the local Xeon Platinum 8573C, 1.889–2.238 ms/op, approximately 439 KB allocated/op, 3138–3139 allocs/op. Includes local engine, fake retrieval, in-memory registry and selection. Excludes HTTP, SQL, disk and live corpus. This is not a VPS throughput estimate. Full Go 1.26 build, real corpus quality and operational benchmarks remain open. Production gate CLOSED.
