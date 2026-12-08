# S1/S19 — migration numbering repair
Before this commit the migration directory contained duplicate 0031, 0032 and 0033 prefixes. The strict migration runner refused that entire directory before connecting to PostgreSQL. Preserve the commercial migrations 0031–0033; rename the four crawler migrations in dependency order, preserving their SQL bytes and SHA-256:
- 0031_sitemap_jobs.sql -> 0034_sitemap_jobs.sql
- 0032_page_etag.sql -> 0035_page_etag.sql
- 0033_paused_crawl_jobs.sql -> 0036_paused_crawl_jobs.sql
- 0034_paused_coverage.sql -> 0037_paused_coverage.sql
Older implementation notes refer to the former names. The current directory is authoritative.
The ordinary runner could not apply the conflicting sequence. No live database has been inspected. If anyone applied SQL manually or used another runner, STOP: audit actual schema and immutable migration ledger against the original blobs on a private staging copy. Do not edit the ledger, replay DDL blindly or bypass the checksum gate. This is a pre-production source repair, not an automatic migration of a deployed database.
Add duplicate-prefix regression and exact ordering assertion; run Python preflight even when Go dependencies are unavailable. No PostgreSQL execution or complete build claimed. Production gate closed.

## Malformed 0047 source repair

The pre-production 0047 source at blob d086d05bed2759db39c96a54f5d3bd928f108c66 contains an unterminated regex and duplicated function tail. The corrected source retains the same migration name but necessarily changes its checksum. An existing database whose ledger contains another checksum must refuse migration; investigate on a private copy. Do not rewrite or delete ledger entries. No existing DB was inspected or modified.
