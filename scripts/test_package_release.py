import hashlib
import pathlib
import tempfile
import unittest
import zipfile

import package_release as r


class TestPackage(unittest.TestCase):
    def test_deterministic_archive(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = pathlib.Path(tmp)
            src = root / 'fixture'
            src.write_bytes(b'fixture')
            files = {'bin/olyctl': src, 'db/migrations/0001_identity.sql': src}
            one = root / 'one.zip'
            two = root / 'two.zip'
            m = r.pack(files, one, '1.2.3')
            r.pack(dict(reversed(list(files.items()))), two, '1.2.3')
            self.assertEqual(one.read_bytes(), two.read_bytes())
            self.assertEqual(m['sha256'], hashlib.sha256(one.read_bytes()).hexdigest())
            self.assertEqual(m['size'], one.stat().st_size)
            with zipfile.ZipFile(one) as z:
                self.assertEqual(z.namelist(), sorted(files))
                self.assertEqual(z.read('bin/olyctl'), b'fixture')

    def test_unsafe_paths(self):
        for name in ('../escape.txt', 'docs/../../escape.txt', 'deploy/config/real.json', 'deploy/secrets/a.txt', 'bin/unknown', 'docs/.env', '/docs/a.txt'):
            self.assertFalse(r.safe_name(name), name)
        self.assertTrue(r.safe_name('deploy/config/search.example.json'))

    def test_symlink_and_invalid_version(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = pathlib.Path(tmp)
            source = root / 'file'
            source.write_bytes(b'x')
            link = root / 'link'
            link.symlink_to(source)
            with self.assertRaises(ValueError):
                r.pack({'docs/a.txt': link}, root / 'out.zip', '1.0.0')
            with self.assertRaises(ValueError):
                r.pack({'docs/a.txt': source}, root / 'out.zip', '../bad')
            self.assertFalse((root / 'out.zip').exists())


if __name__ == '__main__':
    unittest.main()
