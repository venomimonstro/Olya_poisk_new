#!/usr/bin/env python3
"""Restrict optional governor starts for at most one hour, with local audit."""
import argparse
import datetime as dt
import fcntl
import hashlib
import json
import os
import pathlib
import re
import stat
import sys

sys.path.insert(0,str(pathlib.Path(__file__).resolve().parent))
import bootstrap

ROOT=pathlib.Path('/etc/oly')
AUDIT=ROOT/'governor/audit.jsonl'
MAX_AUDIT=1<<20


def make_cap(limit, maximum, minutes, now):
    if type(limit) is not int or type(maximum) is not int or type(minutes) is not int:
        raise ValueError('invalid cap')
    if not 1<=maximum<=8 or not 0<=limit<=maximum or not 1<=minutes<=60 or now.utcoffset()!=dt.timedelta(0):
        raise ValueError('invalid cap or TTL')
    return {'schema':1,'limit':limit,'issued_at':now.isoformat(),
            'expires_at':(now+dt.timedelta(minutes=minutes)).isoformat()}


def append_audit(record):
    data=(json.dumps(record,ensure_ascii=False,separators=(',',':'))+'\n').encode()
    fd=os.open(AUDIT,os.O_WRONLY|os.O_APPEND|os.O_CREAT|os.O_NOFOLLOW|os.O_NONBLOCK,0o600)
    try:
        s=os.fstat(fd)
        if not stat.S_ISREG(s.st_mode) or s.st_uid!=0 or s.st_nlink!=1 or s.st_mode&0o077 or s.st_size+len(data)>MAX_AUDIT:
            raise ValueError('audit unavailable or full')
        if os.write(fd,data)!=len(data):raise OSError('short audit write')
        os.fsync(fd)
    finally:os.close(fd)


def main():
    os.umask(0o077)
    a=argparse.ArgumentParser(description=__doc__)
    a.add_argument('role',choices=('crawl','worker'))
    a.add_argument('--limit',required=True,type=int)
    a.add_argument('--minutes',required=True,type=int)
    a.add_argument('--reason',required=True)
    args=a.parse_args()
    if os.geteuid()!=0 or os.environ.get('AIONET_OPS_CONFIRM')!='REVIEWED_TEMPORARY_DOWNWARD_CAP':
        raise ValueError('explicit root confirmation required')
    if not re.fullmatch(r'[A-Za-z0-9._:/ -]{1,128}',args.reason) or not args.reason.strip():
        raise ValueError('review ticket required')
    bootstrap.payload()
    path=ROOT/'governor'/(args.role+'.json')
    path.parent.mkdir(mode=0o755,exist_ok=True)
    bootstrap.secure_dir(path.parent)
    lock=os.open(path.parent/'.ops.lock',os.O_RDWR|os.O_CREAT|os.O_NOFOLLOW|os.O_NONBLOCK,0o600)
    try:
        info=os.fstat(lock)
        if not stat.S_ISREG(info.st_mode) or info.st_uid!=0 or info.st_nlink!=1 or info.st_mode&0o077:
            raise ValueError('untrusted lock')
        fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
        cfg=json.loads(bootstrap.read(ROOT/(args.role+'.json'),16384))
        maximum=cfg.get('concurrency') if args.role=='crawl' else 1
        if cfg.get('governor_mode')!='apply' or cfg.get('governor_override_file')!=str(path):
            raise ValueError('reviewed governor apply profile required')
        now=dt.datetime.now(dt.timezone.utc)
        cap=make_cap(args.limit,maximum,args.minutes,now)
        previous=None
        if path.exists() or path.is_symlink():
            previous=hashlib.sha256(bootstrap.read(path,4096)).hexdigest()
        data=(json.dumps(cap,separators=(',',':'))+'\n').encode()
        record={'role':args.role,'reason':args.reason,'effective_uid':os.geteuid(),
                'previous_sha256':previous,'sha256':hashlib.sha256(data).hexdigest(),
                'cap':cap}
        append_audit(dict(record,phase='intent'))
        bootstrap.atomic(path,data,0o644)
        append_audit(dict(record,phase='applied'))
        print(json.dumps({'role':args.role,'cap':cap,'audit_written':True,
                          'service_restarted':False,'effective_limit_verified':False}))
    finally:os.close(lock)


if __name__=='__main__':
    try:main()
    except (OSError,ValueError,TypeError,KeyError):
        raise SystemExit('Limit operation refused or incomplete; inspect private audit and cap before retrying.')
