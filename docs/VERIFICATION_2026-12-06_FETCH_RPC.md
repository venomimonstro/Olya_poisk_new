# Local verification: delegated fetch and Unix RPC

Go 1.23.2 linux/amd64, dependency-free selected packages copied into a temporary local module. Not a full Go 1.26 checkout. Exact source Git blob hashes checked against commit f19fd24ee59fcf627f5527bb780063563bb1bbb3:
- fetchrpc/rpc.go 846d5dd03b3fe8e221d31bebe2db9ede73a367ec
- fetchrpc/rpc_test.go original 1f691927558d1e3bed50c9a953ae0d504b8c024d
- crawlrun/delegated.go aa3c50163c29582b8a5ccd1586ebd59264d930bf
- crawlrun/runner.go db40887b90489dca9025b2fb05d52c590e33f0d6
- crawlrun/runner_test.go c53871f7dfd6182ae7ccc20f366f8670f1d4a21a
- fetch/address.go 3b64be62e8ef557767d802107cabbc0bc20be952
- fetch/bounded.go 338b64b9605ffa0ef818c82234876ab8126220ac
- fetch/client.go 2ed081003ecbcd4807dbfda4ea7e3e307eb6bdb8
- registry/url.go 7b4abbac4deb374ec7f966d474296ceb2143958c
- crawlpolicy/robots.go a9dfd0e82b31762458473bee5c724226b8540f81
- crawlpolicy/robots_status.go 6a0c16340a26e0c4b4f4594dbdb5909529517d1b

Additional tested blobs included in the verification commit:
- crawlrun/delegated_test.go 4377d14687642a6f33233f86b400bd6aeac0d155
- fetchrpc/rpc_test.go updated bbce36be522d77c3939c80382f10897c2284f7fd

go test -race -count=1 -v ./internal/fetchrpc ./internal/crawlrun — PASS, 5 top-level tests, 10 subtests.
go vet ./internal/fetchrpc ./internal/crawlrun — PASS.
Real local Unix socket with simulated HTTP result, wrong token, malformed and oversized JSON rejection, private IP rejected by actual production handler, permit-before-fetch ordering and robots denial verified. No live external site requests, database, Manticore, systemd activation or full build tested. SQL migrations 0011 and role grants remain unverified. No go.sum generated. Production gate closed.
