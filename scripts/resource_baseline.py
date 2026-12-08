#!/usr/bin/env python3
"""Bounded read-only Linux cgroup v2 snapshots; no resource control."""
import argparse
import json
import math
import pathlib
import re
import time

LABEL = re.compile(r'[a-z][a-z0-9_-]{0,31}')
LIMIT = 65536
MAX = (1 << 64) - 1


def number(raw):
    if not re.fullmatch(r'[0-9]{1,20}', raw) or int(raw) > MAX:
        raise ValueError('invalid counter')
    return int(raw)


def read(path):
    with path.open('rb') as f:
        data = f.read(LIMIT + 1)
    if len(data) > LIMIT:
        raise ValueError('oversized metric')
    return data.decode('ascii').strip()


def pairs(raw):
    out = {}
    for line in raw.splitlines():
        key, value = line.split()
        if key in out:
            raise ValueError('duplicate metric')
        out[key] = number(value)
    return out


def io_stats(raw):
    out = {}
    for line in raw.splitlines():
        device, *fields = line.split()
        if not re.fullmatch(r'[0-9]+:[0-9]+', device) or device in out or len(out) >= 256:
            raise ValueError('invalid io device')
        out[device] = pairs('\n'.join(field.replace('=', ' ', 1) for field in fields))
    return out


def pressure(raw):
    out = {}
    for line in raw.splitlines():
        kind, *fields = line.split()
        if kind not in ('some', 'full') or kind in out:
            raise ValueError('invalid pressure class')
        values = {}
        for field in fields:
            k, v = field.split('=', 1)
            if k in values or k not in ('avg10', 'avg60', 'avg300', 'total'):
                raise ValueError('invalid pressure field')
            x = number(v) if k == 'total' else float(v)
            if k != 'total' and (not math.isfinite(x) or not 0 <= x <= 100):
                raise ValueError('invalid pressure average')
            values[k] = x
        if len(values) != 4:
            raise ValueError('incomplete pressure')
        out[kind] = values
    if 'some' not in out:
        raise ValueError('missing pressure')
    return out


def limit_value(raw):
    return raw if raw == 'max' else number(raw)


FILES = {'cpu': ('cpu.stat', pairs), 'memory_bytes': ('memory.current', number),
         'memory_limit': ('memory.max', limit_value), 'memory_high': ('memory.high', limit_value),
         'memory_events': ('memory.events', pairs), 'io': ('io.stat', io_stats),
         **{f'{r}_pressure': (f'{r}.pressure', pressure) for r in ('cpu', 'memory', 'io')}}


def snapshot(path):
    start = time.monotonic_ns()
    before = path.stat()
    metrics = {}
    for key, (name, parse) in FILES.items():
        try:
            metrics[key] = parse(read(path / name))
        except (OSError, ValueError, UnicodeError):
            metrics[key] = None
    after = path.stat()
    if (before.st_dev, before.st_ino) != (after.st_dev, after.st_ino):
        raise ValueError('cgroup replaced during snapshot')
    return (before.st_dev, before.st_ino), start, metrics


def delta(a, b):
    elapsed = (b[1] - a[1]) / 1e9
    result = {'elapsed_seconds': elapsed, 'cpu_cores': None, 'io_bytes_per_second': None,
              'oom_kills': None}
    if elapsed <= 0 or a[0] != b[0]:
        return result
    x, y = a[2], b[2]
    def difference(old, new, key):
        if old is None or new is None or key not in old or key not in new or new[key] < old[key]:
            return None
        return new[key] - old[key]
    cpu = difference(x['cpu'], y['cpu'], 'usage_usec')
    if cpu is not None:
        result['cpu_cores'] = cpu / 1e6 / elapsed
    result['oom_kills'] = difference(x['memory_events'], y['memory_events'], 'oom_kill')
    old, new = x['io'], y['io']
    if old is not None and new is not None and old.keys() == new.keys():
        rates = {}
        for key in ('rbytes', 'wbytes'):
            parts = [difference(old[d], new[d], key) for d in old]
            rates[key] = None if any(v is None for v in parts) else sum(parts) / elapsed
        result['io_bytes_per_second'] = rates
    return result


def collect(components, seconds, root=pathlib.Path('/sys/fs/cgroup')):
    if not 1 <= len(components) <= 16 or not 1 <= seconds <= 30:
        raise ValueError('invalid collection bounds')
    if not (root / 'cgroup.controllers').is_file():
        raise ValueError('cgroup v2 required')
    paths = {}
    for label, raw in components.items():
        p = pathlib.Path(raw)
        if not LABEL.fullmatch(label) or not p.is_absolute() or p.resolve(strict=True) != p or not p.is_dir() or not p.is_relative_to(root):
            raise ValueError('invalid cgroup path')
        if any(p == q or p in q.parents or q in p.parents for q in paths.values()):
            raise ValueError('overlapping cgroups')
        paths[label] = p
    first = {k: snapshot(p) for k, p in paths.items()}
    time.sleep(seconds)
    result = {}
    for label, path in paths.items():
        try:
            last = snapshot(path)
            result[label] = {'metrics': last[2], 'rates': delta(first[label], last),
                             'same_cgroup': first[label][0] == last[0]}
        except (OSError, ValueError):
            result[label] = {'metrics': None, 'rates': None, 'same_cgroup': False}
    return {'schema': 1, 'components': result,
            'caveat': 'Cgroup counters, not host utilization. Null means unavailable or invalid. IO may include stacked devices; no network or search latency measurement.'}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--component', action='append', required=True, help='label=/sys/fs/cgroup/path')
    p.add_argument('--seconds', type=int, default=2)
    args = p.parse_args()
    try:
        components = {}
        for item in args.component:
            label, sep, path = item.partition('=')
            if not sep or label in components:
                raise ValueError('invalid component')
            components[label] = path
        report = collect(components, args.seconds)
    except (OSError, ValueError, RuntimeError):
        p.exit(1, 'Resource measurement refused.\n')
    print(json.dumps(report, sort_keys=True, indent=2, allow_nan=False))


if __name__ == '__main__':
    main()
