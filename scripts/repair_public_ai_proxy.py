#!/usr/bin/env python3
"""Patch only a reviewed public AIONET IP vhost. Never alter port 8443."""
import ipaddress
import pathlib
import re
import sys

def end_block(s, start):
    level = 0
    quote = None
    escape = False
    comment = False
    for i in range(start, len(s)):
        c = s[i]
        if comment:
            if c == '\n':
                comment = False
            continue
        if escape:
            escape = False
            continue
        if c == '\\':
            escape = True
            continue
        if quote:
            if c == quote:
                quote = None
            continue
        if c in "'\"":
            quote = c
        elif c == '#':
            comment = True
        elif c == '{':
            level += 1
        elif c == '}':
            level -= 1
            if level == 0:
                return i
    raise ValueError('unbalanced nginx config')


ZONE = "aionet_public_ai_fix"
ROUTES = ("/ai", "/ai/", "/ai/chat.js", "/ai/style.css")

def public_blocks(text, ip):
    for m in re.finditer(r"(?m)^[ \t]*server[ \t]*\{", text):
        start = text.index("{", m.start())
        end = end_block(text, start)
        body = text[start+1:end]
        if (re.search(r"(?m)^\s*listen\s+(?:[0-9.]+:)?443\s+ssl(?:\s+[^;]+)?\s*;", body)
            and re.search(r"(?m)^\s*server_name\s+" + re.escape(ip) + r"\s*;", body)):
            yield start, end, body

def repair(text, ip):
    blocks = list(public_blocks(text, ip))
    if len(blocks) != 1:
        raise ValueError("Expected one public IP preview vhost")
    start, end, body = blocks[0]
    # Only exact locations managed by the dedicated preview are replaced.
    for route in ROUTES:
        matches = list(re.finditer(r"(?m)^[ \t]*location\s*=\s*" + re.escape(route) + r"\s*\{", body))
        if len(matches) > 1:
            raise ValueError("Duplicate exact route: " + route)
        if matches:
            m = matches[0]
            close = end_block(body, body.index("{", m.start()))
            body = body[:m.start()] + body[close+1:]
        extra = ""
        if route in ("/ai", "/ai/"):
            extra = (f"        limit_req zone={ZONE} burst=10 nodelay;\n"
                     "        limit_req_status 429;\n"
                     "        proxy_set_header X-Aionet-Client-IP $remote_addr;\n"
                     "        proxy_read_timeout 145s;\n"
                     "        client_max_body_size 64k;\n")
        body += (f"\n    location = {route} {{\n"
                 "        proxy_pass http://127.0.0.1:8092;\n"
                 f"        proxy_set_header Host {ip};\n"
                 '        proxy_set_header Authorization "";\n'
                 "        access_log off;\n" + extra + "    }\n")
    result = text[:start+1] + body + text[end:]
    zone = f"limit_req_zone $binary_remote_addr zone={ZONE}:1m rate=30r/m;\n"
    if not re.search(r"(?m)^\s*limit_req_zone\s+[^;]*\bzone=" + ZONE + r":", result):
        result = zone + result
    return result

def main():
    ip = str(ipaddress.IPv4Address(sys.argv[1]))
    target = pathlib.Path(sys.argv[2])
    candidates = [pathlib.Path(p) for p in sys.argv[3:]]
    matches = [(p, p.read_text()) for p in candidates if p.is_file() and not p.is_symlink()]
    matches = [(p, s) for p, s in matches if list(public_blocks(s, ip))]
    if len(matches) != 1:
        raise SystemExit("Expected exactly one dedicated public IP vhost across known configuration files; no changes made")
    path, source = matches[0]
    target.write_text(repair(source, ip))
    print(path)

if __name__ == "__main__":
    main()
