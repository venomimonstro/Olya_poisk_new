import unittest
from unittest.mock import patch, MagicMock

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

    def test_resume_uses_existing_credentials(self):
        from pathlib import Path
        with patch.object(m.bootstrap,'stopped'), patch.object(m,'ensure_free') as free, patch.object(m.bootstrap,'read',side_effect=[m.CONFIG,b'unit',b'unit']), patch.object(m,'saved_password',return_value='existing') as saved, patch.object(m,'load_schema',return_value='ddl'), patch.object(m,'initialize',return_value={'ok':True}) as init:
            self.assertEqual(m.resume(Path('/opt/oly')),{'ok':True})
            free.assert_called_once_with(resume=True)
            self.assertEqual(saved.call_count,4)
            init.assert_called_once_with('ddl','existing',{name:'existing' for name in m.USERS})

    def test_resume_refuses_changed_config(self):
        from pathlib import Path
        with patch.object(m.bootstrap,'stopped'),patch.object(m,'ensure_free'),patch.object(m.bootstrap,'read',return_value=b'changed'),patch.object(m,'initialize') as init:
            with self.assertRaises(ValueError):m.resume(Path('/opt/oly'))
            init.assert_not_called()


if __name__=='__main__':unittest.main()
