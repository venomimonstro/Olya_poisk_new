#!/usr/bin/env python3
"""Explicit private core activation on a reviewed prepared host.
No optional billing, SMTP, public beta, TLS proxy or timer is started.
"""
import argparse
import base64
import http.client
import json
import os
import pathlib
import subprocess
import sys
import time

sys.path.insert(0,str(pathlib.Path(__file__).resolve().parent))
import bootstrap
from host_safety import CORE, rollback_core
def unit(action,name):
    return bootstrap.command('/usr/bin/systemctl',action,name)
def request(port,path,body=None,credential=None):
    conn=http.client.HTTPConnection('127.0.0.1',port,timeout=3)
    headers={'Content-Type':'application/json'} if body is not None else {}
    if credential:
        headers['Authorization']='Basic '+base64.b64encode(credential.encode()).decode()
    try:
        conn.request('POST' if body is not None else 'GET',path,body,headers)
        r=conn.getresponse();data=r.read((128<<10)+1)
        if len(data)>128<<10:raise ValueError('response limit')
        return r.status,data
    finally:conn.close()
def index_guard():
    q=json.dumps({'table':'oly_web','query':{'equals':{'id':1}},'limit':1,'_source':False})
    for login,secret in [('oly_search','search'),('oly_index_writer','worker')]:
        p=pathlib.Path('/etc/oly/secrets')/secret/'index_password'
        raw=bootstrap.read(p,256)
        if p.stat().st_mode&0o077:raise ValueError('index credential is not private')
        password=raw.decode().strip()
        if not 16<=len(password)<=128 or any(c.isspace() for c in password):raise ValueError('invalid index credential')
        code,data=request(9308,'/search',q,login+':'+password)
        obj=json.loads(data)
        if code!=200 or not isinstance(obj,dict) or obj.get('error') or obj.get('timed_out') or not isinstance(obj.get('hits'),dict):
            raise ValueError('authenticated engine schema probe failed')
    for credential in (None,'oly_search:invalid-probe-password'):
        code,_=request(9308,'/search',q,credential)
        if code not in (401,403):raise ValueError('engine authentication not enforced')
def preview_guard():
    path=pathlib.Path('/etc/oly/secrets/source-admin/ui_password')
    raw=bootstrap.read(path,256)
    if path.stat().st_mode&0o077 or not __import__('re').fullmatch(rb'[a-f0-9]{64}\n',raw):
        raise ValueError('invalid private administrator credential')
    password=raw.decode().strip()
    for credential in (None,'operator:invalid-probe-password'):
        code,_=request(8090,'/',credential=credential)
        if code!=401:raise ValueError('administrator authentication not enforced')
    code,body=request(8090,'/',credential='operator:'+password)
    if code!=200 or b'AIONET / Discovery' not in body:raise ValueError('administrator interface not ready')
    for route,marker in (('/status','AIONET / Обзор'.encode()),('/admin.css',b'--blue')):
        code,body=request(8090,route,credential='operator:'+password)
        if code!=200 or marker not in body:raise ValueError('administrator dashboard asset not ready')
    for path,marker in (('/',b'AIONET'),('/search?q=aionet',b'AIONET'),('/assets/search.css',b'--bg')):
        code,body=request(8080,path)
        if code!=200 or marker not in body:raise ValueError('search preview not ready')


def start():
    bootstrap.stopped()
    for n in ('search','worker','crawl','fetch'):
        p=pathlib.Path('/etc/oly')/(n+'.json')
        cfg=json.loads(bootstrap.read(p))
        if n=='search' and (cfg.get('search_mode','private')!='private' or cfg.get('listen')!='127.0.0.1:8080'):
            raise ValueError('private search profile required')
        if n in ('search','worker') and cfg.get('index_endpoint')!='http://127.0.0.1:9308':
            raise ValueError('fixed private engine required')
    index_guard()
    started=[]
    try:
        for name in CORE:
            started.append(name)
            unit('start',name)
            if unit('is-active',name).strip()!='active':raise ValueError('core service inactive')
        deadline=time.monotonic()+30
        while time.monotonic()<deadline:
            try:
                code,_=request(8080,'/readyz')
                if code==204:
                    preview_guard()
                    if any(unit('is-active',name).strip()!='active' for name in CORE):
                        raise ValueError('core service stopped during readiness checks')
                    return {'core_started':list(CORE),'search_ready':True,'admin_ready':True,'search_preview_ready':True,'production_ready':False}
            except (OSError,http.client.HTTPException,ValueError):pass
            time.sleep(1)
        raise ValueError('search readiness failed')
    except BaseException as cause:
        # Keep nftables rules and stop the socket before the activated agent.
        failed=rollback_core(started,unit)
        if failed:
            print('Core cleanup failed for: '+', '.join(failed),file=sys.stderr)
            raise ValueError('core cleanup incomplete; inspect service states') from cause
        raise
def main():
    os.umask(0o077)
    a=argparse.ArgumentParser(description=__doc__)
    a.add_argument('mode',choices=('plan','start'))
    args=a.parse_args()
    if os.geteuid()!=0:raise ValueError('root required')
    p=bootstrap.payload()
    if args.mode=='plan':
        print(json.dumps({'start_order':CORE,'optional_services_started':False}));return
    if os.environ.get('AIONET_CORE_START')!='REVIEWED_PRIVATE_DB_INDEX_FIREWALL_AND_CONFIG':
        raise ValueError('explicit private activation confirmation required')
    fd=os.open(p.parent.parent/'.install.lock',os.O_CREAT|os.O_RDWR|os.O_NOFOLLOW,0o600)
    try:
        bootstrap.fcntl.flock(fd,bootstrap.fcntl.LOCK_EX|bootstrap.fcntl.LOCK_NB)
        if bootstrap.payload()!=p:raise ValueError('active release changed')
        print(json.dumps(start()))
    finally:os.close(fd)
if __name__=='__main__':
    try:main()
    except (ValueError,OSError,TypeError,KeyError,subprocess.SubprocessError,http.client.HTTPException):
        print('Private core activation refused or failed; inspect all service states.',file=sys.stderr);sys.exit(1)
