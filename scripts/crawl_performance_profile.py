#!/usr/bin/env python3
"""Select a bounded performance profile; retain reviewed sandbox limits."""
import json
import os
import pathlib
import shutil
import sys
import tempfile

def profile(ram_mib,available_mib,cpus,free_gib):
    if available_mib < 300 or free_gib < 4:
        raise ValueError("Insufficient available memory or disk; no increase applied")
    if ram_mib >= 7000 and cpus >= 4 and available_mib >= 1800 and free_gib >= 25:
        return (400000,40000,100,15,16)
    if ram_mib >= 3500 and cpus >= 2 and available_mib >= 1000 and free_gib >= 12:
        return (250000,25000,100,15,16)
    if ram_mib >= 1700 and available_mib >= 500 and free_gib >= 8:
        return (120000,12000,125,10,11)
    return (80000,8000,200,8,9)

def maximum_profile(ram_mib,available_mib,cpus,free_gib):
    base=profile(ram_mib,available_mib,cpus,free_gib)
    # Operator opt-in: raise the daily allowance, not the reviewed maximum
    # connection/memory envelope. Counters are never reset. Retain 10%
    # discovery share within the existing 40k absolute ceiling.
    if base[0]==400000:
        return (500000,100000,100,15,24)
    if base[0]==250000:
        return (400000,80000,100,15,24)
    if base[0]==120000:
        return (300000,60000,100,10,17)
    return base

def select(maximum=False):
    mem={}
    for line in pathlib.Path("/proc/meminfo").read_text().splitlines():
        if line.startswith(("MemTotal:","MemAvailable:")):
            k,v=line.split(":",1);mem[k]=int(v.split()[0])//1024
    free=min(shutil.disk_usage(p).free for p in ("/","/var/lib"))/(1<<30)
    choose=maximum_profile if maximum else profile
    return choose(mem["MemTotal"],mem["MemAvailable"],len(os.sched_getaffinity(0)),free)

def update(path,changes):
    p=pathlib.Path(path)
    if p.is_symlink() or not p.is_file():
        raise ValueError("Expected regular configuration file")
    data=json.loads(p.read_text());data.update(changes)
    st=p.stat()
    fd,name=tempfile.mkstemp(dir=p.parent)
    try:
        with os.fdopen(fd,"w") as out:
            os.fchmod(out.fileno(),st.st_mode&0o777);os.fchown(out.fileno(),st.st_uid,st.st_gid)
            json.dump(data,out,indent=2);out.write("\n");out.flush();os.fsync(out.fileno())
        os.replace(name,p)
    finally:
        if os.path.exists(name):os.unlink(name)

if __name__=="__main__":
    if sys.argv[1:] in (["select"],["select","--max"]):
        print(*select(maximum=len(sys.argv)==3))
    elif len(sys.argv)==4 and sys.argv[1]=="apply":
        crawl,fetch=map(int,sys.argv[2:])
        if not 1<=crawl<=15 or not crawl<fetch<=24:raise ValueError("Invalid concurrency")
        update("/etc/oly/crawl.json",{"concurrency":crawl,"adaptive_crawl":True,"frontier_coalesce":True,"frontier_batch_discovery":True})
        update("/etc/oly/fetch.json",{"parallel":fetch,"reuse_connections":True})
    else:raise SystemExit("Usage: select | apply CRAWL FETCH")
