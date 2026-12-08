#!/usr/bin/env python3
"""Build an unsigned AIONET ZIP from a reviewed, tested Git checkout."""
import argparse
import hashlib
import json
import os
import pathlib
import re
import shutil
import stat
import subprocess
import tempfile
import zipfile

ROOT = pathlib.Path(__file__).resolve().parents[1]
VERSION = re.compile(r'(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})')
PART = re.compile(r'[A-Za-z0-9][A-Za-z0-9._-]{0,127}')
BINARIES = ('olyctl', 'oly-lab', 'oly-service', 'oly-fetch', 'oly-metrics', 'oly-id', 'oly-workspace', 'oly-seed', 'oly-source', 'oly-replay', 'oly-index-check')
EXTENSIONS = {'.sql', '.json', '.md', '.conf', '.inc', '.service', '.socket', '.timer', '.py', '.sh', '.txt'}
MAX_ENTRY = 256 << 20
MAX_TOTAL = 2 << 30


def safe_name(name):
    parts = name.split('/')
    if len(name) > 512 or len(parts) > 8 or not all(PART.fullmatch(p) for p in parts):
        return False
    if name in ('README.md', 'STATUS.md'):
        return True
    if parts[0] == 'bin':
        return len(parts) == 2 and parts[1] in BINARIES
    if len(parts) < 2 or parts[0] not in ('db', 'deploy', 'docs', 'scripts') or pathlib.PurePosixPath(name).suffix not in EXTENSIONS:
        return False
    # Config packages contain examples only, never populated credentials.
    if parts[:2] == ['deploy', 'config']:
        return len(parts) == 3 and name.endswith('.example.json')
    return not any(p.lower() in ('secrets', 'credentials', 'keys', 'private') for p in parts)


def archive_files(root, bin_dir, tracked):
    files = {f'bin/{name}': bin_dir / name for name in BINARIES}
    for name in tracked:
        if not safe_name(name) or name.startswith('bin/') or name in files:
            raise ValueError('unexpected tracked release path: ' + name)
        files[name] = root / name
    if 'db/migrations/0001_identity.sql' not in files:
        raise ValueError('missing core migrations')
    if len(files) > 2048:
        raise ValueError('too many release files')
    return files


def pack(files, target, version):
    if not VERSION.fullmatch(version):
        raise ValueError('invalid version')
    total = 0
    for name, p in files.items():
        if not safe_name(name):
            raise ValueError('invalid archive path')
        info = p.lstat()
        if not stat.S_ISREG(info.st_mode) or info.st_size > MAX_ENTRY:
            raise ValueError('regular bounded file required')
        total += info.st_size
        if total > MAX_TOTAL:
            raise ValueError('expanded package too large')
    with zipfile.ZipFile(target, 'x', compression=zipfile.ZIP_DEFLATED, compresslevel=6) as z:
        for name, p in sorted(files.items()):
            info = zipfile.ZipInfo(name, (1980, 1, 1, 0, 0, 0))
            info.create_system = 3
            info.external_attr = (stat.S_IFREG | (0o755 if name.startswith('bin/') else 0o644)) << 16
            info.compress_type = zipfile.ZIP_DEFLATED
            with p.open('rb') as src, z.open(info, 'w', force_zip64=True) as dst:
                shutil.copyfileobj(src, dst, 1 << 20)
    h = hashlib.sha256()
    with target.open('rb') as f:
        for chunk in iter(lambda: f.read(1 << 20), b''):
            h.update(chunk)
    return {'schema': 1, 'version': version, 'artifact': target.name, 'size': target.stat().st_size, 'sha256': h.hexdigest()}


def git(*args):
    return subprocess.check_output(['git', *args], cwd=ROOT)


def clean_commit():
    if git('status', '--porcelain', '--untracked-files=normal').strip():
        raise ValueError('clean committed checkout required')
    git('ls-files', '--error-unmatch', 'go.sum')
    return git('rev-parse', 'HEAD').decode().strip()


def build(parent, version):
    if not VERSION.fullmatch(version) or not parent.is_absolute() or parent.is_symlink() or not parent.is_dir() or parent.stat().st_mode & 0o077:
        raise ValueError('valid version and private absolute output directory required')
    commit = clean_commit()
    # This gate includes the full dependency lock, race tests, vet and builds.
    subprocess.run(['bash', 'scripts/verify-local.sh'], cwd=ROOT, check=True)
    env = dict(os.environ, GOTOOLCHAIN='local', GOWORK='off', GOENV='off', CGO_ENABLED='1', GOFLAGS='-mod=readonly')
    dest = pathlib.Path(tempfile.mkdtemp(prefix=f'aionet-{version}-', dir=parent))
    done = False
    try:
        with tempfile.TemporaryDirectory(prefix='aionet-build-') as tmp:
            bin_dir = pathlib.Path(tmp)
            for name in BINARIES:
                subprocess.run(['go', 'build', '-trimpath', '-buildvcs=true', '-tags', 'olyzstd', '-o', str(bin_dir / name), './cmd/' + name], cwd=ROOT, env=env, check=True)
            tracked = git('ls-files', '-z', '--', 'db', 'deploy', 'docs', 'scripts', 'README.md', 'STATUS.md').decode().split('\0')
            files = archive_files(ROOT, bin_dir, [n for n in tracked if n])
            if clean_commit() != commit:
                raise ValueError('source changed during build')
            target = dest / f'aionet-{version}.zip'
            manifest = pack(files, target, version)
            if clean_commit() != commit:
                raise ValueError('source changed during packaging')
        (dest / 'manifest.json').write_text(json.dumps(manifest, separators=(',', ':'), sort_keys=True) + '\n', encoding='utf-8')
        (dest / 'build-commit.txt').write_text(commit + '\n', encoding='utf-8')
        done = True
        return {'directory': str(dest), 'commit': commit, 'manifest': manifest, 'signed': False, 'production_ready': False}
    finally:
        if not done:
            shutil.rmtree(dest)


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--parent', required=True, type=pathlib.Path)
    parser.add_argument('--version', required=True)
    args = parser.parse_args()
    print(json.dumps(build(args.parent, args.version), ensure_ascii=False))


if __name__ == '__main__':
    main()
