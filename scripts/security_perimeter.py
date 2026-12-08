#!/usr/bin/env python3
"""Read-only TCP/UDP listener audit for a private AIONET staging host."""
import argparse
import ipaddress
import json
import subprocess

MAX_ROWS = 16384
MAX_BYTES = 4 * 1024 * 1024


def endpoint(value):
    host, port = value.rsplit(':', 1)
    if not port.isascii() or not port.isdecimal() or not 1 <= int(port) <= 65535:
        raise ValueError('invalid local port')
    if host.startswith('[') and host.endswith(']'):
        host = host[1:-1]
    if host == '*':
        return host, int(port), False
    addr = ipaddress.ip_address(host)
    if getattr(addr, 'ipv4_mapped', None):
        addr = addr.ipv4_mapped
    return str(addr), int(port), addr.is_loopback


def audit(raw, allowed):
    if not isinstance(raw, str) or len(raw.encode()) > MAX_BYTES:
        raise ValueError('invalid listener inventory')
    permitted = set()
    for item in allowed:
        proto, local = item.split('/', 1)
        addr, port, loopback = endpoint(local)
        if proto not in ('tcp', 'udp') or loopback:
            raise ValueError('invalid perimeter exception')
        permitted.add((proto, addr, port))
    rows = raw.splitlines()
    if len(rows) > MAX_ROWS:
        raise ValueError('too many listeners')
    seen, denied, matched = set(), set(), set()
    for row in rows:
        fields = row.split()
        if len(fields) != 6 or (fields[0], fields[1]) not in (('tcp', 'LISTEN'), ('udp', 'UNCONN')):
            raise ValueError('unknown ss output')
        addr, port, loopback = endpoint(fields[4])
        key = (fields[0], addr, port)
        seen.add(key)
        if not loopback:
            if key in permitted:
                matched.add(key)
            else:
                denied.add(key)
    return {'listeners': len(seen), 'unexpected': [list(x) for x in sorted(denied)],
            'missing_exceptions': [list(x) for x in sorted(permitted - matched)],
            'local_listener_gate': bool(seen) and not denied and permitted == matched,
            'external_reachability_verified': False, 'production_approved': False}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--allow', action='append', default=[], help='exact proto/address:port exception')
    a = p.parse_args()
    try:
        r = subprocess.run(['/usr/bin/ss', '-H', '-lntu'], capture_output=True, timeout=10,
                           check=True, env={'PATH': '/usr/bin:/bin', 'LC_ALL': 'C'})
        report = audit(r.stdout.decode('ascii'), a.allow)
    except (OSError, ValueError, subprocess.SubprocessError):
        p.exit(2, 'Listener inventory unavailable or invalid. No acceptance.\n')
    print(json.dumps(report, indent=2))
    return 0 if report['local_listener_gate'] else 1


if __name__ == '__main__':
    raise SystemExit(main())
