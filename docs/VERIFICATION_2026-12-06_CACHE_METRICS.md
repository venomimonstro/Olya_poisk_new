# Local verification: robots cache, budget deferral and metrics
Go 1.23.2 linux/amd64. Selected dependency-free packages in temporary local module; not full Go 1.26 checkout.
go test -race -count=1 -v ./... and go vet ./... PASS in local cache-check module (10 top-level tests, 14 named subtests, plus table cases).
Updated source blobs verified against commit 558aa378b796c8c4e76835e6e1cf58865fa18d8c:
- crawlrun/runner.go 896f548a0effdf7f422e20e1db2c3dc456686f2c
- crawlrun/cache.go cb8c66475aa5a03dad263400d2e1f17adc66fb9a
- crawlrun/cache_test.go 2d59fbaadfa859514155c44e180935fcea1d3531
- fetchrpc/rpc.go a337c378448a4907d7ef5c666365223b53c7d79f
- crawlpolicy/outcome.go 06e533a8195ff19ccdd90fcb9515e10aaa7cfedc
- crawlpolicy/outcome_test.go 35c2db0dfa1276c68213b5de17b5d576e62ac7b4
New tested cache_flow_test.go blob 556e613b5a7afac32893cdd546eb9a590eff814c.
Cache flow uses fake authority/remote; verifies cache hit saves one network request, denial prevents page fetch, miss saves policy, cache failure fails closed. Tests cover lifetime and budget-deferred policy. No actual SQL cache, quota or attempt refund transaction tested.
Metrics collector exact files at commit 119893df4b9d399a9fc0935f845c482d35be6ce9: collector.go 72d047e0b22b9d9c1a111095accfecaf58779957, collector_test.go 17a843c233b2e483eda479c3fc3816782819f3d2. GO111MODULE=off go test -race -count=1 -v collector.go collector_test.go and go vet same files PASS (1 test, 8 cases).
Full build, SQL, live engines, deployment and real traffic remain unverified. Production gate closed.
