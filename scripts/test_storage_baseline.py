import os
import pathlib
import tempfile
import unittest

from storage_baseline import measure


class StorageBaselineTests(unittest.TestCase):
    def test_hardlinks_and_sparse(self):
        with tempfile.TemporaryDirectory() as raw:
            root = pathlib.Path(raw).resolve()
            a, b = root / 'a', root / 'b'
            a.mkdir(); b.mkdir()
            f = a / 'content'
            with f.open('wb') as stream:
                stream.truncate(1024 * 1024)
            os.link(f, b / 'alias')
            r = measure({'db': a, 'index': b}, 2)
            self.assertEqual(r['allocated_bytes'], sum(p.stat().st_blocks * 512 for p in (a, b, f)))
            self.assertEqual(sum(c['unique_files'] for c in r['components']), 1)
            self.assertEqual(r['allocated_bytes_per_supplied_document'], r['allocated_bytes'] / 2)

    def test_reject_overlap_and_bounds(self):
        with tempfile.TemporaryDirectory() as raw:
            root = pathlib.Path(raw).resolve()
            child = root / 'child'; child.mkdir()
            for roots, docs, cap in [({'a': root, 'b': child}, 1, 100), ({'a': root}, 0, 100), ({'a': root}, 1, 1), ({'a': '/'}, 1, 100)]:
                with self.subTest(roots=roots, docs=docs, cap=cap):
                    with self.assertRaises(ValueError):
                        measure(roots, docs, cap)

    def test_reject_symlink_and_fifo(self):
        with tempfile.TemporaryDirectory() as raw:
            root = pathlib.Path(raw).resolve()
            path = root / 'bad'; path.symlink_to('/etc/passwd')
            with self.assertRaises(ValueError):
                measure({'db': root}, 1)
            path.unlink(); os.mkfifo(path)
            with self.assertRaises(ValueError):
                measure({'db': root}, 1)
