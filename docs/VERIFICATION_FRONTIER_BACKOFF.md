# S4 frontier cooldown adapter verification
Go 1.23.2 local temporary module, actual frontier backoff.go, store.go, queries.go and store_test.go copied from be0e570e1315820c2f5f60a2065ac7dca161e2e4. Git object hashes matched:
- backoff.go 02112aed9a4d6009eb31f471e5ba0f5babcb19f8
- store.go 53b4ed7e6717c4bd6b1b27defc9e30edc1527964
- queries.go e2002d73c9bf7973110cce21258b8d070d8b18f8
- store_test.go 9c033c78a97996af86277150493248821abea2d6
- new backoff_test.go adeea92fee7636ab878efa33314c848f5a34b1ea
go test -race -count=1 -v ./internal/frontier and go vet ./internal/frontier PASS (4 top-level tests, 6 named subtests; two new tests plus two existing). Scripted database/sql driver asserts cooldown origin/job lock ordering, policy and lease fences, ceiling rounding (600.001s -> 601s), rollback on refusal/expiry and denial before HTTP budget query. This validates adapter calls and compilation of selected files, not actual PostgreSQL semantics, indexes, permissions, lock timing, or query plans. Combined iteration: 6 sitemap/discovery tests, 18 crawlpolicy/crawlrun/fetch/RPC tests, 4 frontier tests; all selected local race/vet checks passed. Full Go 1.26 build and staging acceptance remain blocked. Production gate closed.
