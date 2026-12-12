#!/usr/bin/env python3
"""Local aggregate-only project collector. No raw access logs or queries."""
import datetime as dt
import json
import subprocess
import urllib.request

def collect():
    rows=[]
    opener=urllib.request.build_opener(urllib.request.ProxyHandler({}))
    for port in (8080,8092):
        try:
            with opener.open(f"http://127.0.0.1:{port}/internal/project-traffic",timeout=3) as r:
                raw=r.read(512*1024+1)
                if len(raw)>512*1024:raise ValueError("response cap")
                data=json.loads(raw)
                if not isinstance(data,list) or len(data)>1000:raise ValueError("shape")
                rows.extend(data)
        except (OSError,ValueError) as exc:
            print(f"Traffic endpoint {port} unavailable: {type(exc).__name__}",flush=True)
    sql="""
BEGIN;
SET LOCAL statement_timeout='30s';
INSERT INTO project.traffic(day,instance,service,route,device,channel,requests,views,errors)
SELECT day,instance,service,route,device,channel,requests,views,errors
FROM jsonb_to_recordset(:'payload'::jsonb) AS r(day date,instance text,service text,route text,device text,channel text,requests bigint,views bigint,errors bigint)
WHERE day BETWEEN (now() AT TIME ZONE 'UTC')::date-1 AND (now() AT TIME ZONE 'UTC')::date
ON CONFLICT(day,instance,service,route,device,channel) DO UPDATE SET
requests=greatest(project.traffic.requests,excluded.requests),views=greatest(project.traffic.views,excluded.views),errors=greatest(project.traffic.errors,excluded.errors);
DELETE FROM project.traffic WHERE day<(now() AT TIME ZONE 'UTC')::date-90;
DELETE FROM wordstat.daily WHERE day<(now() AT TIME ZONE 'UTC')::date-90;
INSERT INTO project.index_daily(day,sampled_at,stats)
SELECT (now() AT TIME ZONE 'UTC')::date,clock_timestamp(),jsonb_build_object(
 'sites',v.sites,'approved',v.approved,'pages',v.pages,
 'published_sites',(SELECT count(DISTINCT d.origin_id) FROM corpus.documents d JOIN corpus.revisions r ON r.id=d.published_revision_id AND r.document_id=d.id JOIN crawl.origins o ON o.id=d.origin_id WHERE d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved AND r.indexed_at IS NOT NULL AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version),
 'candidates',(SELECT count(*) FROM crawl.discovery_pool),
 'pending_candidates',(SELECT count(*) FROM crawl.discovery_pool WHERE state IN ('pending','retry')),
 'admitted',(SELECT count(*) FROM crawl.discovery_pool WHERE state='admitted'),
 'queued',(SELECT count(*) FROM crawl.jobs WHERE state='queued'),
 'leased',(SELECT count(*) FROM crawl.jobs WHERE state='leased'),
 'failed',(SELECT count(*) FROM crawl.jobs WHERE state='failed'),
 'outbox',(SELECT count(*) FROM corpus.index_outbox),
 'http_used',CASE WHEN b.budget_day=(now() AT TIME ZONE 'UTC')::date THEN b.reserved_count ELSE 0 END,
 'http_limit',b.daily_limit,'discovery_limit',b.discovery_reserve,
 'discovery_used',CASE WHEN d.budget_day=(now() AT TIME ZONE 'UTC')::date THEN d.reserved ELSE 0 END,
 'pending_limit',c.max_pending,'retained_limit',c.max_retained,
 'retained',(SELECT count(*) FROM crawl.jobs),
 'ai_spent_micro',a.spent,'ai_reserved_micro',a.reserved,'ai_cap_micro',a.monthly_cap,'ai_paused',a.paused,
 'ai_dialogs',(SELECT count(*) FROM ai.chat_dialogs),
 'reasons',(SELECT coalesce(jsonb_object_agg(reason,n),'{}'::jsonb) FROM (SELECT reason,count(*) n FROM crawl.discovery_pool WHERE reason<>'' GROUP BY reason ORDER BY n DESC LIMIT 20) reasons))
FROM corpus.public_index_coverage() v CROSS JOIN crawl.http_budget b CROSS JOIN crawl.discovery_budget d CROSS JOIN crawl.capacity c CROSS JOIN ai.budget a
WHERE b.singleton AND d.singleton AND c.singleton AND a.singleton
ON CONFLICT(day) DO UPDATE SET sampled_at=excluded.sampled_at,stats=excluded.stats;
DELETE FROM project.index_daily WHERE day<(now() AT TIME ZONE 'UTC')::date-365;
COMMIT;
"""
    subprocess.run(["runuser","-u","postgres","--","psql","-X","-q","-P","pager=off","-p","55432","-d","aionet","-v","ON_ERROR_STOP=1","-v","payload="+json.dumps(rows,separators=(",",":"))],input=sql,text=True,check=True,timeout=90)
    print("Project aggregate snapshot updated",flush=True)
if __name__=="__main__":collect()
