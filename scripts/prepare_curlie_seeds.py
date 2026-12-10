#!/usr/bin/env python3
"""Read official Curlie website TSV(s) and create reviewable AIONET import batches.

No requests, no automatic approval, no archive extraction. Source attribution:
Curlie.org (https://www.curlie.org/), CC BY 3.0, https://www.curlie.org/docs/en/license.html
"""
import argparse
import csv
import ipaddress
import pathlib
import re
import sys
import tarfile
import io
from urllib.parse import urlsplit

EXCLUDED = ("yandex.ru","ya.ru","dzen.ru","google.ru","google.com","mail.ru","rambler.ru","vk.com","ok.ru","liveinternet.ru","2gis.ru")
def origin(value, suffixes):
    try:
        u=urlsplit(value.strip())
        if u.scheme not in ("http","https") or not u.hostname or u.username or u.password or u.port is not None:
            return None
        h=u.hostname.rstrip(".").encode("idna").decode("ascii").lower()
        if len(h)>253 or not all(re.fullmatch(r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?",x) for x in h.split(".")) or "." not in h:
            return None
        try:
            ipaddress.ip_address(h)
            return None
        except ValueError:
            pass
        if suffixes and not any(h.endswith("."+s) for s in suffixes):
            return None
        if any(h==x or h.endswith("."+x) for x in EXCLUDED):
            return None
        return u.scheme+"://"+h
    except (ValueError,UnicodeError):
        return None

def records(path):
    if tarfile.is_tarfile(path):
        with tarfile.open(path,"r|*") as archive:
            for member in archive:
                if not member.isfile() or not member.name.lower().endswith("-c.tsv"):
                    continue
                handle=archive.extractfile(member)
                if handle is not None:
                    with io.TextIOWrapper(handle,encoding="utf-8-sig",errors="strict",newline="") as stream:
                        yield from csv.reader(stream,delimiter="\t")
    else:
        with path.open(encoding="utf-8-sig",newline="") as stream:
            yield from csv.reader(stream,delimiter="\t")

def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("input",type=pathlib.Path)
    parser.add_argument("output",type=pathlib.Path)
    parser.add_argument("--limit",type=int,default=1000)
    parser.add_argument("--url-column",type=int,help="1-based URL column; default: unique URL cell")
    parser.add_argument("--all-tlds",action="store_true",help="Include non-Russian TLDs (review separately)")
    args=parser.parse_args()
    if not 1<=args.limit<=30000 or args.url_column is not None and args.url_column<1:
        parser.error("invalid limit/column")
    if args.output.exists():
        parser.error("output directory must be new")
    suffixes=() if args.all_tlds else ("ru","su","xn--p1ai")
    seen=set()
    results=[]
    for row in records(args.input):
        if args.url_column is not None:
            fields=row[args.url_column-1:args.url_column]
        else:
            fields=[v for v in row if v.strip().startswith(("http://","https://"))]
            if len(fields)!=1:
                continue
        for field in fields:
            v=origin(field,suffixes)
            if v and v not in seen:
                seen.add(v);results.append(v)
        if len(results)>=args.limit:
            break
    if not results:
        raise SystemExit("No candidates found; inspect the official README/TSV URL column.")
    args.output.mkdir()
    for i in range(0,len(results),100):
        (args.output/f"batch-{i//100+1:04d}.txt").write_text("\n".join(results[i:i+100])+"\n",encoding="utf-8")
    (args.output/"SOURCE.txt").write_text("Curlie.org — https://www.curlie.org/ — CC BY 3.0\nhttps://www.curlie.org/docs/en/license.html\nReview candidates; domains are not verified locations or permission to crawl.\n",encoding="utf-8")
    print(f"Prepared {len(results)} candidates in {args.output}. Review before import; retain attribution.")
if __name__=="__main__":
    main()
