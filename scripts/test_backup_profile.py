import pathlib
import tempfile
import unittest

from migration_safety import target, target_details


class ProfileTests(unittest.TestCase):
    def test_explicit_backup_target(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = pathlib.Path(tmp)
            ca = root / 'ca.pem'
            ca.write_text('fixture')
            config = root / 'pg.conf'
            profile = '[backup]\nhost=127.0.0.1\nport=55432\ndbname=aionet_restore_test\nuser=postgres\nsslmode=verify-full\nsslrootcert=' + str(ca) + '\n'
            config.write_text(profile)
            config.chmod(0o600)
            env = {'PGSERVICE': 'backup', 'PGSERVICEFILE': str(config)}
            self.assertEqual(target_details(env), ('backup', 'aionet_restore_test'))
            self.assertEqual(target(env), 'backup')
            for extra in ('hostaddr=127.0.0.2', 'options=-c search_path=public', 'service=other', 'gssencmode=require'):
                config.write_text(profile + extra + '\n')
                with self.subTest(extra=extra), self.assertRaises(ValueError):
                    target_details(env)
            config.write_text(profile)
            with self.assertRaises(ValueError):
                target_details(dict(env, PGHOSTADDR='127.0.0.2'))


if __name__ == '__main__':
    unittest.main()
