#!/usr/bin/env python3
"""Read-only live search regression laboratory, using manually judged URL pools."""
import argparse
import hashlib
import html.parser
import json
import math
import os
import pathlib
import re
import statistics
import time
import urllib.request
from urllib.parse import urlencode, urlsplit

LIMIT = 2 << 20
BASE = "http://127.0.0.1:8080"

def read_json(path):
    with open(path, "rb") as f:
        raw = f.read((16 << 20) + 1)
    if len(raw) > 16 << 20:
        raise ValueError("JSON too large")
    def unique(pairs):
        d = {}
        for k, v in pairs:
            if k in d:
                raise ValueError("duplicate key")
            d[k] = v
        return d
    return json.loads(raw, object_pairs_hook=unique)

def write_json(path, obj):
    with open(path, "x", encoding="utf-8") as f:
        json.dump(obj, f, ensure_ascii=False, indent=2, allow_nan=False)
        f.write("\n")

def digest(obj):
    return hashlib.sha256(json.dumps(obj, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode()).hexdigest()

def suite(path):
    rows = read_json(path)
    if not isinstance(rows, list) or not 1 <= len(rows) <= 1000:
        raise ValueError("suite bounds")
    seen, queries = set(), set()
    for r in rows:
        if set(r) != {"id", "group", "query"} or not all(isinstance(v, str) for v in r.values()):
            raise ValueError("invalid query record")
        if not re.fullmatch(r"[a-z0-9-]{1,64}", r["id"]) or not re.fullmatch(r"[a-z0-9-]{1,64}", r["group"]) or not 1 <= len(r["query"]) <= 256:
            raise ValueError("invalid query fields")
        if r["id"] in seen or r["query"] in queries:
            raise ValueError("duplicate query")
        seen.add(r["id"])
        queries.add(r["query"])
    return rows

def valid_url(url):
    if not isinstance(url, str) or not 1 <= len(url) <= 4096 or any(ord(c) < 32 for c in url):
        return False
    try:
        p = urlsplit(url)
        return p.scheme in ("http", "https") and bool(p.hostname) and p.username is None and p.password is None and p.port in (None, 80, 443)
    except ValueError:
        return False

class SERP(html.parser.HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.layout = False
        self.results = []
        self.current = None
        self.field = None
        self.notice = False
        self.notices = []
        self.product_count = 0

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        cls = a.get("class", "").split()
        if "serp-layout" in cls:
            self.layout = True
        if tag == "article" and "product-card" in cls:
            self.product_count += 1
        if tag == "article" and "result-card" in cls:
            if self.current is not None:
                raise ValueError("nested result")
            self.current = {"url": "", "title": "", "snippet": ""}
        if self.current is not None:
            if tag == "h2":
                self.field = "title"
            elif tag == "a" and self.field == "title":
                self.current["url"] = a.get("href", "")
            elif tag == "p" and "snippet" in cls:
                self.field = "snippet"
        if tag == "p" and "notice" in cls:
            self.notice = True
            self.notices.append("")

    def handle_data(self, data):
        if self.current is not None and self.field:
            self.current[self.field] += data
        if self.notice:
            self.notices[-1] += data

    def handle_endtag(self, tag):
        if tag in ("h2", "p"):
            self.field = None
        if tag == "p":
            self.notice = False
        if tag == "article" and self.current is not None:
            row = self.current
            self.current = None
            self.field = None
            if not valid_url(row["url"]):
                raise ValueError("invalid result URL")
            for key in ("title", "snippet"):
                row[key] = " ".join(row[key].split())
            self.results.append(row)

    def finish(self):
        self.close()
        if not self.layout or self.current is not None or len(self.results) > 10:
            raise ValueError("unexpected SERP structure")
        if len({r["url"] for r in self.results}) != len(self.results):
            raise ValueError("duplicate organic URL")
        return {"results": self.results, "notices": self.notices, "product_count": self.product_count}

class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        raise ValueError("unexpected redirect")

def fetch(query):
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    start = time.monotonic()
    with opener.open(BASE + "/search?" + urlencode({"q": query}), timeout=5) as response:
        raw = response.read(LIMIT + 1)
        if response.status != 200 or len(raw) > LIMIT:
            raise ValueError("invalid response")
    parser = SERP()
    parser.feed(raw.decode("utf-8", errors="strict"))
    out = parser.finish()
    out["ms"] = round((time.monotonic() - start) * 1000, 3)
    return out

def capture(rows, revision, request=fetch, pause=time.sleep):
    results = {}
    for i, row in enumerate(rows):
        if i:
            pause(0.25)
        try:
            results[row["id"]] = request(row["query"])
        except (OSError, ValueError) as err:
            results[row["id"]] = {"error": type(err).__name__}
    return {"schema": 1, "suite_sha256": digest(rows), "revision_label": revision,
            "observed_utc": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()), "results": results}

def validate_run(rows, run):
    if run["schema"] != 1 or run["suite_sha256"] != digest(rows) or set(run["results"]) != {r["id"] for r in rows}:
        raise ValueError("run/suite mismatch")
    for row in run["results"].values():
        if "error" in row:
            continue
        hits = row["results"]
        if not isinstance(hits, list) or len(hits) > 10 or len({h["url"] for h in hits}) != len(hits):
            raise ValueError("invalid hits")
        if not all(valid_url(h["url"]) and isinstance(h["title"], str) and isinstance(h["snippet"], str) for h in hits):
            raise ValueError("invalid hit")
        if type(row["ms"]) not in (int, float) or not math.isfinite(row["ms"]) or row["ms"] < 0:
            raise ValueError("invalid latency")

def pool(rows, runs, prior=None):
    out = {}
    if prior is not None:
        if prior["suite_sha256"] != digest(rows):
            raise ValueError("judgment suite mismatch")
        out = prior["queries"]
        if set(out) != {r["id"] for r in rows}:
            raise ValueError("judgment IDs mismatch")
    for run in runs:
        validate_run(rows, run)
    for row in rows:
        q = out.setdefault(row["id"], {"query": row["query"], "urls": {}})
        if q["query"] != row["query"]:
            raise ValueError("judgment query mismatch")
        for run in runs:
            for h in run["results"][row["id"]].get("results", []):
                q["urls"].setdefault(h["url"], {"title": h["title"], "snippet": h["snippet"], "grade": None})
    return {"schema": 1, "suite_sha256": digest(rows), "queries": out}

def grades_for(q):
    grades = {}
    for url, row in q["urls"].items():
        g = row["grade"]
        if not valid_url(url) or (g is not None and (type(g) is not int or not 0 <= g <= 3)):
            raise ValueError("invalid judgment")
        if g is not None:
            grades[url] = g
    return grades

def dcg(grades):
    return sum((2**g - 1) / math.log2(i + 2) for i, g in enumerate(grades[:10]))

def measure(run_row, grades):
    if "error" in run_row:
        return {"error": run_row["error"]}
    urls = [h["url"] for h in run_row["results"]]
    known = sum(u in grades for u in urls)
    relevant = sum(grades.get(u, 0) > 0 for u in urls)
    ideal = dcg(sorted(grades.values(), reverse=True))
    positives = sum(g > 0 for g in grades.values())
    # Unknown results are not silently treated as bad. Only complete returned
    # sets have scores; NDCG/recall are relative to the judged pool, not corpus.
    complete = known == len(urls)
    return {"returned": len(urls), "judged": known, "ms": run_row["ms"],
            "precision_at_10": relevant / 10 if complete and positives else None,
            "ndcg_at_10": dcg([grades.get(u, 0) for u in urls]) / ideal if complete and ideal else None,
            "pooled_recall_at_10": relevant / positives if complete and positives else None,
            "known_positive_pool": positives, "empty": not urls}

def aggregate(values):
    ok = [v for v in values if "error" not in v]
    latency = sorted(v["ms"] for v in ok)
    scores = [v for v in ok if v["ndcg_at_10"] is not None]
    def avg(k):
        return statistics.mean(v[k] for v in scores) if scores else None
    return {"queries": len(values), "errors": len(values)-len(ok), "empty": sum(v["empty"] for v in ok),
            "scored_queries": len(scores), "returned": sum(v["returned"] for v in ok),
            "judged": sum(v["judged"] for v in ok), "p95_ms": latency[math.ceil(.95*len(latency))-1] if latency else None,
            "precision_at_10": avg("precision_at_10"), "ndcg_at_10": avg("ndcg_at_10"),
            "pooled_recall_at_10": avg("pooled_recall_at_10")}

def evaluate(rows, run, judgments, baseline=None):
    validate_run(rows, run)
    merged = pool(rows, [run] + ([baseline] if baseline is not None else []), judgments)
    values, groups, regressions = {}, {}, []
    paired = []
    for row in rows:
        ident = row["id"]
        grades = grades_for(merged["queries"][ident])
        v = measure(run["results"][ident], grades)
        values[ident] = v
        groups.setdefault(row["group"], []).append(v)
        if baseline is not None:
            old = measure(baseline["results"][ident], grades)
            a, b = old.get("ndcg_at_10"), v.get("ndcg_at_10")
            if a is not None and b is not None:
                paired.append((a, b))
                if b < a - 1e-9:
                    regressions.append({"id": ident, "query": row["query"], "before": a, "after": b})
    summary = aggregate(list(values.values()))
    report = {"revision_label": run["revision_label"], "suite_sha256": digest(rows), "summary": summary,
              "groups": {g: aggregate(v) for g, v in groups.items()}, "queries": values,
              "paired_scored_queries": len(paired), "regressions": regressions,
              "paired_ndcg_delta": statistics.mean(b-a for a,b in paired) if paired else None,
              "production_approved": False,
              "note": "Live mutable index; scores are conditional on manual pooled judgments. No corpus-wide recall or load-test claim."}
    return report

def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--suite", default="lab/fixtures/live_queries.json")
    sub = p.add_subparsers(dest="mode", required=True)
    c = sub.add_parser("capture")
    c.add_argument("--out", required=True)
    c.add_argument("--revision", default="unverified")
    q = sub.add_parser("pool")
    q.add_argument("--run", action="append", required=True)
    q.add_argument("--prior")
    q.add_argument("--out", required=True)
    e = sub.add_parser("evaluate")
    e.add_argument("--run", required=True)
    e.add_argument("--judgments", required=True)
    e.add_argument("--baseline")
    e.add_argument("--out", required=True)
    args = p.parse_args()
    os.umask(0o077)
    rows = suite(args.suite)
    if args.mode == "capture":
        result = capture(rows, args.revision)
        write_json(args.out, result)
        failed = sum("error" in v for v in result["results"].values())
        print(f"Captured {len(rows)} queries; errors={failed}; {args.out}")
        return int(failed > 0)
    if args.mode == "pool":
        result = pool(rows, [read_json(v) for v in args.run], read_json(args.prior) if args.prior else None)
        write_json(args.out, result)
        print("Judgment pool created. Grade 0–3 manually; null means unjudged.")
        return 0
    result = evaluate(rows, read_json(args.run), read_json(args.judgments), read_json(args.baseline) if args.baseline else None)
    write_json(args.out, result)
    print(json.dumps({k: result[k] for k in ("summary", "paired_scored_queries", "paired_ndcg_delta", "regressions")}, ensure_ascii=False, indent=2))
    return int(result["summary"]["errors"] > 0)

if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (OSError, ValueError, KeyError, TypeError) as err:
        raise SystemExit("Search laboratory failed: " + str(err))
