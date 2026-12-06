# S4 local sitemap evidence
Go 1.23.2 temporary subset module. First go test -race -count=1 -v ./... and go vet ./... passed (17 top-level tests, 14 named subtests plus table cases) for selected fetch/RPC/runner/discovery/sitemap/crawlpolicy packages before adding routing test. Checked exact changed source and parser blob hashes against 99a87366370e4ebf8bda987a90c2d53db566dbe9:
- fetch/client.go 5343a79bcd6937883726e1b5e1c71dc1fc2c045c
- fetch/bounded.go f2e4fd6c60c53998626b4777df1b37e095e57343
- fetch/sitemap_test.go 3ab09b7dacbd496b26f269935dc420c7997d4567
- fetchrpc/rpc.go 9bf1c713da5b99073b174ae6c51f6baf07bf8406
- crawlrun/runner.go 49dbaacd6fb22552a9b839f56d92d9dd276d92a0
- crawlrun/runner_test.go f3a3ba0ba5f604ea9cbdfe449019925c60901f9f
- crawlrun/sitemap_test.go 59cb256a01810bd1653db3843d3805e9dd7bf782
- sitemap/parse.go 3d19edd77a2fed80053a13592005958d922046a7
- sitemap/sample.go 6f2d8065d7d9933e3f692973000737e53d4adce1
- sitemap/traverse.go ae0665eab0987c35a1c5bf611d34f70a04e33a24
- sitemap/traverse_test.go 7b1e2743b4e724604669592a9aec0f85c193a2f4
- discovery/links.go d08c3be708994a1a8a1824e8a05eaced1cd16265

Separate orchestration subset: go test -race -count=1 -v ./internal/servicerun and go vet ./internal/servicerun passed (3 tests, 3 named subtests), using exact crawl.go b82164fa15d6ab65815e9c68da57c37dcbcd386c, crawl_test.go 590c62136cc4550f3be5c323c8b5ac2e13a43dad, loop.go b5a95cf2a22d7065545c1e3273adc0e7dcadbe7e and new sitemap_test.go 74a36831dc039bddf0bda23fe4ea034f801f5326. For this subset only, ingest contains local stand-in type declarations matching Job/Receipt/ProcessResult; real parser and database dependencies are not built. No stub is shipped. Tests verify success, budget exhaustion and failure route to typed sitemap completion, not HTML ingestion; a successful HTML document forwards robots maps even without extracted links.

Migration 0031, grants, full frontier SQL adapter and actual queue transitions remain untested with PostgreSQL. New application code requires migration and updated role grants before startup. No external HTTP request, live deployment, full Go 1.26 compilation, 50 MiB XML streaming or complete sitemap coverage claimed. Production gate CLOSED.
