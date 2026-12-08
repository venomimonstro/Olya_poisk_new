#!/usr/bin/env python3
"""Private loopback site-search API load; no bypass of commercial quotas."""
import argparse
import base64
import functools
import http.client
import ipaddress
import json
import os
import pathlib
import re
import stat
import time
import urllib.parse

import load_search


def validate_token(token):
    if not re.fullmatch(r'oly_[0-9a-f]{16}\.[A-Za-z0-9_-]{43}', token):
        raise ValueError('invalid staging API key')
    secret = token.split('.')[1]
    raw = base64.urlsafe_b64decode(secret + '=')
    if len(raw) != 32 or base64.urlsafe_b64encode(raw).decode().rstrip('=') != secret:
        raise ValueError('invalid staging API key')
    return token


def read_token(path):
    with os.fdopen(os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK), 'rb') as f:
        info = os.fstat(f.fileno())
        if not stat.S_ISREG(info.st_mode) or info.st_mode & 0o077 or info.st_uid != os.getuid():
            raise ValueError('key file must be owned by caller and private')
        return validate_token(f.read(128).decode('ascii').rstrip('\n'))


def preflight(qps, duration, daily_remaining, monthly_remaining):
    if not 1 <= qps <= 50 or not 1 <= duration <= 86400:
        raise ValueError('invalid load profile')
    if not 0 <= daily_remaining <= 100000 or not 0 <= monthly_remaining <= 50000:
        raise ValueError('invalid verified remaining quota')
    if qps * duration > min(daily_remaining, monthly_remaining):
        raise ValueError('requested load exceeds one staging project quota; no quota bypass')


def validate_result(body, origin):
    try:
        payload = json.loads(body)
        if not isinstance(payload, dict) or set(payload) != {'results'}:
            return False
        rows = payload['results']
        if not isinstance(rows, list) or len(rows) > 10:
            return False
        seen = set()
        for row in rows:
            if not isinstance(row, dict) or set(row) != {'url', 'title', 'snippet'} or not all(isinstance(x, str) for x in row.values()):
                return False
            u = urllib.parse.urlsplit(row['url'])
            if u.scheme != 'https' or u.username is not None or u.password is not None or u.fragment or u.netloc != origin or row['url'] in seen:
                return False
            seen.add(row['url'])
        return True
    except (ValueError, UnicodeError, RecursionError):
        return False


def request(host, port, query, *, token, origin):
    start = time.monotonic()
    conn = http.client.HTTPConnection(host, port, timeout=3)
    try:
        conn.request('POST', '/v1/site-search', json.dumps({'query': query}, ensure_ascii=False).encode(),
                     {'Authorization': 'Bearer ' + token, 'Content-Type': 'application/json'})
        response = conn.getresponse()
        body = response.read((1 << 20) + 1)
        ok = (response.status == 200 and len(body) <= 1 << 20 and
              response.getheader('Content-Type', '').split(';')[0].strip().lower() == 'application/json' and
              validate_result(body, origin))
        return ok, (time.monotonic() - start) * 1000, str(response.status)
    except (OSError, http.client.HTTPException):
        return False, (time.monotonic() - start) * 1000, 'transport_error'
    finally:
        conn.close()


def run(host, port, queries, qps, duration, workers, token, origin, daily_remaining, monthly_remaining):
    preflight(qps, duration, daily_remaining, monthly_remaining)
    validate_token(token)
    if not re.fullmatch(r'[a-z0-9](?:[a-z0-9.-]{0,251}[a-z0-9])?', origin) or '..' in origin:
        raise ValueError('expected canonical HTTPS hostname without port')
    result = load_search.run(host, port, queries, qps, duration, workers,
                             request_fn=functools.partial(request, token=token, origin=origin), profile='api')
    result['endpoint'] = '/v1/site-search'
    result['quota_scope'] = 'single_project'
    result['full_s17_acceptance'] = False
    return result


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--host', default='127.0.0.1')
    p.add_argument('--port', type=int, default=8082)
    p.add_argument('--queries', type=pathlib.Path, required=True)
    p.add_argument('--key-file', type=pathlib.Path, required=True)
    p.add_argument('--origin', required=True)
    p.add_argument('--daily-remaining', type=int, required=True)
    p.add_argument('--monthly-remaining', type=int, required=True)
    p.add_argument('--qps', type=int, default=20)
    p.add_argument('--duration', type=int, default=120)
    p.add_argument('--workers', type=int, default=8)
    p.add_argument('--confirm-private-staging', action='store_true', required=True)
    a = p.parse_args()
    try:
        if a.queries.stat().st_size > 4 * 1024 * 1024:
            raise ValueError('query file too large')
        queries = [s.strip() for s in a.queries.read_text(encoding='utf-8').splitlines() if s.strip()]
        result = run(a.host, a.port, queries, a.qps, a.duration, a.workers,
                     read_token(a.key_file), a.origin, a.daily_remaining, a.monthly_remaining)
    except (OSError, ValueError):
        p.error('invalid staging configuration, credentials, or quota; see documented bounds')
    print(json.dumps(result, indent=2))
    return 0 if result['api_gate'] else 1


if __name__ == '__main__':
    raise SystemExit(main())
