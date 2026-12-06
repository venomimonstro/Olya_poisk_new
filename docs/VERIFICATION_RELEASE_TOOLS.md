# Local verification: S3, S12, S14, S16–S19
Go 1.23.2 linux/amd64, Node 22.16.0 and local Python. No full Go 1.26 checkout or external service. Exact tested new blobs were compared to main:
- discovery/links.go 4e4e419338197e12e67412d33c1bdcf35ecd9568; links_test.go fd284fe2de8c75147684bcbde41d58e8c99defa0
- discovery/seed.go 6c6fcacd950d91f2d09633d0816f92e46eda39a9; seed_test.go 207a70e0520359b2b37f9d1f6cfc370d6af70ad2
- commercial/token.go b5d3c57fbdb64ab6cd629340df323d1d046644db; token_test.go 79bb5cfe87337a96f5479b26e0b33be1e5b25dc7
- maps/nearby.go 2ca045ce1e9a1e216419439b03a03d80e33fc22c; nearby_test.go 5e57a91fe174d36bff123ff1c1c7e376b49723d3
- search/engine.go 2e4f000eac252de9aed29ddfcc0ee0b87d048f83; scope_test.go ee95098a7722d97bf8653201b7f04c72848873ac
- scripts/migrate.py b32437a72140ba65b586a8e093166ecb7b824831; test_migrate.py dd44ae325dbf89d600c881945a0771b17f763ddd
- scripts/load_search.py f3a73023a58a2b40ef5171faed8c21df905a31e3; test_load_search.py b76d9ae9785eb656d24f4112409437c9e8d75824

Passed: go test -race -count=1 -v ./internal/discovery (2 tests), go vet ./internal/discovery; go test -race -count=1 -v ./internal/commercial ./internal/maps ./internal/search in a selected local module (token 1, maps 1, search 5 incl. 4 existing regression tests), go vet same selected packages. The commercial local module contains token files only, not the new DB adapter or handler. Search uses previously transferred equivalent dependencies and mock HTTP backend; exact new engine and scope test hashes match. Initial local patch failed because prior copy had different formatting; replaced with exact engine and reran successfully.

Python: python -m unittest -v test_migrate.TestMigration.test_build test_migrate.TestMigration.test_reject test_load_search — PASS (4 tests). Load smoke uses a local mock OLY HTML server, not actual search. Migration tests use fixtures. All 21 core migration filenames/outer BEGIN and COMMIT were inspected via GitHub, plus optional maps migration; full repository test_repository was not run locally. No SQL applied.

Together with earlier verification in docs/VERIFICATION_DISCOVERY_METRICS.md: 17 distinct top-level tests (Go 11, Node 2, Python 4) exercised in this iteration, including prior regressions. This count does not mean all tests in repository were executed. New AI and business import tests, actual API, real DB, PostGIS, Manticore, retention, full build and security acceptance remain unverified. Production gate CLOSED.
