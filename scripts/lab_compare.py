#!/usr/bin/env python3
"""Compare isolated morphology runs on one immutable, reviewed JSONL corpus."""
import argparse
import hashlib
import json
import math
import pathlib
import subprocess

PROFILES = ('none', 'lemmatize_ru', 'lemmatize_ru_all')
MAX_LINE = 1 << 20
MAX_REPORT = 1 << 20


def decode(raw):
    def unique(pairs):
        out = {}
        for key, value in pairs:
            if key in out:
                raise ValueError('duplicate JSON key')
            out[key] = value
        return out
    return json.loads(raw, object_pairs_hook=unique)


def rows(path, maximum, visit):
    h = hashlib.sha256()
    n = 0
    with pathlib.Path(path).open('rb') as f:
        while raw := f.readline(MAX_LINE + 1):
            n += 1
            if len(raw) > MAX_LINE or n > maximum:
                raise ValueError('dataset bounds exceeded')
            h.update(raw)
            visit(decode(raw))
    if not n:
        raise ValueError('empty dataset')
    return n, h.hexdigest()


def inventory(corpus, queries):
    ids, seen_queries = set(), set()
    positives = 0
    def document(d):
        if not isinstance(d, dict) or set(d) != {'id', 'title', 'body'}:
            raise ValueError('invalid document fields')
        ident, title, body = d['id'], d['title'], d['body']
        if type(ident) is not int or not 0 < ident < 2**63 or ident in ids or not isinstance(title, str) or not isinstance(body, str) or len(title.encode()) > 8192 or len(body.encode()) > 128 << 10 or not (title + body).strip():
            raise ValueError('invalid document')
        ids.add(ident)
    def judgment(j):
        nonlocal positives
        if not isinstance(j, dict) or set(j) != {'query', 'grades'} or not isinstance(j['query'], str) or not isinstance(j['grades'], dict):
            raise ValueError('invalid judgment')
        q = j['query']
        if not q.strip() or len(q.encode()) > 1024 or q in seen_queries:
            raise ValueError('invalid or duplicate query')
        seen_queries.add(q)
        relevant = False
        for k, v in j['grades'].items():
            if not k.isascii() or not k.isdecimal() or len(k) > 19 or str(int(k)) != k or int(k) not in ids or type(v) is not int or not 0 <= v <= 3:
                raise ValueError('invalid qrel')
            relevant |= v > 0
        positives += int(relevant)
    documents, corpus_hash = rows(corpus, 1000000, document)
    query_count, queries_hash = rows(queries, 10000, judgment)
    return dict(documents=documents, queries=query_count, positive_queries=positives,
                corpus_sha256=corpus_hash, queries_sha256=queries_hash)


def number(x, low, high):
    if type(x) not in (int, float) or not math.isfinite(x) or not low <= x <= high:
        raise ValueError('invalid measurement')
    return x


def validate(report, profile, data, repeat):
    if report['profile'] != profile or report['documents'] != data['documents'] or report['queries'] != data['queries']:
        raise ValueError('dataset or profile mismatch')
    for k in ('documents', 'queries', 'success', 'failed', 'judged_successful_first_pass'):
        if type(report[k]) is not int or report[k] < 0:
            raise ValueError('invalid count')
    if report['success'] + report['failed'] != data['queries'] * repeat:
        raise ValueError('inconsistent request count')
    if report['failed'] or report['judged_successful_first_pass'] != data['positive_queries']:
        raise ValueError('failed or incomplete workload')
    if not data['positive_queries']:
        raise ValueError('no positive judgments')
    p = [number(report[k], 0, 60000) for k in ('p50_ms', 'p95_ms', 'p99_ms')]
    if p != sorted(p):
        raise ValueError('inconsistent percentiles')
    for k in ('ndcg_at_10', 'pooled_recall_at_100'):
        number(report[k], 0, 1)
    number(report['ingest_seconds'], 0, 86400)
    return {k: report[k] for k in ('profile', 'documents', 'queries', 'success', 'failed', 'judged_successful_first_pass', 'p50_ms', 'p95_ms', 'p99_ms', 'ndcg_at_10', 'pooled_recall_at_100', 'ingest_seconds')}


def compare(corpus, queries, repeat, run):
    if type(repeat) is not int or not 1 <= repeat <= 10:
        raise ValueError('invalid repeat count')
    data = inventory(corpus, queries)
    results = []
    for profile in PROFILES:
        report = run(profile)
        if inventory(corpus, queries) != data:
            raise ValueError('dataset changed during comparison')
        results.append(validate(report, profile, data, repeat))
    return dict(schema=1, dataset=data, repeat=repeat, profiles=results,
                meets_corpus_size_target=data['documents'] >= 10000,
                meets_judgment_count_target=data['positive_queries'] >= 1500,
                production_approved=False,
                caveat='Sequential lab measurements only; no proof of lawful provenance, quality significance or concurrent capacity.')


def main():
    p = argparse.ArgumentParser(description=__doc__)
    for name in ('binary', 'corpus', 'queries'):
        p.add_argument('--' + name, required=True, type=pathlib.Path)
    p.add_argument('--repeat', type=int, default=1)
    p.add_argument('--port', type=int, default=9308)
    p.add_argument('--confirm-private-lab', action='store_true', required=True)
    a = p.parse_args()
    if not 1 <= a.port <= 65535 or not a.binary.is_absolute() or not a.binary.is_file():
        p.error('absolute reviewed binary and loopback port required')
    def run(profile):
        r = subprocess.run([str(a.binary), '-endpoint', f'http://127.0.0.1:{a.port}',
                            '-corpus', str(a.corpus), '-queries', str(a.queries), '-morphology', profile,
                            '-repeat', str(a.repeat)], stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
                           timeout=7200, check=True)
        if len(r.stdout) > MAX_REPORT:
            raise ValueError('oversized lab report')
        return decode(r.stdout)
    try:
        result = compare(a.corpus, a.queries, a.repeat, run)
    except (OSError, ValueError, TypeError, KeyError, AttributeError, RecursionError, subprocess.SubprocessError):
        p.exit(2, 'Lab comparison failed; inspect isolated engine and dataset. No acceptance.\n')
    print(json.dumps(result, indent=2, allow_nan=False))
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
