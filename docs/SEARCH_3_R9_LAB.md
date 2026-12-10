# R9 — Live Search Laboratory

Extends the existing offline lab (cmd/oly-lab and scripts/engine_lab.py). The live runner uses only the loopback web search; no outbound crawling, DB mutations, query logs or user IPs. Sequential requests at least 250 ms apart. Captures organic top 10 separately from product card counts, notices, elapsed time and errors. The 56 starter queries are diagnostic queries, not human judgments.

## Run on VPS
```bash
cd /root/aionet
python3 -m unittest discover -s scripts -p test_live_search_lab.py
mkdir -p /root/aionet-lab
python3 scripts/live_search_lab.py capture --out /root/aionet-lab/baseline.json
python3 scripts/live_search_lab.py pool --run /root/aionet-lab/baseline.json --out /root/aionet-lab/judgments.json
```
Grade the URL pool independently: 0 unrelated, 1 tangential, 2 useful, 3 directly satisfies intent. Inspect actual documents when necessary. Null = unjudged. Avoid judgments based solely on rank or title. Do not assign synthetic labels automatically. Keep judgment files private. Then:
```bash
python3 scripts/live_search_lab.py evaluate --run /root/aionet-lab/baseline.json --judgments /root/aionet-lab/judgments.json --out /root/aionet-lab/baseline-report.json
```
After a future release, capture candidate.json, pool both runs with --prior judgments.json into judgments-next.json, grade new URLs, evaluate candidate with --baseline baseline.json. New output names are required (no silent overwriting). Optional --revision is an operator-supplied label, not a verified binary identity. Record running binary versions separately.

Metrics: P@10 (missing slots count as zero), NDCG@10 relative to judged pool, pooled recall@10, returned/judged counts, errors, empty queries, sequential p95 latency, per-group results and paired regressions. Unjudged returned URLs disable scores for that query; no known relevant pool also disables scores. Reports never approve production automatically. Empty queries are distinguished from errors. This is a changing live index; changes may reflect corpus growth, not just ranking. Use existing fixed-pool offline lab for controlled algorithm comparisons.

Acceptance: passing Python tests, successful VPS capture, independent judgments, report and paired comparison on identical query suite. First capture can be done without updating running binaries. Full 500–1000 query judged suite and holdout are future data work, not claimed complete.
