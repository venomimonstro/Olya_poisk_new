import copy
import json
import pathlib
import tempfile
import unittest
from unittest.mock import patch
from baseline_report import combine, read_pages, read_json


def page(after, last, n, missing=0):
    return dict(after=after, apply=False, complete_page=True, publication_changed=False,
                result=dict(last_revision=last, checked=n, published_checked=n,
                            published_matched=n-missing, obsolete_checked=0, missing=missing,
                            mismatched=0, obsolete_present=0, repaired=0, removed=0, changed=0))


class BaselineTests(unittest.TestCase):
    def setUp(self):
        self.db = dict(schema=1, eligible_published=3)
        self.pages = [page(0, 9, 3), page(9, 9, 0)]
        self.storage = dict(schema=1, complete_selected_paths=True,
                            supplied_useful_documents=3, allocated_bytes=15000)

    def test_consistent(self):
        r = combine(self.db, self.pages, self.storage)
        self.assertTrue(r['denominator_consistent'])
        self.assertEqual(r['selected_bytes_per_document'], 5000)
        self.assertFalse(r['production_verified'])

    def test_mismatch(self):
        self.pages[0] = page(0, 9, 3, 1)
        r = combine(self.db, self.pages, self.storage)
        self.assertFalse(r['denominator_consistent'])
        self.assertIsNone(r['selected_bytes_per_document'])

    def test_invalid(self):
        for case in ('no_terminal', 'gap', 'apply', 'bad_count', 'incomplete', 'changed', 'after_terminal'):
            with self.subTest(case=case):
                pages = copy.deepcopy(self.pages)
                if case == 'no_terminal': pages.pop()
                if case == 'gap': pages[1]['after'] = 8
                if case == 'apply': pages[0]['apply'] = True
                if case == 'bad_count': pages[0]['result']['published_matched'] = 4
                if case == 'incomplete': pages[0]['complete_page'] = False
                if case == 'changed': pages[0]['result']['changed'] = 1
                if case == 'after_terminal': pages.append(page(9, 9, 0))
                with self.assertRaises(ValueError):
                    combine(self.db, pages, self.storage)

    def test_obsolete_present(self):
        self.pages[0]['result'].update(checked=4, obsolete_checked=1, obsolete_present=1)
        result = combine(self.db, self.pages, self.storage)
        self.assertFalse(result['denominator_consistent'])
        self.assertIsNone(result['selected_bytes_per_document'])
        self.pages[0]['result']['obsolete_present'] = 0
        self.assertTrue(combine(self.db, self.pages, self.storage)['denominator_consistent'])

    def test_streaming_equivalent(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp)/'pages.jsonl'
            path.write_text(''.join(json.dumps(p)+'\n' for p in self.pages))
            self.assertEqual(combine(self.db, read_pages(path), self.storage),
                             combine(self.db, self.pages, self.storage))
            with patch('baseline_report.MAX_PAGES', 1), self.assertRaises(ValueError):
                combine(self.db, read_pages(path), self.storage)
            path.write_text('x'*16385)
            with self.assertRaises(ValueError): list(read_pages(path))

    def test_duplicate_json_and_zero_bytes(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp)/'bad.json'
            path.write_text('{"schema":1,"schema":1}')
            with self.assertRaises(ValueError): read_json(path)
            with self.assertRaises(ValueError): list(read_pages(path))
        self.storage['allocated_bytes'] = 0
        with self.assertRaises(ValueError): combine(self.db, self.pages, self.storage)

    def test_large_generator(self):
        n = 10000
        db = dict(schema=1, eligible_published=n*50)
        storage = dict(schema=1, complete_selected_paths=True,
                       supplied_useful_documents=n*50, allocated_bytes=n*50*6000)
        def generate():
            for i in range(n):
                yield page(i*50, (i+1)*50, 50)
            yield page(n*50, n*50, 0)
        r = combine(db, generate(), storage)
        self.assertTrue(r['denominator_consistent'])
        self.assertEqual(r['audit_pages'], n+1)
        self.assertEqual(r['selected_bytes_per_document'], 6000)
