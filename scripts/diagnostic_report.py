#!/usr/bin/env python3
"""Export only synthetic public-search observations and structured test status.
Never copy raw stdout, journals, environment, database rows or credentials."""
import datetime
import json
import pathlib
import re
import subprocess
import sys
import unicodedata
from urllib.parse import urlsplit

def run(*args):
    try:return subprocess.check_output(args,stderr=subprocess.DEVNULL,text=True,timeout=5).strip()
    except (OSError,subprocess.SubprocessError):return ""
def revision(s):
    m=re.search(r"vcs.revision=([a-f0-9]{40})",s)
    return m.group(1) if m else None
def clean(s,n):
    return "".join(c for c in str(s) if unicodedata.category(c) not in ("Cc","Cf"))[:n]
def host(url):
    try:return clean(urlsplit(url).hostname or "",253)
    except ValueError:return ""
def read_json(path):
    if path.stat().st_size>32<<20:raise ValueError("oversized diagnostic")
    return json.loads(path.read_text())
def build(folder):
    target=run("git","rev-parse","HEAD")
    pid=run("systemctl","show","-p","MainPID","--value","oly-search.service")
    actual=revision(run("go","version","-m","/proc/"+pid+"/exe")) if pid.isdigit() and int(pid)>0 else None
    tests={"passed_packages":0,"failed_packages":0,"failed_tests":[],"failed_package_names":[],"seen":False}
    path=folder/"go-tests.jsonl"
    if path.exists():
        for line in path.open():
            try:r=json.loads(line)
            except ValueError:continue
            tests["seen"]=True
            action=r.get("Action");name=r.get("Test")
            package=r.get("Package","")
            if action=="fail" and name and re.fullmatch(r"[A-Za-z0-9_./#-]{1,200}",name):
                tests["failed_tests"].append({"package":clean(package,180),"test":name})
            elif not name and action in ("pass","fail"):
                tests["passed_packages" if action=="pass" else "failed_packages"]+=1
                if action=="fail":tests["failed_package_names"].append(clean(package,180))
    result={"schema":1,"utc":datetime.datetime.now(datetime.timezone.utc).isoformat(),"target_revision":target if re.fullmatch("[a-f0-9]{40}",target) else None,"running_search_revision":actual,"upgrade_exit":int((folder/"upgrade.exit").read_text()),"serp_exit":int((folder/"serp.exit").read_text()),"go_tests":tests,"serp":None}
    # Aggregates only; no raw SQL logs or user data in exported report.
    sql="""SELECT json_build_object('sites',v.sites,'approved',v.approved,'pages',v.pages,'candidates',g.candidates,'published_sites',g.published_sites,'sampled_at',g.sampled_at,'http_used',b.reserved_count,'http_limit',b.daily_limit,'discovery_used',d.reserved,'discovery_limit',b.discovery_reserve,'queued',(SELECT count(*) FROM crawl.jobs WHERE state='queued'),'leased',(SELECT count(*) FROM crawl.jobs WHERE state='leased'),'retained',(SELECT count(*) FROM crawl.jobs),'pending_cap',c.max_pending,'retained_cap',c.max_retained,'outbox',(SELECT count(*) FROM corpus.index_outbox)) FROM corpus.public_index_coverage() v CROSS JOIN crawl.http_budget b CROSS JOIN crawl.discovery_budget d CROSS JOIN crawl.capacity c LEFT JOIN project.public_index_growth g ON true WHERE b.singleton AND d.singleton AND c.singleton"""
    raw=run("runuser","-u","postgres","--","psql","-X","-qAt","-p","55432","-d","aionet","-v","ON_ERROR_STOP=1","-c",sql)
    try:result["index_growth"]=json.loads(raw)
    except ValueError:result["index_growth"]=None
    funnel=run("runuser","-u","postgres","--","psql","-X","-qAt","-p","55432","-d","aionet","-c","SELECT jsonb_build_object('sampled_at',sampled_at,'stats',stats) FROM project.index_funnel WHERE singleton")
    try:result["index_funnel"]=json.loads(funnel)
    except ValueError:result["index_funnel"]=None
    maps_raw=run("runuser","-u","postgres","--","psql","-X","-qAt","-p","55432","-d","aionet","-c","SELECT json_build_object('cities',(SELECT count(*) FROM business.map_cities),'branches',(SELECT coalesce(sum(branches),0) FROM business.map_counts()),'websites',(SELECT coalesce(sum(websites),0) FROM business.map_counts()),'queued',(SELECT count(*) FROM business.map_api_jobs WHERE state='queued'),'map_domains',(SELECT count(*) FROM crawl.discovery_pool WHERE maps_observed))")
    try:result["maps"]=json.loads(maps_raw)
    except ValueError:result["maps"]=None
    audit=folder/"serp/audit.json"
    if audit.exists():
        data=read_json(audit)
        cases=read_json(folder/"serp/cases.json")
        rows=[]
        for c in cases:
            v=data["cases"][c["id"]]
            # Hosts and public titles only; never export query parameters,
            # snippets, arbitrary notices or raw HTML.
            hits=[{"host":host(h["url"]),"title":clean(h["title"],110),"expected_signals":bool(h.get("all_expected_signals"))} for h in v["hits"][:10]]
            rows.append({"id":c["id"],"query":c["query"],"status":v["status"],"ms":v.get("ms"),"first_full_signal_rank":v.get("first_full_signal_rank"),"flags":v.get("flags",[]),"hits":hits})
        result["serp"]={"summary":data["summary"],"cases":rows,"note":"Synthetic search queries; heuristic evidence, not human relevance grades."}
    return result
if __name__=="__main__":
    p=pathlib.Path(sys.argv[1])
    (p/"report.json").write_text(json.dumps(build(p),ensure_ascii=False,indent=2)+"\n")
