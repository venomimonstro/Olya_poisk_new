import hashlib
import io
import json
import os
import pathlib
import sys
import tempfile
import unittest
import backup


class BackupTest(unittest.TestCase):
    def test_stream(self):
        out = io.BytesIO()
        self.assertEqual(backup.stream([sys.executable, '-c', 'print("hello", end="")'], out, 5, timeout=2), 5)
        self.assertEqual(out.getvalue(), b'hello')
        with self.assertRaises(ValueError):
            backup.stream([sys.executable, '-c', 'print("excess")'], io.BytesIO(), 2, timeout=2)
        with self.assertRaises(ValueError):
            backup.stream([sys.executable, '-c', 'raise SystemExit(4)'], io.BytesIO(), 10, timeout=2)
        with self.assertRaises(ValueError):
            backup.stream([sys.executable, '-c', 'import time; time.sleep(2)'], io.BytesIO(), 10, timeout=.05)

    def test_manifest(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = pathlib.Path(tmp)
            for name in backup.FILES:
                p = root / name
                p.write_bytes(b'ciphertext fixture')
                p.chmod(0o600)
            manifest = {'version': 1, 'source_db': 'aionet', 'created_utc': '2026-12-06T00:00:00Z',
                        'files': {n: backup.digest_file(root / n) for n in backup.FILES}}
            raw = json.dumps(manifest).encode()
            p = root / 'manifest.json'
            p.write_bytes(raw)
            p.chmod(0o600)
            expected = hashlib.sha256(raw).hexdigest()
            self.assertEqual(backup.checked_manifest(root, expected, 1024), manifest)
            with self.assertRaises(ValueError):
                backup.checked_manifest(root, '0' * 64, 1024)
            (root / backup.FILES[0]).write_bytes(b'tampered ciphertext')
            with self.assertRaises(ValueError):
                backup.checked_manifest(root, expected, 1024)

    def test_restore_guard(self):
        for db in ('aionet', 'aionet_restore_original'):
            with self.assertRaises(ValueError):
                backup.target_guard('service=fixture', db, 'aionet_restore_original')


if __name__ == '__main__':
    unittest.main()
