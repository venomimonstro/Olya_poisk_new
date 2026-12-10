# AIONET: sources and contextual indexing

Prefer reviewed domain candidates from Curlie's downloadable directory (https://www.curlie.org/docs/en/rdf.html), with CC BY 3.0 attribution (https://www.curlie.org/docs/en/license.html). The local seed preparation script accepts the official tar archive or a website TSV, defaults to .ru/.su/.рф, and outputs batches of 100 for operator review. It does not import or approve automatically. It does not yet join the directory's category IDs or import its geo metadata; current topic/geo hints come from observed page metadata. Use SOURCE.txt as provenance and follow the license's attribution terms before publishing derived data.

Later: filter Common Crawl host index offline or on an appropriate analytical service, then import reviewed origin lists. Do not fetch an entire global graph onto the current VPS. A site with a .ru suffix is not necessarily targeted at Russia or Moscow.

Source profiles are computed from at most 50 current published pages, not from domain names, and remain hypotheses. Geographic labels indicate text evidence, not a verified address. No user IP geolocation is used. Use administrative page details to inspect the actual sample.

Discovery retains four link slots and twelve sitemap slots per step. Prioritize content routes, preserve exploration, and retain all existing policy, robots, and queue caps. Audit existing published titles and URL patterns with scripts/audit_content.sql.
