# Search Engine 3.0 — R1–R3 acceptance

Status: implementation in main; VPS acceptance pending. Do not mark the sprint closed until tests and running revision are verified.

R1: preserve object and known automotive brand identity across spelling recovery; exclude conflicting objects, require exact model identifiers, retain heading evidence and publication checks. Tests: TestObjectRelevance, TestBrandIdentityAcrossRecovery, TestEndToEndObjectGateWithCache, TestObjectHeadingEvidenceNotLost, TestModelIdentifierStillRequired, cache regressions.

R2: actual frontier priority in batch and single admission paths; R3: conservative automatic URL filtering. Existing explicit operator seeds are unaffected. Tests: discovery, frontier, sitemap.

Acceptance command: go test -count=1 -tags olyzstd ./internal/search ./internal/discovery ./internal/frontier ./internal/sitemap ./internal/websearch
Then run scripts/upgrade_admin_quality.sh and verify current binary revisions. Live relevance is conditional on corpus coverage: an empty result is preferable to a mismatched object. This is a conservative lexical gate, not general semantic understanding.

Next: R9 Search Laboratory, with independently judged query/document pairs and precision/NDCG. Do not equate synthetic unit fixtures with live relevance measurement.
