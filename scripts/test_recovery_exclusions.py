import hashlib
import json
import unittest
import recovery_exclusions as recovery

class RecoveryTest(unittest.TestCase):
    def fixture(self):
        return {'schema':1,'observed_at':'2026-12-08T00:00:00Z',
                'approved':['https://example.org'],'excluded':[['https://example.org','https://example.org/blocked']]}
    def test_snapshot(self):
        data=self.fixture()
        self.assertEqual(recovery.validate(json.dumps(data).encode()),data)
        data['excluded'].append(data['excluded'][0])
        with self.assertRaises(ValueError):recovery.validate(json.dumps(data).encode())
        data=self.fixture();data['excluded'][0][1]='https://other.org/blocked'
        with self.assertRaises(ValueError):recovery.validate(json.dumps(data).encode())
        with self.assertRaises(ValueError):recovery.validate(b'null')
        with self.assertRaises(ValueError):recovery.validate(b'{"schema":1,"schema":1}')
    def test_deny_only_sql(self):
        m=self.fixture()
        m['excluded'][0][1]="https://example.org/'abc"
        sql='\n'.join(recovery.replay_sql(m))
        self.assertNotIn(m['excluded'][0][1],sql)
        self.assertIn('allowed=false',sql)
        self.assertIn('published_revision_id=NULL',sql)
        self.assertIn('ON CONFLICT(origin_id,url_hash) DO NOTHING',sql)
        self.assertNotIn('SET allowed=true',sql)
