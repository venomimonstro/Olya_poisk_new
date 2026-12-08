import pathlib
import tempfile
import unittest
from unittest.mock import patch

from resource_baseline import collect, delta, io_stats, number, pairs, pressure, snapshot


class ResourceBaselineTests(unittest.TestCase):
    def test_parsers(self):
        self.assertEqual(pairs('usage_usec 12\nuser_usec 9')['usage_usec'], 12)
        self.assertEqual(io_stats('8:0 rbytes=4 wbytes=5')['8:0']['wbytes'], 5)
        self.assertEqual(pressure('some avg10=1.00 avg60=2.00 avg300=3.00 total=4')['some']['total'], 4)
        for fn, raw in [(number, '-1'), (pairs, 'x 1\nx 2'), (io_stats, '8:0 rbytes=1\n8:0 rbytes=2'),
                        (pressure, 'some avg10=nan avg60=0 avg300=0 total=1')]:
            with self.subTest(raw=raw), self.assertRaises(ValueError):
                fn(raw)

    def test_snapshot_and_rates(self):
        with tempfile.TemporaryDirectory() as raw:
            p = pathlib.Path(raw)
            (p / 'cpu.stat').write_text('usage_usec 1000000\n')
            (p / 'memory.current').write_text('123\n')
            (p / 'memory.max').write_text('max\n')
            (p / 'io.stat').write_text('8:0 rbytes=100 wbytes=200\n')
            (p / 'memory.events').write_text('oom_kill 1\n')
            with patch('resource_baseline.time.monotonic_ns', return_value=1000000000):
                a = snapshot(p)
            self.assertEqual(a[2]['memory_limit'], 'max')
            self.assertIsNone(a[2]['cpu_pressure'])
            (p / 'cpu.stat').write_text('usage_usec 1500000\n')
            (p / 'io.stat').write_text('8:0 rbytes=300 wbytes=500\n')
            (p / 'memory.events').write_text('oom_kill 2\n')
            with patch('resource_baseline.time.monotonic_ns', return_value=2000000000):
                b = snapshot(p)
            rates = delta(a, b)
            self.assertEqual(rates['cpu_cores'], .5)
            self.assertEqual(rates['io_bytes_per_second'], {'rbytes': 200, 'wbytes': 300})
            self.assertEqual(rates['oom_kills'], 1)
            self.assertIsNone(delta(b, (b[0], 3000000000, a[2]))['cpu_cores'])
            self.assertIsNone(delta(a, ((0, 0), b[1], b[2]))['cpu_cores'])

    def test_scope_and_missing(self):
        with tempfile.TemporaryDirectory() as raw:
            root = pathlib.Path(raw).resolve()
            (root / 'cgroup.controllers').touch()
            child = root / 'service'; child.mkdir()
            (child / 'cpu.stat').write_text('x' * 65537)
            with patch('resource_baseline.time.sleep'):
                report = collect({'search': child}, 1, root)
            self.assertIsNone(report['components']['search']['metrics']['cpu'])
            for components in ({'a': root, 'b': child}, {'a': '/etc'}, {'BAD': child}):
                with self.subTest(components=components), self.assertRaises(ValueError):
                    collect(components, 1, root)


if __name__ == '__main__':
    unittest.main()
