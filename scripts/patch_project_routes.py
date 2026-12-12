#!/usr/bin/env python3
"""Add only exact public KeyStat and analytics asset locations to known vhosts."""
import ipaddress
import pathlib
import re
import sys
from repair_public_ai_proxy import public_blocks,end_block

def patch(text,host):
    blocks=list(public_blocks(text,host))
    if len(blocks)!=1:raise ValueError("Expected one exact public vhost for "+host)
    start,end,body=blocks[0]
    for route in ("/keystat","/wordstat","/assets/project-analytics.js","/favicon.svg","/maps","/assets/maps.js","/assets/maps.css"):
        matches=list(re.finditer(r"(?m)^[ \t]*location\s*=\s*"+re.escape(route)+r"\s*\{",body))
        if len(matches)>1:raise ValueError("Duplicate exact route")
        if matches:
            m=matches[0];close=end_block(body,body.index("{",m.start()));body=body[:m.start()]+body[close+1:]
        body+=("\n    location = "+route+" {\n"
               "        proxy_pass http://127.0.0.1:8080;\n"
               "        proxy_set_header Host "+host+";\n"
               '        proxy_set_header X-Aionet-Edge "";\n'
               '        proxy_set_header Authorization "";\n'
               "        access_log off;\n    }\n")
    return text[:start+1]+body+text[end:]
def main():
    host=sys.argv[1]
    if host!="aionet.ru":host=str(ipaddress.IPv4Address(host))
    src,dst=map(pathlib.Path,sys.argv[2:])
    if src.is_symlink():raise ValueError("Unexpected symlink")
    dst.write_text(patch(src.read_text(),host))
if __name__=="__main__":main()
