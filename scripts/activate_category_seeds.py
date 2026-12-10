#!/usr/bin/env python3
"""Activate only explicitly reviewed, never previously approved catalog origins.
Uses the original audited SQL operator functions, not a new binary or raw policy updates.
"""
import argparse
import ipaddress
import pathlib
import re
import subprocess
from collections import Counter

REGISTER_REASON = "Curlie.org (CC BY 3.0): thematic directory import"
APPROVAL_REASON = "Curlie catalog: operator reviewed exact imported list; initial crawl"
MAX_ORIGINS = 7000
BATCH = 20

def read_origins(path):
    if path.stat().st_size>256<<10:
        raise ValueError("input too large")
    result=[]
    seen=set()
    for line in path.read_text(encoding="utf-8").splitlines():
        v=line.strip()
        if not v:
            continue
        if not re.fullmatch(r"https?://[a-z0-9](?:[a-z0-9.-]{0,251}[a-z0-9])?",v):
            raise ValueError("invalid origin")
        host=v.split("://",1)[1]
        if "." not in host or any(not re.fullmatch(r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?",x) for x in host.split(".")):
            raise ValueError("invalid host")
        try:
            ipaddress.ip_address(host)
        except ValueError:
            pass
        else:
            raise ValueError("IP origin is forbidden")
        if host.endswith((".localhost",".local",".internal",".invalid",".test",".example",".onion",".home.arpa")):
            raise ValueError("private or invalid host")
        if v not in seen:
            seen.add(v);result.append(v)
        if len(result)>MAX_ORIGINS:
            raise ValueError("origin count limit")
    if not result:
        raise ValueError("empty list")
    return result

def batch_sql(origins,limit):
    if not 1<=limit<=2000 or not 1<=len(origins)<=BATCH:
        raise ValueError("batch bounds")
    # Callers use the strictly ASCII host-validated list. Quote again to
    # keep this function safe if called independently.
    values=",".join("('"+v.replace("'","''")+"')" for v in origins)
    return f"""
BEGIN;
SET LOCAL lock_timeout='3s';
SET LOCAL statement_timeout='45s';
-- Existing seed_source takes this lock. Acquire it before origin locks
-- to preserve the same ordering as the live frontier.
SELECT singleton FROM crawl.capacity WHERE singleton FOR UPDATE;
CREATE TEMP TABLE seed_input(origin text PRIMARY KEY) ON COMMIT DROP;
INSERT INTO seed_input VALUES {values};
CREATE TEMP TABLE seed_result(status text NOT NULL) ON COMMIT DROP;
-- Prevent a concurrent manual policy decision (including version-preserving
-- limit edits) between the provenance check and the audited policy function.
DO $lock_origins$
BEGIN
 PERFORM o.id FROM crawl.origins o JOIN seed_input i ON i.origin=o.origin ORDER BY o.id FOR UPDATE OF o;
END
$lock_origins$;
GRANT SELECT ON seed_input TO oly_source_admin;
GRANT SELECT,INSERT ON seed_result TO oly_source_admin;
SET LOCAL ROLE oly_source_admin;
DO $activate$
DECLARE v record; site record; current_version bigint; outcome text;
BEGIN
 FOR v IN SELECT origin FROM seed_input ORDER BY origin LOOP
  SELECT o.id,o.origin,o.allowed,o.index_approved,o.policy_version,o.discovery_limit INTO site
  FROM crawl.origins o WHERE o.origin=v.origin;
  IF NOT FOUND THEN
   INSERT INTO seed_result VALUES('missing'); CONTINUE;
  END IF;
  IF NOT EXISTS(SELECT 1 FROM crawl.source_audit a WHERE a.origin_id=site.id AND a.action='register' AND a.reason='{REGISTER_REASON}') THEN
   INSERT INTO seed_result VALUES('other_source'); CONTINUE;
  END IF;
  IF NOT site.allowed AND NOT site.index_approved AND site.policy_version=1
   AND NOT EXISTS(SELECT 1 FROM crawl.source_audit a WHERE a.origin_id=site.id AND a.action='policy') THEN
   current_version:=crawl.set_source_policy(site.id,site.policy_version,true,{limit},'{APPROVAL_REASON}');
  ELSIF site.allowed AND site.index_approved AND site.policy_version=2 AND site.discovery_limit={limit}
   AND (SELECT a.reason FROM crawl.source_audit a WHERE a.origin_id=site.id AND a.action='policy' ORDER BY a.id DESC LIMIT 1)='{APPROVAL_REASON}' THEN
   current_version:=site.policy_version;
  ELSE
   INSERT INTO seed_result VALUES('policy_preserved'); CONTINUE;
  END IF;
  outcome:=crawl.seed_source(site.id,current_version,site.origin||'/','page','{APPROVAL_REASON}');
  IF outcome NOT IN ('queued','already_known','capacity','not_eligible') THEN RAISE EXCEPTION 'unexpected seed status'; END IF;
  INSERT INTO seed_result VALUES(outcome);
 END LOOP;
END
$activate$;
SELECT status,count(*) FROM seed_result GROUP BY status ORDER BY status;
COMMIT;
"""

def activate(origins,limit,invoke=subprocess.run):
    totals=Counter()
    for start in range(0,len(origins),BATCH):
        batch=origins[start:start+BATCH]
        result=invoke(["runuser","-u","postgres","--","psql","-X","-qAt","-F","\t","-p","55432","-d","aionet","-v","ON_ERROR_STOP=1"],
                      input=batch_sql(batch,limit),text=True,encoding="utf-8",stdout=subprocess.PIPE,check=True,timeout=60)
        counts=Counter()
        for line in result.stdout.splitlines():
            if line=="t": # locked singleton
                continue
            status,number=line.split("\t")
            if status not in {"queued","already_known","capacity","not_eligible","missing","other_source","policy_preserved"} or status in counts or not number.isascii() or not number.isdecimal():
                raise ValueError("unexpected database report")
            counts[status]=int(number)
        if sum(counts.values())!=len(batch):
            raise ValueError("incomplete database report")
        totals.update(counts)
        print(f"Processed {start+len(batch)}/{len(origins)}: "+", ".join(f"{k}={v}" for k,v in sorted(totals.items())),flush=True)
        if counts["capacity"]:
            print("Queue capacity reached; remaining batches not started. Rerun after space is available.",flush=True)
            break
    return totals

def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--input",required=True,type=pathlib.Path)
    p.add_argument("--limit",type=int,default=20)
    p.add_argument("--start-reviewed",action="store_true",required=True,help="explicitly authorize reviewed catalog origins for crawl and reuse")
    a=p.parse_args()
    import os
    if os.geteuid()!=0 or not 1<=a.limit<=2000:
        p.error("run as root; invalid limit")
    origins=read_origins(a.input)
    print(f"Exact list: {len(origins)} origins; initial discovery limit: {a.limit}. Prior policies are preserved.",flush=True)
    activate(origins,a.limit)
if __name__=="__main__":
    try:
        main()
    except (OSError,ValueError,subprocess.SubprocessError) as err:
        raise SystemExit("Activation stopped: "+type(err).__name__+". Completed batches are retained; rerun the same list.")
