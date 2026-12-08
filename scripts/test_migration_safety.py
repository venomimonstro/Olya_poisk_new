import pathlib
import tempfile
import unittest
from migration_safety import target, ledger_guard


class TestMigrationSafety(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = pathlib.Path(tmp.name)
        self.ca = self.root / 'ca.pem'
        self.ca.write_text('fixture')
        self.file = self.root / 'service.conf'
        self.profile = dict(host='127.0.0.1', port='5432', dbname='aionet', user='postgres',
                            sslmode='verify-full', sslrootcert=str(self.ca), connect_timeout='5')
        self.env = dict(PGSERVICE='aionet_admin', PGSERVICEFILE=str(self.file))
        self.write()

    def write(self, **updates):
        self.file.write_text('[aionet_admin]\n' + ''.join(k+'='+v+'\n' for k,v in {**self.profile, **updates}.items()))
        self.file.chmod(0o600)

    def test_valid(self):
        self.assertEqual(target(self.env), 'aionet_admin')

    def test_ambient(self):
        for name in ('PGHOSTADDR', 'PGSSLMODE', 'PGOPTIONS', 'PGPASSWORD', 'PGSYSCONFDIR'):
            with self.subTest(name=name), self.assertRaises(ValueError):
                target(dict(self.env, **{name:'x'}))

    def test_profile(self):
        for changes in ({'sslmode':'disable'}, {'host':'a,b'}, {'hostaddr':'127.0.0.2'},
                        {'service':'other'}, {'dbname':''}, {'port':'65536'},
                        {'sslrootcert':'relative'}, {'options':'-c search_path=x'}):
            self.write(**changes)
            with self.subTest(changes=changes), self.assertRaises(ValueError): target(self.env)

    def test_private_and_symlink(self):
        self.file.chmod(0o644)
        with self.assertRaises(ValueError): target(self.env)
        self.file.chmod(0o600)
        link = self.root/'link'; link.symlink_to(self.file)
        with self.assertRaises(ValueError): target(dict(self.env, PGSERVICEFILE=str(link)))
        with self.assertRaises(ValueError): target(dict(self.env, PGPASSFILE=str(link)))

    def test_duplicate_and_defaults(self):
        self.file.write_text(self.file.read_text()+'host=evil.example\n')
        with self.assertRaises(ValueError): target(self.env)
        self.write()
        self.file.write_text('[DEFAULT]\nport=5432\n'+self.file.read_text())
        with self.assertRaises(ValueError): target(self.env)

    def test_ledger_guard(self):
        for module in ('core','maps'):
            sql=ledger_guard(module)
            self.assertIn("module='"+module+"'", sql)
            self.assertIn('count(*)<>max(left(name,4)::integer)', sql)
        with self.assertRaises(ValueError): ledger_guard('unknown')
