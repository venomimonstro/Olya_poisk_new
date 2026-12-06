# S7/S8 — first integrated read path

Query parser -> authenticated loopback Manticore JSON read adapter -> bounded RRF fusion -> provisional title boost -> publication registry batch check -> domain diversity -> final publication check.

AND, uppercase OR (up to 3 branches), phrases, global minus terms, exact-host site filter. Max 24 tokens, 256 runes, 100 candidates per branch. No raw MATCH expressions. No external API or LLM. Concurrency limit rejects overload instead of unbounded queuing. Per branch deadline 130 ms; request deadline 500 ms. Manticore max_query_time 100 ms. Timeouts and warnings are rejected rather than silently returned as success. The registry refuses stale snapshots even on empty results.

Four tests (parser, fusion and revocation, stale policy, HTTP contract and registry integration) passed in local Go 1.23.2 copy; go test -race and go vet passed for these modules. Local registry copy used equivalent New/Replace/Apply/fresh code, not a complete checkout. HTTP test uses mock engine, not live Manticore. No production benchmark or real quality calibration. The adapter requires table oly_web with row ID=revision ID, document_id, site_id, host, url, title, headings, body, snippet, active_hint; writer and deployment remain unfinished.

Remaining: real schema/index writer, event pump, origin deny barriers, HTML extraction and persistent ingestion, supported engine version/auth test, exact-form morphology and protected identifier handling, navigation, correction/expansion, calibrated ranking, relevance threshold, query evaluation corpus. Current phrase behavior is engine-token phrase matching, not guaranteed punctuation-sensitive exact forms. Current domain diversity is provisional. No public deployment until dependent gates pass.
