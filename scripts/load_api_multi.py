#!/usr/bin/env python3
"""Private multi-project load profile; ordinary API authentication and quotas."""
import argparse
import ipaddress
import json
import os
import pathlib
import re
import stat
import threading


def plan(projects, qps, duration):
    if type(qps) is not int or type(duration) is not int or not 1 <= qps <= 50 or not 1 <= duration <= 7200:
        raise ValueError('invalid workload')
    if not isinstance(projects, list) or not 2 <= len(projects) <= 32:
        raise ValueError('2-32 independent staging projects required')
    target = qps * duration
    if target < len(projects):
        raise ValueError('workload too small')
    base, extra = divmod(target, len(projects))
    ids, origins, tokens = set(), set(), set()
    allocation = []
    for i, p in enumerate(projects):
        if set(p) != {'project_id', 'origin', 'token', 'daily_remaining', 'monthly_remaining'}:
            raise ValueError('invalid project fields')
        project, origin, token = p['project_id'], p['origin'], p['token']
        if not isinstance(project, str) or not re.fullmatch(r'[A-Za-z0-9_-]{1,80}', project):
            raise ValueError('invalid project id')
        if not isinstance(origin, str) or not re.fullmatch(r'[a-z0-9](?:[a-z0-9.-]{0,251}[a-z0-9])?', origin) or '..' in origin:
            raise ValueError('invalid origin')
        if not isinstance(token, str) or not re.fullmatch(r'oly_[0-9a-f]{16}\.[A-Za-z0-9_-]{43}', token):
            raise ValueError('invalid token')
        key = token.split('.')[0]
        if project in ids or origin in origins or key in tokens:
            raise ValueError('duplicate project, origin or key id')
        ids.add(project); origins.add(origin); tokens.add(key)
        daily, monthly = p['daily_remaining'], p['monthly_remaining']
        count = base + (i < extra)
        if type(daily) is not int or type(monthly) is not int or not count <= daily <= 100000 or not count <= monthly <= 50000:
            raise ValueError('insufficient verified quota')
        allocation.append(count)
    return allocation


class Dispatcher:
    def __init__(self, projects, allocation, queries, request_fn):
        self.projects, self.allocation, self.queries = projects, allocation, queries
        self.request_fn = request_fn
        self.lock = threading.Lock()
        self.next = 0
        self.attempts = [0] * len(projects)
        self.errors = [0] * len(projects)

    def request(self, host, port, _query):
        with self.lock:
            i = self.next % len(self.projects)
            if self.attempts[i] >= self.allocation[i]:
                raise ValueError('allocation exhausted')
            query = self.queries[self.attempts[i] % len(self.queries)]
            self.next += 1
            self.attempts[i] += 1
        p = self.projects[i]
        ok, elapsed, code = self.request_fn(host, port, query, token=p['token'], origin=p['origin'])
        if not ok:
            with self.lock:
                self.errors[i] += 1
        return ok, elapsed, code

    def report(self):
        return [{'allocated': n, 'attempted': a, 'failed': e} for n, a, e in zip(self.allocation, self.attempts, self.errors)]


def run(host, port, queries, qps, duration, workers, projects):
    import load_api
    import load_search
    if not ipaddress.ip_address(host).is_loopback:
        raise ValueError('literal loopback required')
    allocation = plan(projects, qps, duration)
    for p in projects:
        load_api.validate_token(p['token'])
    d = Dispatcher(projects, allocation, queries, load_api.request)
    result = load_search.run(host, port, queries, qps, duration, workers, request_fn=d.request, profile='api')
    rows = d.report()
    if sum(r['attempted'] for r in rows) != result['success'] + result['failed'] or sum(r['failed'] for r in rows) != result['failed']:
        raise ValueError('inconsistent dispatch accounting')
    result['api_gate'] = (result['api_gate'] and result['attempted_p95_ms'] is not None and
                          result['attempted_p95_ms'] <= 300 and all(r['attempted'] > 0 and r['failed'] * 200 < r['attempted'] for r in rows))
    result.update(endpoint='/v1/site-search', quota_scope='independent_staging_projects', projects=rows, full_s17_acceptance=False)
    return result


def read_private_manifest(path):
    import load_api
    with os.fdopen(os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK), 'rb') as f:
        st = os.fstat(f.fileno())
        if not stat.S_ISREG(st.st_mode) or st.st_mode & 0o077 or st.st_uid != os.getuid():
            raise ValueError('private manifest required')
        raw = f.read(65537)
    if len(raw) > 65536:
        raise ValueError('oversized manifest')
    def unique(pairs):
        result = {}
        for k, v in pairs:
            if k in result:
                raise ValueError('duplicate field')
            result[k] = v
        return result
    rows = json.loads(raw, object_pairs_hook=unique)
    if not isinstance(rows, list) or not 2 <= len(rows) <= 32:
        raise ValueError('invalid project list')
    result = []
    for p in rows:
        if set(p) != {'project_id', 'origin', 'key_file', 'daily_remaining', 'monthly_remaining'}:
            raise ValueError('invalid manifest fields')
        row = dict(p)
        key_file = pathlib.Path(row.pop('key_file'))
        if not key_file.is_absolute():
            raise ValueError('absolute private key path required')
        row['token'] = load_api.read_token(key_file)
        result.append(row)
    return result


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--host', default='127.0.0.1')
    p.add_argument('--port', type=int, default=8082)
    p.add_argument('--projects', type=pathlib.Path, required=True)
    p.add_argument('--queries', type=pathlib.Path, required=True)
    p.add_argument('--qps', type=int, default=20)
    p.add_argument('--duration', type=int, default=7200)
    p.add_argument('--workers', type=int, default=16)
    p.add_argument('--confirm-independent-private-projects', action='store_true', required=True)
    a = p.parse_args()
    try:
        with a.queries.open('rb') as f:
            raw = f.read(4 * 1024 * 1024 + 1)
        if len(raw) > 4 * 1024 * 1024:
            raise ValueError('query file too large')
        queries = [s.strip() for s in raw.decode('utf-8').splitlines() if s.strip()]
        result = run(a.host, a.port, queries, a.qps, a.duration, a.workers, read_private_manifest(a.projects))
    except (OSError, ValueError, TypeError, KeyError, RecursionError):
        p.exit(2, 'Invalid private workload, credentials or quota. No acceptance.\n')
    print(json.dumps(result, indent=2, allow_nan=False))
    return 0 if result['api_gate'] else 1


if __name__ == '__main__':
    raise SystemExit(main())
