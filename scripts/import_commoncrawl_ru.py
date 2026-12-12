#!/usr/bin/env python3
"""Stream the official CC domain vertices gzip; insert only isolated candidates."""
import argparse
import gzip
import pathlib
import re
import subprocess
import time

DOMAIN=re.compile(rb"(ru|su|xn--p1ai)\.([a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)\Z")
BATCH=2000

def parse_line(raw):
    fields=raw.rstrip(b"\r\n").split(b"\t")
    if len(fields)!=3 or not fields[0].isdigit() or not fields[2].isdigit():
        return None
    rev=fields[1].lower()
    if not rev.startswith((b"ru.",b"su.",b"xn--p1ai.","рф.".encode("utf-8"))):
        return None
    # CC may use UTF-8 IDN labels instead of ASCII.
    if not rev.isascii():
        try:rev=rev.decode("utf-8").encode("idna").lower()
        except UnicodeError:return None
    m=DOMAIN.fullmatch(rev)
    if not m:return None
    return (m[2]+b"."+m[1]).decode("ascii")

def insert_batch(hosts):
    # Values have passed the strict ASCII domain regex: no quotes or escapes.
    if not hosts or any(not DOMAIN.fullmatch(".".join(reversed(h.split("."))).encode("ascii")) for h in hosts):
        raise ValueError("invalid batch")
    sql="SET statement_timeout='25s'; SET lock_timeout='5s'; SELECT crawl.import_cc_ru_candidates(ARRAY["+",".join("'"+h+"'" for h in hosts)+"]::text[]);"
    cmd=["runuser","-u","postgres","--","psql","-X","-P","pager=off","-p","55432","-d","aionet","-v","ON_ERROR_STOP=1","-Atq"]
    for attempt in range(3):
        result=subprocess.run(cmd,input=sql,text=True,capture_output=True,timeout=40)
        if result.returncode==0:return int(result.stdout.strip())
        if "lock timeout" not in result.stderr or attempt==2:raise RuntimeError(result.stderr[:1000])
        time.sleep(2**attempt)

def run(path,target):
    # Idempotent reruns; target is new candidates, not matched rows.
    total=0;scanned=0;matched=0;batch=set()
    with gzip.open(path,"rb") as data:
        while total<target:
            line=data.readline(8193)
            if not line:break
            if len(line)>8192:raise ValueError("oversized graph row")
            scanned+=1
            if scanned%1000000==0:
                print(f"rows={scanned} Russian rows={matched} new={total}",flush=True)
            if scanned>160_000_000:raise ValueError("unexpected graph size")
            h=parse_line(line)
            if h:batch.add(h);matched+=1
            if len(batch)>=min(BATCH,target-total):
                total+=insert_batch(sorted(batch));batch.clear()
                if total//10000!=(total-BATCH)//10000:print(f"rows={scanned} Russian rows={matched} new={total}",flush=True)
                time.sleep(.1)
        if batch and total<target:total+=insert_batch(sorted(batch)[:target-total])
    print(f"Finished: scanned={scanned}, Russian rows={matched}, newly added={total}. Not approved for indexing.",flush=True)
    return total

if __name__=="__main__":
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("input",type=pathlib.Path);p.add_argument("--target",type=int,default=1000000)
    args=p.parse_args()
    if not 1<=args.target<=1000000:p.error("target must be 1..1000000")
    run(args.input,args.target)
