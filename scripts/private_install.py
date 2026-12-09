#!/usr/bin/env python3
"""Run the reviewed fresh private installation profile from a signed payload."""
import argparse
import json
import os
import pathlib
import re
import subprocess
import sys

sys.path.insert(0,str(pathlib.Path(__file__).resolve().parent))
import bootstrap
from host_safety import require_stage_result
from install_profile import network_args
from startup_preflight import checked_stage, StageFailure

def stages(version,prefixes,resolver):
    if not re.fullmatch(r'[1-9][0-9]?',version):
        raise ValueError('explicit PostgreSQL major required')
    net=network_args(prefixes,resolver)
    return (
        ('bootstrap.py',('setup',),'AIONET_BOOTSTRAP','REVIEWED_SIGNED_RELEASE_STOPPED_SERVICES',120),
        ('postgres_cluster.py',('setup','--version',version),'AIONET_PROVISION','REVIEWED_DEDICATED_POSTGRES_CLUSTER',600),
        ('provision.py',('db-init','--service-file','/etc/oly/secrets/postgres-admin.conf'),'AIONET_PROVISION','REVIEWED_EMPTY_DEDICATED_TLS_DATABASE',2100),
        ('provision.py',('core-config',*net),'AIONET_PROVISION','REVIEWED_PRIVATE_CORE_CONFIG',120),
        ('manticore_setup.py',('setup',),'AIONET_PROVISION','REVIEWED_EMPTY_LOCAL_AUTHENTICATED_INDEX',300),
        ('private_tls.py',('setup',),'AIONET_TLS','REVIEWED_LOOPBACK_PRIVATE_TLS',120),
        ('core_start.py',('start',),'AIONET_CORE_START','REVIEWED_PRIVATE_DB_INDEX_FIREWALL_AND_CONFIG',300),
    )

def run_stage(payload,stage):
    script,args,key,value,timeout=stage
    if bootstrap.payload()!=payload:raise ValueError('release changed during installation')
    # Each underlying command holds its own activation lock where needed.
    # Do not inherit arbitrary database, Python, proxy or secret environment.
    env=dict(bootstrap.ENV)
    env[key]=value
    result=subprocess.run(['/usr/bin/python3','-I',str(payload/'scripts'/script),*args],
        env=env,stdin=subprocess.DEVNULL,stdout=subprocess.PIPE,stderr=subprocess.DEVNULL,
        timeout=timeout,check=False)
    if result.returncode or len(result.stdout)>128<<10:
        raise ValueError('failed stage: '+script+' '+args[0])
    response=json.loads(result.stdout)
    if not isinstance(response,dict):raise ValueError('invalid stage result')
    return response

def execute(payload,version,prefixes,resolver,run=run_stage):
    completed=[]
    for stage in stages(version,prefixes,resolver):
        checked_stage(stage[0]+':'+stage[1][0], lambda: run(payload,stage), lambda result: require_stage_result(stage,result))
        completed.append(stage[0]+':'+stage[1][0])
    return {'completed':completed,'private_core_started':True,'tls_prepared':True,
        'admin_ready':True,'search_preview_ready':True,'public_access_enabled':False,'production_ready':False}

def main():
    os.umask(0o077)
    a=argparse.ArgumentParser(description=__doc__)
    a.add_argument('mode',choices=('plan','install','resume'))
    a.add_argument('--postgres-version',required=True)
    a.add_argument('--blocked-prefix',action='append',required=True)
    a.add_argument('--dns-resolver',required=True)
    args=a.parse_args()
    if os.geteuid()!=0:raise ValueError('root required')
    p=bootstrap.payload()
    plan=stages(args.postgres_version,args.blocked_prefix,args.dns_resolver)
    if args.mode=='plan':
        print(json.dumps({'stages':[{'script':x[0],'arguments':x[1]} for x in plan],
            'prerequisites':'reviewed packages installed, dedicated host and local release',
            'public_access_enabled':False,'applied':False}))
        return
    if args.mode=='resume':
        if os.environ.get('AIONET_PRIVATE_INSTALL')!='REVIEWED_RESUME_PARTIAL_PRIVATE_INSTALL':
            raise ValueError('explicit resume confirmation required')
        checkout=pathlib.Path(__file__).resolve().parents[1]
        bootstrap.secure_dir(checkout)
        env=dict(bootstrap.ENV)
        env['AIONET_PROVISION']='REVIEWED_EMPTY_LOCAL_AUTHENTICATED_INDEX'
        subprocess.run(['/usr/bin/python3','-I',str(checkout/'scripts/manticore_setup.py'),'resume'],
            env=env,stdin=subprocess.DEVNULL,check=True,timeout=300)
        env=dict(bootstrap.ENV);env['AIONET_TLS']='REVIEWED_LOOPBACK_PRIVATE_TLS'
        subprocess.run(['/usr/bin/python3','-I',str(checkout/'scripts/private_tls.py'),'setup'],
            env=env,stdin=subprocess.DEVNULL,check=True,timeout=120)
        env=dict(bootstrap.ENV);env['AIONET_CORE_START']='REVIEWED_PRIVATE_DB_INDEX_FIREWALL_AND_CONFIG'
        subprocess.run(['/usr/bin/python3','-I',str(checkout/'scripts/core_start.py'),'start'],
            env=env,stdin=subprocess.DEVNULL,check=True,timeout=300)
        print(json.dumps({'resumed':True,'private_core_started':True,'admin_ready':True,
            'search_preview_ready':True,'public_access_enabled':False,'production_ready':False}))
        return
    if os.environ.get('AIONET_PRIVATE_INSTALL')!='REVIEWED_FRESH_DEDICATED_HOST_PACKAGES_FIREWALL_AND_SIGNED_RELEASE':
        raise ValueError('explicit private install confirmation required')
    for binary in ('/usr/bin/searchd','/usr/bin/openssl','/usr/bin/psql','/usr/bin/pg_createcluster','/usr/sbin/nft','/usr/sbin/nginx',
                   '/usr/lib/postgresql/'+args.postgres_version+'/bin/postgres'):
        if not pathlib.Path(binary).is_file():raise ValueError('required package missing')
    # One fresh installation at a time. A different privileged operator can
    # still interfere: the external maintenance window remains mandatory.
    fd=os.open(p.parent.parent/'.private-install.lock',os.O_CREAT|os.O_RDWR|os.O_NOFOLLOW,0o600)
    try:
        bootstrap.fcntl.flock(fd,bootstrap.fcntl.LOCK_EX|bootstrap.fcntl.LOCK_NB)
        bootstrap.stopped()
        print(json.dumps(execute(p,args.postgres_version,args.blocked_prefix,args.dns_resolver)))
    finally:os.close(fd)

if __name__=='__main__':
    try:main()
    except StageFailure as e:
        print(str(e),file=sys.stderr);sys.exit(1)
    except (ValueError,OSError,KeyError,TypeError,subprocess.SubprocessError):
        print('Private installation stopped; no destructive rollback was performed.',file=sys.stderr)
        sys.exit(1)
