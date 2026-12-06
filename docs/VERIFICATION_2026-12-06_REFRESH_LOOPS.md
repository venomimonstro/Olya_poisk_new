# Local verification: recrawl policy and service loops
Go 1.23.2 linux/amd64, go test -race -count=1 -v ./... and go vet ./... passed on local module containing the exact following blobs from main (not a full repository checkout):
outcome.go c039d0a55ffb422278e5c9564aa80b9d60838389
outcome_test.go 9cd939a6ed47c3df798e9c0abdb97f02dcf8b818
priority.go aefb1670cbd47c74a3f6630f28a74366b3f65457
refresh_schedule.go 65d63174b3ba6045465ee0adff866d99b1c7cce1
refresh_schedule_test.go af93bb222c08ef36f30991a0492fc3426dde2ee1
servicerun/loop.go b5a95cf2a22d7065545c1e3273adc0e7dcadbe7e
servicerun/loop_test.go c738f1c2e260b50112e90dc2bf294da6bfa63bad
servicerun/pipeline.go 84c2077cc3fe0aa66d97ed8a9659a9df858b45a2
4 top-level tests passed: observation decisions, successful refresh intervals, failure recovery and deadlines/duplicate loop rejection.
New group and search composition added after these tests: actual PostgreSQL read source + policy sync + Manticore read adapter + Search Core + SSR, loopback listener, bounded HTTP server timeouts, graceful shutdown, initial snapshot gate. /readyz indicates policy freshness only; must not be exposed via public Nginx. No installed driver, executable process entrypoint, real PostgreSQL/Manticore or external port check. New composition and group tests pending execution. Production gate closed.
