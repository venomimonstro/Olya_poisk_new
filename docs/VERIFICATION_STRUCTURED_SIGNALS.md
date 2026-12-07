# S5 structured evidence and revision checks
Current code at fd5c5a96383c847a568f82aa650be4fc8be46c9e. Complete internal/document package copied exactly to a local temporary directory, Go 1.23.2. GO111MODULE=off go test -race -count=1 -v . and GO111MODULE=off go vet . PASS (8 tests: TestPrepare, TestEntityGuard, TestCMSDetector, TestMetadataRevision, TestStructuredRevision, TestStructuredEvidence, TestStructuredReject, TestStructuredLimits). Git blob hashes matched for every file in the package:
- document.go 604487f6139d78cae14489bf5f1287a964a2b087
- document_test.go ed05d6f03343ba214db377a00d1167b55973aadc
- signals.go 5306a18a0aeba54213a0aad9b5319414ef2a4a09
- signals_test.go f15bd18dfc93925030ed4d5b60d897d022cb3e08
- structured.go aeeaadc731690ed3429e5650e2d2a009ff29b566
- structured_revision_test.go 68d446661f103b2fb547929f18236a33ba6a4e7e
- structured_test.go f3aa341b0cf7bdb96a2cac590691dcfad1983a55
The tests validate schema context, block and recursion limits, malformed/duplicate JSON, origin-scoped product hash, ambiguous product identity, metadata-sensitive revision hash, preserved body deduplication and near-duplicate review guard. They are not live HTML or database tests. HTML integration tests added but not run: proxy.golang.org DNS failed, Go 1.26/x/net dependency unavailable, no PostgreSQL executable. The Git tree contains 39 contiguous unique core migration numbers; SQL was not executed. No search engine, external source, or production instance accessed. Production gate CLOSED.
