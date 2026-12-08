#!/usr/bin/env python3
"""Offline exact-token ranked-OR engine experiments; not a serving adapter."""
import argparse
import hashlib
import json
import math
import pathlib
import re
import sys
import unicodedata

PROFILE = 'aionet-exact-or-v1'
MAX_ID = 2**63 - 1
CAP = 64 << 20


def rows(path, limit, byte_limit):
    total = 0
    with open(path, 'rb') as f:
        for i in range(limit + 1):
            line = f.readline((1 << 20) + 1)
            if not line:
                return
            total += len(line)
            if i >= limit or total > byte_limit or len(line) > 1 << 20:
                raise ValueError('input limit')
            row = json.loads(line)
            if not isinstance(row, dict):
                raise ValueError('object required')
            yield row


def valid_id(v):
    return type(v) is int and 1 <= v <= MAX_ID


class Analyzer:
    def __init__(self):
        self.words = {}

    def tokens(self, text):
        if not isinstance(text, str) or len(text.encode('utf-8')) > 136 << 10:
            raise ValueError('text limit')
        clean = ''.join(c if unicodedata.category(c)[0] in ('L', 'N') else ' ' for c in text.lower())
        out = []
        for word in clean.split():
            if len(word) > 64:
                continue
            token = 't' + hashlib.sha256(word.encode()).hexdigest()[:32]
            if self.words.setdefault(token, word) != word or len(self.words) > 500000:
                raise ValueError('token collision or dictionary limit')
            out.append(token)
        return out


def prepare(corpus, queries):
    analyzer = Analyzer()
    docs, qs = {}, {}
    size = 0
    for row in rows(corpus, 10000, CAP):
        if set(row) != {'id', 'title', 'body'} or not valid_id(row['id']) or row['id'] in docs:
            raise ValueError('invalid document')
        tokens = analyzer.tokens(row['title']) + analyzer.tokens(row['body'])
        size += len(tokens) * 34
        if not tokens or size > CAP or len(tokens) > 15000:
            raise ValueError('document token budget')
        docs[row['id']] = ' '.join(tokens)
    for row in rows(queries, 300, 4 << 20):
        if set(row) != {'id', 'query', 'grades'} or not valid_id(row['id']) or row['id'] in qs:
            raise ValueError('invalid query')
        tokens = analyzer.tokens(row['query'])
        if not 1 <= len(tokens) <= 24 or len(set(tokens)) != len(tokens):
            raise ValueError('query must contain 1-24 distinct tokens')
        if not isinstance(row['grades'], dict) or not row['grades']:
            raise ValueError('judgments required')
        grades = {}
        for key, grade in row['grades'].items():
            if not re.fullmatch(r'[1-9][0-9]{0,18}', key) or int(key) not in docs or type(grade) is not int or not 0 <= grade <= 3:
                raise ValueError('invalid judgment')
            grades[int(key)] = grade
        if not any(grades.values()):
            raise ValueError('positive judgment required')
        qs[row['id']] = {'tokens': tokens, 'grades': grades}
    if not docs or not qs:
        raise ValueError('empty corpus or queries')
    h = hashlib.sha256()
    for value in (PROFILE, docs, qs):
        h.update(json.dumps(value, sort_keys=True, separators=(',', ':')).encode())
        h.update(b'\n')
    return docs, qs, h.hexdigest()


def export(docs, qs, digest, dest):
    dest = pathlib.Path(dest)
    dest.mkdir(mode=0o700, exist_ok=False)
    with (dest / 'pisa.jsonl').open('x', encoding='utf-8') as f:
        for i, content in sorted(docs.items()):
            f.write(json.dumps({'title': str(i), 'content': content}) + '\n')
    with (dest / 'queries.txt').open('x', encoding='utf-8') as f:
        for i, q in sorted(qs.items()):
            f.write(f"{i}:{' '.join(q['tokens'])}\n")
    (dest / 'manifest.json').write_text(json.dumps({'profile': PROFILE, 'digest': digest, 'docs': len(docs), 'queries': len(qs)}))


def validate_hits(ids, docs, q):
    if not isinstance(ids, list) or len(ids)>100 or any(not valid_id(i) or i not in docs for i in ids) or len(set(ids)) != len(ids):
        raise ValueError('invalid or out-of-snapshot results')
    for i in ids:
        if not set(q['tokens']).intersection(docs[i].split()):
            raise ValueError('nonmatching result')
    return ids


def quality(ids, grades):
    def gain(values):
        return sum((2**v - 1) / math.log2(i + 2) for i, v in enumerate(values[:10]))
    return {'ndcg10': gain([grades.get(i, 0) for i in ids]) / gain(sorted(grades.values(), reverse=True)),
            'pooled_recall100': sum(grades.get(i, 0)>0 for i in ids)/sum(v>0 for v in grades.values()),
            'judged_fraction': sum(i in grades for i in ids)/max(1, len(ids))}


def evaluate(docs, qs, digest, run):
    if set(run) != {'profile','digest','engine','results'} or run['profile'] != PROFILE or run['digest'] != digest:
        raise ValueError('snapshot or profile mismatch')
    if run['engine'] not in ('manticore','tantivy','pisa-wand','pisa-block-max-wand'):
        raise ValueError('unknown engine')
    if not isinstance(run['results'],dict) or set(run['results']) != {str(i) for i in qs}:
        raise ValueError('incomplete query coverage')
    scores = [quality(validate_hits(run['results'][str(i)],docs,q),q['grades']) for i,q in qs.items()]
    return {'engine':run['engine'],'queries':len(scores),**{k:sum(s[k] for s in scores)/len(scores) for k in scores[0]}}


def read_run(path):
    with open(path,'rb') as f:
        raw=f.read((2<<20)+1)
    if len(raw)>2<<20:
        raise ValueError('run limit')
    return json.loads(raw)


def trec_rows(raw,qid,docs,q):
    if len(raw)>128<<10:
        raise ValueError('TREC limit')
    ids=[]
    prev=None
    for line in raw.decode('ascii').splitlines():
        a=line.split()
        if len(a)!=6 or a[0]!=str(qid) or a[1]!='Q0' or not re.fullmatch(r'[1-9][0-9]{0,18}',a[2]) or not math.isfinite(float(a[4])):
            raise ValueError('invalid TREC row')
        rank=int(a[3])
        if prev is None and rank not in (0,1) or prev is not None and rank!=prev+1:
            raise ValueError('noncontiguous rank')
        prev=rank
        ids.append(int(a[2]))
    return validate_hits(ids,docs,q)


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('mode',choices=['export','compare'])
    p.add_argument('--corpus',required=True)
    p.add_argument('--queries',required=True)
    p.add_argument('--output')
    p.add_argument('--run',action='append',default=[])
    a=p.parse_args()
    docs,qs,digest=prepare(a.corpus,a.queries)
    if a.mode=='export':
        if not a.output or a.run:
            raise ValueError('new output directory required')
        export(docs,qs,digest,a.output)
        print(digest)
        return
    if a.output or not 2<=len(a.run)<=4:
        raise ValueError('2-4 runs required')
    scores=[evaluate(docs,qs,digest,read_run(path)) for path in a.run]
    if len({s['engine'] for s in scores})!=len(scores) or not any(s['engine']=='manticore' for s in scores):
        raise ValueError('unique engines and Manticore baseline required')
    print(json.dumps({'profile':PROFILE,'digest':digest,'scores':scores,'production_approved':False},indent=2))


if __name__=='__main__':
    try:
        main()
    except (ValueError,OSError,TypeError,KeyError):
        raise SystemExit('Engine lab rejected input; inspect private artifacts.')
