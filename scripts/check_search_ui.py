#!/usr/bin/env python3
"""Read-only local SERP check; verifies cache-busted CSS and product navigation."""
import hashlib
import re
import urllib.request
from urllib.parse import urlencode

opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
base = "http://127.0.0.1:8080"
def get(path):
    with opener.open(base + path, timeout=5) as response:
        body = response.read((2 << 20) + 1)
        if response.status != 200 or len(body) > 2 << 20:
            raise RuntimeError(f"Bad response for {path}")
        return body

def main():
    html = get("/search?" + urlencode({"q": "BMW X5"})).decode("utf-8")
    if 'class="serp-layout"' not in html or '</div><aside class="index-coverage"' not in html:
        raise RuntimeError("SERP sidebar layout missing")
    if 'href="/favicon.svg"' not in html or b"<svg" not in get("/favicon.svg"):
        raise RuntimeError("AIONET favicon missing")
    m = re.search(r'href="(/assets/search[.]css[?]v=([a-f0-9]{64}))"', html)
    if not m:
        raise RuntimeError("Versioned stylesheet missing")
    css = get(m.group(1))
    if hashlib.sha256(css).hexdigest() != m.group(2) or b".serp-layout{display:grid" not in css:
        raise RuntimeError("Stylesheet does not match HTML version")
    page = get("/search?" + urlencode({"type": "products", "q": "BMW X5"})).decode("utf-8")
    if 'name="type" value="products"' not in page:
        raise RuntimeError("Product vertical missing")
    print("SERP sidebar, exact CSS content and product search HTTP 200 verified locally.")
if __name__ == "__main__":
    main()
