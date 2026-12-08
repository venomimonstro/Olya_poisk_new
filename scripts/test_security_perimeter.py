import unittest

from security_perimeter import audit, endpoint


def row(proto, local):
    state = 'LISTEN' if proto == 'tcp' else 'UNCONN'
    return f'{proto} {state} 0 128 {local} *:*\n'


class TestPerimeter(unittest.TestCase):
    def test_loopback(self):
        raw = row('tcp', '127.0.0.1:5432') + row('tcp', '[::1]:9308')
        self.assertTrue(audit(raw, [])['local_listener_gate'])
        self.assertTrue(endpoint('[::ffff:127.0.0.1]:80')[2])

    def test_unexpected(self):
        raw = row('tcp', '0.0.0.0:5432') + row('udp', '*:53') + row('tcp', '[::]:9308')
        report = audit(raw, [])
        self.assertFalse(report['local_listener_gate'])
        self.assertEqual(len(report['unexpected']), 3)
        self.assertFalse(report['production_approved'])

    def test_exact_exception(self):
        raw = row('tcp', '0.0.0.0:22') + row('udp', '[::]:51820')
        self.assertTrue(audit(raw, ['tcp/0.0.0.0:22', 'udp/[::]:51820'])['local_listener_gate'])
        self.assertFalse(audit(raw, ['tcp/*:22', 'udp/[::]:51820'])['local_listener_gate'])
        self.assertFalse(audit(raw, ['tcp/0.0.0.0:22', 'udp/[::]:51820', 'tcp/*:443'])['local_listener_gate'])

    def test_fail_closed(self):
        self.assertFalse(audit('', [])['local_listener_gate'])
        for raw in ('bad', row('tcp', '*:0'), row('tcp', 'localhost:80'), row('tcp', '*:http')):
            with self.subTest(raw=raw), self.assertRaises(ValueError):
                audit(raw, [])
        with self.assertRaises(ValueError):
            audit(row('tcp', '*:22'), ['tcp/127.0.0.1:22'])


if __name__ == '__main__':
    unittest.main()
