import datetime as dt
import hashlib
import json
import pathlib
import tempfile
import unittest

import release_review as r

NOW = dt.datetime(2026, 12, 8, 12, tzinfo=dt.timezone.utc)
COMMIT = 'a' * 40


class TestReview(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = pathlib.Path(tmp.name)
        self.artifact = self.root/'aionet-1.0.0.zip'
        self.artifact.write_bytes(b'fixture')
        self.artifact.chmod(0o600)
        self.digest = hashlib.sha256(b'fixture').hexdigest()
        self.manifest = self.root/'manifest.json'
        self.bundle = dict(schema=1, commit=COMMIT, evidence={}, month=dict(monthly_infra_rub=4000,
                           other_cash_cost_rub=500, one_time_rub=500, cash_available_rub=5000, revenue_rub=0))
        self.bundle['release_manifest_sha256'] = self.write(self.manifest, dict(schema=1, version='1.0.0',
                    artifact=self.artifact.name, size=7, sha256=self.digest))

    def write(self, path, obj):
        raw = json.dumps(obj).encode()
        path.write_bytes(raw)
        path.chmod(0o600)
        return hashlib.sha256(raw).hexdigest()

    def evidence(self, gate, **changes):
        digest = self.write(self.root/(gate+'.report'), {'synthetic': True})
        obj = dict(schema=1, gate=gate, commit=COMMIT, artifact_sha256=self.digest,
                   observed_at=NOW.isoformat(), passed=True, p0_p1=0, report_sha256=digest)
        obj.update(changes)
        self.bundle['evidence'][gate] = self.write(self.root/(gate+'.json'), obj)

    def review(self):
        return r.review(self.bundle, self.artifact, self.manifest, self.root, NOW)

    def test_missing_and_complete(self):
        self.assertFalse(self.review()['candidate_complete'])
        for gate in r.GATES: self.evidence(gate)
        result = self.review()
        self.assertTrue(result['candidate_complete'])
        self.assertFalse(result['production_approved'])

    def test_failed_and_stale(self):
        self.evidence('build', passed=False)
        self.evidence('security_faults', p0_p1=1)
        self.evidence('signature', observed_at='2026-10-01T00:00:00Z')
        result = self.review()['gates']
        self.assertEqual(result['build'], 'failed')
        self.assertEqual(result['security_faults'], 'failed')
        self.assertEqual(result['signature'], 'stale_or_future')

    def test_identity_and_tamper(self):
        self.evidence('build', commit='c'*40)
        with self.assertRaises(ValueError): self.review()
        self.evidence('build')
        (self.root/'build.report').write_bytes(b'wrong')
        with self.assertRaises(ValueError): self.review()

    def test_artifact_and_permissions(self):
        self.artifact.chmod(0o644)
        with self.assertRaises(ValueError): self.review()
        self.artifact.chmod(0o600)
        self.artifact.write_bytes(b'wrong')
        with self.assertRaises(ValueError): self.review()

    def test_budget(self):
        self.bundle['month']['monthly_infra_rub'] = 6000
        result = self.review()
        self.assertEqual(result['gates']['first_month'], 'failed_budget_or_cash')
        self.assertEqual(result['month_scenario']['cash_gap_without_revenue_rub'], 2000)

    def test_duplicate_and_symlink(self):
        with self.assertRaises(ValueError): r.decode(b'{"a":1,"a":2}')
        link = self.root/'alias'
        link.symlink_to(self.manifest)
        with self.assertRaises(OSError): r.read(link)


if __name__ == '__main__': unittest.main()
