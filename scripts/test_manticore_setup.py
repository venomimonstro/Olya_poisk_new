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

    def test_reconcile_migrates_trusted_old_aionet_unit(self):
        current=b'''[Unit]
Description=AIONET dedicated private Manticore index
[Service]
User=oly-index
Group=oly-index
ExecStart=/usr/bin/searchd --config /etc/oly/manticore.conf --nodetach
StateDirectory=oly-index
RuntimeDirectory=oly-index
LogsDirectory=oly-index
NoNewPrivileges=yes
ProtectSystem=strict
InaccessiblePaths=/etc/oly/secrets
IPAddressDeny=any
IPAddressAllow=localhost
TimeoutStopSec=60s
'''
        expected=current.replace(b'TimeoutStopSec=60s',b'TimeoutStopSec=10s')+b'RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6 AF_NETLINK\n'
        with patch.object(m.bootstrap,'read',return_value=current), patch.object(m.bootstrap,'atomic') as atomic, patch.object(m,'command') as command, patch.object(m,'reset_index_failed') as reset:
            m.reconcile_unit(Path('/etc/systemd/system/oly-index.service'),expected)
            atomic.assert_called_once_with(Path('/etc/systemd/system/oly-index.service'),expected,0o644)
            self.assertIn(unittest.mock.call('/usr/bin/systemctl','daemon-reload'),command.call_args_list)
            reset.assert_called_once_with()

    def test_http_sql_omits_trailing_terminator(self):
        for statement in ('CREATE TABLE example (title text);', 'CREATE TABLE example (title text);\n', 'CREATE TABLE example (title text)'):
            with self.subTest(statement=statement), patch.object(m,'http',return_value=(200,b'[{"total":0}]')) as http:
                self.assertEqual(m.sql(statement,'admin'),{'total':0})
                http.assert_called_once_with('/sql?mode=raw',b'CREATE TABLE example (title text)','admin','text/plain')

    def test_http_sql_rejects_empty_statement(self):
        with patch.object(m,'http') as http:
            with self.assertRaises(ValueError):m.sql(' ; ','admin')
            http.assert_not_called()

    def test_probe_uses_documented_manticore_json(self):
        import json
        with patch.object(m,'http',return_value=(200,b'{"hits":{"total":0,"hits":[]}}')) as http:
            self.assertEqual(m.index_probe.check(*m.query('admin')),0)
            args=http.call_args.args
            self.assertEqual(args[0],'/search')
            self.assertEqual(json.loads(args[1]),{'table':'oly_web','query':{'match_all':{}},'limit':1,'_source':['document_id']})

    def test_probe_rejects_error(self):
        for code,raw in ((400,b'{}'),(200,b'{"error":"failure"}'),(200,b'{"hits":{"total":0}}')):
            with self.subTest(code=code,raw=raw),self.assertRaises(ValueError):
                m.index_probe.check(code,raw)

    def test_schema_validation_accepts_raw_http_key_casing_and_int_alias(self):
        rows=[
            {'field':'id','type':'bigint','properties':''},
            {'Field':'document_id','Type':'bigint','Properties':''},
            {'Field':'site_id','Type':'bigint','Properties':''},
            {'Field':'host','Type':'string','Properties':'attribute'},
            {'Field':'active_hint','Type':'uint','Properties':''},
            {'Field':'revision_digest','Type':'string','Properties':'attribute'},
            {'Field':'title','Type':'text','Properties':'indexed stored'},
            {'Field':'headings','Type':'text','Properties':'indexed'},
            {'Field':'body','Type':'text','Properties':'indexed'},
            {'Field':'url','Type':'text','Properties':'stored'},
            {'Field':'snippet','Type':'text','Properties':'stored'},
        ]
        self.assertTrue(m.validate_schema_rows(rows))

    def test_schema_validation_rejects_missing_or_wrong_field(self):
        rows=[
            {'Field':'id','Type':'bigint','Properties':''},
            {'Field':'document_id','Type':'bigint','Properties':''},
        ]
        with self.assertRaises(ValueError):m.validate_schema_rows(rows)

    def test_inactive_unit_needs_no_reset(self):
        with patch.object(m.subprocess,'run') as run, patch.object(m,'command') as command:
            run.return_value.stdout='LoadState=loaded\nActiveState=inactive\n'
            m.reset_index_failed()
            command.assert_not_called()

    def test_failed_unit_reset(self):
        with patch.object(m.subprocess,'run') as run, patch.object(m,'command') as command:
            run.return_value.stdout='LoadState=loaded\nActiveState=failed\n'
            m.reset_index_failed()
            command.assert_called_once_with('/usr/bin/systemctl','reset-failed',m.UNIT)

    def test_unchanged_unit_skips_rewrite(self):
        with patch.object(m.bootstrap,'read',return_value=b'unit'), patch.object(m.bootstrap,'atomic') as atomic, patch.object(m,'reset_index_failed') as reset:
            m.reconcile_unit(Path('/etc/systemd/system/oly-index.service'),b'unit')
            atomic.assert_not_called()
            reset.assert_called_once_with()

    def test_reconcile_refuses_foreign_exec(self):
        current=b'''Description=AIONET dedicated private Manticore index
User=oly-index
Group=oly-index
ExecStart=/bin/sh -c bad
StateDirectory=oly-index
RuntimeDirectory=oly-index
LogsDirectory=oly-index
NoNewPrivileges=yes
ProtectSystem=strict
InaccessiblePaths=/etc/oly/secrets
IPAddressDeny=any
IPAddressAllow=localhost
'''
        with patch.object(m.bootstrap,'read',return_value=current), patch.object(m.bootstrap,'atomic') as atomic:
            with self.assertRaises(ValueError):
                m.reconcile_unit(Path('/etc/systemd/system/oly-index.service'),b'expected')
            atomic.assert_not_called()


if __name__=='__main__':unittest.main()
