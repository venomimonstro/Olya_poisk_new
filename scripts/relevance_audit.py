#!/usr/bin/env python3
"""Read-only live relevance diagnosis; heuristics are not human relevance labels."""
import argparse
import collections
import csv
import json
import math
import os
import pathlib
import re
import time
import urllib.error
import urllib.request
from urllib.parse import unquote, urlencode, urlsplit
import live_search_lab as lab

SUITE="lab/fixtures/relevance_audit.json"

def norm(s):
    return s.casefold().replace("ё","е")
def tokens(s):
    return re.findall(r"[^\W_]+",norm(s),re.UNICODE)

def load_cases(path):
    rows=lab.read_json(path)
    if not isinstance(rows,list) or not 1<=len(rows)<=1000:
        raise ValueError("invalid suite")
    ids=set();queries=set()
    for c in rows:
        if set(c)!={"id","group","query","required"}:
            raise ValueError("invalid case")
        if any(not isinstance(c[k],str) or not re.fullmatch(r"[a-z0-9-]{1,64}",c[k]) for k in ("id","group")):
            raise ValueError("invalid ID")
        if not isinstance(c["query"],str) or not 1<=len(c["query"])<=256 or c["id"] in ids or c["query"] in queries:
            raise ValueError("invalid or duplicate query")
        ids.add(c["id"]);queries.add(c["query"])
        g=c["required"]
        if not isinstance(g,list) or not 1<=len(g)<=8 or any(not isinstance(a,list) or not 1<=len(a)<=12 or any(not isinstance(v,str) or not 1<=len(v)<=64 for v in a) for a in g):
            raise ValueError("invalid evidence")
    return rows

class AuditSERP(lab.SERP):
    def __init__(self):
        super().__init__()
        self.products=[];self.product=None;self.pfield=None
    def handle_starttag(self,tag,attrs):
        super().handle_starttag(tag,attrs)
        a=dict(attrs);cls=a.get("class","").split()
        if tag=="article" and "product-card" in cls:
            self.product={"url":"","title":"","snippet":"","price":""}
        if self.product is not None:
            if tag=="h3":self.pfield="title"
            elif tag=="a" and self.pfield=="title":self.product["url"]=a.get("href","")
            elif tag=="p" and "product-description" in cls:self.pfield="snippet"
            elif tag=="p" and "product-price" in cls:self.pfield="price"
    def handle_data(self,data):
        super().handle_data(data)
        if self.product is not None and self.pfield:
            self.product[self.pfield]+=data
    def handle_endtag(self,tag):
        super().handle_endtag(tag)
        if tag in ("p","h3"):self.pfield=None
        if tag=="article" and self.product is not None:
            if not lab.valid_url(self.product["url"]):raise ValueError("invalid product URL")
            self.products.append({k:" ".join(v.split()) for k,v in self.product.items()})
            self.product=None
    def finish(self):
        self.close()
        if not self.layout or self.current is not None or self.product is not None or len(self.results)>10 or len(self.products)>10:
            raise ValueError("unexpected SERP structure")
        return {"results":self.results,"products":self.products,"notices":self.notices}

def fetch(q):
    start=time.monotonic()
    op=urllib.request.build_opener(urllib.request.ProxyHandler({}),lab.NoRedirect())
    try:
        with op.open(lab.BASE+"/search?"+urlencode({"q":q}),timeout=5) as response:
            raw=response.read(lab.LIMIT+1)
            if response.status!=200 or len(raw)>lab.LIMIT:raise ValueError("invalid response")
        p=AuditSERP();p.feed(raw.decode("utf-8",errors="strict"));v=p.finish()
        v["ms"]=round((time.monotonic()-start)*1000,3)
        return v
    except urllib.error.HTTPError as e:return {"error":"HTTP "+str(e.code)}
    except (OSError,ValueError) as e:return {"error":type(e).__name__}

def signal(pattern,words,host):
    p=norm(pattern)
    if p.startswith("@"):return host==p[1:] or host.endswith("."+p[1:])
    if len(p)<4 or any(ch.isdigit() for ch in p):return p in words
    return any(w.startswith(p) for w in words)

def evidence(case,hit):
    u=urlsplit(hit["url"]);host=norm(u.hostname or "")
    text=hit["title"]+" "+hit["snippet"]+" "+unquote(u.path)
    w=tokens(text)
    missing=[g for g in case["required"] if not any(signal(p,w,host) for p in g)]
    return {**hit,"missing":missing,"all_expected_signals":not missing}

def analyze(case,raw):
    if "error" in raw:return {"status":"error","error":raw["error"],"hits":[],"products":[]}
    hits=[evidence(case,h) for h in raw["results"]]
    products=[evidence(case,h) for h in raw["products"]]
    ranks=[i+1 for i,h in enumerate(hits) if h["all_expected_signals"]]
    status="empty" if not hits else "no_full_signal" if not ranks else "below_top3" if ranks[0]>3 else "top3_signal"
    flags=[]
    if len({h["url"] for h in hits})!=len(hits):flags.append("duplicate_url")
    if any(len(h["title"])>110 for h in hits):flags.append("oversized_title")
    if any(len(h["snippet"])>230 for h in hits):flags.append("oversized_snippet")
    hosts=collections.Counter(urlsplit(h["url"]).hostname for h in hits)
    if len(hits)>=5 and max(hosts.values(),default=0)>=len(hits)*.8:flags.append("host_concentration")
    if products and (case["group"]=="navigation" or case["query"].split()[0].lower() in {"как","что","почему","когда","сколько"}):flags.append("review_product_intent")
    if products and not any(h["all_expected_signals"] for h in products):flags.append("review_product_relevance")
    return {"status":status,"ms":raw["ms"],"first_full_signal_rank":ranks[0] if ranks else None,"flags":flags,"hits":hits,"products":products,"notices":raw["notices"]}

def summarize(results):
    times=sorted(r["ms"] for r in results if "ms" in r)
    return {"queries":len(results),"statuses":dict(collections.Counter(r["status"] for r in results)),
            "flags":dict(collections.Counter(f for r in results for f in r.get("flags",[]))),
            "p95_ms":times[math.ceil(.95*len(times))-1] if times else None}

# Explicit natural-language probes for representative difficult cases.
PROBES={
 "купить квартиру":"квартира","купть квартру":"квартира",
 "купть бмв х5":"BMW X5","remont kvartiry":"ремонт квартиры",
 "ghbdtn":"привет","rfhnf vjcrds":"карта Москвы","gjujlf":"погода",
 "что такое инфляция":"инфляция","почему небо голубое":"голубое небо",
 "как приготовить борщ":"борщ","купить стиральную машину":"стиральная машина",
 "купить ноутбук":"ноутбук","стамотология Москва":"стоматология Москва",
 "холодилник купить":"холодильник","ноутбку купить":"ноутбук",
}
def topic_probe(c):
    if c["query"] in PROBES:return PROBES[c["query"]]
    words=tokens(c["query"])
    result=[]
    for group in c["required"][:2]:
        if any(p.startswith("@") for p in group):continue
        for w in words:
            if any(signal(p,[w],"") for p in group) and w not in result:
                result.append(w);break
    return " ".join(result)

def audit(cases,request=fetch,pause=time.sleep,probe_limit=40):
    out={};probes={};groups=collections.defaultdict(list)
    for i,c in enumerate(cases):
        if i:pause(.25)
        v=analyze(c,request(c["query"]))
        # A controlled topic-only probe can reveal a possible retrieval
        # miss, but even its absence cannot prove the corpus has no document.
        if v["status"] in {"empty","no_full_signal"} and c["group"]!="operators":
            probe=topic_probe(c)
            if probe and probe!=c["query"]:
                if probe not in probes and len(probes)<probe_limit:
                    pause(.25);probes[probe]=request(probe)
                if probe in probes:
                    p=probes[probe]
                    v["topic_probe"]={"query":probe,"hits":p.get("results",[]),"matching_original_signals":sum(evidence(c,h)["all_expected_signals"] for h in p.get("results",[])),"error":p.get("error")}
        out[c["id"]]=v;groups[c["group"]].append(v)
        if (i+1)%25==0:print(f"{i+1}/{len(cases)} captured",flush=True)
    return {"schema":1,"suite_sha256":lab.digest(cases),"observed_utc":time.strftime("%Y-%m-%dT%H:%M:%SZ",time.gmtime()),
            "summary":summarize(list(out.values())),"groups":{k:summarize(v) for k,v in groups.items()},"topic_probes":len(probes),"cases":out,
            "note":"Observable evidence only; not human relevance grades, Precision or NDCG. Absence of visible evidence is not proof of missing corpus documents."}

def compare(cases,before,after):
    if before["suite_sha256"]!=after["suite_sha256"] or set(before["cases"])!=set(after["cases"]):raise ValueError("baseline suite mismatch")
    order={"error":0,"empty":1,"no_full_signal":2,"below_top3":3,"top3_signal":4}
    changes=[]
    for c in cases:
        a=before["cases"][c["id"]];b=after["cases"][c["id"]]
        ar=a.get("first_full_signal_rank");br=b.get("first_full_signal_rank")
        delta=order[b["status"]]-order[a["status"]]
        if delta or ar!=br:
            changes.append({"id":c["id"],"query":c["query"],"before":a["status"],"after":b["status"],"before_rank":ar,"after_rank":br,"direction":"improved_signal" if delta>0 or not delta and ar is not None and br is not None and br<ar else "regressed_signal"})
    return {"before":before["summary"],"after":after["summary"],"changes":changes,"note":"Live index changes can confound ranking comparisons."}

def cell(v):
    s=str(v if v is not None else "").replace("\r"," ").replace("\n"," ").replace("\t"," ")
    return "'"+s if s.startswith(("=","+","-","@")) else s

def export(cases,report,dest):
    dest.mkdir(mode=0o700,parents=True,exist_ok=False)
    lab.write_json(dest/"audit.json",report)
    lab.write_json(dest/"cases.json",cases)
    with (dest/"results.tsv").open("w",encoding="utf-8-sig",newline="") as stream:
        writer=csv.writer(stream,delimiter="\t")
        writer.writerow(["id","group","query","expected","status","vertical","rank","url","title","snippet","missing_evidence","human_grade_0_to_3"])
        for c in cases:
            r=report["cases"][c["id"]]
            rows=[(vertical,i,h) for vertical,key in (("web","hits"),("product","products")) for i,h in enumerate(r[key],1)]
            for vertical,i,h in rows or [("",0,{})]:
                writer.writerow([cell(v) for v in (c["id"],c["group"],c["query"],json.dumps(c["required"],ensure_ascii=False),r["status"],vertical,i,h.get("url"),h.get("title"),h.get("snippet"),json.dumps(h.get("missing"),ensure_ascii=False),"")])
    problems=[{"query":c["query"],"group":c["group"],**report["cases"][c["id"]]} for c in cases if report["cases"][c["id"]]["status"]!="top3_signal" or report["cases"][c["id"]].get("flags")]
    lab.write_json(dest/"problems.json",problems)
    with (dest/"review.txt").open("w",encoding="utf-8") as w:
        w.write(json.dumps(report["summary"],ensure_ascii=False,indent=2)+"\n\n")
        for g,v in report["groups"].items():w.write(g+": "+json.dumps(v,ensure_ascii=False)+"\n")
        w.write("\n=== PROBLEMS ===\n")
        for c in problems:
            w.write("\n"+c["query"]+" | "+c["status"]+" | "+", ".join(c.get("flags",[]))+"\n")
            if c.get("error"):w.write("HTTP: "+c["error"]+"\n")
            for i,h in enumerate(c["hits"][:3],1):w.write(f"{i}. {h['title']} | {h['url']} | missing={h['missing']}\n")
            if "topic_probe" in c:w.write("Probe: "+c["topic_probe"]["query"]+" | "+str(len(c["topic_probe"]["hits"]))+" results\n")
    poolrows=[{k:c[k] for k in ("id","group","query")} for c in cases]
    capture={"schema":1,"suite_sha256":lab.digest(poolrows),"revision_label":"operator live audit","observed_utc":report["observed_utc"],"results":{}}
    for c in cases:
        ident=c["id"];r=report["cases"][ident];unique={}
        for h in r["hits"]:unique.setdefault(h["url"],{k:h[k] for k in ("url","title","snippet")})
        capture["results"][ident]={"error":r["error"]} if r["status"]=="error" else {"results":list(unique.values()),"ms":r["ms"],"notices":r["notices"],"product_count":len(r["products"])}
    for name,obj in (("judgment-suite.json",poolrows),("capture.json",capture),("judgments.json",lab.pool(poolrows,[capture]))):lab.write_json(dest/name,obj)

def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--suite",default=SUITE);p.add_argument("--out",required=True,type=pathlib.Path)
    p.add_argument("--baseline",type=pathlib.Path);p.add_argument("--probe-limit",type=int,default=40)
    p.add_argument("--limit",type=int,default=1000)
    a=p.parse_args()
    if not 0<=a.probe_limit<=100 or not 1<=a.limit<=1000 or a.out.exists():p.error("invalid limits or output exists")
    os.umask(0o077)
    cases=load_cases(a.suite)[:a.limit]
    report=audit(cases,probe_limit=a.probe_limit)
    if a.baseline:report["comparison"]=compare(cases,lab.read_json(a.baseline),report)
    export(cases,report,a.out)
    print(json.dumps(report["summary"],ensure_ascii=False,indent=2))
    print("Audit files:",a.out)
    return int(bool(report["summary"]["statuses"].get("error")))
if __name__=="__main__":
    try:raise SystemExit(main())
    except (OSError,ValueError,KeyError,TypeError) as e:raise SystemExit("Audit failed: "+str(e))
