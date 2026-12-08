#!/usr/bin/env python3
"""Bounded open-loop SSR load test against an explicitly local AIONET listener."""
import argparse
import concurrent.futures
import http.client
import ipaddress
import json
import math
import pathlib
import time
import urllib.parse

MAX_LATENCY_MS = 10000

class Histogram:
    """Conservative millisecond upper bounds; overflow is never a fast hit."""
    def __init__(self):
        self.bins = [0] * (MAX_LATENCY_MS + 1)
        self.count = 0
        self.overflow = 0

    def add(self, elapsed):
        self.count += 1
        if not math.isfinite(elapsed) or elapsed < 0 or elapsed > MAX_LATENCY_MS:
            self.overflow += 1
        else:
            self.bins[math.ceil(elapsed)] += 1

    def percentile(self, p):
        if not self.count:
            return None
        rank = math.ceil(self.count * p)
        total = 0
        for ms, n in enumerate(self.bins):
            total += n
            if total >= rank:
                return ms
        return None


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


def run(host, port, queries, qps, duration, workers, *, request_fn=request, profile="ssr"):
    if profile not in ("ssr", "api"):
        raise ValueError("unknown load profile")
    if not ipaddress.ip_address(host).is_loopback or not 1 <= port <= 65535:
        raise ValueError("literal loopback listener required")
    if not 1 <= qps <= 50 or not 1 <= duration <= 86400 or not 1 <= workers <= 32:
        raise ValueError("load profile exceeds bounds")
    if not queries or len(queries) > 10000 or any(not isinstance(q, str) or not q.strip() or len(q)>256 or len(q.encode('utf-8'))>1024 for q in queries):
        raise ValueError("invalid query set")
    target = qps * duration
    pending = set()
    success, failures, dropped = 0, 0, 0
    timings, attempted, codes = Histogram(), Histogram(), {}
    def reap(done):
        nonlocal success, failures
        for future in done:
            ok, elapsed, code = future.result()
            codes[code] = codes.get(code, 0)+1
            attempted.add(elapsed)
            if ok:
                success += 1
                timings.add(elapsed)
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
            pending.add(pool.submit(request_fn, host, port, queries[i % len(queries)]))
        reap(concurrent.futures.as_completed(pending))
    p95 = timings.percentile(.95)
    return {"target":target,"success":success,"failed":failures,"dropped":dropped,
            "error_rate":(failures+dropped)/target,"p50_ms":timings.percentile(.5),
            "p95_ms":p95,"p99_ms":timings.percentile(.99),
            "attempted_p95_ms":attempted.percentile(.95),"attempted_latency_overflow":attempted.overflow,
            "success_latency_overflow":timings.overflow,"latency_bucket_ms":1,
            "status_counts":codes,"qps":qps,"duration_seconds":duration,
            "workers":workers,"connection_profile":"new_connection_per_request",
            profile+"_gate":success>0 and (failures+dropped)/target<.005 and p95 is not None and p95<=(500 if profile=="ssr" else 300) and attempted.overflow==0}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--host",default="127.0.0.1")
    p.add_argument("--port",type=int,default=8081)
    p.add_argument("--queries",type=pathlib.Path,required=True)
    p.add_argument("--qps",type=int,default=20)
    p.add_argument("--duration",type=int,default=120)
    p.add_argument("--workers",type=int,default=8)
    p.add_argument("--confirm-soak",action="store_true",help="required for runs longer than two hours")
    a=p.parse_args()
    if a.duration>7200 and not a.confirm_soak:
        p.error("explicit private staging soak confirmation required")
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
