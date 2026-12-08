import datetime as dt
import unittest

from recovery_freshness import require_current


class TestFreshness(unittest.TestCase):
    now = dt.datetime(2026, 12, 8, 12, tzinfo=dt.timezone.utc)

    def test_boundary(self):
        self.assertEqual(require_current('2026-12-08T11:45:00Z', self.now), 900)
        self.assertEqual(require_current('2026-12-08T15:00:00+03:00', self.now), 0)
        self.assertEqual(require_current('2026-12-08T12:00:05Z', self.now), -5)

    def test_refused(self):
        for timestamp in ('2026-12-08T11:44:59Z', '2026-12-08T12:00:06Z',
                          '2026-12-08T12:00:00', 'not a timestamp', None):
            with self.subTest(timestamp=timestamp), self.assertRaises(ValueError):
                require_current(timestamp, self.now)


if __name__ == '__main__':
    unittest.main()
