import socket
import unittest

from startup_preflight import check_ports, checked_stage, StageFailure


class StartupTests(unittest.TestCase):
    def test_actual_busy_port(self):
        with socket.socket() as s:
            s.bind(('127.0.0.1', 0))
            port = s.getsockname()[1]
            with self.assertRaisesRegex(ValueError, str(port)):
                check_ports((port,))
        check_ports((port,))

    def test_stage_redacts_child_error(self):
        def fail():
            raise ValueError('secret credential')
        with self.assertRaises(StageFailure) as cm:
            checked_stage('bootstrap', fail, lambda _: None)
        self.assertEqual(str(cm.exception), 'installation stage failed: bootstrap')
        self.assertNotIn('secret', str(cm.exception))

    def test_stage_receipt_failure(self):
        def validate(_):
            raise ValueError('bad receipt')
        with self.assertRaisesRegex(StageFailure, 'db-init'):
            checked_stage('db-init', lambda: {}, validate)
        self.assertEqual(checked_stage('ready', lambda: 1, lambda _: None), 1)
