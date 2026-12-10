#!/usr/bin/env python3
"""Download the official Curlie catalog and import selected origins via oly-source.
Default: registration only. --start-reviewed is an explicit operator approval
of new origins, not a claim that the directory guarantees current site quality.
"""
import argparse
import fcntl
import json
import os
import pathlib
import subprocess
import tempfile
from prepare_category_seeds import prepare, export, RULES

BASE = pathlib.Path("/root/aionet-seeds")
BIN = "/opt/oly/bin/oly-source"
DSN = "/etc/oly/secrets/source-admin/postgres_dsn"
URL = "https://curlie.org/directory-dl"
REASON = "Curlie.org (CC BY 3.0): thematic directory import"
BATCH = 100

def read_batch_result(raw, expected, reviewed):
    data = json.loads(raw)
    items = data["imported"] if reviewed else data
    if not isinstance(items,list) or len(items)!=len(expected):
        raise ValueError("unexpected registration response")
    if any(not isinstance(x,dict) or type(x.get("Created")) is not bool or
           type(x.get("ID")) is not int or x["ID"]<1 or x.get("Origin")!=v
           for x,v in zip(items,expected)):
        raise ValueError("registration response mismatch")
    new = {x["ID"] for x in items if x["Created"]}
    counts = dict(new=len(new),existing=len(items)-len(new),queued=0,capacity=0)
    if reviewed:
        activation=data["activation"] or []
        if not isinstance(activation,list) or len(activation)!=len(new):
            raise ValueError("incomplete activation response")
        for a in activation:
            if a["ID"] not in new:
                raise ValueError("unexpected activation ID")
            new.remove(a["ID"])
            if a["Status"]=="Добавлен, главная страница в очереди":
                counts["queued"]+=1
            elif a["Status"]=="Допущен; очередь заполнена, запуск требуется позже":
                counts["capacity"]+=1
            else:
                raise ValueError("unexpected activation status")
    return counts

def import_origins(origins, run_dir, reviewed, limit, invoke=subprocess.run):
    if not origins or len(origins)>len(RULES)*500 or len(set(origins))!=len(origins):
        raise ValueError("invalid origin list")
    totals=dict(new=0,existing=0,queued=0,capacity=0)
    env=os.environ.copy()
    if reviewed:
        env["AIONET_SOURCE_APPROVAL"]="REVIEWED_CRAWL_AND_REUSE_RIGHTS"
    for start in range(0,len(origins),BATCH):
        batch=origins[start:start+BATCH]
        path=run_dir/f"batch-{start//BATCH+1:04d}.txt"
        path.write_text("\n".join(batch)+"\n",encoding="utf-8")
        args=[BIN,"import-reviewed" if reviewed else "import","-dsn-file",DSN,
              "-input",str(path),"-reason",REASON+("; operator reviewed crawl and reuse rights" if reviewed else "")]
        if reviewed:
            args.extend(["-limit",str(limit)])
        result=invoke(args,env=env,stdout=subprocess.PIPE,check=True,timeout=30)
        counts=read_batch_result(result.stdout,batch,reviewed)
        for k,n in counts.items():
            totals[k]+=n
        record={"processed":start+len(batch),**totals}
        (run_dir/"PROGRESS.json").write_text(json.dumps(record,ensure_ascii=False,indent=2)+"\n",encoding="utf-8")
        print(f"Imported {record['processed']}/{len(origins)}: new={totals['new']} existing={totals['existing']} queued={totals['queued']} capacity={totals['capacity']}",flush=True)
    return totals

def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--per-category",type=int,default=300)
    p.add_argument("--limit",type=int,default=20,help="initial jobs per approved site")
    p.add_argument("--refresh",action="store_true",help="replace cached catalog after successful download")
    p.add_argument("--start-reviewed",action="store_true",help="confirm review of crawl/reuse rights and start new sites; existing policies unchanged")
    a=p.parse_args()
    if os.geteuid()!=0 or not 1<=a.per_category<=500 or not 1<=a.limit<=2000:
        p.error("run as root; invalid limits")
    if not pathlib.Path(BIN).is_file() or not pathlib.Path(DSN).is_file():
        p.error("installed oly-source or private DSN missing")
    os.umask(0o077)
    BASE.mkdir(mode=0o700,parents=True,exist_ok=True)
    with (BASE/".import.lock").open("a") as lock:
        fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
        cache=BASE/"catalog.tar.gz"
        if a.refresh or not cache.is_file():
            with tempfile.TemporaryDirectory(dir=BASE,prefix="download-") as tmp:
                partial=pathlib.Path(tmp)/"catalog.tar.gz"
                subprocess.run(["curl","--fail","--show-error","--silent","--location",
                                "--proto","=https","--proto-redir","=https",
                                "--connect-timeout","20","--max-time","900",
                                "--max-filesize","400000000","--output",str(partial),URL],check=True)
                # Validate and select before replacing an older cached archive.
                selected=prepare(partial,a.per_category)
                if not any(selected.values()):
                    raise ValueError("no catalog candidates")
                partial.replace(cache)
        else:
            selected=prepare(cache,a.per_category)
        run_dir=pathlib.Path(tempfile.mkdtemp(dir=BASE,prefix="run-"))
        packs=run_dir/"packs"
        report=export(selected,packs,a.per_category)
        print(json.dumps(report,ensure_ascii=False,indent=2),flush=True)
        print("Source files:",packs,flush=True)
        origins=(packs/"ALL.txt").read_text(encoding="utf-8").splitlines()
        totals=import_origins(origins,run_dir,a.start_reviewed,a.limit)
        print(json.dumps({"total":len(origins),**totals,"start_reviewed":a.start_reviewed,
                          "report":str(packs/"REPORT.json"),"directory":str(run_dir)},ensure_ascii=False,indent=2))

if __name__=="__main__":
    try:
        main()
    except (OSError,ValueError,KeyError,TypeError,subprocess.SubprocessError) as err:
        raise SystemExit("Catalog import stopped: "+type(err).__name__+
                         ". Completed transactions remain; rerun to skip existing origins.")
