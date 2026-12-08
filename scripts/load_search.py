#!/usr/bin/env python3
"""Bounded open-loop SSR load test against an explicitly local OLY listener."""
import argparse
import concurrent.futures
import http.client
import ipaddress
import json
import math
import pathlib
import time
import urllib.parse

def request(host, port, query):
    start = time.monotonic()
    conn = http.client.HTTPConnection(host, port, timeout=2)
    try:
        conn.request("GET", "/search?" + urllib.parse.urlencode({"q": query}))
        response = conn.getresponse()
        body = response.read((1 << 20) + 1)
        ok = (response.status == 200 and len(body) <= 1 << 20 and
              "text/html" in response.getheader("Content-Type", "") and b"<title>AIONET " in body)
        return ok, (time.monotonic()-start)*1000, str(response.status)
    except (OSError, http.client.HTTPException):
        return False, (time.monotonic()-start)*1000, "transport_error"
    finally:
        conn.close()

def percentile(values, p):
    if not values:
        return None
    data = sorted(values)
    return round(data[max(0, math.ceil(len(data)*p)-1)], 3)

def run(host, port, queries, qps, duration, workers):
    if not ipaddress.ip_address(host).is_loopback or not 1 <= port <= 65535:
        raise ValueError("literal loopback listener required")
    if not 1 <= qps <= 50 or not 1 <= duration <= 7200 or not 1 <= workers <= 32:
        raise ValueError("load profile exceeds bounds")
    if not queries or len(queries) > 10000:
        raise ValueError("invalid query set")
    target = qps * duration
    pending = set()
    success, failures, dropped = 0, 0, 0
    timings, codes = [], {}
    def reap(done):
        nonlocal success, failures
        for future in done:
            ok, elapsed, code = future.result()
            codes[code] = codes.get(code, 0)+1
            if ok:
                success += 1
                timings.append(elapsed)
            else:
                failures += 1
    with concurrent.futures.ThreadPoolExecutor(max_workers=workers) as pool:
        start = time.monotonic()
        for i in range(target):
            due = start+i/qps
            delay = due-time.monotonic()
            if delay > 0:
                time.sleep(delay)
            done = {f for f in pending if f.done()}
            reap(done)
            pending -= done
            # Do not queue or catch up in bursts.
            if len(pending) >= workers or time.monotonic()-due > 1/qps:
                dropped += 1
                continue
            pending.add(pool.submit(request, host, port, queries[i % len(queries)]))
        reap(concurrent.futures.as_completed(pending))
    return {"target":target,"success":success,"failed":failures,"dropped":dropped,
            "error_rate":(failures+dropped)/target,"p50_ms":percentile(timings,.5),
            "p95_ms":percentile(timings,.95),"p99_ms":percentile(timings,.99),
            "status_counts":codes,"qps":qps,"duration_seconds":duration,
            "workers":workers,"connection_profile":"new_connection_per_request",
            "ssr_gate":success>0 and (failures+dropped)/target<.005 and percentile(timings,.95)<=500}

def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--host",default="127.0.0.1")
    p.add_argument("--port",type=int,default=8081)
    p.add_argument("--queries",type=pathlib.Path,required=True)
    p.add_argument("--qps",type=int,default=20)
    p.add_argument("--duration",type=int,default=120)
    p.add_argument("--workers",type=int,default=8)
    a=p.parse_args()
    if a.queries.stat().st_size>4*1024*1024:
        p.error("query file too large")
    queries=[s.strip() for s in a.queries.read_text(encoding="utf-8").splitlines() if s.strip()]
    if any(len(s)>256 or len(s.encode("utf-8"))>1024 for s in queries):
        p.error("oversized query")
    result=run(a.host,a.port,queries,a.qps,a.duration,a.workers)
    print(json.dumps(result,indent=2))
    return 0 if result["ssr_gate"] else 1

if __name__=="__main__":
    raise SystemExit(main())
