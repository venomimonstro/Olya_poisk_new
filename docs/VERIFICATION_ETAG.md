# S4 conditional refresh verification
Go 1.23.2 local subset, tests and vet:
- fetch/fetchrpc/crawlrun: 14 top-level tests including existing regressions and new ETag syntax, Vary/no-store, and Unix socket RPC cases; race/vet passed.
- ingest: TestNotModifiedTransaction, seven subtests (success/revoked/stale job/stale revision/expired completion/bad tag/robots header); race/vet passed with scripted database/sql driver and subset of existing type/validation definitions. No live SQL execution.
- servicerun: four top-level tests including three cases of validator loader scope; race/vet passed with local subset type declarations. No complete ingest/parser or production executable build.
Local source hashes checked in Git object form:
fetch/etag.go 88ab7b5a39ce00fb3f8e3c7e237ca2575966625a
fetch/etag_test.go 7271f294e16c34873b900031b4e7a146fa7073c7
fetch/client.go af47f1bb05a690e79ad62207515b2e0f0bdd2847
fetchrpc/rpc.go 19882719e56db0b787ec9e4983715f21d64df397
fetchrpc/conditional_test.go 0cc879cf902e2467da10648d462357089541437a
crawlrun/runner.go 7a731430bc8519eeb0e7062b9e8cadbca23649f0
crawlrun/delegated.go 0d89ba7079467102ff4bd0b607403cf2717fa92f
ingest/not_modified.go b6843345c1085881d26c52bc83bf5799c4561914
ingest/not_modified_test.go d8638126b48096bcc840e241415267535476d88a
servicerun/crawl.go cf5d2b2a2ef867446ec7e18dd32afb6944ba84ba
servicerun/etag_test.go 6512a2671827d422b15e23a2437673304c890f1b
Full parser/store/frontier composition, migration 0032, PostgreSQL lock/isolation behavior, network conditional fetch against real origin, and measured traffic savings remain unverified. Production gate closed.
