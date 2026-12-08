#!/usr/bin/env python3
"""Offline S19 release evidence consistency review; never activates a release."""
import argparse
import datetime as dt
import hashlib
import json
import os
import pathlib
import re
import stat

GATES = ('build', 'signature', 'install_upgrade_rollback', 'sql_roles',
         'crawl_search', 'product_contracts', 'capacity_quality', 'security_faults',
         'offsite_restore', 'exclusions', 'operations', 'first_month')
LIMIT = 256 * 1024


def hex_id(value, length=64):
    if not isinstance(value, str) or not re.fullmatch('[0-9a-f]{%d}' % length, value):
        raise ValueError('invalid digest or commit')
    return value


def integer(value, low=0, high=10**12):
    if type(value) is not int or not low <= value <= high:
        raise ValueError('invalid integer')
    return value


def fields(obj, keys):
    if not isinstance(obj, dict) or set(obj) != set(keys):
        raise ValueError('unexpected fields')
    return obj


def read(path, limit=LIMIT, digest=False):
    with os.fdopen(os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK), 'rb') as f:
        st = os.fstat(f.fileno())
        if not stat.S_ISREG(st.st_mode) or st.st_uid != os.getuid() or st.st_mode & 0o077 or not 0 < st.st_size <= limit:
            raise ValueError('private regular bounded file required')
        if not digest:
            raw = f.read(limit + 1)
            if len(raw) != st.st_size:
                raise ValueError('file changed')
            return raw
        h, n = hashlib.sha256(), 0
        for chunk in iter(lambda: f.read(1 << 20), b''):
            n += len(chunk)
            if n > limit:
                raise ValueError('artifact too large')
            h.update(chunk)
        if n != st.st_size:
            raise ValueError('file changed')
        return n, h.hexdigest()


def decode(raw):
    def unique(pairs):
        result = {}
        for k, v in pairs:
            if k in result:
                raise ValueError('duplicate field')
            result[k] = v
        return result
    return json.loads(raw, object_pairs_hook=unique)


def month(row):
    fields(row, ('monthly_infra_rub', 'other_cash_cost_rub', 'one_time_rub', 'cash_available_rub', 'revenue_rub'))
    costs = integer(row['monthly_infra_rub'], 1) + integer(row['other_cash_cost_rub']) + integer(row['one_time_rub'])
    cash, revenue = integer(row['cash_available_rub']), integer(row['revenue_rub'])
    return {'cash_required_without_revenue_rub': costs,
            'cash_gap_without_revenue_rub': max(0, costs - cash),
            'scenario_net_rub': revenue - costs,
            'infra_budget_pass': row['monthly_infra_rub'] <= 5000,
            'zero_revenue_cash_covered': cash >= costs}


def review(bundle, artifact, manifest, evidence_dir, now):
    fields(bundle, ('schema', 'commit', 'release_manifest_sha256', 'evidence', 'month'))
    if type(bundle['schema']) is not int or bundle['schema'] != 1:
        raise ValueError('unknown schema')
    commit = hex_id(bundle['commit'], 40)
    raw = read(manifest)
    if hashlib.sha256(raw).hexdigest() != hex_id(bundle['release_manifest_sha256']):
        raise ValueError('manifest mismatch')
    m = fields(decode(raw), ('schema', 'version', 'artifact', 'size', 'sha256'))
    if type(m['schema']) is not int or m['schema'] != 1 or not isinstance(m['version'], str) or not re.fullmatch(r'(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})', m['version']):
        raise ValueError('invalid release manifest')
    if m['artifact'] != pathlib.Path(artifact).name or m['artifact'] != 'aionet-' + m['version'] + '.zip':
        raise ValueError('artifact name mismatch')
    size, digest = read(artifact, 2 << 30, True)
    if size != integer(m['size'], 1, 2 << 30) or digest != hex_id(m['sha256']):
        raise ValueError('artifact mismatch')
    supplied = bundle['evidence']
    if not isinstance(supplied, dict) or not set(supplied) <= set(GATES):
        raise ValueError('unknown gate')
    results = {}
    for gate in GATES:
        if gate not in supplied:
            results[gate] = 'missing'
            continue
        raw = read(pathlib.Path(evidence_dir) / (gate + '.json'))
        if hashlib.sha256(raw).hexdigest() != hex_id(supplied[gate]):
            raise ValueError('evidence mismatch')
        e = fields(decode(raw), ('schema', 'gate', 'commit', 'artifact_sha256', 'observed_at', 'passed', 'p0_p1', 'report_sha256'))
        if type(e['schema']) is not int or e['schema'] != 1 or e['gate'] != gate or e['commit'] != commit or e['artifact_sha256'] != digest or type(e['passed']) is not bool:
            raise ValueError('evidence identity mismatch')
        report_path = pathlib.Path(evidence_dir) / (gate + '.report')
        _, report_digest = read(report_path, 64 << 20, True)
        if report_digest != hex_id(e['report_sha256']):
            raise ValueError('report mismatch')
        stamp = dt.datetime.fromisoformat(e['observed_at'].replace('Z', '+00:00'))
        if stamp.tzinfo is None or stamp.utcoffset() is None:
            raise ValueError('timezone required')
        incidents = integer(e['p0_p1'])
        age = (now - stamp).total_seconds()
        if not -5 <= age <= 30 * 86400:
            results[gate] = 'stale_or_future'
        elif not e['passed'] or incidents:
            results[gate] = 'failed'
        else:
            results[gate] = 'candidate_pass'
    scenario = month(bundle['month'])
    if not scenario['infra_budget_pass'] or not scenario['zero_revenue_cash_covered']:
        results['first_month'] = 'failed_budget_or_cash'
    return {'commit': commit, 'version': m['version'], 'artifact_sha256': digest, 'gates': results,
            'month_scenario': scenario, 'candidate_complete': all(v == 'candidate_pass' for v in results.values()),
            'production_approved': False,
            'caveat': 'File consistency only; evidence truth, signature and independent review must be verified separately.'}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    for name in ('bundle', 'artifact', 'release-manifest', 'evidence-dir'):
        p.add_argument('--' + name, required=True, type=pathlib.Path)
    a = p.parse_args()
    try:
        result = review(decode(read(a.bundle)), a.artifact, a.release_manifest,
                        a.evidence_dir, dt.datetime.now(dt.timezone.utc))
    except (OSError, ValueError, TypeError, KeyError, AttributeError, RecursionError, OverflowError):
        p.exit(2, 'Invalid release evidence. No acceptance.\n')
    print(json.dumps(result, indent=2, allow_nan=False))
    return 0 if result['candidate_complete'] else 1


if __name__ == '__main__':
    raise SystemExit(main())
