"""Explicit, reviewed network settings for a fresh private AIONET install."""
import ipaddress
import json


def network(prefixes, resolver):
    if not isinstance(prefixes, (list, tuple)) or not 1 <= len(prefixes) <= 128:
        raise ValueError('1-128 explicit infrastructure prefixes required')
    if not isinstance(resolver, str):
        raise ValueError('literal loopback DNS resolver required')
    dns = ipaddress.ip_address(resolver)
    if not dns.is_loopback or getattr(dns, 'scope_id', None) or getattr(dns, 'ipv4_mapped', None):
        raise ValueError('literal loopback DNS resolver required')
    mapped = ipaddress.ip_network('::ffff:0:0/96')
    out = []
    for raw in prefixes:
        if not isinstance(raw, str) or '/' not in raw:
            raise ValueError('explicit CIDR required')
        n = ipaddress.ip_network(raw, strict=True)
        if n.prefixlen == 0 or n.version == 6 and n.overlaps(mapped):
            raise ValueError('invalid infrastructure prefix')
        canonical = str(n)
        if canonical in out:
            raise ValueError('duplicate infrastructure prefix')
        out.append(canonical)
    return out, str(dns)


def fetch_config(raw, prefixes, resolver):
    blocked, dns = network(prefixes, resolver)
    obj = json.loads(raw)
    if not isinstance(obj, dict) or set(obj) - {'reuse_connections'} != {'token_file', 'blocked_prefixes', 'parallel', 'dns_resolver'}:
        raise ValueError('invalid signed fetch template')
    obj['blocked_prefixes'] = blocked
    obj['dns_resolver'] = dns
    return (json.dumps(obj, indent=2, ensure_ascii=True) + '\n').encode()


def network_args(prefixes, resolver):
    blocked, dns = network(prefixes, resolver)
    args = ['--dns-resolver', dns]
    for prefix in blocked:
        args.extend(('--blocked-prefix', prefix))
    return tuple(args)
