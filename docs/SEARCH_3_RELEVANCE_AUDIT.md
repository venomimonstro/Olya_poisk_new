# Search relevance incident
240 authored queries / 24 groups; expected term or official-host signals are not ground-truth judgments. Capture the running service before deployment:
```bash
cd /root/aionet
mkdir -p /root/aionet-quality
python3 scripts/relevance_audit.py --out /root/aionet-quality/before
```
After successful deployment:
```bash
python3 scripts/relevance_audit.py --out /root/aionet-quality/after --baseline /root/aionet-quality/before/audit.json
tar -czf /root/aionet-quality-audit.tar.gz -C /root/aionet-quality before after
```
All observed organic and product results, missing signals, duplicate URLs, host concentration, notices, HTTP failures and latency are recorded. Bounded topic probes can reveal possible retrieval misses; lack of a probe result does not prove missing documents. problems.json highlights cases needing inspection. results.tsv is review-ready. capture.json, judgments.json and judgment-suite.json work with live_search_lab.py; grades remain null until independently judged. Never claim heuristic signals are measured precision or NDCG. Compare on the same query suite, record deployed binary revision separately; changing index confounds results. No external result-page fetching or database changes. Reports are written even on HTTP errors. Reuse new directory names on repeated runs. This audit is not representative traffic sampling, and it does not verify truth, freshness or semantic negation.

review.txt contains category summaries and the top three visible results of each problematic query. Topic probes use actual query tokens or explicitly curated natural alternatives, not arbitrary truncated stems. Copy the summary and first problem cases with `sed -n '1,150p' /root/aionet-quality/before/review.txt`.
