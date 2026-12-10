# C1 — initial site admission and observed passport

The operator already imported 4003 origins with the exact Curlie registration reason.
Use the exact original ALL.txt, after reviewing crawl/reuse rights:
```bash
python3 scripts/activate_category_seeds.py --input /root/aionet-seeds/run-j6qpy358/packs/ALL.txt --start-reviewed --limit 20
```
This uses the original audited database functions, so it works before replacing oly-source. Only version-1 never-approved sources from that import reason are eligible. Prior manual policies, including blocks, are preserved. Each transaction is at most 20 sites; capacity failures stop further batches and can be retried with the identical list and limit. Existing queued jobs are not duplicated. Registration and approval are distinct from verification of current site content; ordinary robots, fetch and publication checks continue to apply.

After deploying 0085, the source detail page shows a read-only passport from up to 50 current published revisions: CMS and script evidence, observed types, distinct content hashes, quality flags and mean token count. Existing regional/category context remains unchanged. This first passport is a bounded live sample, not a persistent learned route model or spam verdict. No automatic broadening of the discovery cap. Next C2/C3: learn route yield from actual outcomes and enforce validated quality gates. Acceptance requires real PostgreSQL and server UI tests; the script has unit tests for input, policy constraints and bounded batching.
