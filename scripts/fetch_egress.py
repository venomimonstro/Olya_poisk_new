#!/usr/bin/env python3
"""Install only the AIONET fetch UID's independent nftables output boundary."""
import argparse
import ipaddress
import json
import os
import pathlib
import pwd
import stat
import subprocess

TABLE = 'aionet_fetch'
NFT = '/usr/sbin/nft'
DENY4 = ('0.0.0.0/8', '10.0.0.0/8', '100.64.0.0/10', '127.0.0.0/8', '169.254.0.0/16',
         '172.16.0.0/12', '192.0.0.0/24', '192.0.2.0/24', '192.88.99.0/24', '192.168.0.0/16',
         '198.18.0.0/15', '198.51.100.0/24', '203.0.113.0/24', '224.0.0.0/3')
DENY6 = ('2001::/23', '2001:db8::/32', '2002::/16', '3fff::/20')


def policy(config):
    resolver = ipaddress.ip_address(config['dns_resolver'])
    if not resolver.is_loopback or getattr(resolver, 'scope_id', None) or getattr(resolver, 'ipv4_mapped', None):
        raise ValueError('literal loopback DNS resolver required')
    values = config['blocked_prefixes']
    if not isinstance(values, list) or not 1 <= len(values) <= 128:
        raise ValueError('explicit infrastructure prefixes required')
    prefixes = [ipaddress.ip_network(v, strict=True) for v in values]
    if any(n.prefixlen == 0 or n.version == 6 and n.overlaps(ipaddress.ip_network('::ffff:0:0/96')) for n in prefixes):
        raise ValueError('invalid infrastructure prefix')
    return resolver, prefixes


def render(uid, config, replace=False):
    if type(uid) is not int or not 1 <= uid <= 4294967294:
        raise ValueError('dedicated non-root UID required')
    resolver, prefixes = policy(config)
    family = 'ip' if resolver.version == 4 else 'ip6'
    v4 = ', '.join(str(n) for n in ipaddress.collapse_addresses([ipaddress.ip_network(x) for x in DENY4] + [n for n in prefixes if n.version == 4]))
    v6 = ', '.join(str(n) for n in ipaddress.collapse_addresses([ipaddress.ip_network(x) for x in DENY6] + [n for n in prefixes if n.version == 6]))
    remove = f'delete table inet {TABLE}\n' if replace else ''
    return remove + f'''table inet {TABLE} {{
 chain output {{
  type filter hook output priority -5; policy accept;
  meta skuid {uid} jump fetch_only
 }}
 chain fetch_only {{
  {family} daddr {resolver} udp dport 53 accept
  {family} daddr {resolver} tcp dport 53 accept
  oifname "lo" reject
  fib daddr type local reject
  ip daddr {{ {v4} }} reject
  ip6 daddr != 2000::/3 reject
  ip6 daddr {{ {v6} }} reject
  tcp dport {{ 80, 443 }} accept
  reject
 }}
}}
'''


def load(path):
    p = pathlib.Path(path)
    if not p.is_absolute() or p.resolve() != p:
        raise ValueError('canonical absolute configuration required')
    for directory in p.parents:
        st = directory.lstat()
        if st.st_uid != 0 or st.st_mode & 0o022 or not stat.S_ISDIR(st.st_mode):
            raise ValueError('untrusted configuration ancestor')
    st = p.lstat()
    if st.st_uid != 0 or st.st_mode & 0o022 or not stat.S_ISREG(st.st_mode) or st.st_size > 16384:
        raise ValueError('untrusted configuration')
    with p.open('rb') as f:
        raw = f.read(16385)
    if len(raw) > 16384:
        raise ValueError('configuration too large')
    config = json.loads(raw)
    if set(config)-{'reuse_connections'} != {'token_file', 'blocked_prefixes', 'parallel', 'dns_resolver'} or 'reuse_connections' in config and type(config['reuse_connections']) is not bool:
        raise ValueError('invalid fetch config fields')
    policy(config)
    return config


def apply(config, uid):
    if os.geteuid() != 0:
        raise ValueError('root required')
    tables = subprocess.run([NFT, '-j', 'list', 'tables'], capture_output=True, check=True, timeout=10).stdout
    exists = any(x.get('table', {}).get('family') == 'inet' and x['table'].get('name') == TABLE for x in json.loads(tables)['nftables'])
    rules = render(uid, config, exists)
    # Check and apply only our table; no flush ruleset, no global policy changes.
    for args in ([NFT, '-c', '-f', '-'], [NFT, '-f', '-']):
        subprocess.run(args, input=rules, text=True, capture_output=True, check=True, timeout=10)
    subprocess.run([NFT, 'list', 'table', 'inet', TABLE], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=True, timeout=10)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('mode', choices=['plan', 'apply'])
    p.add_argument('--config', required=True)
    args = p.parse_args()
    config = load(args.config)
    uid = pwd.getpwnam('oly-fetch').pw_uid
    if args.mode == 'plan':
        print(render(uid, config), end='')
    else:
        apply(config, uid)
        print('AIONET fetch egress table applied; external isolation tests still required.')


if __name__ == '__main__':
    main()
