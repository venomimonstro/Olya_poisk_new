import pathlib
import unittest
from unittest.mock import patch
import private_install
import manticore_setup

class InstallPlanTests(unittest.TestCase):
    def test_plan_and_order(self):
        stages=private_install.stages('17',['192.0.2.10/32'],'127.0.0.53')
        self.assertEqual([x[0] for x in stages],['bootstrap.py','postgres_cluster.py','provision.py','provision.py','manticore_setup.py','private_tls.py','core_start.py'])
        self.assertEqual(stages[1][1],('setup','--version','17'))
        with self.assertRaises(ValueError):private_install.stages('17; rm',['192.0.2.10/32'],'127.0.0.53')
    def test_failure_stops_chain(self):
        seen=[]
        def run(p,stage):
            seen.append(stage[0])
            if stage[0]=='manticore_setup.py':raise ValueError('failed')
            return {
                ('bootstrap.py','setup'):dict(units_installed=19,services_started=False,schema_migrated=False,production_ready=False),
                ('postgres_cluster.py','setup'):dict(cluster='aionet',tls_verified=True,public_access_enabled=False),
                ('provision.py','db-init'):dict(applied=True,services_started=False,migrations=69,roles_created=20,runtime_credentials=14),
                ('provision.py','core-config'):dict(core_configs=4,fetch_token_created=True,admin_password_created=True,services_started=False),
            }[(stage[0],stage[1][0])]
        with self.assertRaises(ValueError):private_install.execute(pathlib.Path('/opt/fake'),'17',['192.0.2.10/32'],'127.0.0.53',run)
        self.assertEqual(seen[-1],'manticore_setup.py')
        self.assertNotIn('core_start.py',seen)
    def test_false_success_receipt_stops_chain(self):
        with self.assertRaises(ValueError):
            private_install.execute(pathlib.Path('/opt/fake'),'17',['192.0.2.10/32'],'127.0.0.53',lambda *_: {})
    def test_password(self):
        p=manticore_setup.password()
        self.assertRegex(p,r'^Aa1![a-f0-9]{64}$')
        self.assertNotEqual(p,manticore_setup.password())
    def test_unauthenticated_engine_refused(self):
        with patch.object(manticore_setup,'query',return_value=(200,b'{}')):
            with self.assertRaises(ValueError):manticore_setup.verify({},'admin')

class ResumeInstallTests(unittest.TestCase):
    @patch('private_install.subprocess.run')
    @patch('private_install.bootstrap.secure_dir')
    @patch('private_install.bootstrap.payload',return_value=pathlib.Path('/opt/aionet/releases/1.0.0/payload'))
    def test_resume_runs_only_recovery_tls_and_core(self,payload,secure,run):
        import argparse,os
        run.return_value.returncode=0
        with patch.dict(os.environ,{'AIONET_PRIVATE_INSTALL':'REVIEWED_RESUME_PARTIAL_PRIVATE_INSTALL'},clear=False), \
             patch('sys.argv',['private_install.py','resume','--postgres-version','17','--blocked-prefix','192.0.2.10/32','--dns-resolver','127.0.0.53']), \
             patch('builtins.print'):
            private_install.main()
        argv=[x.args[0] for x in run.call_args_list]
        self.assertEqual(len(argv),3)
        self.assertIn('manticore_setup.py',argv[0][2])
        self.assertEqual(argv[0][-1],'resume')
        self.assertIn('private_tls.py',argv[1][2])
        self.assertIn('core_start.py',argv[2][2])
        self.assertNotIn('/opt/aionet/releases/',argv[1][2])
        self.assertNotIn('/opt/aionet/releases/',argv[2][2])

class PortableManticoreSchemaTests(unittest.TestCase):
    def test_schema_uses_builtin_morphology(self):
        raw=pathlib.Path(__file__).resolve().parents[1].joinpath('db/manticore/001_web.sql').read_text()
        self.assertIn("morphology='stem_enru'",raw)
        self.assertNotIn('lemmatize_ru',raw)
    def test_index_unit_has_bounded_stop(self):
        raw=pathlib.Path(__file__).resolve().parents[1].joinpath('deploy/systemd/oly-index.service').read_text()
        self.assertIn('TimeoutStopSec=10s',raw)
        self.assertIn('AF_NETLINK',raw)

class ManticoreDDLTests(unittest.TestCase):
    def test_create_table_is_idempotent_and_option_order_is_valid(self):
        raw=pathlib.Path(__file__).resolve().parents[1].joinpath('db/manticore/001_web.sql').read_text()
        self.assertIn('CREATE TABLE IF NOT EXISTS oly_web (',raw)
        self.assertIn('title text stored indexed',raw)
        self.assertNotIn('title text indexed stored',raw)
    def test_sql_http_error_keeps_bounded_reason(self):
        with patch.object(manticore_setup,'http',return_value=(400,b'{"error":"P01: syntax error near stored"}')):
            with self.assertRaisesRegex(ValueError,'HTTP 400.*syntax error'):
                manticore_setup.sql('bad','admin')
