# S6 — reconciliation verification
Local Go 1.23.2 temporary module, go test -race -count=1 -v ./... and go vet ./... PASS (4 top-level tests, 13 named subtests). Exact Git blobs:
- internal/indexwriter/reconcile.go e9c8437e924c15731aa53bdaf19e62e1a7e846b4
- internal/indexwriter/reconcile_test.go 3a03393e836eac8270ec7643815b17d55359d357
- internal/indexwriter/manticore.go 7a230fec97f4686bbaa85792eef74f06d615cb1a
- internal/indexwriter/reconcile_manticore.go d9a1867fc1de5e6f51f1fe2e3542bf2454f26f5d
- internal/indexwriter/reconcile_manticore_test.go 7b8769f1efa3a150d32f0b78c196287a01c746ef
This subset uses a matching local Record declaration, not the complete writer, content codec or database adapter. HTTP tests use a local httptest server and verify exact ID lookup/deletion, authenticated requests, malformed and timed-out replies, acknowledgement and absence readback. A digest attribute match is not a proof that all indexed terms or fields are intact. PostgreSQL SELECTs, CLI, actual Manticore version/auth/permissions and full Go 1.26 build remain untested. No real index modified. No automatic compaction, reverse orphan scan, corpus garbage collection or resource benchmark. Production gate CLOSED.
