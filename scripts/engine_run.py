#!/usr/bin/env python3
"""Run explicit local research backends on one immutable experimental snapshot."""
import argparse
import base64
import http.client
import json
import math
import os
import pathlib
import secrets
import stat
import subprocess
import tempfile
import time
import engine_lab as lab


class Manticore:
    def __init__(self, port):
        self.port = port
        self.user = os.environ.get('OLY_LAB_USER', '')
        self.password = os.environ.get('OLY_LAB_PASSWORD', '')
        if not 1 <= port <= 65535 or not self.user or not self.password:
            raise ValueError('explicit isolated engine credentials required')
        self.table = 'oly_lab_' + secrets.token_hex(8)

    def post(self, path, body, kind='application/json'):
        conn = http.client.HTTPConnection('127.0.0.1', self.port, timeout=15)
        credential = base64.b64encode((self.user+':'+self.password).encode()).decode()
        try:
            conn.request('POST',path,body,{'Authorization':'Basic '+credential,'Content-Type':kind})
            response=conn.getresponse()
            raw=response.read((4<<20)+1)
            if response.status!=200 or len(raw)>4<<20:
                raise ValueError('engine HTTP error')
            return json.loads(raw)
        finally:
            conn.close()

    def sql(self, stmt):
        value=self.post('/sql?mode=raw',stmt.encode(),'text/plain')
        if not isinstance(value,list) or len(value)!=1 or value[0].get('error') or value[0].get('warning'):
            raise ValueError('lab SQL rejected')

    def run(self, docs, qs):
        started=time.perf_counter()
        self.sql("CREATE TABLE "+self.table+" (body text indexed) min_word_len='1' index_field_lengths='1' rt_mem_limit='32M'")
        try:
            for i,body in sorted(docs.items()):
                ack=self.post('/replace',json.dumps({'table':self.table,'id':i,'doc':{'body':body}}).encode())
                if ack.get('error') or ack.get('warning') or ack.get('table')!=self.table or ack.get('id')!=i or ack.get('result') not in ('created','updated'):
                    raise ValueError('unverified lab insertion')
            build=time.perf_counter()-started
            results={}
            elapsed=[]
            for i,q in sorted(qs.items()):
                start=time.perf_counter()
                value=self.post('/search',json.dumps({'table':self.table,'limit':100,'_source':False,
                    'query':{'match':{'body':{'query':' '.join(q['tokens']),'operator':'or'}}},
                    'options':{'ranker':'bm25','max_query_time':500,'max_matches':10000}}).encode())
                if value.get('error') or value.get('warning') or value.get('timed_out') or not isinstance(value.get('hits',{}).get('hits'),list):
                    raise ValueError('incomplete retrieval')
                results[str(i)]=lab.validate_hits([x['_id'] for x in value['hits']['hits']],docs,q)
                elapsed.append(time.perf_counter()-start)
            return results,build,elapsed
        finally:
            self.sql('DROP TABLE '+self.table)


def tantivy_run(docs,qs,work):
    import tantivy
    started=time.perf_counter()
    builder=tantivy.SchemaBuilder()
    builder.add_text_field('rid',stored=True,tokenizer_name='raw')
    builder.add_text_field('body',stored=False,index_option='freq')
    schema=builder.build()
    work.mkdir(mode=0o700)
    index=tantivy.Index(schema,path=str(work))
    writer=index.writer(heap_size=32_000_000,num_threads=1)
    for i,body in sorted(docs.items()):
        document=tantivy.Document()
        document.add_text('rid',str(i))
        document.add_text('body',body)
        writer.add_document(document)
    writer.commit()
    writer.wait_merging_threads()
    index.reload()
    build=time.perf_counter()-started
    results={}
    elapsed=[]
    for i,q in sorted(qs.items()):
        start=time.perf_counter()
        searcher=index.searcher()
        query=tantivy.Query.boolean_query([(tantivy.Occur.Should,tantivy.Query.term_query(schema,'body',token,index_option='freq')) for token in q['tokens']])
        found=searcher.search(query,limit=100).hits
        ids=[int(searcher.doc(address).get_first('rid')) for score,address in found]
        results[str(i)]=lab.validate_hits(ids,docs,q)
        elapsed.append(time.perf_counter()-start)
    return results,build,elapsed


def pisa_run(docs,qs,digest,work,binaries,encoding,algorithm):
    binaries=pathlib.Path(binaries)
    if not binaries.is_absolute() or binaries.resolve(strict=True)!=binaries or not binaries.is_dir():
        raise ValueError('canonical local binary directory required')
    lab.export(docs,qs,digest,work)
    def command(name,args,stdin=None,capture=False):
        exe=binaries/name
        if not exe.is_file() or not os.access(exe,os.X_OK):
            raise ValueError('PISA binary unavailable')
        # Bound output via regular temporary file; user must additionally
        # apply the documented process/cgroup disk and memory quotas.
        with tempfile.TemporaryFile(dir=work) as out:
            subprocess.run([str(exe),*args],stdin=stdin if stdin is not None else subprocess.DEVNULL,
                stdout=out if capture else subprocess.DEVNULL,stderr=subprocess.DEVNULL,cwd=work,
                env={'PATH':'/usr/bin:/bin','LANG':'C','OMP_NUM_THREADS':'1'},timeout=180,check=True)
            if not capture:
                return b''
            out.seek(0)
            result=out.read((128<<10)+1)
            if len(result)>128<<10:
                raise ValueError('result limit')
            return result
    started=time.perf_counter()
    with (work/'pisa.jsonl').open('rb') as inp:
        command('parse_collection',['-f','jsonl','--tokenizer','whitespace','-j','1','-b','1000','-o','forward'],inp)
    command('invert',['-i','forward','-o','inverted','-j','1','--batch-size','1000'])
    command('compress_inverted_index',['-t',encoding,'-c','inverted','-o','compressed','--check'])
    command('create_wand_data',['-c','inverted','-o','wand','-s','bm25','-b','128'])
    build=time.perf_counter()-started
    results={}
    elapsed=[]
    for i,q in sorted(qs.items()):
        (work/'one.query').write_text(f"{i}:{' '.join(q['tokens'])}\n",encoding='ascii')
        start=time.perf_counter()
        raw=command('evaluate_queries',['-e',encoding,'-i','compressed','-w','wand','--tokenizer','whitespace','-q','one.query','--terms','forward.termlex','--documents','forward.doclex','-k','100','-a',algorithm,'-s','bm25','-j','1'],capture=True)
        results[str(i)]=lab.trec_rows(raw,i,docs,q)
        elapsed.append(time.perf_counter()-start)
    return results,build,elapsed


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--engine',required=True,choices=['manticore','tantivy','pisa-wand','pisa-block-max-wand'])
    p.add_argument('--corpus',required=True)
    p.add_argument('--queries',required=True)
    p.add_argument('--work',required=True,type=pathlib.Path)
    p.add_argument('--output',required=True,type=pathlib.Path)
    p.add_argument('--port',type=int,default=19308)
    p.add_argument('--pisa-bin')
    p.add_argument('--encoding',choices=['opt','ef','block_interpolative'],default='opt')
    a=p.parse_args()
    if os.environ.get('AIONET_ENGINE_LAB')!='ISOLATED_REVIEWED_CORPUS_AND_ENGINE' or os.geteuid()==0:
        raise ValueError('explicit isolated unprivileged lab required')
    os.umask(0o077)
    if not a.work.is_absolute() or a.work.exists() or a.work.is_symlink() or a.output.exists() or a.output.is_symlink():
        raise ValueError('new work/output paths required')
    if a.work.parent.resolve(strict=True)!=a.work.parent or a.work.parent.stat().st_mode&0o077:
        raise ValueError('private work parent required')
    if a.output.parent.resolve(strict=True)!=a.output.parent or a.output.parent.stat().st_mode&0o077:
        raise ValueError('private output parent required')
    docs,qs,digest=lab.prepare(a.corpus,a.queries)
    if a.engine=='manticore':
        if a.port==9308:
            raise ValueError('production default port refused')
        a.work.mkdir(mode=0o700)
        results,build,times=Manticore(a.port).run(docs,qs)
    elif a.engine=='tantivy':
        results,build,times=tantivy_run(docs,qs,a.work)
    else:
        if not a.pisa_bin:
            raise ValueError('explicit local PISA binaries required')
        results,build,times=pisa_run(docs,qs,digest,a.work,a.pisa_bin,a.encoding,'wand' if a.engine=='pisa-wand' else 'block_max_wand')
    run={'profile':lab.PROFILE,'digest':digest,'engine':a.engine,'results':results}
    score=lab.evaluate(docs,qs,digest,run)
    with a.output.open('x',encoding='utf-8') as out:
        json.dump(run,out)
    ordered=sorted(times)
    print(json.dumps({'quality':score,'digest':digest,'build_seconds':build,
        'query_wall_p95_ms':ordered[math.ceil(.95*len(ordered))-1]*1000,
        'query_wall_includes_client_or_process_start':True,'production_approved':False}))


if __name__=='__main__':
    try:
        main()
    except (ValueError,OSError,TypeError,KeyError,ImportError,RuntimeError,subprocess.SubprocessError,http.client.HTTPException):
        raise SystemExit('Engine experiment failed; inspect isolated engine and private work directory.')
