#!/usr/bin/env python3
"""Collect an operator-reviewed, read-only AIONET infrastructure snapshot."""
import argparse
import datetime as dt
import json
import os
import pathlib
import re
import stat
import subprocess
import sys
import time

sys.path.insert(0,str(pathlib.Path(__file__).resolve().parent))
import bootstrap
from install_permissions import ensure_mode_directory
import ops_model
import resource_baseline as resource

OUT = pathlib.Path('/etc/oly/ops/snapshot.json')
UNITS = ('oly-search.service','oly-worker.service','oly-crawl.service',
         'oly-fetch.service','oly-fetch.socket','oly-fetch-egress.service','oly-index.service','oly-id.service','oly-workspace.service','oly-source-admin.service')
MAX = 256 << 10


def system_unit(unit):
    try:
        raw = subprocess.check_output(['/usr/bin/systemctl','show','--no-pager',
            '-p','ActiveState','-p','LoadState','-p','ControlGroup','-p','MemoryCurrent',
            '-p','MemoryMax','-p','TasksCurrent',unit],env=bootstrap.ENV,
            stdin=subprocess.DEVNULL,stderr=subprocess.DEVNULL,timeout=3)
        if len(raw)>8192: raise ValueError('unit data limit')
        values = dict(line.split('=',1) for line in raw.decode('ascii').splitlines() if '=' in line)
        result = {'name':unit,'active':values.get('ActiveState','unknown'),
                  'loaded':values.get('LoadState','unknown')}
        for k, name in (('MemoryCurrent','memory_bytes'),('MemoryMax','memory_limit'),('TasksCurrent','tasks')):
            value=values.get(k,'')
            result[name]=int(value) if re.fullmatch(r'[0-9]{1,18}',value) else None
        group=values.get('ControlGroup','')
        root=pathlib.Path('/sys/fs/cgroup')
        path=root/group.lstrip('/')
        if group.startswith('/') and path.is_relative_to(root) and path.resolve()==path and path.is_dir():
            identity,start,metrics=resource.snapshot(path)
            result['io_pressure']=metrics['io_pressure']['some']['avg10'] if metrics['io_pressure'] else None
            result['oom_kills']=metrics['memory_events'].get('oom_kill') if metrics['memory_events'] else None
            result['_sample']=(path,(identity,start,metrics))
        return result
    except (OSError,ValueError,subprocess.SubprocessError):
        return {'name':unit,'active':'unknown','loaded':'unknown'}


def disk(path):
    v=pathlib.Path(path)
    if not v.is_absolute() or v.resolve(strict=True)!=v or not v.is_dir():
        raise ValueError('canonical disk directory required')
    fs=os.statvfs(v)
    return {'path':str(v),'total_bytes':fs.f_blocks*fs.f_frsize,
            'available_bytes':fs.f_bavail*fs.f_frsize,
            'reserve_ok':fs.f_bavail*fs.f_frsize>=2*(1<<30) and fs.f_bavail*100>=fs.f_blocks*15}


def capture(args):
    started=dt.datetime.now(dt.timezone.utc)
    units=[system_unit(u) for u in UNITS]
    time.sleep(2)
    for unit in units:
        sample=unit.pop('_sample',None)
        if sample:
            path,first=sample
            try:unit['cpu_cores']=resource.delta(first,resource.snapshot(path))['cpu_cores']
            except (OSError,ValueError):unit['cpu_cores']=None
    disks=[disk(p) for p in args.disk]
    corpus=None
    if args.gc_dsn_file:
        # Existing narrow read-only operator role. No credentials in report.
        path=pathlib.Path(args.gc_dsn_file)
        bootstrap.secure_dir(path.parent)
        bootstrap.read(path,8192)
        if path.stat().st_mode&0o077:raise ValueError('private credential required')
        try:
            raw=subprocess.check_output(['/opt/oly/bin/oly-index-check','-mode','storage',
                '-gc-dsn-file',str(path)],env=bootstrap.ENV,stdin=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,timeout=35)
            if len(raw)>MAX:raise ValueError('inventory limit')
            value=json.loads(raw)
            counts=value['counts']
            corpus={'published':counts['Published'],'documents':counts['Documents'],
                    'jobs':counts['Jobs'],'outbox':counts['Outbox'],
                    'postgres_bytes':value['postgres_bytes']}
            if any(type(v) is not int or not 0<=v<=10**15 for v in corpus.values()):
                raise ValueError('invalid inventory')
        except (OSError,ValueError,KeyError,TypeError,subprocess.SubprocessError):
            corpus=None
    scenario=ops_model.forecast(args.monthly_rub,
        corpus['published'] if corpus else 0,
        corpus['postgres_bytes'] if corpus else 0,args.disk_budget_bytes,args.target)
    return {'schema':1,'observed_at':started.isoformat(),
            'release':bootstrap.payload().parent.name,'units':units,'disks':disks,
            'corpus':corpus,'scenario':scenario}


def main():
    os.umask(0o077)
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--disk',action='append',required=True)
    p.add_argument('--gc-dsn-file')
    p.add_argument('--monthly-rub',type=int,required=True)
    p.add_argument('--disk-budget-bytes',type=int,required=True)
    p.add_argument('--target',type=int,default=1000000)
    args=p.parse_args()
    if os.geteuid()!=0 or len(args.disk)>4 or len(set(args.disk))!=len(args.disk):
        raise ValueError('root and 1–4 distinct disks required')
    bootstrap.payload()
    # Snapshot contains only aggregate infrastructure data, no secrets,
    # URLs, raw SQL or request payloads. Directory readable by local UI user.
    bootstrap.secure_dir(OUT.parent.parent)
    ensure_mode_directory(OUT.parent,0o755)
    bootstrap.secure_dir(OUT.parent)
    data=json.dumps(capture(args),ensure_ascii=False,allow_nan=False).encode()
    if len(data)>MAX:raise ValueError('snapshot limit')
    bootstrap.atomic(OUT,data+b'\n',0o644)
    print(json.dumps({'snapshot_written':True,'production_ready':False}))


if __name__=='__main__':
    try:main()
    except (ValueError,OSError,KeyError,TypeError,subprocess.SubprocessError):
        raise SystemExit('Infrastructure collection refused; inspect protected host state.')
