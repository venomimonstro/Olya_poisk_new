# Mass source import
One admin request accepts 10,000 normalized unique origins, with a 256 KiB raw input cap and 800 KiB form cap. The operator must explicitly confirm review before automatic admission. New approved sites start with a configurable discovery cap (20 by default in the form), root jobs priority 400. Existing sites, including blocked ones, retain their prior policies. Registration and root seeding run in one transaction, respecting both existing global capacities and the 100,000 origin ceiling. Sites without space in the queue are explicitly marked capacity, not silently reported as queued. The 200-source paginated list and reviewed visible-set bulk operation remain bounded. No automatic crawl permission is inferred from a directory entry.

## Thematic candidate packs
Use the official Curlie download (https://www.curlie.org/docs/en/rdf.html) and the new local TSV parser:
curl -fL --max-filesize 400000000 https://curlie.org/directory-dl -o /root/curlie.tar.gz
python3 scripts/prepare_category_seeds.py /root/curlie.tar.gz /root/aionet-seeds --per-category 300
The output ALL.txt is ready for the mass import form; individual category text files, attribution, source records and a count report are also provided. The 14 initial categories match corpus.context_category. This is a conservative editorial directory seed source, not a live safety or availability check. If a category has fewer candidates, the report shows the shortfall. No fabricated filler, automatic approval or network requests to the listed sites.

## One-command server import
Run as root from /root/aionet:
```bash
python3 scripts/import_category_seeds.py --per-category 300
```
Downloads the official archive once, selects up to 300 origins per topic, registers all candidates through the existing least-privilege CLI in batches of 100. Does not require the new mass-import binary for registration. Reports and source attribution under /root/aionet-seeds/run-*/packs. --refresh fetches a fresh archive. Already registered origins retain policy. If the operator has reviewed the new origins and authorizes crawling and reuse, after deploying the new binary and 0084 use --start-reviewed --limit 20 **on the first import**. This mode approves and queues only new origins; previously registered origins must be approved using the existing operator workflow. No automatic reactivation of blocked sites. The directory is not a live safety verdict. Counts reflect actual responses, and a failed batch stops the import. Re-running does not duplicate origins.
