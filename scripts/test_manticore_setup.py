import unittest
from pathlib import Path
from unittest.mock import patch

import manticore_setup as m


class ManticoreSetupTests(unittest.TestCase):
    def test_http_module_not_shadowed(self):
        with patch.object(m.http_client,'HTTPConnection') as conn:
            c=conn.return_value
            r=c.getresponse.return_value
            r.status=401
            r.read.return_value=b'{}'
            self.assertEqual(m.query(None),(401,b'{}'))
            conn.assert_called_once_with('127.0.0.1',9308,timeout=5)
            c.close.assert_called_once()

    def test_reconcile_accepts_known_previous_units(self):
        expected=b'RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6 AF_NETLINK\nTimeoutStopSec=10s\n'
        variants=[
            expected,
            expected.replace(b' AF_NETLINK\n',b'\n'),
            expected.replace(b'TimeoutStopSec=10s\n',b'TimeoutStopSec=60s\n'),
            expected.replace(b' AF_NETLINK\n',b'\n').replace(b'TimeoutStopSec=10s\n',b'TimeoutStopSec=60s\n'),
        ]
        for current in variants:
            with self.subTest(current=current), patch.object(m.bootstrap,'read',return_value=current), \
                 patch.object(m.bootstrap,'atomic') as atomic, patch.object(m,'command') as command:
                m.reconcile_unit(Path('/etc/systemd/system/oly-index.service'),expected)
                if current==expected: atomic.assert_not_called()
                else: atomic.assert_called_once()
                self.assertTrue(any(call.args[-2:]==('reset-failed',m.UNIT) for call in command.call_args_list))

    def test_reconcile_refuses_unknown_unit(self):
        with patch.object(m.bootstrap,'read',return_value=b'unknown'), patch.object(m.bootstrap,'atomic') as atomic:
            with self.assertRaises(ValueError):
                m.reconcile_unit(Path('/etc/systemd/system/oly-index.service'),b'expected')
            atomic.assert_not_called()

    def test_resume_forwards_detected_auth_state(self):
        root=Path('/root/aionet')
        expected=b'unit'
        with patch.object(m.bootstrap,'stopped'), \
             patch.object(m,'ensure_free',return_value='auth-nonempty'), \
             patch.object(m.pathlib.Path,'resolve',return_value=root/'scripts/manticore_setup.py'), \
             patch.object(m.bootstrap,'secure_dir'), \
             patch.object(m.bootstrap,'read',side_effect=[m.CONFIG,expected]), \
             patch.object(m,'reconcile_unit'), \
             patch.object(m,'saved_password',return_value='existing'), \
             patch.object(m,'load_schema',return_value='ddl'), \
             patch.object(m,'initialize',return_value={'ok':True}) as init:
            self.assertEqual(m.resume(Path('/opt/oly')),{'ok':True})
            init.assert_called_once_with('ddl','existing',{name:'existing' for name in m.USERS},auth_state='auth-nonempty')


if __name__=='__main__':unittest.main()
