#!/usr/bin/env python3
"""Join already configured explicit IPv4 listeners, never add unrelated binds."""
import ipaddress
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parents[1]

def render(template, effective, ip, port):
    ip = str(ipaddress.IPv4Address(ip))
    if port not in (80,443):
        raise ValueError("Unsupported port")
    expected = "    listen 80;" if port == 80 else "    listen 443 ssl;"
    if template.count(expected) != 1:
        raise ValueError("Unexpected vhost template")
    # Nginx chooses the local address:port before matching server_name.
    # Match only actual literal listen directives on the two known endpoints.
    # Do not create explicit-address groups if they did not already exist.
    extra = []
    for addr in dict.fromkeys(("127.0.0.1", ip)):
        if re.search(r"(?m)^[ \t]*listen[ \t]+" + re.escape(addr) + ":" + str(port) + r"(?=[ \t;])", effective):
            extra.append(f"    listen {addr}:{port}" + (" ssl;" if port == 443 else ";"))
    return template.replace(expected, "\n".join([expected] + extra), 1)

def main():
    ip, conf, output = sys.argv[1:]
    text = pathlib.Path(conf).read_text()
    for protocol, port in (("http",80),("https",443)):
        template=(ROOT / "deploy" / "nginx" / f"aionet-domain-{protocol}.conf").read_text()
        (pathlib.Path(output) / f"domain-{protocol}.generated").write_text(render(template,text,ip,port))

if __name__ == "__main__":
    main()
