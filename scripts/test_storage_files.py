import pathlib
import tempfile
import unittest
import storage_files


class InventoryTest(unittest.TestCase):
    def test_separate_and_symlink(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = pathlib.Path(tmp)
            index = root / 'index'
            wal = root / 'wal'
            index.mkdir()
            wal.mkdir()
            (index / 'chunk').write_bytes(b'abc')
            (wal / 'segment').write_bytes(b'12345')
            pg = {'complete_corpus_footprint': False, 'postgres_bytes': 100, 'counts': {'Published': 2}}
            got = storage_files.report(pg, {'index': str(index), 'wal': str(wal)})
            self.assertEqual(got['observed_search_structure_bytes'], 103)
            self.assertEqual(got['observed_bytes_per_published'], 51.5)
            self.assertEqual(got['directories']['wal']['apparent_bytes'], 5)
            with self.assertRaises(ValueError):
                storage_files.report(pg, {'index': str(index), 'wal': str(index)})
            (index / 'symlink').symlink_to(wal)
            with self.assertRaises(ValueError):
                storage_files.scan(index)
