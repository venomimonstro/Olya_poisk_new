# S4 — local verification
Go 1.23.2 linux/amd64:
- go test -race -count=1 -v ./internal/fetch ./internal/crawlrun — PASS, 2 top-level tests, including 7 bounded body cases and 7 runner subtests.
- go vet ./internal/fetch ./internal/crawlrun — PASS.
Source files copied from commit 443856e1cedb360bc4962f678637183fefcc5402. Exact Git blobs confirmed:
registry/url.go 7b4abbac4deb374ec7f966d474296ceb2143958c
fetch/client.go 2ed081003ecbcd4807dbfda4ea7e3e307eb6bdb8
fetch/address.go 3b64be62e8ef557767d802107cabbc0bc20be952
fetch/bounded.go 338b64b9605ffa0ef818c82234876ab8126220ac
fetch/bounded_test.go d39be579cecdafb950864c5e0032ea2875e391cf
crawlpolicy/robots.go a9dfd0e82b31762458473bee5c724226b8540f81
crawlpolicy/robots_status.go 6a0c16340a26e0c4b4f4594dbdb5909529517d1b
crawlrun/runner.go db40887b90489dca9025b2fb05d52c590e33f0d6
crawlrun/runner_test.go c53871f7dfd6182ae7ccc20f366f8670f1d4a21a

Runner uses a simulated HTTP getter and authority. Not a live network integration test, not a full checkout. Newly added SQL permit replay protection and its unit test have not yet been executed. Migration 0008 must precede deployment; drain old workers before changing the lease schema. This control limits each lease to one robots permit and one page permit, not proof that robots was honored by a compromised worker. Independent egress policy and trusted publication validation remain mandatory.
