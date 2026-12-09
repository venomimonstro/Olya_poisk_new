#!/usr/bin/env python3
"""Install reviewed AIONET service definitions and private config templates.
No packages, DB roles, TLS keys, firewall or service startup are inferred.
"""
import argparse
import hashlib
import fcntl
import json
import os
import pathlib
import re
import stat
import subprocess
import sys
import tempfile

sys.path.insert(0,str(pathlib.Path(__file__).resolve().parent))
from install_permissions import ensure_mode_directory

ROOT=pathlib.Path('/opt/oly')
UNITS=('oly-search.service','oly-worker.service','oly-crawl.service','oly-fetch.socket','oly-fetch.service','oly-fetch-egress.service','oly-id.service','oly-id-retention.service','oly-id-retention.timer','oly-workspace.service','oly-metrics.service','oly-metrics-retention.service','oly-metrics-retention.timer','oly-api.service','oly-billing.service','oly-siterank.service','oly-siterank.timer','oly-coverage.service','oly-coverage.timer','oly-source-admin.service')
NAME=re.compile(r'oly-[a-z-]{1,32}')
STATE=pathlib.Path('/etc/oly/bootstrap-state.json')
UNITDIR=pathlib.Path('/etc/systemd/system')
ETC=pathlib.Path('/etc/oly')
ENV={'PATH':'/usr/sbin:/usr/bin:/sbin:/bin','LANG':'C','SYSTEMD_PAGER':'cat'}
def command(*args):
    return subprocess.run(args,env=ENV,stdin=subprocess.DEVNULL,stdout=subprocess.PIPE,stderr=subprocess.DEVNULL,timeout=60,check=True,text=True).stdout
def secure_dir(p):
    for q in (p,*p.parents):
        s=q.lstat()
        if not stat.S_ISDIR(s.st_mode) or s.st_uid!=0 or s.st_mode&0o022:
            raise ValueError('untrusted directory')
def read(p,limit=1<<20):
    s=p.lstat()
    if not stat.S_ISREG(s.st_mode) or s.st_uid!=0 or s.st_mode&0o022 or s.st_size>limit:
        raise ValueError('untrusted file')
    with p.open('rb') as f:
        b=f.read(limit+1)
    if len(b)>limit:raise ValueError('file limit')
    return b
def digest(b):return hashlib.sha256(b).hexdigest()
def atomic(p,data,mode):
    secure_dir(p.parent)
    fd,tmp=tempfile.mkstemp(prefix='.oly-',dir=p.parent)
    try:
        with os.fdopen(fd,'wb') as f:
            os.fchmod(f.fileno(),mode);f.write(data);f.flush();os.fsync(f.fileno())
        os.replace(tmp,p)
        d=os.open(p.parent,os.O_RDONLY|os.O_DIRECTORY)
        try:os.fsync(d)
        finally:os.close(d)
    finally:
        if os.path.exists(tmp):os.unlink(tmp)
def stopped():
    for u in UNITS:
        result=subprocess.run(['/usr/bin/systemctl','show','-p','ActiveState','-p','LoadState',u],env=ENV,stdin=subprocess.DEVNULL,stdout=subprocess.PIPE,stderr=subprocess.DEVNULL,timeout=10,text=True)
        v=dict(line.split('=',1) for line in result.stdout.splitlines() if '=' in line)
        if v.get('ActiveState')!='inactive' or v.get('LoadState') not in ('loaded','not-found') or result.returncode and v.get('LoadState')!='not-found':
            raise ValueError('unit not inactive: '+u)
def payload():
    if not ROOT.is_symlink():raise ValueError('signed release must be installed first')
    p=ROOT.resolve(strict=True)
    if p.parent.parent!=pathlib.Path('/opt/aionet/releases') or p.name!='payload' or not re.fullmatch(r'[0-9]+\.[0-9]+\.[0-9]+',p.parent.name):
        raise ValueError('unmanaged release')
    secure_dir(p)
    if not (p.parent/'verified.json').is_file():raise ValueError('missing release receipt')
    return p
def prepare(apply):
    p=payload()
    files={u:read(p/'deploy/systemd'/u) for u in UNITS}
    users=set();groups=set();primary={}
    for raw in files.values():
        lines=raw.decode().splitlines()
        user=next((v[5:] for v in lines if v.startswith('User=')),None)
        group=next((v[6:] for v in lines if v.startswith('Group=')),None)
        if user and user!='root' and group:
            if user in primary and primary[user]!=group:raise ValueError('inconsistent primary group')
            primary[user]=group
        for line in lines:
            for prefix,collection in (('User=',users),('Group=',groups),('SocketGroup=',groups),('SocketUser=',users)):
                if line.startswith(prefix):
                    v=line[len(prefix):]
                    if v=='root':continue
                    if not NAME.fullmatch(v):raise ValueError('unexpected service account')
                    collection.add(v)
    groups.update(users)
    previous={}
    if STATE.exists() or STATE.is_symlink():previous=json.loads(read(STATE))
    if not isinstance(previous,dict):raise ValueError('invalid bootstrap state')
    for u,raw in files.items():
        dest=UNITDIR/u
        if dest.exists() or dest.is_symlink():
            current=digest(read(dest))
            if current!=digest(raw) and previous.get(u)!=current:raise ValueError('unmanaged or manually edited unit: '+u)
    configs=sorted((p/'deploy/config').glob('*.example.json'))
    if not apply:return {'release':p.parent.name,'units':list(files),'users':sorted(users),'templates':[v.name for v in configs],'applied':False}
    stopped()
    for g in sorted(groups):
        import grp
        try:record=grp.getgrnam(g)
        except KeyError:
            command('/usr/sbin/groupadd','--system',g);record=grp.getgrnam(g)
        if not 0<record.gr_gid<1000:raise ValueError('not a system group: '+g)
    import pwd,grp
    for u in sorted(users):
        try:record=pwd.getpwnam(u)
        except KeyError:
            command('/usr/sbin/useradd','--system','--no-create-home','--home-dir','/nonexistent','--shell','/usr/sbin/nologin','--gid',primary.get(u,u),u);record=pwd.getpwnam(u)
        if not 0<record.pw_uid<1000 or record.pw_gid!=grp.getgrnam(primary.get(u,u)).gr_gid or record.pw_shell not in ('/usr/sbin/nologin','/sbin/nologin','/bin/false'):raise ValueError('unsafe existing service account')
    for d,mode in ((ETC,0o755),(ETC/'secrets',0o700),(ETC/'examples',0o755),(ETC/'nginx',0o755)):
        secure_dir(d.parent)
        ensure_mode_directory(d,mode)
        secure_dir(d)
    for f in configs:
        dest=ETC/'examples'/f.name
        if not dest.exists():atomic(dest,read(f),0o644)
    for f in sorted((p/'deploy/nginx').glob('*')):
        if f.suffix not in ('.conf','.inc'):continue
        dest=ETC/'nginx'/f.name
        raw=read(f)
        if dest.exists() and read(dest)!=raw:raise ValueError('review changed Nginx include manually')
        if not dest.exists():atomic(dest,raw,0o644)
    # Persist ownership after each unit. Interrupted setup is resumable.
    for u,raw in files.items():
        dest=UNITDIR/u
        if not dest.exists() or read(dest)!=raw:atomic(dest,raw,0o644)
        previous[u]=digest(raw)
        atomic(STATE,(json.dumps(previous,sort_keys=True)+'\n').encode(),0o600)
    command('/usr/bin/systemctl','daemon-reload')
    return {'release':p.parent.name,'units_installed':len(files),'services_started':False,'schema_migrated':False,'production_ready':False}
def main():
    os.umask(0o077)
    a=argparse.ArgumentParser(description=__doc__)
    a.add_argument('mode',choices=('plan','setup'))
    args=a.parse_args()
    if os.geteuid()!=0:raise ValueError('root required')
    if args.mode=='setup' and os.environ.get('AIONET_BOOTSTRAP')!='REVIEWED_SIGNED_RELEASE_STOPPED_SERVICES':raise ValueError('maintenance confirmation required')
    p=payload()
    releases=p.parent.parent
    fd=os.open(releases/'.install.lock',os.O_CREAT|os.O_RDWR|os.O_NOFOLLOW,0o600)
    try:
        fcntl.flock(fd,fcntl.LOCK_EX|fcntl.LOCK_NB)
        if payload()!=p:raise ValueError('active release changed')
        print(json.dumps(prepare(args.mode=='setup'),ensure_ascii=False))
    finally:os.close(fd)
if __name__=='__main__':
    try:main()
    except (ValueError,OSError,KeyError,subprocess.SubprocessError):
        print('Bootstrap refused or incomplete; inspect protected host state.',file=sys.stderr);sys.exit(1)
