# Local verification
Selected dependency-free source files tested on Go 1.23.2 and Node 22.16.0. No full Go 1.26 build.

- Discovery: go test -race -count=1 ./internal/discovery; go vet ./internal/discovery: PASS. Exact Git blobs links.go 4e4e419338197e12e67412d33c1bdcf35ecd9568, links_test.go fd284fe2de8c75147684bcbde41d58e8c99defa0.
- Metrics: GO111MODULE=off go test -race -count=1 -v collector.go collector_test.go script.go script_test.go; go vet same files: PASS (2 tests, including earlier 8 collector cases). Exact blobs collector.go fd3760e147f5232cf635ebce2a7e8f6ae99f64b4, collector_test.go 17a843c233b2e483eda479c3fc3816782819f3d2, script.go d7f33eaf1c89efd8c52c9e5059713c22c3a64be8, new script_test.go 897560fbf245aada48c4ff99b3ebd5ce9d108b19.
- node --test counter.test.cjs: PASS (2 tests using mocked fetch, not real browser). Exact counter.js c79799ed9b1a9bbaada7497ba5fefb588f7649c9, new counter.test.cjs 92d29199bb973999b70c738c931f7c8b1dac8711.
No live database, migrations, retention scheduling, HTTP perimeter, browser or full repo tests. Production gate CLOSED.
