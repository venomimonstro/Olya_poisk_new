import copy
import hashlib
import pathlib
import tempfile
import unittest

import scale_acceptance as a

H = 'a' * 64


def phase(seconds):
    return dict(duration_seconds=seconds, qps=20, target=seconds*20, success=seconds*20,
                failed=0, dropped=0, p50_ms=40, p95_ms=100, p99_ms=200,
                attempted_p95_ms=100, attempted_latency_overflow=0)


def stage(n):
    return dict(documents=n, corpus_sha256=H, configuration_sha256=H, corpus_kind='lawful_real',
                artifacts=dict.fromkeys(a.ARTIFACTS, H),
                persistent_bytes=dict.fromkeys(a.COMPONENTS, n*1000),
                peak_disk_bytes=n*5000+10**9, peak_ram_bytes=2*10**9,
                checks=dict.fromkeys(a.CHECKS, True), quality=dict(judged_queries=1500,
                ndcg_lower_ratio_bp=9900, recall_lower_ratio_bp=9900), indexing_seconds=86400,
                new_useful_documents=n, denominator_consistent=True, servable_documents=n,
                api_load=phase(7200), ssr_load=phase(7200), ssr_soak=phase(86400), p0_p1=0)


def fixture():
    return dict(schema=1, profile=dict(configuration_sha256=H, disk_bytes=150*10**9,
                ram_bytes=8*10**9, budget_rub=5000, monthly_rub=dict(compute=3500, storage=0,
                network=0, backup=500, services=0)), stages=[stage(100000), stage(500000)])


class TestScale(unittest.TestCase):
    def evaluate(self, m):
        return a.evaluate(m, lambda *_: True)

    def test_candidate_and_economics(self):
        r = self.evaluate(fixture())
        self.assertEqual(r['highest_candidate_documents'], 500000)
        self.assertEqual(r['disk_only_scenario_documents'], 22300000)
        self.assertEqual(r['stages'][1]['monthly_rub_per_million_maintained'], 8000)
        self.assertFalse(r['production_approved'])

    def test_no_measurements(self):
        m = fixture(); m['stages'] = []
        r = self.evaluate(m)
        self.assertIsNone(r['highest_candidate_documents'])
        self.assertIsNone(r['disk_only_scenario_documents'])

    def test_fail_closed_ladder(self):
        for key, value in [('corpus_kind', 'synthetic'), ('peak_disk_bytes', 120*10**9),
                           ('peak_ram_bytes', 7*10**9), ('p0_p1', 1), ('servable_documents', 1)]:
            with self.subTest(key=key):
                m = fixture(); m['stages'][0][key] = value
                r = self.evaluate(m)
                self.assertIsNone(r['highest_candidate_documents'])
                self.assertIn('prior_stage', r['stages'][1]['failed'])

    def test_quality_and_load(self):
        m = fixture(); m['stages'][1]['quality']['recall_lower_ratio_bp'] = 9899
        m['stages'][1]['api_load']['attempted_p95_ms'] = 301
        r = self.evaluate(m)
        self.assertEqual(r['highest_candidate_documents'], 100000)
        self.assertIn('quality', r['stages'][1]['failed'])
        self.assertIn('api_load', r['stages'][1]['failed'])

    def test_invalid_evidence(self):
        for mutate in [lambda m: m['stages'].reverse(),
                       lambda m: m['stages'][0]['api_load'].update(target=1),
                       lambda m: m['stages'][0].update(configuration_sha256='b'*64),
                       lambda m: m['profile']['monthly_rub'].update(backup=0),
                       lambda m: m['stages'][0]['checks'].update(policy=1)]:
            m = fixture(); mutate(m)
            with self.assertRaises(ValueError): self.evaluate(m)
        with self.assertRaises(ValueError): a.evaluate(fixture(), lambda *_: False)

    def test_artifact_hash(self):
        with tempfile.TemporaryDirectory() as d:
            p = pathlib.Path(d)/'100000-baseline.json'; p.write_bytes(b'{}')
            verify = a.artifact_verifier(d)
            self.assertTrue(verify(100000, 'baseline', hashlib.sha256(b'{}').hexdigest()))
            self.assertFalse(verify(100000, 'baseline', H))
            self.assertFalse(verify(100000, 'quality', H))

    def test_budget_and_zero_new(self):
        m = fixture(); m['profile']['budget_rub'] = 3000; m['stages'][0]['new_useful_documents'] = 0
        r = self.evaluate(m)
        self.assertIn('budget', r['stages'][0]['failed'])
        self.assertIsNone(r['stages'][0]['prorated_rub_per_million_new'])


if __name__ == '__main__': unittest.main()
