#!/usr/bin/env python3
"""Private encrypted PostgreSQL backup and isolated restore rehearsal.
No live services are stopped/started. No credentials in arguments or output.
"""
import argparse
import configparser
import datetime as dt
import hashlib
import json
import os
import pathlib
import re
import selectors
import shutil
import subprocess
import sys
import tempfile
import time

FILES = ('database.age', 'roles.age')
GIB = 1 << 30
TIMEOUT = 7200
HEX = re.compile(r'[0-9a-f]{64}')
NAME = re.compile(r'[a-zA-Z0-9_-]{1,63}')


def private(path, directory=False):
    p = pathlib.Path(path)
    if not p.is_absolute() or p.is_symlink() or p.stat().st_mode & 0o077:
        raise ValueError('private absolute path required')
    if not (p.is_dir() if directory else p.is_file()):
        raise ValueError('unexpected path type')
    return p


def profile():
    name = os.environ.get('PGSERVICE', '')
    if not NAME.fullmatch(name):
        raise ValueError('PGSERVICE required')
    conf = private(os.environ.get('PGSERVICEFILE', ''))
    if any(k.startswith('PG') and k not in ('PGSERVICE', 'PGSERVICEFILE', 'PGPASSFILE') for k in os.environ):
        raise ValueError('ambient PostgreSQL options prohibited')
    if os.environ.get('PGPASSFILE'):
        private(os.environ['PGPASSFILE'])
    cfg = configparser.ConfigParser(interpolation=None)
    with conf.open() as f:
        cfg.read_file(f)
    if name not in cfg:
        raise ValueError('service profile missing')
    s = cfg[name]
    db = s.get('dbname', '')
    if not NAME.fullmatch(db) or not s.get('host') or ',' in s['host'] or not s.get('user') or s.get('sslmode') != 'verify-full' or s.get('service'):
        raise ValueError('explicit database, host, user and verified TLS required')
    return 'service=' + name, db


def digest_file(p):
    h = hashlib.sha256()
    count = 0
    with p.open('rb') as f:
        for chunk in iter(lambda: f.read(1 << 20), b''):
            h.update(chunk)
            count += len(chunk)
    return {'size': count, 'sha256': h.hexdigest()}


def stop(p):
    if p is not None:
        if p.poll() is None:
            p.kill()
        p.wait()


def stream(command, out, limit, stdin=None, disk=None, timeout=TIMEOUT):
    """Consume full subprocess output with size/time/free-space bounds."""
    p = subprocess.Popen(command, stdin=stdin if stdin is not None else subprocess.DEVNULL,
                         stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
    deadline = time.monotonic() + timeout
    n = 0
    try:
        with selectors.DefaultSelector() as sel:
            sel.register(p.stdout, selectors.EVENT_READ)
            while True:
                left = deadline - time.monotonic()
                if left <= 0 or not sel.select(left):
                    raise ValueError('backup stream timed out')
                chunk = os.read(p.stdout.fileno(), 1 << 20)
                if not chunk:
                    break
                n += len(chunk)
                if n > limit or disk is not None and shutil.disk_usage(disk).free < 5 * GIB:
                    raise ValueError('backup disk or size limit exceeded')
                out.write(chunk)
        if p.wait(timeout=max(0.1, deadline - time.monotonic())) != 0:
            raise ValueError('backup stream failed')
        out.flush()
        return n
    finally:
        p.stdout.close()
        stop(p)


def encrypted(command, recipients, target, limit):
    producer = subprocess.Popen(command, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                                stderr=subprocess.DEVNULL)
    try:
        with target.open('xb') as out:
            stream(['age', '-R', str(recipients)], out, limit, stdin=producer.stdout, disk=target.parent)
            os.fsync(out.fileno())
        if producer.wait(timeout=10) != 0:
            raise ValueError('database dump failed')
    finally:
        producer.stdout.close()
        stop(producer)


def backup(parent, recipients, limit):
    service, db = profile()
    root = pathlib.Path(tempfile.mkdtemp(prefix='aionet-backup-', dir=parent))
    done = False
    try:
        encrypted(['pg_dump', '--no-password', '--format=custom', '--dbname=' + service], recipients, root / FILES[0], limit)
        encrypted(['pg_dumpall', '--no-password', '--roles-only', '--no-role-passwords', '--dbname=' + service,
                   '--database=' + db], recipients, root / FILES[1], min(limit, 16 << 20))
        manifest = {'version': 1, 'source_db': db, 'created_utc': dt.datetime.now(dt.timezone.utc).isoformat(),
                    'files': {name: digest_file(root / name) for name in FILES}}
        raw = json.dumps(manifest, sort_keys=True, separators=(',', ':')).encode() + b'\n'
        with (root / 'manifest.json').open('xb') as f:
            f.write(raw)
            f.flush()
            os.fsync(f.fileno())
        done = True
        return {'directory': str(root), 'manifest_sha256': hashlib.sha256(raw).hexdigest(), 'offsite_verified': False}
    finally:
        if not done:
            shutil.rmtree(root)


def checked_manifest(root, expected, limit):
    if not HEX.fullmatch(expected):
        raise ValueError('independent trusted manifest SHA-256 required')
    p = private(root / 'manifest.json')
    with p.open('rb') as f:
        raw = f.read(8193)
    if len(raw) > 8192 or hashlib.sha256(raw).hexdigest() != expected:
        raise ValueError('manifest integrity mismatch')
    m = json.loads(raw)
    if not isinstance(m, dict) or set(m) != {'version', 'source_db', 'created_utc', 'files'} or m['version'] != 1 or not NAME.fullmatch(m['source_db']) or not isinstance(m['files'], dict) or set(m['files']) != set(FILES):
        raise ValueError('invalid backup manifest')
    for name in FILES:
        p = private(root / name)
        meta = m['files'][name]
        if not isinstance(meta, dict) or set(meta) != {'size', 'sha256'} or type(meta['size']) is not int or not 1 <= meta['size'] <= limit or not HEX.fullmatch(meta['sha256']) or p.stat().st_size != meta['size'] or digest_file(p) != meta:
            raise ValueError('backup integrity mismatch')
    return m


def target_guard(service, db, source):
    if not db.startswith('aionet_restore_') or db == source:
        raise ValueError('restore requires a separate aionet_restore_* database')
    sql = """SELECT current_database() || '|' ||
    CASE WHEN NOT EXISTS(SELECT 1 FROM pg_catalog.pg_namespace WHERE nspname NOT LIKE 'pg_%' AND nspname NOT IN ('information_schema','public'))
    AND NOT EXISTS(SELECT 1 FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public')
    AND NOT EXISTS(SELECT 1 FROM pg_catalog.pg_proc p JOIN pg_catalog.pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='public')
    THEN 'empty' ELSE 'nonempty' END"""
    p = subprocess.run(['psql', '-XAt', '--no-password', '--dbname=' + service, '-v', 'ON_ERROR_STOP=1', '-c', sql],
                       stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, timeout=10, check=False, text=True)
    if p.returncode != 0 or p.stdout.strip() != db + '|empty':
        raise ValueError('restore target is not the expected empty database')


def check_or_restore(root, identity, expected, limit, parent, restore):
    m = checked_manifest(root, expected, limit)
    if restore:
        if os.environ.get('AIONET_RESTORE') != 'REVIEWED_ISOLATED_EMPTY_DATABASE_AND_ROLES':
            raise ValueError('isolated restore confirmation required')
        service, db = profile()
        target_guard(service, db, m['source_db'])
    # Authenticate the complete role dump without executing its SQL.
    with open(os.devnull, 'wb') as sink:
        stream(['age', '-d', '-i', str(identity), str(root / FILES[1])], sink, 16 << 20)
    # Authenticate the complete custom dump before pg_restore. The temporary
    # plaintext file is private/unlinked where supported; use encrypted disk.
    with tempfile.TemporaryFile(dir=parent) as plain:
        stream(['age', '-d', '-i', str(identity), str(root / FILES[0])], plain, limit, disk=parent)
        plain.seek(0)
        subprocess.run(['pg_restore', '--list'], stdin=plain, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                       timeout=60, check=True)
        if restore:
            target_guard(service, db, m['source_db'])
            plain.seek(0)
            subprocess.run(['pg_restore', '--no-password', '--exit-on-error', '--single-transaction', '--dbname=' + service],
                           stdin=plain, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=TIMEOUT, check=True)
    return {'authenticated_and_listable': True, 'staging_restore_executed': restore, 'production_ready': False}


def replicate(root, destination, expected, limit):
    # Separate device is not proof of geographically independent storage.
    if root.stat().st_dev == destination.stat().st_dev:
        raise ValueError('separate mounted backup device required')
    checked_manifest(root, expected, limit)
    work = pathlib.Path(tempfile.mkdtemp(prefix='aionet-copy-', dir=destination))
    done = False
    try:
        for name in (*FILES, 'manifest.json'):
            source = private(root / name)
            with source.open('rb') as src, (work / name).open('xb') as dst:
                n = 0
                for chunk in iter(lambda: src.read(1 << 20), b''):
                    n += len(chunk)
                    if n > limit or shutil.disk_usage(destination).free < GIB:
                        raise ValueError('replication capacity exceeded')
                    dst.write(chunk)
                dst.flush()
                os.fsync(dst.fileno())
        checked_manifest(work, expected, limit)
        for path in (work, destination):
            fd = os.open(path, os.O_RDONLY | os.O_DIRECTORY)
            try: os.fsync(fd)
            finally: os.close(fd)
        done = True
        return {'directory': str(work), 'manifest_sha256': expected, 'copy_verified': True, 'offsite_verified': False}
    finally:
        if not done:
            shutil.rmtree(work)


def main():
    os.umask(0o077)
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('mode', choices=['backup', 'check', 'restore', 'replicate'])
    p.add_argument('--destination', help='separately mounted private backup directory')
    p.add_argument('--parent', required=True, help='existing private directory on encrypted disk')
    p.add_argument('--recipients')
    p.add_argument('--identity')
    p.add_argument('--bundle')
    p.add_argument('--manifest-sha256')
    p.add_argument('--max-gib', type=int, default=40)
    a = p.parse_args()
    parent = private(a.parent, True)
    if not 1 <= a.max_gib <= 100:
        raise ValueError('invalid size budget')
    limit = a.max_gib * GIB
    if a.mode == 'replicate':
        if not a.destination or not a.bundle or not a.manifest_sha256 or a.identity or a.recipients:
            raise ValueError('replicate requires bundle, trusted hash and destination')
        result = replicate(private(a.bundle, True), private(a.destination, True), a.manifest_sha256, limit)
    elif a.mode == 'backup':
        if not a.recipients or a.identity or a.bundle or a.manifest_sha256:
            raise ValueError('backup requires recipients only')
        result = backup(parent, private(a.recipients), limit)
    else:
        if not a.identity or not a.bundle or not a.manifest_sha256 or a.recipients:
            raise ValueError('check/restore requires identity, bundle and trusted hash')
        result = check_or_restore(private(a.bundle, True), private(a.identity), a.manifest_sha256, limit, parent, a.mode == 'restore')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    try:
        main()
    except (ValueError, OSError, TypeError, KeyError, subprocess.SubprocessError):
        print('Backup operation refused or failed; review protected diagnostics.', file=sys.stderr)
        sys.exit(1)
