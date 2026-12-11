#!/usr/bin/env python3
"""Import reviewed host-level decisions only. No network access."""
import argparse
import ipaddress
import pathlib
import re
import subprocess

def read_hosts(path):
    if path.stat().st_size > 32 * 1024 * 1024:
        raise ValueError("input too large")
    hosts = set()
    for line in path.read_text(encoding="utf-8-sig").splitlines():
        v = line.strip().lower()
        if not v or v.startswith("#"):
            continue
        # Reject URLs, IPs and wildcards; URL-level decisions are not host bans.
        v = v.removeprefix("www.")
        if len(v)>253 or "." not in v or any(not re.fullmatch(r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?",p) for p in v.split(".")):
            raise ValueError("invalid host input; use ASCII IDNA hostnames only")
        try:
            ipaddress.ip_address(v)
        except ValueError:
            pass
        else:
            raise ValueError("IP address is not a host decision")
        hosts.add(v)
    if not hosts:
        raise ValueError("empty input")
    return sorted(hosts)

def sql_quote(v):
    return "'" + v.replace("'", "''") + "'"

def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--input", type=pathlib.Path, required=True)
    p.add_argument("--reason", required=True)
    p.add_argument("--apply-reviewed", action="store_true")
    a=p.parse_args()
    if not a.reason.strip() or len(a.reason.encode())>1024 or any(ord(c)<32 for c in a.reason):
        p.error("invalid reason")
    try:
        hosts=read_hosts(a.input)
    except (OSError, ValueError) as exc:
        p.error(str(exc))
    print("Validated host decisions:",len(hosts),flush=True)
    if not a.apply_reviewed:
        print("Dry run. Use --apply-reviewed only after reviewing scope and basis.")
        return
    for i in range(0,len(hosts),200):
        batch=hosts[i:i+200]
        sql="BEGIN; SET LOCAL lock_timeout='3s'; SET LOCAL statement_timeout='60s'; SELECT crawl.block_source_hosts(ARRAY["+ ",".join(map(sql_quote,batch)) +"]::text[],"+sql_quote(a.reason)+"); COMMIT;"
        # Avoid displaying host names, URL paths or registry contents in logs.
        result=subprocess.run(["runuser","-u","postgres","--","psql","-X","-qAt","-v","ON_ERROR_STOP=1","-p","55432","-d","aionet"],input=sql,text=True,capture_output=True,timeout=75)
        if result.returncode:
            raise SystemExit("Import stopped; inspect PostgreSQL securely. Completed batches are retained.")
        print("Processed",i+len(batch),"of",len(hosts),"; disabled origins:",result.stdout.strip(),flush=True)

if __name__=="__main__":
    main()
