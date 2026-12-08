import pathlib
import subprocess
import tempfile
import unittest
from unittest.mock import patch

from host_safety import CORE, private_path, require_stage_result, rollback_core, sync_directories, verify_tls_pair


class HostSafetyTests(unittest.TestCase):
    def test_private_path_and_sync(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = pathlib.Path(tmp)
            p = root / 'file'
            p.write_bytes(b'fixture')
            p.chmod(0o600)
            self.assertEqual(private_path(root, True), root)
            self.assertEqual(private_path(p), p)
            sync_directories(root)
            p.chmod(0o644)
            with self.assertRaises(ValueError):
                private_path(p)
            p.chmod(0o600)
            link = root / 'link'
            link.symlink_to(p)
            with self.assertRaises(ValueError):
                private_path(link)
            sub = root / 'dir'
            sub.mkdir(mode=0o700)
            nested = sub / 'secret'
            nested.write_bytes(b'x')
            nested.chmod(0o600)
            alias = root / 'alias'
            alias.symlink_to(sub, target_is_directory=True)
            with self.assertRaises(ValueError):
                private_path(alias / 'secret')
            with self.assertRaises(ValueError):
                private_path(root)

    def test_backup_directory_sync_errors_propagate(self):
        with tempfile.TemporaryDirectory() as tmp:
            with patch('host_safety.os.fsync', side_effect=OSError('disk error')):
                with self.assertRaises(OSError):
                    sync_directories(tmp)

    def test_receipts(self):
        stage = ('core_start.py', ('start',))
        valid = {'core_started': list(CORE), 'search_ready': True, 'admin_ready': True, 'search_preview_ready': True, 'production_ready': False}
        require_stage_result(stage, valid)
        for obj in ({}, None, dict(valid, search_ready=1), dict(valid, production_ready=True),
                    dict(valid, core_started=[]), dict(valid, search_ready=False)):
            with self.subTest(obj=obj), self.assertRaises(ValueError):
                require_stage_result(stage, obj)

    def test_database_and_tls_receipts(self):
        stage = ('provision.py', ('db-init',))
        good = dict(applied=True, services_started=False, migrations=69, roles_created=20, runtime_credentials=10)
        require_stage_result(stage, good)
        for name in ('migrations', 'roles_created', 'runtime_credentials'):
            with self.assertRaises(ValueError):
                require_stage_result(stage, dict(good, **{name: 0}))
        with self.assertRaises(ValueError):
            require_stage_result(('postgres_cluster.py', ('setup',)), {'cluster': 'aionet', 'tls_verified': False, 'public_access_enabled': False})

    def test_tls_key_pair(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = pathlib.Path(tmp)
            cert, key, other = root/'cert.pem', root/'key.pem', root/'other.pem'
            def openssl(*args):
                subprocess.run(['/usr/bin/openssl', *args], check=True, stdout=subprocess.DEVNULL,
                               stderr=subprocess.DEVNULL, timeout=10)
            openssl('req', '-x509', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:prime256v1',
                    '-nodes', '-days', '2', '-subj', '/CN=localhost', '-keyout', str(key), '-out', str(cert))
            openssl('genpkey', '-algorithm', 'EC', '-pkeyopt', 'ec_paramgen_curve:prime256v1', '-out', str(other))
            verify_tls_pair(cert, key)
            with self.assertRaises(ValueError):
                verify_tls_pair(cert, other)

    def test_rollback_order_and_failure(self):
        calls = []
        def unit(action, name):
            calls.append((action, name))
            if name == 'oly-crawl.service':
                raise subprocess.CalledProcessError(1, 'systemctl')
        self.assertEqual(rollback_core(CORE, unit), ['oly-crawl.service'])
        self.assertEqual([name for _, name in calls], ['oly-source-admin.service', 'oly-search.service', 'oly-crawl.service',
                          'oly-worker.service', 'oly-fetch.socket', 'oly-fetch.service'])
        self.assertTrue(all(action == 'stop' for action, _ in calls))
        calls.clear()
        self.assertEqual(rollback_core(CORE[:1], unit), [])
        self.assertEqual(calls, [])


if __name__ == '__main__':
    unittest.main()
