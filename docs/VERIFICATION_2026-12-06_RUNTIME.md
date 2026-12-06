# Runtime configuration verification

Go 1.23.2 linux/amd64. Exact sources from commit 2e55ece84471e4f995ba1f819501f0bcc8dee07d:
- internal/runtimecfg/config.go: a9b9bfa796dc50cbec32160fbbed090800a78f33
- internal/runtimecfg/config_test.go: 80c92af3dddd732aafea04bfe16e97b6b218bab9

Verified using git hash-object on transferred files. GO111MODULE=off go test -race -count=1 -v config.go config_test.go: PASS, 2 tests. GO111MODULE=off go vet config.go config_test.go: PASS. This is only the dependency-free configuration loader, not the complete runtime package. New go.mod requires Go 1.26 and lacks resolved go.sum. Current environment cannot reach github.com or module/toolchain downloads.

Added trusted ingestion processor connecting crawler observations to HTML extraction, policy approval and transactional document/negative-observation handling. Candidate body is never submitted to CommitApproved before parsing and policy approval; restrictive metadata uses CompleteObservation, parse failure retries instead of revoking. Outcome/HTTP status consistency and exact leased URL checked. This is an internal integration component, not a crawler RPC or evidence verification service. Provenance validation, actual eligibility implementation, service-specific ingestion grants and transport are still required. Tests written but not executed because new dependencies cannot be fetched. No deployment.
