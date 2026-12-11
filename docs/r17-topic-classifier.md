# R17 topic classifier v2
Replaces unanchored substring matching with normalized token-start evidence and weighted title, description and headings. Distinguishes subject categories from generic commerce and abstains on ties or weak headings alone. No paid model, recrawl, data rewrite or new index. Existing public and operator context functions keep their signatures. Rules cover electronics, IT, industry, food, clothing and other categories; content type (product/article/service) is separate. A deterministic lexical baseline, not a semantic ML model.

Acceptance: run scripts/check_classifiers.sql with ON_ERROR_STOP, compare before/after current-policy category coverage and run the existing relevance audit. Do not infer page type or physical region from category. No server runtime or latency claim until accepted.

Run `scripts/audit_topic_classifier.sql` before and after applying the migration to measure category coverage for the newest 1000 currently eligible documents and SQL context timing for 100 revisions. Samples can change while crawling; the read-only report is not a labeled accuracy benchmark or a full SERP latency measurement.
