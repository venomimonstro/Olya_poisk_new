#!/usr/bin/env python3
"""Export and replay a current exclusion snapshot, independently of a DB backup.
Deny-only replay into an isolated restored database; never auto-approve sources.
"""
import argparse
import hashlib
import json
import os
import pathlib
import re
import subprocess
import sys
import tempfile

sys.path.insert(0,str(pathlib.Path(__file__).resolve().parent))
import backup
from recovery_freshness import require_current
MAX=64<<20
MAX_ORIGINS=100000
MAX_DOCS=500000
ORIGIN=re.compile(r'https?://[a-z0-9.-]{1,504}')
def literal(s):
    return "convert_from(decode('"+s.encode('utf-8').hex()+"','hex'),'UTF8')"
def validate(raw):
    if len(raw)>MAX:raise ValueError('snapshot too large')
    def unique(pairs):
        d={}
        for k,v in pairs:
            if k in d:raise ValueError('duplicate JSON key')
            d[k]=v
        return d
    m=json.loads(raw,object_pairs_hook=unique)
    if not isinstance(m,dict) or set(m)!={'schema','approved','excluded','observed_at'} or m['schema']!=1 or not isinstance(m['observed_at'],str):
        raise ValueError('invalid snapshot')
    if not isinstance(m['approved'],list) or not isinstance(m['excluded'],list) or len(m['approved'])>MAX_ORIGINS or len(m['excluded'])>MAX_DOCS:
        raise ValueError('snapshot bounds')
    approved=set()
    for o in m['approved']:
        if not isinstance(o,str) or not ORIGIN.fullmatch(o) or o in approved:raise ValueError('invalid approved origin')
        approved.add(o)
    seen=set()
    for item in m['excluded']:
        if not isinstance(item,list) or len(item)!=2:raise ValueError('invalid exclusion')
        o,u=item
        if not isinstance(o,str) or not ORIGIN.fullmatch(o) or not isinstance(u,str) or not u.startswith(o+'/') or not 8<=len(u.encode())<=4096 or any(ord(c)<32 or ord(c)==127 for c in u) or (o,u) in seen:raise ValueError('invalid exclusion')
        seen.add((o,u))
    return m
def export(parent):
    service,_=backup.profile()
    # One consistent statement snapshot, bounded by explicit count guard.
    query="""WITH a AS (SELECT origin FROM crawl.origins WHERE allowed AND index_approved ORDER BY origin LIMIT 100001),
    d AS (SELECT o.origin,doc.url FROM corpus.documents doc JOIN crawl.origins o ON o.id=doc.origin_id
    WHERE NOT doc.allowed OR doc.crawl_hidden ORDER BY o.origin,doc.url LIMIT 500001)
    SELECT CASE WHEN (SELECT count(*) FROM a)>100000 OR (SELECT count(*) FROM d)>500000 OR
    coalesce((SELECT sum(octet_length(origin)+octet_length(url)+32) FROM d),0)>33554432 OR
    coalesce((SELECT sum(octet_length(origin)+8) FROM a),0)>8388608 THEN NULL ELSE
    json_build_object('schema',1,'observed_at',statement_timestamp(),
    'approved',coalesce((SELECT json_agg(origin ORDER BY origin) FROM a),'[]'::json),
    'excluded',coalesce((SELECT json_agg(json_build_array(origin,url) ORDER BY origin,url) FROM d),'[]'::json)) END;"""
    path=pathlib.Path(tempfile.mkdtemp(prefix='aionet-exclusions-',dir=parent))
    try:
        target=path/'exclusions.json'
        with target.open('xb') as f:
            backup.stream(['psql','-XAt','--no-password','--dbname='+service,'-v','ON_ERROR_STOP=1','-c',query],f,MAX,timeout=120)
            os.fsync(f.fileno())
        raw=target.read_bytes();m=validate(raw)
        for d in (path,parent):
            fd=os.open(d,os.O_RDONLY|os.O_DIRECTORY)
            try:os.fsync(fd)
            finally:os.close(fd)
        return {'file':str(target),'sha256':hashlib.sha256(raw).hexdigest(),'approved':len(m['approved']),'excluded':len(m['excluded'])}
    except BaseException:
        import shutil
        shutil.rmtree(path);raise
def replay_sql(m):
    yield """DO $$ BEGIN IF left(current_database(),15)<>'aionet_restore_' THEN RAISE EXCEPTION 'isolated restore database required'; END IF; END $$;
    SET LOCAL lock_timeout='5s';
    SET LOCAL statement_timeout='5min';
    CREATE TEMP TABLE recovered_approved(origin text PRIMARY KEY) ON COMMIT DROP;
    CREATE TEMP TABLE recovered_excluded(origin text NOT NULL,url text NOT NULL) ON COMMIT DROP;"""
    for name,rows in [('recovered_approved',[(v,) for v in m['approved']]),('recovered_excluded',m['excluded'])]:
        for i in range(0,len(rows),500):
            yield 'INSERT INTO '+name+' VALUES '+','.join('('+','.join(literal(v) for v in row)+')' for row in rows[i:i+500])+';'
    yield """CREATE INDEX ON recovered_excluded(origin);
    ANALYZE recovered_excluded;
    ANALYZE recovered_approved;
    -- No permissions can be granted by recovery.
    UPDATE crawl.origins o SET allowed=false,index_approved=false
    WHERE (o.allowed OR o.index_approved) AND NOT EXISTS(SELECT 1 FROM recovered_approved a WHERE a.origin=o.origin);
    INSERT INTO crawl.origins(origin) SELECT DISTINCT origin FROM recovered_excluded ON CONFLICT(origin) DO NOTHING;
    INSERT INTO corpus.documents(origin_id,url,url_hash,allowed)
    SELECT o.id,e.url,sha256(convert_to(e.url,'UTF8')),false FROM recovered_excluded e JOIN crawl.origins o ON o.origin=e.origin
    ON CONFLICT(origin_id,url_hash) DO NOTHING;
    -- Fail closed if a hash collision or corrupt stored URL prevents exact matching.
    DO $$ BEGIN IF EXISTS(SELECT 1 FROM recovered_excluded e JOIN crawl.origins o ON o.origin=e.origin
      LEFT JOIN corpus.documents d ON d.origin_id=o.id AND d.url_hash=sha256(convert_to(e.url,'UTF8'))
      WHERE d.id IS NULL OR d.url<>e.url) THEN RAISE EXCEPTION 'exclusion collision'; END IF; END $$;
    UPDATE corpus.documents d SET allowed=false,published_revision_id=NULL,policy_version=policy_version+1
    FROM recovered_excluded e JOIN crawl.origins o ON o.origin=e.origin
    WHERE d.origin_id=o.id AND d.url_hash=sha256(convert_to(e.url,'UTF8')) AND d.url=e.url
    AND (d.allowed OR d.published_revision_id IS NOT NULL);
    -- Clock gap forces every read-side registry to reload before search.
    UPDATE corpus.publication_clock SET version=version+1 WHERE singleton;"""
def replay(path,expected,apply):
    if not backup.HEX.fullmatch(expected):raise ValueError('trusted snapshot hash required')
    with backup.private(path).open('rb') as f:raw=f.read(MAX+1)
    if hashlib.sha256(raw).hexdigest()!=expected:raise ValueError('snapshot digest mismatch')
    m=validate(raw)
    if apply:
        require_current(m['observed_at'])
        if os.environ.get('AIONET_EXCLUSION_REPLAY')!='REVIEWED_CURRENT_SNAPSHOT_ISOLATED_STOPPED_RESTORE':raise ValueError('explicit recovery confirmation required')
        service,db=backup.profile()
        if not db.startswith('aionet_restore_'):raise ValueError('isolated restored database required')
        # Spool privately, then apply the entire replay atomically.
        with tempfile.TemporaryFile() as sql:
            for line in replay_sql(m):sql.write(line.encode()+b'\n')
            sql.seek(0)
            require_current(m['observed_at'])
            subprocess.run(['psql','-X','--no-password','--single-transaction','-v','ON_ERROR_STOP=1','--dbname='+service,'--file=-'],
                stdin=sql,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,check=True,timeout=1800)
    return {'approved_snapshot_count':len(m['approved']),'excluded':len(m['excluded']),'applied':apply,'production_ready':False}
def main():
    os.umask(0o077)
    a=argparse.ArgumentParser(description=__doc__)
    a.add_argument('mode',choices=('export','check','replay'))
    a.add_argument('--parent')
    a.add_argument('--snapshot')
    a.add_argument('--sha256')
    args=a.parse_args()
    if args.mode=='export':
        if not args.parent or args.snapshot or args.sha256:raise ValueError('export requires private parent')
        result=export(backup.private(args.parent,True))
    else:
        if not args.snapshot or not args.sha256 or args.parent:raise ValueError('snapshot and trusted hash required')
        result=replay(args.snapshot,args.sha256,args.mode=='replay')
    print(json.dumps(result))
if __name__=='__main__':
    try:main()
    except (ValueError,OSError,TypeError,KeyError,subprocess.SubprocessError):
        print('Exclusion recovery refused or failed.',file=sys.stderr);sys.exit(1)
