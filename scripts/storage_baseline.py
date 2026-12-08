#!/usr/bin/env python3
"""Read-only footprint audit for explicitly selected, quiescent staging paths."""
import argparse
import json
import os
import pathlib
import re
import stat
import time

LABEL = re.compile(r'[a-z][a-z0-9_-]{0,31}')


def measure(roots, documents, max_entries=500000, seconds=30):
    if not 1 <= documents <= 20000000 or not 1 <= max_entries <= 2000000 or not 1 <= seconds <= 120:
        raise ValueError('invalid measurement bounds')
    if not 1 <= len(roots) <= 16:
        raise ValueError('invalid component count')
    paths = {}
    for label, raw in roots.items():
        p = pathlib.Path(raw)
        if not LABEL.fullmatch(label) or not p.is_absolute() or p.resolve(strict=True) != p or p == pathlib.Path('/') or not p.is_dir():
            raise ValueError('component must be a canonical absolute directory')
        if any(p == q or p in q.parents or q in p.parents for q in paths.values()):
            raise ValueError('overlapping components')
        paths[label] = p
    deadline = time.monotonic() + seconds
    seen = set()
    count = 0
    result = []
    for label, root in sorted(paths.items()):
        device = root.stat().st_dev
        allocated = apparent = files = 0
        stack = [root]
        while stack:
            if count >= max_entries or time.monotonic() >= deadline:
                raise ValueError('measurement budget exhausted')
            path = stack.pop()
            st = path.lstat()
            count += 1
            if st.st_dev != device or not (stat.S_ISDIR(st.st_mode) or stat.S_ISREG(st.st_mode)):
                raise ValueError('unexpected mount or nonregular entry')
            key = (st.st_dev, st.st_ino)
            if key in seen:
                if stat.S_ISDIR(st.st_mode):
                    raise ValueError('directory alias')
                continue
            seen.add(key)
            allocated += st.st_blocks * 512
            apparent += st.st_size
            if stat.S_ISREG(st.st_mode):
                files += 1
            else:
                with os.scandir(path) as entries:
                    for entry in entries:
                        if count + len(stack) >= max_entries or time.monotonic() >= deadline:
                            raise ValueError('measurement budget exhausted')
                        stack.append(pathlib.Path(entry.path))
        fs = os.statvfs(root)
        result.append(dict(component=label, allocated_bytes=allocated, apparent_bytes=apparent,
                           unique_files=files, filesystem_bytes=fs.f_blocks * fs.f_frsize,
                           available_bytes=fs.f_bavail * fs.f_frsize))
    total = sum(r['allocated_bytes'] for r in result)
    return dict(schema=1, supplied_useful_documents=documents, components=result,
                allocated_bytes=total, allocated_bytes_per_supplied_document=total / documents,
                visited_entries=count, complete_selected_paths=True,
                caveat='Quiescent selected paths only; supplied document count not verified. Hardlinks counted once; shared extents and snapshots not resolved. Not a capacity or peak disk test.')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--component', action='append', required=True, help='label=/canonical/absolute/directory')
    parser.add_argument('--documents', type=int, required=True)
    parser.add_argument('--max-entries', type=int, default=500000)
    parser.add_argument('--seconds', type=int, default=30)
    parser.add_argument('--confirm', choices=['QUIESCENT_STAGING'], required=True)
    args = parser.parse_args()
    try:
        roots = {}
        for item in args.component:
            label, sep, path = item.partition('=')
            if not sep or label in roots:
                raise ValueError('invalid or duplicate component')
            roots[label] = path
        report = measure(roots, args.documents, args.max_entries, args.seconds)
    except (ValueError, OSError, RuntimeError):
        parser.exit(1, 'Storage measurement refused or incomplete; no result emitted.\n')
    print(json.dumps(report, indent=2, sort_keys=True, allow_nan=False))


if __name__ == '__main__':
    main()
