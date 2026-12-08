#!/usr/bin/env python3
"""Validate a quiescent AIONET baseline denominator against completed audits."""
import argparse
import json
import pathlib

MAX_BYTES = 4 * 1024 * 1024
MAX_PAGES = 2000001
MAX_PAGE_BYTES = 16384


def integer(value, low=0, high=2**63-1):
    if type(value) is not int or not low <= value <= high:
        raise ValueError('invalid integer')
    return value


def decode(raw):
    def unique(pairs):
        result = {}
        for key, value in pairs:
            if key in result:
                raise ValueError('duplicate JSON key')
            result[key] = value
        return result
    return json.loads(raw, object_pairs_hook=unique)


def read_json(path):
    with pathlib.Path(path).open('rb') as f:
        raw = f.read(MAX_BYTES+1)
    if len(raw) > MAX_BYTES:
        raise ValueError('oversized evidence')
    return decode(raw)


def read_pages(path):
    """Stream trusted local compact JSONL without retaining an array in memory."""
    with pathlib.Path(path).open('rb') as f:
        for _ in range(MAX_PAGES):
            raw = f.readline(MAX_PAGE_BYTES+1)
            if not raw:
                return
            if len(raw) > MAX_PAGE_BYTES:
                raise ValueError('oversized audit page')
            yield decode(raw)
        if f.read(1):
            raise ValueError('audit page count exceeds bound')


def combine(db, pages, storage):
    if integer(db.get('schema')) != 1 or integer(storage.get('schema')) != 1:
        raise ValueError('unknown evidence schema')
    expected = integer(db['eligible_published'])
    if isinstance(pages, (dict, str, bytes)):
        raise ValueError('invalid reconciliation page sequence')
    totals = dict(checked=0, published_checked=0, published_matched=0,
                  obsolete_checked=0, missing=0, mismatched=0, obsolete_present=0)
    cursor, count, terminal = 0, 0, False
    for page in pages:
        count += 1
        if count > MAX_PAGES or terminal:
            raise ValueError('page count exceeded or data after terminal page')
        if page.get('apply') is not False or page.get('complete_page') is not True or page.get('publication_changed') is not False:
            raise ValueError('not a completed read-only audit')
        if integer(page['after']) != cursor:
            raise ValueError('cursor discontinuity')
        r = page['result']
        n = integer(r['checked'], 0, 50)
        last = integer(r['last_revision'])
        if n == 0:
            if last != cursor:
                raise ValueError('invalid terminal page')
            terminal = True
        elif last <= cursor:
            raise ValueError('nonadvancing cursor')
        for key in totals:
            totals[key] += integer(r[key], 0, n)
        if (r['published_checked']+r['obsolete_checked'] != n or
                r['published_matched']+r['missing']+r['mismatched'] != r['published_checked'] or
                r['obsolete_present'] > r['obsolete_checked'] or
                any(integer(r[k], 0, n) != 0 for k in ('repaired', 'removed', 'changed'))):
            raise ValueError('inconsistent audit page')
        cursor = last
    if not terminal:
        raise ValueError('missing terminal page')
    if storage.get('complete_selected_paths') is not True:
        raise ValueError('incomplete storage scan')
    supplied = integer(storage['supplied_useful_documents'], 1, 20000000)
    size = integer(storage['allocated_bytes'], 1)
    matched = totals['published_matched']
    consistent = (expected == totals['published_checked'] == matched == supplied
                  and totals['obsolete_present'] == 0)
    return dict(schema=1, eligible_published=expected, reconciliation=totals,
                audit_pages=count, allocated_selected_bytes=size, supplied_documents=supplied,
                denominator_consistent=consistent,
                selected_bytes_per_document=size/matched if consistent and matched else None,
                production_verified=False,
                caveat='Operator-asserted quiescent evidence; counts are not proof of retrieval or arbitrary orphan absence. Selected storage paths only.')


def main():
    p = argparse.ArgumentParser(description=__doc__)
    for name in ('db', 'storage'):
        p.add_argument('--'+name, required=True)
    group = p.add_mutually_exclusive_group(required=True)
    group.add_argument('--pages', help='legacy bounded JSON array')
    group.add_argument('--pages-jsonl', help='streaming compact audit pages')
    p.add_argument('--confirm', required=True, choices=['SAME_QUIESCENT_STAGING_SNAPSHOT'])
    a = p.parse_args()
    try:
        pages = read_json(a.pages) if a.pages else read_pages(a.pages_jsonl)
        if a.pages and not isinstance(pages, list):
            raise ValueError('expected array')
        result = combine(read_json(a.db), pages, read_json(a.storage))
    except (OSError, ValueError, TypeError, KeyError, AttributeError, RecursionError):
        p.exit(1, 'Evidence refused; no verified denominator.\n')
    print(json.dumps(result, indent=2, allow_nan=False))
    return 0 if result['denominator_consistent'] else 1


if __name__ == '__main__':
    raise SystemExit(main())
