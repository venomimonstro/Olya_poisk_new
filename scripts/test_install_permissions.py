import os
import pathlib
import stat
import tempfile
import unittest

from install_permissions import ensure_mode_directory


class InstallPermissionsTests(unittest.TestCase):
    def test_umask(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = pathlib.Path(tmp)
            old = os.umask(0o077)
            try:
                ensure_mode_directory(root / 'public', 0o755)
                ensure_mode_directory(root / 'secret', 0o700)
            finally:
                os.umask(old)
            self.assertEqual(stat.S_IMODE((root / 'public').stat().st_mode), 0o755)
            self.assertEqual(stat.S_IMODE((root / 'secret').stat().st_mode), 0o700)

    def test_existing_permissions_not_changed(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / 'existing'
            path.mkdir(mode=0o700)
            with self.assertRaises(ValueError):
                ensure_mode_directory(path, 0o755)
            self.assertEqual(stat.S_IMODE(path.stat().st_mode), 0o700)
            ensure_mode_directory(path, 0o700)

    def test_symlink_and_file(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = pathlib.Path(tmp)
            path = root / 'link'
            path.symlink_to(root, target_is_directory=True)
            with self.assertRaises(ValueError):
                ensure_mode_directory(path, 0o700)
            path.unlink()
            path.write_text('fixture')
            with self.assertRaises(ValueError):
                ensure_mode_directory(path, 0o700)
