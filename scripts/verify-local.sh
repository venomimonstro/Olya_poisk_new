#!/usr/bin/env bash
# Explicit developer-side verification only. No CI, no deployment.
set -euo pipefail
cd "$(dirname "$0")/.."
export GOTOOLCHAIN=local
export GOFLAGS=-mod=readonly
command -v python3 >/dev/null
python3 scripts/migrate.py --plan
python3 -m unittest discover -s scripts -p 'test_*.py'
command -v go >/dev/null
command -v node >/dev/null
[[ -s go.sum ]] || { echo "BLOCKED: reviewed go.sum required; resolve dependencies on a trusted connected builder." >&2; exit 1; }
go version
go mod verify
go test -race -count=1 -tags olyzstd ./...
go vet -tags olyzstd ./...
node --test internal/metrics/counter.test.cjs
output="$(mktemp -d)"
trap 'rm -rf "$output"' EXIT
for target in olyctl oly-lab oly-service oly-fetch oly-metrics oly-seed oly-id oly-workspace oly-source oly-replay oly-index-check; do
  go build -trimpath -tags olyzstd -o "$output/$target" "./cmd/$target"
done
echo "LOCAL BUILD AND TESTS PASSED. This is not a production or live integration gate."
