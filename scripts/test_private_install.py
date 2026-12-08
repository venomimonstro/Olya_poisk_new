import pathlib
import unittest
from unittest.mock import patch
import private_install
import manticore_setup

class InstallPlanTests(unittest.TestCase):
    def test_plan_and_order(self):
        stages=private_install.stages('17')
        self.assertEqual([x[0] for x in stages],['bootstrap.py','postgres_cluster.py','provision.py','provision.py','manticore_setup.py','private_tls.py','core_start.py'])
        self.assertEqual(stages[1][1],('setup','--version','17'))
        with self.assertRaises(ValueError):private_install.stages('17; rm')
    def test_failure_stops_chain(self):
        seen=[]
        def run(p,stage):
            seen.append(stage[0])
            if stage[0]=='manticore_setup.py':raise ValueError('failed')
        with self.assertRaises(ValueError):private_install.execute(pathlib.Path('/opt/fake'),'17',run)
        self.assertEqual(seen[-1],'manticore_setup.py')
        self.assertNotIn('core_start.py',seen)
    def test_password(self):
        p=manticore_setup.password()
        self.assertRegex(p,r'^Aa1![a-f0-9]{64}$')
        self.assertNotEqual(p,manticore_setup.password())
    def test_unauthenticated_engine_refused(self):
        with patch.object(manticore_setup,'query',return_value=(200,b'{}')):
            with self.assertRaises(ValueError):manticore_setup.verify({},'admin')
