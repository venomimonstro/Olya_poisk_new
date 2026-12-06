# Local verification: S6 Index Writer and S11 Webmaster
Source: main commit 6db006fa1c3c671fc3938ce63c398b0990f8b180, plus worker_test.go with blob ddd0d8e030a6099156a309141f9cc3bcdfc5a85b.
Network clone unavailable (github.com DNS resolution failure); selected sources transferred into a local Go module. Exact Git blob hashes checked against the remote tree, not approximate rewrites:
- go.mod ec7878f178ffadac3a4691d6073172140b3dbfd6
- registry/url.go 7b4abbac4deb374ec7f966d474296ceb2143958c
- contentcodec/codec.go 5215e3468a18ce62fe11a53d69aa825ad41ac11e
- publication/sql.go 956341fa545b80904fbdaa7ef7fdbf760a91b7a2
- indexwriter/manticore.go 95f5dc080cf40ac720f94859a3c66f9c4d116b5b
- indexwriter/manticore_test.go e7c21d11adfc7e2d7ab8186966feca07abd456c1
- indexwriter/postgres.go 1d30e99447162b04f7fcb691f889da65822ce532
- indexwriter/writer.go 605a7dedba4f12c2814d8f5a5471d77d17d2829d
- webmaster/proof.go 2dacca47bbc18f2a870746d480aa5a318d65a88d
- webmaster/proof_test.go 3654f0f6612cb4ae5e632fecbcf5408e12c365ec

Go 1.23.2 linux/amd64:
go test -race -count=1 -v ./internal/indexwriter ./internal/webmaster — PASS (4 top-level tests, including 4 worker subtests).
go vet ./internal/indexwriter ./internal/webmaster — PASS.
Verified HTTP acknowledgement/read-back mismatch, successful worker processing, stale revision retirement, corrupted content retry, index failure retry, DNS proof expiry and file proof origin matching. Uses test HTTP server, test-only codec, fake queue, fake DNS/file resolver; no live PostgreSQL, Manticore, DNS, production codec or full repository build. No CI/Actions. All sprint gates remain open.
