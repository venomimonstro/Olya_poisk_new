import unittest
import fetch_egress as f


class TestEgress(unittest.TestCase):
    def test_uid_scoped_and_ordered(self):
        c = {'dns_resolver': '127.0.0.53', 'blocked_prefixes': ['8.8.8.8/32', '2606:4700::/32']}
        r = f.render(1234, c)
        self.assertIn('meta skuid 1234 jump fetch_only', r)
        self.assertIn('8.8.8.8/32', r)
        self.assertIn('2606:4700::/32', r)
        self.assertIn('ip6 daddr != 2000::/3 reject', r)
        self.assertLess(r.index('udp dport 53 accept'), r.index('oifname "lo" reject'))
        self.assertLess(r.index('fib daddr type local reject'), r.index('tcp dport { 80, 443 } accept'))
        self.assertTrue(f.render(1234, c, True).startswith('delete table inet aionet_fetch\n'))
        self.assertNotIn('flush ruleset', r)

    def test_refuse_unsafe_policy(self):
        for config in ({'dns_resolver': '8.8.8.8', 'blocked_prefixes': ['10.0.0.0/8']},
                       {'dns_resolver': '127.0.0.1', 'blocked_prefixes': []},
                       {'dns_resolver': '::1', 'blocked_prefixes': ['0.0.0.0/0']},
                       {'dns_resolver': '::1', 'blocked_prefixes': ['::ffff:10.0.0.0/104']},
                       {'dns_resolver': '127.0.0.1', 'blocked_prefixes': ['1.2.3.4; flush ruleset']}):
            with self.assertRaises(ValueError):
                f.render(1234, config)
        with self.assertRaises(ValueError):
            f.render(0, {'dns_resolver': '::1', 'blocked_prefixes': ['8.8.8.8/32']})


if __name__ == '__main__':
    unittest.main()
