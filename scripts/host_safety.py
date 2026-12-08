"""Private deployment/recovery guards shared by operator scripts."""
import os
import pathlib
import stat
import subprocess


CORE = ('oly-fetch-egress.service', 'oly-fetch.socket', 'oly-worker.service',
        'oly-crawl.service', 'oly-search.service', 'oly-source-admin.service')


def private_path(raw, directory=False):
    p = pathlib.Path(raw)
    if not p.is_absolute() or p.resolve(strict=True) != p:
        raise ValueError('canonical absolute private path required')
    s = p.lstat()
    kind = stat.S_ISDIR if directory else stat.S_ISREG
    if not kind(s.st_mode) or s.st_uid != os.getuid() or s.st_mode & 0o077:
        raise ValueError('caller-owned private path required')
    return p


def sync_directories(*paths):
    for path in paths:
        fd = os.open(path, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
        try:
            os.fsync(fd)
        finally:
            os.close(fd)


def require_stage_result(stage, result):
    script, args = stage[:2]
    key = (script, args[0])
    # Check concrete success receipts; a JSON object alone is not success.
    expected = {
        ('bootstrap.py', 'setup'): {'services_started': False, 'schema_migrated': False, 'production_ready': False},
        ('postgres_cluster.py', 'setup'): {'cluster': 'aionet', 'tls_verified': True, 'public_access_enabled': False},
        ('provision.py', 'db-init'): {'applied': True, 'services_started': False},
        ('provision.py', 'core-config'): {'core_configs': 4, 'fetch_token_created': True, 'admin_password_created': True, 'services_started': False},
        ('manticore_setup.py', 'setup'): {'authenticated': True, 'reader_write_denied': True, 'index_started': True, 'public_access_enabled': False},
        ('private_tls.py', 'setup'): {'mode': 'setup', 'public_access_enabled': False, 'nginx_reloaded': False},
        ('core_start.py', 'start'): {'core_started': list(CORE), 'search_ready': True, 'admin_ready': True, 'search_preview_ready': True, 'production_ready': False},
    }
    if not isinstance(result, dict) or key not in expected:
        raise ValueError('invalid stage receipt')
    for field, value in expected[key].items():
        actual = result.get(field)
        if type(actual) is not type(value) or actual != value:
            raise ValueError('stage success condition missing: ' + script + ' ' + args[0])
    if key == ('bootstrap.py', 'setup'):
        if type(result.get('units_installed')) is not int or result['units_installed'] <= 0:
            raise ValueError('service definitions not installed')
    if key == ('provision.py', 'db-init'):
        for field in ('migrations', 'roles_created', 'runtime_credentials'):
            if type(result.get(field)) is not int or result[field] <= 0:
                raise ValueError('database bootstrap incomplete')


def rollback_core(started, unit):
    """Stop the socket before its activated service; preserve egress rules."""
    started = set(started)
    order = [name for name in reversed(CORE) if name in started and name != 'oly-fetch-egress.service']
    if 'oly-fetch.socket' in started:
        order.append('oly-fetch.service')
    failed = []
    for name in order:
        try:
            unit('stop', name)
        except (OSError, ValueError, subprocess.SubprocessError):
            failed.append(name)
    return failed


def verify_tls_pair(cert, key):
    """Check certificate and private-key correspondence before reporting setup."""
    def public(args):
        raw = subprocess.check_output(['/usr/bin/openssl', *args], stdin=subprocess.DEVNULL,
                                      stderr=subprocess.DEVNULL, timeout=10)
        if not raw.startswith(b'-----BEGIN PUBLIC KEY-----\n') or len(raw) > 16384:
            raise ValueError('invalid TLS public key')
        return raw
    if public(['x509', '-in', str(cert), '-noout', '-pubkey']) != public(['pkey', '-in', str(key), '-pubout']):
        raise ValueError('TLS certificate and private key do not match')
