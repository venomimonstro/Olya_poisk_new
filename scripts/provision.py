#!/usr/bin/env python3
"""Explicit staged Debian/Ubuntu VPS preparation. Never expose a public port.
Run from a trusted, signed installed payload. Each operation is separately gated.
"""
import argparse
import configparser
import hashlib
import json
import os
import pathlib
import re
import secrets
import subprocess
import sys
import urllib.parse

# -I ignores the script directory; import only siblings in the trusted payload.
sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import bootstrap
import migrate
from install_profile import fetch_config

ROOT = pathlib.Path(__file__).resolve().parents[1]
ROLES = (
    'runtime_roles','crawl_role','seed_role','source_admin_role',
    'identity_role','identity_retention_role','workspace_role','metrics_roles',
    'business_roles','business_operator_roles','api_role','plan_role','billing_role',
    'ai_wordstat_roles','baseline_role','replay_role','reconcile_role','gc_role',
    'siterank_role','rank_writer_role',
)
SERVICE = re.compile(r'[a-zA-Z0-9_-]{1,63}')
ROLE = re.compile(r'oly_[a-z_]{1,48}')
PACKAGES = ('ca-certificates','openssl','python3','postgresql','postgresql-client',
            'nginx','nftables','age','libzstd1','manticore')
# Core secrets match LoadCredential sources exactly. Optional integrations
# require their own provider secrets; operator roles stay NOLOGIN by default.
CREDENTIALS = {
    'search/postgres_dsn':'oly_search',
    'source-admin/postgres_dsn':'oly_source_admin',
    'worker/postgres_dsn':'oly_worker',
    'crawl/postgres_dsn':'oly_crawl',
    'id/postgres_dsn':'oly_identity',
    'id-retention/postgres_dsn':'oly_identity_retention',
    'workspace/postgres_dsn':'oly_workspace',
    'metrics/postgres_dsn':'oly_metrics',
    'metrics-retention/postgres_dsn':'oly_metrics_retention',
    'api/access_dsn':'oly_api',
    'api/search_dsn':'oly_api_search',
    'api/business_dsn':'oly_business_reader',
    'billing/postgres_dsn':'oly_billing',
    'siterank/postgres_dsn':'oly_siterank',
    'siterank/writer_dsn':'oly_rank_writer',
}
def confirm(value):
    if os.geteuid()!=0 or os.environ.get('AIONET_PROVISION')!=value:
        raise ValueError('root and explicit operation confirmation required')
def run(args, *, data=None, timeout=120, env=None):
    p=subprocess.run(args,input=data,stdout=subprocess.PIPE,stderr=subprocess.DEVNULL,
                     timeout=timeout,check=False,env=env or bootstrap.ENV)
    if p.returncode!=0 or len(p.stdout)>8<<20:raise ValueError('provisioning subprocess failed')
    return p.stdout
def packages(apply):
    # APT repositories (including Manticore) must be configured and verified
    # independently. No curl|shell, no unreviewed repository/key import.
    cfg={}
    for line in pathlib.Path('/etc/os-release').read_text().splitlines():
        if '=' in line:
            k,v=line.split('=',1);cfg[k]=v.strip('"')
    if cfg.get('ID') not in ('debian','ubuntu'):raise ValueError('unsupported package profile')
    if apply:
        confirm('REVIEWED_DEDICATED_HOST_AND_APT_SOURCES')
        # A dedicated host only. Refuse package-triggered service start unless
        # administrator has independently installed a deny-start policy.
        policy=pathlib.Path('/usr/sbin/policy-rc.d')
        if bootstrap.read(policy,4096).strip()!=b'#!/bin/sh\nexit 101':
            raise ValueError('explicit policy-rc.d deny-start guard required')
        run(['/usr/bin/apt-get','update'],timeout=900)
    plan=run(['/usr/bin/apt-get','-s','--no-install-recommends','--no-remove','install',*PACKAGES])
    if apply:
        run(['/usr/bin/apt-get','-y','--no-install-recommends','--no-remove','install',*PACKAGES],
            timeout=1800,env=dict(bootstrap.ENV,DEBIAN_FRONTEND='noninteractive'))
    return {'packages':list(PACKAGES),'applied':apply,'plan':plan.decode(errors='replace')[:12000],
            'public_access_enabled':False}
def admin_profile(path, service):
    if not path or not SERVICE.fullmatch(service):raise ValueError('invalid service name')
    path=pathlib.Path(path)
    if not path.is_absolute():raise ValueError('absolute private service file required')
    bootstrap.secure_dir(path.parent)
    raw=bootstrap.read(path,65536)
    if path.stat().st_mode&0o077:raise ValueError('private service file required')
    cfg=configparser.ConfigParser(interpolation=None)
    cfg.read_string(raw.decode())
    s=cfg[service]
    if s.get('host')!='127.0.0.1' or s.get('sslmode')!='verify-full' or s.get('dbname')!='aionet' or not s.get('user') or s.get('service'):
        raise ValueError('dedicated local aionet TLS profile required')
    if set(s)-{'host','port','dbname','user','password','sslmode','sslrootcert','connect_timeout'}:
        raise ValueError('unsupported admin service options')
    port=int(s.get('port','5432'))
    if not 1<=port<=65535 or not s.get('password'):raise ValueError('explicit admin credential required')
    ca=pathlib.Path(s.get('sslrootcert',''))
    if not ca.is_absolute():raise ValueError('explicit root CA required')
    bootstrap.secure_dir(ca.parent);bootstrap.read(ca,1<<20)
    if ca.stat().st_mode&0o004==0:raise ValueError('runtime CA must be publicly readable')
    for ancestor in ca.parents:
        if not ancestor.stat().st_mode&0o001:raise ValueError('runtime CA directory must be traversable')
    return dict(bootstrap.ENV,PGSERVICEFILE=str(path),PGSERVICE=service),port,ca
def role_bodies(maps):
    names=ROLES+ (('maps_role',) if maps else ())
    out=[];roles=[]
    for name in names:
        raw=bootstrap.read(ROOT/'deploy/db'/(name+'.sql')).decode()
        lines=raw.splitlines()
        idx=[i for i,l in enumerate(lines) if l.strip() and not l.lstrip().startswith('--')]
        if not idx or lines[idx[0]].strip()!='BEGIN;' or lines[idx[-1]].strip()!='COMMIT;':
            raise ValueError('invalid role script')
        body='\n'.join(lines[idx[0]+1:idx[-1]])
        if any(l.lstrip().startswith('\\') or re.fullmatch(r'\s*(BEGIN|COMMIT|ROLLBACK);\s*',l,re.I) for l in body.splitlines()):
            raise ValueError('invalid role transaction')
        found=re.findall(r'^CREATE ROLE (oly_[a-z_]+) NOLOGIN ',body,re.M)
        if not found or any(not ROLE.fullmatch(v) or v in roles for v in found):raise ValueError('invalid role list')
        roles.extend(found);out.append(body)
    return '\n'.join(out),roles
def literal(s):
    # Fixed generated identifiers and hex-encoded UTF8 text only.
    return "convert_from(decode('"+s.encode().hex()+"','hex'),'UTF8')"
def private_secret(path,data):
    path.parent.mkdir(mode=0o700,parents=True,exist_ok=True)
    bootstrap.secure_dir(path.parent)
    if path.parent.stat().st_mode&0o077:raise ValueError('credential directory not private')
    if path.exists() or path.is_symlink():
        existing=bootstrap.read(path,8192)
        if path.stat().st_mode&0o077 or existing!=data:raise ValueError('credential collision')
    else:bootstrap.atomic(path,data,0o600)
def database(args):
    env,port,ca=admin_profile(args.service_file,args.service)
    roles_sql,roles=role_bodies(args.maps)
    core=migrate.migrations(ROOT/'db/migrations')
    maps=migrate.migrations(ROOT/'db/modules/maps') if args.maps else None
    if args.mode=='db-plan':
        return {'migrations':len(core),'maps':args.maps,'runtime_roles':roles,'applied':False}
    confirm('REVIEWED_EMPTY_DEDICATED_TLS_DATABASE')
    bootstrap.stopped()
    # No role or schema changes on an existing deployment. One transaction
    # for migrations, role grants and credentials, with explicit empty guard.
    guard="""DO $$ BEGIN
    IF current_database()<>'aionet' OR NOT EXISTS(SELECT 1 FROM pg_roles WHERE rolname=current_user AND rolsuper)
    OR EXISTS(SELECT 1 FROM pg_namespace WHERE nspname NOT LIKE 'pg_%' AND nspname NOT IN ('public','information_schema'))
    OR EXISTS(SELECT 1 FROM pg_roles WHERE rolname LIKE 'oly\\_%' ESCAPE '\\')
    OR EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public')
    THEN RAISE EXCEPTION 'not a clean dedicated database'; END IF;
    END $$;"""
    cmd=['/usr/bin/psql','-X','--no-password','--single-transaction','-v','ON_ERROR_STOP=1','--dbname=service='+args.service,'--file=-']
    # Preflight before writing secrets. Repeated inside transaction.
    run(cmd,data=guard.encode(),env=env)
    credential_root=pathlib.Path('/etc/oly/secrets')
    bootstrap.secure_dir(credential_root)
    if credential_root.stat().st_mode&0o077:raise ValueError('private secret root required')
    passwords={}
    for path,role in CREDENTIALS.items():
        if role not in roles:raise ValueError('missing runtime role')
        target=credential_root/path
        if target.exists() or target.is_symlink():
            # Permit resume only for exact locally generated DSN profile.
            raw=bootstrap.read(target,8192).decode().strip()
            u=urllib.parse.urlsplit(raw)
            q=urllib.parse.parse_qs(u.query,strict_parsing=True)
            if target.stat().st_mode&0o077 or u.scheme!='postgres' or u.username!=role or u.hostname!='127.0.0.1' or u.port!=port or u.path!='/aionet' or q!={'sslmode':['verify-full'],'sslrootcert':[str(ca)]} or not re.fullmatch(r'[a-f0-9]{64}',u.password or ''):
                raise ValueError('existing credential differs from installer profile')
            passwords[role]=u.password
        else:
            passwords[role]=secrets.token_hex(32)
            dsn='postgres://'+role+':'+passwords[role]+'@127.0.0.1:'+str(port)+'/aionet?'+urllib.parse.urlencode({'sslmode':'verify-full','sslrootcert':str(ca)})
            private_secret(target,(dsn+'\n').encode())
    # User credentials are generated locally and not written to stdout or argv.
    # Use literal hex-only passwords, not expressions (ALTER ROLE syntax).
    changes=['SET LOCAL password_encryption=\'scram-sha-256\';',
             'REVOKE CONNECT,TEMPORARY ON DATABASE aionet FROM PUBLIC;']
    for role,pwd in passwords.items():
        changes.append("ALTER ROLE "+role+" LOGIN PASSWORD '"+pwd+"'; GRANT CONNECT ON DATABASE aionet TO "+role+";")
    # Secret files precede DB commit; after a failed transaction they are
    # safe to reuse, never regenerate a password for an existing live role.
    script=guard+'\n'+migrate.build_script(core,maps)+'\n'+roles_sql+'\n'+'\n'.join(changes)+'\n'
    run(cmd,data=script.encode(),timeout=1800,env=env)
    return {'migrations':len(core),'roles_created':len(roles),'runtime_credentials':len(passwords),'applied':True,'services_started':False}
def templates(args):
    confirm('REVIEWED_PRIVATE_CORE_CONFIG')
    bootstrap.stopped()
    fetch_raw=fetch_config(bootstrap.read(ROOT/'deploy/config/fetch.example.json'),args.blocked_prefix,args.dns_resolver)
    # Only the four core services have no external provider/domain settings.
    for name in ('search','worker','crawl','fetch'):
        dest=pathlib.Path('/etc/oly')/(name+'.json')
        raw=fetch_raw if name=='fetch' else bootstrap.read(ROOT/'deploy/config'/(name+'.example.json'))
        if dest.exists() or dest.is_symlink():
            if bootstrap.read(dest)!=raw:raise ValueError('existing config must be reviewed manually')
        else:bootstrap.atomic(dest,raw,0o644)
    root=pathlib.Path('/etc/oly/secrets')
    f=root/'fetch/fetch_token';c=root/'crawl/fetch_token'
    raw=bootstrap.read(f,256) if f.exists() or f.is_symlink() else (secrets.token_hex(32)+'\n').encode()
    if not re.fullmatch(rb'[a-f0-9]{64}\n',raw):raise ValueError('invalid generated fetch token')
    private_secret(f,raw);private_secret(c,raw)
    admin=root/'source-admin/ui_password'
    password=bootstrap.read(admin,256) if admin.exists() or admin.is_symlink() else (secrets.token_hex(32)+'\n').encode()
    if not re.fullmatch(rb'[a-f0-9]{64}\n',password):raise ValueError('invalid private administrator password')
    private_secret(admin,password)
    return {'core_configs':4,'fetch_token_created':True,'admin_password_created':True,'index_credentials_required':True,'services_started':False}
def main():
    os.umask(0o077)
    if os.geteuid()!=0 or bootstrap.payload()!=ROOT:raise ValueError('signed installed root required')
    a=argparse.ArgumentParser(description=__doc__)
    a.add_argument('mode',choices=('packages-plan','packages','db-plan','db-init','core-config'))
    a.add_argument('--service-file')
    a.add_argument('--service',default='aionet_admin')
    a.add_argument('--maps',action='store_true')
    a.add_argument('--blocked-prefix',action='append')
    a.add_argument('--dns-resolver')
    args=a.parse_args()
    fd=os.open(ROOT.parent.parent/'.install.lock',os.O_CREAT|os.O_RDWR|os.O_NOFOLLOW,0o600)
    try:
        bootstrap.fcntl.flock(fd,bootstrap.fcntl.LOCK_EX|bootstrap.fcntl.LOCK_NB)
        if bootstrap.payload()!=ROOT:raise ValueError('active release changed')
        if args.mode.startswith('packages'):result=packages(args.mode=='packages')
        elif args.mode.startswith('db-'):result=database(args)
        else:result=templates(args)
        print(json.dumps(result,ensure_ascii=False))
    finally:os.close(fd)
if __name__=='__main__':
    try:main()
    except (ValueError,OSError,KeyError,TypeError,subprocess.SubprocessError):
        print('Provisioning refused or incomplete; inspect protected host diagnostics.',file=sys.stderr);sys.exit(1)
