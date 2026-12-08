import unittest
import datetime as dt
import ops_model
import ops_limits


class OpsTest(unittest.TestCase):
    def test_forecast(self):
        result=ops_model.forecast(4000,100000,8000000000,40000000000,500000)
        self.assertEqual(result['bytes_per_document'],80000)
        self.assertEqual(result['projected_bytes'],40000000000)
        self.assertEqual(result['disk_document_ceiling'],500000)
        self.assertEqual(result['monthly_rub_per_1000_published'],40)
        self.assertFalse(result['production_approved'])
        self.assertIsNone(ops_model.forecast(4000,0,0,40000000000,500000)['projected_bytes'])
        with self.assertRaises(ValueError):
            ops_model.forecast(4000,-1,800,1000,1)

    def test_cap(self):
        now=dt.datetime(2026,12,8,tzinfo=dt.timezone.utc)
        cap=ops_limits.make_cap(0,4,30,now)
        self.assertEqual(cap['expires_at'],'2026-12-08T00:30:00+00:00')
        for limit,maximum,minutes in [(5,4,1),(-1,4,1),(1,9,1),(1,4,61),(1,4,0),(True,4,1)]:
            with self.assertRaises(ValueError):
                ops_limits.make_cap(limit,maximum,minutes,now)


if __name__=='__main__':
    unittest.main()
