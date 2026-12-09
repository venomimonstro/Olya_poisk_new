#!/usr/bin/env python3
"""One-command private installation from a reviewed local or signed release on a fresh VPS."""
import argparse
import json
import os
import pathlib
import re
import stat
import subprocess
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
from install_profile import network_args
from startup_preflight import check_ports, checked_stage, StageFailure

ENV = {'PATH': '/usr/sbin:/usr/bin:/sbin:/bin', 'LANG': 'C', 'SYSTEMD_PAGER': 'cat'}
VERSION = re.compile(r'(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})')
PASSWORD_FILE = '/etc/oly/secrets/source-admin/ui_password'


def trusted_file(raw, executable=False):
    p = pathlib.Path(raw)
    if not p.is_absolute() or p.resolve(strict=True) != p:
        raise ValueError('canonical absolute input path required')
    s = p.lstat()
    if not stat.S_ISREG(s.st_mode) or s.st_uid != 0 or s.st_mode & 0o022 or executable and not s.st_mode & 0o100:
        raise ValueError('root-owned trusted input required')
    for d in p.parents:
        st = d.lstat()
        if not stat.S_ISDIR(st.st_mode) or st.st_uid != 0 or st.st_mode & 0o022:
            raise ValueError('untrusted input directory')
    return str(p)


def commands(a):
    if not VERSION.fullmatch(a.minimum_version) or not re.fullmatch(r'[1-9][0-9]?', a.postgres_version):
        raise ValueError('invalid explicit release or PostgreSQL version')
    net = network_args(a.blocked_prefix, a.dns_resolver)
    release = [a.ctl, 'install', '--manifest', a.manifest,
               '--minimum-version', a.minimum_version, '--artifact', a.artifact]
    digest = getattr(a, 'sha256', None)
    if digest:
        if not re.fullmatch(r'[a-f0-9]{64}', digest) or a.signature or a.public_key:
            raise ValueError('choose local SHA-256 or signed mode')
        release.extend(('--sha256', digest))
    elif a.signature and a.public_key:
        release.extend(('--signature', a.signature, '--public-key', a.public_key))
    else:
        raise ValueError('explicit local SHA-256 required')
    result = [('release', release, 'AIONET_INSTALL', 'REVIEWED_BACKUP_SCHEMA_AND_STOPPED_SERVICES', 600)]
    if a.install_packages:
        result.append(('packages', ['/usr/bin/python3', '-I', '/opt/oly/scripts/provision.py', 'packages'],
                       'AIONET_PROVISION', 'REVIEWED_DEDICATED_HOST_AND_APT_SOURCES', 3000))
    result.append(('private-core', ['/usr/bin/python3', '-I', '/opt/oly/scripts/private_install.py', 'install',
                   '--postgres-version', a.postgres_version, *net], 'AIONET_PRIVATE_INSTALL',
                   'REVIEWED_FRESH_DEDICATED_HOST_PACKAGES_FIREWALL_AND_SIGNED_RELEASE', 4500))
    return result


def verify_receipt(stage, obj):
    if not isinstance(obj, dict):
        raise ValueError('invalid installation receipt')
    expected = {'release': {'binary_release_activated': True, 'services_started': False, 'production_ready': False},
                'packages': {'applied': True, 'public_access_enabled': False},
                'private-core': {'private_core_started': True, 'admin_ready': True, 'search_preview_ready': True,
                                 'public_access_enabled': False, 'production_ready': False}}[stage]
    if any(type(obj.get(k)) is not type(v) or obj.get(k) != v for k, v in expected.items()):
        raise ValueError('installation stage not confirmed: ' + stage)


def run_stage(stage):
    name, argv, key, value, timeout = stage
    print('AIONET: ' + name, file=sys.stderr, flush=True)
    result = subprocess.run(argv, env=dict(ENV, **{key: value}), stdin=subprocess.DEVNULL,
                            stdout=subprocess.PIPE, stderr=None, timeout=timeout, check=True)
    if len(result.stdout) > 128 << 10:
        raise ValueError('oversized installation receipt')
    return json.loads(result.stdout)


def execute(a, run=run_stage):
    completed = []
    for stage in commands(a):
        checked_stage(stage[0], lambda: run(stage), lambda result: verify_receipt(stage[0], result))
        completed.append(stage[0])
    return {'completed': completed, 'admin_url': 'http://127.0.0.1:8090/',
            'search_preview_url': 'http://127.0.0.1:8080/', 'admin_login': 'operator',
            'admin_password_file': PASSWORD_FILE,
            'ssh_forward': 'ssh -N -L 8090:127.0.0.1:8090 -L 8080:127.0.0.1:8080 USER@SERVER',
            'public_access_enabled': False, 'production_ready': False}


def main():
    os.umask(0o077)
    p = argparse.ArgumentParser(description=__doc__)
    for name in ('ctl', 'artifact', 'manifest', 'minimum-version', 'postgres-version', 'dns-resolver'):
        p.add_argument('--' + name, required=True)
    p.add_argument('--sha256')
    p.add_argument('--signature')
    p.add_argument('--public-key')
    p.add_argument('--blocked-prefix', action='append', required=True)
    p.add_argument('--install-packages', action='store_true')
    p.add_argument('--confirm-fresh-private-host', action='store_true', required=True)
    a = p.parse_args()
    try:
        if os.geteuid() != 0:
            raise ValueError('root required')
        commands(a)
        fields = ('ctl', 'artifact', 'manifest') if a.sha256 else ('ctl', 'artifact', 'manifest', 'signature', 'public_key')
        for field in fields:
            setattr(a, field, trusted_file(getattr(a, field), field == 'ctl'))
        for path in ('/opt/oly', '/etc/oly', '/var/lib/oly-index'):
            if os.path.lexists(path):
                raise ValueError('existing or partial installation: inspect and resume manually')
        checked_stage('local-port-preflight', check_ports, lambda _: None)
        if a.install_packages:
            policy = trusted_file('/usr/sbin/policy-rc.d')
            with open(policy, 'rb') as f:
                if f.read(4097).strip() != b'#!/bin/sh\nexit 101':
                    raise ValueError('reviewed APT deny-start policy required')
        else:
            for binary in ('/usr/bin/searchd', '/usr/bin/openssl', '/usr/bin/psql', '/usr/bin/pg_createcluster', '/usr/sbin/nft', '/usr/sbin/nginx',
                           '/usr/lib/postgresql/' + a.postgres_version + '/bin/postgres'):
                if not pathlib.Path(binary).is_file():
                    raise ValueError('required reviewed package missing')
        print(json.dumps(execute(a), ensure_ascii=False))
    except StageFailure as exc:
        p.exit(1, str(exc) + '. Preserve partial state; no public launch.\n')
    except (OSError, ValueError, TypeError, KeyError, subprocess.SubprocessError):
        p.exit(1, 'Installation stopped. Preserve partial state; inspect protected host diagnostics. No public launch.\n')


if __name__ == '__main__':
    main()
