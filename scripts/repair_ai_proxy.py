#!/usr/bin/env python3
"""Repair exact AI operator routes inside the dedicated IP-preview vhost."""
import ipaddress
import pathlib
import re
import sys

ip = str(ipaddress.IPv4Address(sys.argv[1]))
src, dst = map(pathlib.Path, sys.argv[2:])
text = src.read_text()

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

blocks = []
for m in re.finditer(r'(?m)^[ \t]*server[ \t]*\{', text):
    start = text.index('{', m.start())
    end = end_block(text, start)
    body = text[start+1:end]
    if re.search(r'(?m)^\s*listen\s+8443\s+ssl\s*;', body) and re.search(r'(?m)^\s*server_name\s+'+re.escape(ip)+r'\s*;', body):
        blocks.append((start,end,body))
if len(blocks) != 1:
    raise SystemExit('Expected exactly one reviewed HTTPS operator vhost on 8443')
start,end,body = blocks[0]
for route in ['/ai-admin', '/ai-admin/history', '/ai/style.css', '/ai/chat.js']:
    matches = list(re.finditer(r'(?m)^[ \t]*location\s*=\s*'+re.escape(route)+r'\s*\{', body))
    if len(matches) > 1:
        raise SystemExit('Duplicate AI exact route: '+route)
    if matches:
        m = matches[0]
        close = end_block(body, body.index('{',m.start()))
        body = body[:m.start()]+body[close+1:]
    body += '\n    location = '+route+' {\n        proxy_pass http://127.0.0.1:8092;\n        proxy_set_header Host '+ip+':8443;\n        proxy_set_header Authorization $http_authorization;\n        proxy_read_timeout 145s;\n    }\n'
dst.write_text(text[:start+1]+body+text[end:])
