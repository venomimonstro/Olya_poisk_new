#!/usr/bin/env python3
"""Private offline footprint inventory; stop writers for consistent measurements."""
import argparse
import json
import os
import pathlib
import stat


def scan(root):
    root = pathlib.Path(root)
    if not root.is_absolute() or root.resolve(strict=True) != root or not root.is_dir():
        raise ValueError('canonical directory required')
    device = root.stat().st_dev
    seen = set()
    result = {'apparent_bytes': 0, 'allocated_bytes': 0, 'files': 0, 'directories': 0}
    pending = [root]
    while pending:
        p = pending.pop()
        st = p.lstat()
        if st.st_dev != device or stat.S_ISLNK(st.st_mode):
            raise ValueError('nested mount or symlink refused')
        if (st.st_dev, st.st_ino) in seen:
            raise ValueError('hard-linked or repeated entry refused')
        seen.add((st.st_dev, st.st_ino))
        if len(seen) > 100000:
            raise ValueError('file inventory limit')
        result['allocated_bytes'] += st.st_blocks * 512
        if stat.S_ISDIR(st.st_mode):
            result['directories'] += 1
            with os.scandir(p) as entries:
                for entry in entries:
                    if len(pending) + len(seen) >= 100000:
                        raise ValueError('file inventory limit')
                    pending.append(pathlib.Path(entry.path))
        elif stat.S_ISREG(st.st_mode):
            result['files'] += 1
            result['apparent_bytes'] += st.st_size
        else:
            raise ValueError('non-regular entry refused')
    return result


def report(pg, roots):
    if not isinstance(pg, dict) or pg.get('complete_corpus_footprint') is not False:
        raise ValueError('PostgreSQL storage report required')
    postgres = pg['postgres_bytes']
    published = pg['counts']['Published']
    if type(postgres) is not int or postgres <= 0 or type(published) is not int or published < 0:
        raise ValueError('invalid PostgreSQL totals')
    paths = {}
    for key, path in roots.items():
        if path is not None:
            raw = pathlib.Path(path)
            real = raw.resolve(strict=True)
            if raw != real or any(real == p or real in p.parents or p in real.parents for p in paths.values()):
                raise ValueError('overlapping or noncanonical roots')
            paths[key] = real
    sizes = {key: scan(p) for key, p in paths.items()}
    total = postgres + sizes['index']['apparent_bytes']
    return {'postgres_relation_bytes': postgres, 'directories': sizes,
            'observed_search_structure_bytes': total, 'published_documents': published,
            'observed_bytes_per_published': total / published if published else None,
            'full_peak_disk_measured': False, 'same_corpus_and_stopped_writers_operator_asserted': True}


if __name__ == '__main__':
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--postgres-report', required=True, type=pathlib.Path)
    p.add_argument('--index-dir', required=True)
    p.add_argument('--wal-dir')
    p.add_argument('--backup-dir')
    p.add_argument('--temp-dir')
    args = p.parse_args()
    if os.environ.get('AIONET_STORAGE_CONFIRM') != 'SAME_CORPUS_AND_STOPPED_WRITERS':
        raise SystemExit('Explicit maintenance confirmation required.')
    try:
        with args.postgres_report.open('rb') as f:
            raw = f.read((256 << 10) + 1)
        if len(raw) > 256 << 10:
            raise ValueError('PostgreSQL report limit')
        print(json.dumps(report(json.loads(raw), {'index': args.index_dir, 'wal': args.wal_dir,
                                                 'backup': args.backup_dir, 'temp': args.temp_dir}), indent=2))
    except (OSError, ValueError, KeyError, TypeError):
        raise SystemExit('Inventory rejected; inspect protected input paths and report.')
