import json
import pathlib
import tempfile
import unittest

import lab_compare as lab


class TestCompare(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.c = pathlib.Path(tmp.name) / 'corpus'
        self.q = pathlib.Path(tmp.name) / 'queries'
        self.c.write_text('{"id":1,"title":"title","body":"body"}\n')
        self.q.write_text('{"query":"title","grades":{"1":3}}\n')

    def report(self, profile):
        return dict(profile=profile, documents=1, queries=1, success=2, failed=0,
                    judged_successful_first_pass=1, p50_ms=1, p95_ms=2, p99_ms=3,
                    ndcg_at_10=1, pooled_recall_at_100=1, ingest_seconds=.1)

    def test_same_corpus(self):
        r = lab.compare(self.c, self.q, 2, self.report)
        self.assertEqual([x['profile'] for x in r['profiles']], list(lab.PROFILES))
        self.assertFalse(r['meets_corpus_size_target'])
        self.assertFalse(r['production_approved'])

    def test_bad_inputs(self):
        for raw in ('{"query":"title","grades":{"2":3}}', '{"query":"title","grades":{"01":3}}', '{"query":"title","grades":{"1":true}}', '{"query":"a","query":"b","grades":{}}'):
            self.q.write_text(raw)
            with self.subTest(raw=raw), self.assertRaises(ValueError): lab.inventory(self.c, self.q)

    def test_duplicate_document(self):
        self.c.write_text(self.c.read_text()*2)
        with self.assertRaises(ValueError): lab.inventory(self.c, self.q)

    def test_bad_reports(self):
        for field, value in [('success', 1), ('judged_successful_first_pass', 0), ('p99_ms', 1), ('ndcg_at_10', float('nan')), ('profile', 'wrong')]:
            with self.subTest(field=field), self.assertRaises(ValueError):
                lab.compare(self.c, self.q, 2, lambda p: dict(self.report(p), **{field:value}))

    def test_changed_dataset(self):
        def run(p):
            self.c.write_text('{"id":1,"title":"changed","body":"body"}\n')
            return self.report(p)
        with self.assertRaises(ValueError): lab.compare(self.c, self.q, 2, run)

    def test_no_positive_judgments(self):
        self.q.write_text('{"query":"title","grades":{"1":0}}\n')
        with self.assertRaises(ValueError): lab.compare(self.c, self.q, 2, self.report)


if __name__ == '__main__': unittest.main()
