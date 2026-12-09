import argparse
import json
import unittest

import install_server as installer
from install_profile import fetch_config, network, network_args


def options(**kw):
    a = dict(ctl='/root/olyctl', artifact='/root/aionet-1.0.0.zip', manifest='/root/manifest.json',
             signature='/root/release.sig', public_key='/root/trusted.pub', minimum_version='1.0.0',
             postgres_version='17', blocked_prefix=['192.0.2.10/32'], dns_resolver='127.0.0.53', install_packages=False)
    a.update(kw)
    return argparse.Namespace(**a)


def receipt(stage):
    return {'release': dict(binary_release_activated=True, services_started=False, production_ready=False),
            'packages': dict(applied=True, public_access_enabled=False),
            'private-core': dict(private_core_started=True, admin_ready=True, search_preview_ready=True,
                                 public_access_enabled=False, production_ready=False)}[stage]


class InstallerTests(unittest.TestCase):
    def test_network_validation(self):
        self.assertEqual(network(['192.0.2.10/32', '2001:db8::1/128'], '::1'),
                         (['192.0.2.10/32', '2001:db8::1/128'], '::1'))
        for p, r in [([], '127.0.0.1'), (['0.0.0.0/0'], '127.0.0.1'), (['192.0.2.1/24'], '127.0.0.1'),
                     (['::ffff:192.0.2.0/120'], '::1'), (['192.0.2.10/32'], '8.8.8.8'),
                     (['192.0.2.10/32'] * 2, '127.0.0.1'), (['192.0.2.10'], '127.0.0.1')]:
            with self.subTest(p=p, r=r), self.assertRaises(ValueError): network(p, r)

    def test_fetch_config(self):
        raw = b'{"token_file":"/run/credentials/token","blocked_prefixes":[],"parallel":4,"dns_resolver":"127.0.0.53"}'
        out = json.loads(fetch_config(raw, ['192.0.2.10/32'], '127.0.0.1'))
        self.assertEqual(out['blocked_prefixes'], ['192.0.2.10/32'])
        self.assertEqual(out['dns_resolver'], '127.0.0.1')
        self.assertEqual(out['parallel'], 4)
        with self.assertRaises(ValueError): fetch_config(b'{}', ['192.0.2.10/32'], '127.0.0.1')

    def test_plan_and_network_forwarding(self):
        for package in (False, True):
            a = options(install_packages=package)
            plan = installer.commands(a)
            self.assertEqual([s[0] for s in plan], ['release', 'packages', 'private-core'] if package else ['release', 'private-core'])
            self.assertEqual(tuple(plan[-1][1][-4:]), network_args(a.blocked_prefix, a.dns_resolver))
        with self.assertRaises(ValueError): installer.commands(options(postgres_version='17;bad'))

    def test_local_mode(self):
        a = options(sha256='a'*64, signature=None, public_key=None)
        argv = installer.commands(a)[0][1]
        self.assertIn('--sha256', argv)
        self.assertNotIn('--signature', argv)
        self.assertNotIn('--public-key', argv)
        for kw in (dict(sha256='bad', signature=None, public_key=None),
                   dict(sha256='a'*64), dict(signature=None, public_key=None)):
            with self.assertRaises(ValueError): installer.commands(options(**kw))

    def test_fail_closed(self):
        calls = []
        def run(s):
            calls.append(s[0]); return {}
        with self.assertRaises(ValueError): installer.execute(options(install_packages=True), run)
        self.assertEqual(calls, ['release'])
        with self.assertRaises(ValueError): installer.verify_receipt('private-core', dict(receipt('private-core'), admin_ready=False))
        with self.assertRaises(ValueError): installer.verify_receipt('release', dict(receipt('release'), binary_release_activated=1))

    def test_success_receipt(self):
        report = installer.execute(options(), lambda s: receipt(s[0]))
        self.assertEqual(report['completed'], ['release', 'private-core'])
        self.assertFalse(report['production_ready'])
        self.assertFalse(report['public_access_enabled'])
        self.assertEqual(report['admin_login'], 'operator')
        self.assertEqual(report['admin_password_file'], installer.PASSWORD_FILE)


if __name__ == '__main__': unittest.main()
