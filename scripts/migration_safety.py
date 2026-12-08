"""Fail-closed migration target and ledger preflight; no database writes."""
import configparser
import os
import pathlib
import re
import stat

NAME = re.compile(r'[A-Za-z0-9_-]{1,64}')
HOST = re.compile(r'(?:[A-Za-z0-9][A-Za-z0-9.-]{0,252}|::1)')
OPTIONS = {'host', 'port', 'dbname', 'user', 'password', 'sslmode', 'sslrootcert', 'connect_timeout'}
REQUIRED = {'host', 'port', 'dbname', 'user', 'sslmode', 'sslrootcert'}


def private_file(raw):
    p = pathlib.Path(raw)
    if not p.is_absolute():
        raise ValueError('absolute private PostgreSQL file required')
    s = p.lstat()
    if not stat.S_ISREG(s.st_mode) or s.st_uid != os.getuid() or s.st_mode & 0o077:
        raise ValueError('caller-owned private PostgreSQL file required')
    return p


def target_details(env):
    name = env.get('PGSERVICE', '')
    if not NAME.fullmatch(name):
        raise ValueError('explicit PGSERVICE required')
    if any(k.startswith('PG') and k not in ('PGSERVICE', 'PGSERVICEFILE', 'PGPASSFILE') for k in env):
        raise ValueError('ambient PostgreSQL options prohibited')
    path = private_file(env.get('PGSERVICEFILE', ''))
    if env.get('PGPASSFILE'):
        private_file(env['PGPASSFILE'])
    cfg = configparser.ConfigParser(interpolation=None, delimiters=('=',), strict=True,
                                   empty_lines_in_values=False)
    cfg.optionxform = str
    try:
        with path.open('r', encoding='utf-8') as f:
            raw = f.read(65537)
        if len(raw) > 65536:
            raise ValueError('oversized service file')
        cfg.read_string(raw)
    except configparser.Error:
        raise ValueError('invalid PostgreSQL service file') from None
    if cfg.defaults() or name not in cfg:
        raise ValueError('explicit service section required')
    p = cfg[name]
    if not REQUIRED <= set(p) <= OPTIONS or any('\n' in v or '\r' in v for v in p.values()):
        raise ValueError('unsupported PostgreSQL service options')
    if not HOST.fullmatch(p['host']) or not NAME.fullmatch(p['dbname']) or not NAME.fullmatch(p['user']) or p['sslmode'] != 'verify-full':
        raise ValueError('explicit single host, database, user and verified TLS required')
    port = p['port']
    if not re.fullmatch(r'[0-9]{1,5}', port) or not 1 <= int(port) <= 65535:
        raise ValueError('invalid PostgreSQL port')
    if 'connect_timeout' in p and not re.fullmatch(r'[1-9][0-9]?', p['connect_timeout']):
        raise ValueError('invalid connection timeout')
    ca = pathlib.Path(p['sslrootcert'])
    if not ca.is_absolute() or not ca.is_file():
        raise ValueError('explicit TLS root certificate required')
    return name, p['dbname']


def target(env):
    return target_details(env)[0]


def ledger_guard(module):
    if module not in ('core', 'maps'):
        raise ValueError('unknown migration module')
    # The caller rejects unknown filenames first. Valid names are unique by
    # the ledger primary key and form a prefix iff count == largest ordinal.
    return ("DO $$ BEGIN IF EXISTS(SELECT 1 FROM oly_meta.migrations WHERE module='" + module +
            "' GROUP BY module HAVING count(*)<>max(left(name,4)::integer)) "
            "THEN RAISE EXCEPTION 'migration ledger gap'; END IF; END $$;")
