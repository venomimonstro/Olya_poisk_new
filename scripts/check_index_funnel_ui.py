#!/usr/bin/env python3
"""Private authenticated UI acceptance, never log credentials or page content."""
import base64
import http.client
import ipaddress
import pathlib
import ssl
import sys
ip=str(ipaddress.IPv4Address(sys.argv[1]))
auth="Basic "+base64.b64encode(("operator:"+pathlib.Path("/etc/oly/secrets/source-admin/ui_password").read_text().strip()).encode()).decode()
context=ssl.create_default_context(cafile="/etc/oly/tls/ip-preview.crt")
for path,markers in (("/index-stats",("Доменов в базе обнаружения","Страниц в поисковом индексе","Динамика за последние 48 часов")),("/",("Статистика индекса","Сайты с публикациями"))):
    conn=http.client.HTTPSConnection(ip,8443,context=context,timeout=12)
    try:
        conn.request("GET",path,headers={"Authorization":auth})
        r=conn.getresponse();body=r.read(524289)
        if r.status!=200 or len(body)>524288 or any(m.encode() not in body for m in markers):raise SystemExit(f"Private index statistics check failed: {path} HTTP {r.status}")
        print(path,"HTTP 200, counters present")
    finally:conn.close()
