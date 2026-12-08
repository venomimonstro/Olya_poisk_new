#!/usr/bin/env python3
"""Offline A13 evidence evaluator; never authorizes deployment."""
import argparse
import hashlib
import json
import pathlib
import re

STEPS = (100000, 500000, 1000000, 5000000, 10000000, 20000000)
COMPONENTS = ('corpus_db', 'frontier_db', 'search', 'graph', 'other_persistent')
COSTS = ('compute', 'storage', 'network', 'backup', 'services')
CHECKS = ('policy', 'security', 'faults', 'restore', 'rebuild', 'freshness', 'dedup', 'cold_search', 'concurrent_ingestion')
ARTIFACTS = ('baseline', 'storage', 'quality', 'load', 'soak', 'operations', 'cost')


def integer(x, minimum=0, maximum=10**15):
    if type(x) is not int or not minimum <= x <= maximum:
        raise ValueError('invalid integer')
    return x


def sha(x):
    if not isinstance(x, str) or not re.fullmatch('[0-9a-f]{64}', x):
        raise ValueError('invalid SHA-256')
    return x


def exact_map(obj, keys):
    if not isinstance(obj, dict) or set(obj) != set(keys):
        raise ValueError('invalid field set')
    return obj


def phase(row, seconds, limit):
    duration = integer(row['duration_seconds'], 1, 86400)
    qps = integer(row['qps'], 1, 10000)
    total = integer(row['target'], 1)
    ok = integer(row['success'])
    errors = integer(row['failed']) + integer(row['dropped'])
    if total != duration * qps or total != ok + errors:
        raise ValueError('inconsistent request counts')
    p50, p95, p99 = (integer(row[k]) for k in ('p50_ms', 'p95_ms', 'p99_ms'))
    attempted = integer(row['attempted_p95_ms'])
    overflow = integer(row['attempted_latency_overflow'])
    if not p50 <= p95 <= p99 or overflow > total:
        raise ValueError('inconsistent latency')
    return (duration >= seconds and qps >= 20 and ok > 0 and
            errors * 200 < total and p95 <= limit and attempted <= limit and overflow == 0)


def evaluate(manifest, verify_artifact):
    if type(manifest['schema']) is not int or manifest['schema'] != 1:
        raise ValueError('unknown schema')
    profile = manifest['profile']
    sha(profile['configuration_sha256'])
    disk = integer(profile['disk_bytes'], 1)
    ram = integer(profile['ram_bytes'], 1)
    budget = integer(profile['budget_rub'], 1, 5000)
    costs = exact_map(profile['monthly_rub'], COSTS)
    monthly = sum(integer(v, 0, 10**9) for v in costs.values())
    if not monthly or not costs['compute'] or not costs['backup']:
        raise ValueError('compute and independent backup costs required')
    usable = disk * 75 // 100
    rows = manifest['stages']
    if not isinstance(rows, list) or len(rows) > len(STEPS):
        raise ValueError('invalid stage list')
    results, reached, blocked = [], 0, False
    worst_bpd, worst_overhead = 0, 0
    for target, row in zip(STEPS, rows):
        if integer(row['documents']) != target:
            raise ValueError('missing or unordered stage')
        sha(row['corpus_sha256'])
        if sha(row['configuration_sha256']) != profile['configuration_sha256']:
            raise ValueError('profile changed; start a separate ladder')
        artifacts = exact_map(row['artifacts'], ARTIFACTS)
        for name, digest in artifacts.items():
            if not verify_artifact(target, name, sha(digest)):
                raise ValueError('missing or mismatched evidence artifact')
        components = exact_map(row['persistent_bytes'], COMPONENTS)
        persistent = sum(integer(v) for v in components.values())
        peak = integer(row['peak_disk_bytes'], persistent)
        memory = integer(row['peak_ram_bytes'], 1)
        if not persistent or not components['search'] or not components['corpus_db']:
            raise ValueError('incomplete persistent inventory')
        checks = exact_map(row['checks'], CHECKS)
        if any(type(v) is not bool for v in checks.values()):
            raise ValueError('invalid check result')
        quality = row['quality']
        judged = integer(quality['judged_queries'])
        ratios = [integer(quality[k], 0, 1000000) for k in ('ndcg_lower_ratio_bp', 'recall_lower_ratio_bp')]
        elapsed = integer(row['indexing_seconds'], 1)
        new = integer(row['new_useful_documents'], 0, target)
        conditions = {
            'prior_stage': not blocked,
            'real_corpus': row['corpus_kind'] == 'lawful_real',
            'denominator': row['denominator_consistent'] is True and integer(row['servable_documents']) == target,
            'budget': monthly <= budget,
            'disk_reserve': peak <= usable,
            'ram_reserve': memory * 100 <= ram * 85,
            'api_load': phase(row['api_load'], 7200, 300),
            'ssr_load': phase(row['ssr_load'], 7200, 500),
            'soak': phase(row['ssr_soak'], 86400, 500),
            'quality': judged >= 1500 and min(ratios) >= 9900,
            'incidents': integer(row['p0_p1']) == 0,
            **checks,
        }
        failed = [key for key, passed in conditions.items() if not passed]
        if failed:
            blocked = True
        else:
            reached = target
            worst_bpd = max(worst_bpd, (persistent + target - 1) // target)
            worst_overhead = max(worst_overhead, peak - persistent)
        results.append({'documents': target, 'candidate_pass': not failed, 'failed': failed,
                        'persistent_bytes_per_document': persistent / target,
                        'peak_disk_bytes': peak, 'monthly_rub_per_million_maintained': monthly * 1000000 / target,
                        'prorated_rub_per_million_new': monthly * elapsed * 1000000 / (30 * 86400 * new) if new else None})
    ceiling = max(0, usable - worst_overhead) // worst_bpd if worst_bpd else None
    return {'schema': 1, 'monthly_rub': monthly, 'budget_rub': budget, 'usable_disk_bytes': usable,
            'stages': results, 'highest_candidate_documents': reached or None,
            'next_unaccepted_documents': next((s for s in STEPS if s > reached), None),
            'disk_only_scenario_documents': ceiling, 'production_approved': False,
            'caveat': 'Operator-supplied evidence; hashes verify bytes, not truth. Candidate only; independent review and release gate required.'}


def read_manifest(path):
    with pathlib.Path(path).open('rb') as f:
        raw = f.read(256 * 1024 + 1)
    if len(raw) > 256 * 1024:
        raise ValueError('manifest too large')
    def unique(pairs):
        out = {}
        for k, v in pairs:
            if k in out:
                raise ValueError('duplicate JSON key')
            out[k] = v
        return out
    return json.loads(raw, object_pairs_hook=unique)


def artifact_verifier(root):
    def verify(target, name, digest):
        path = pathlib.Path(root) / (str(target) + '-' + name + '.json')
        if path.is_symlink() or not path.is_file():
            return False
        h, size = hashlib.sha256(), 0
        with path.open('rb') as f:
            for chunk in iter(lambda: f.read(65536), b''):
                size += len(chunk)
                if size > 64 * 1024 * 1024:
                    return False
                h.update(chunk)
        return size > 0 and h.hexdigest() == digest
    return verify


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--manifest', required=True)
    p.add_argument('--evidence-dir', required=True)
    a = p.parse_args()
    try:
        report = evaluate(read_manifest(a.manifest), artifact_verifier(a.evidence_dir))
    except (OSError, ValueError, KeyError, TypeError, AttributeError, RecursionError):
        p.exit(2, 'Invalid or incomplete A13 evidence. No acceptance.\n')
    print(json.dumps(report, indent=2, allow_nan=False))
    return 0 if report['highest_candidate_documents'] and all(s['candidate_pass'] for s in report['stages']) else 1


if __name__ == '__main__':
    raise SystemExit(main())
