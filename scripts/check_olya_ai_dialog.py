#!/usr/bin/env python3
"""Verify real public chat GET/POST and optional paid generation."""
import argparse
import http.client
import ipaddress
import re
import ssl
from html.parser import HTMLParser
from http.cookies import SimpleCookie
from urllib.parse import urlencode

class ChatHTML(HTMLParser):
    def __init__(self):
        super().__init__()
        self.csrf = ""
        self.answer = False
        self.user = False
    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if tag == "input" and a.get("name") == "csrf":
            self.csrf = a.get("value", "")
        if tag == "article":
            cls = a.get("class", "").split()
            if "message" in cls:
                self.answer |= "assistant" in cls
                self.user |= "user" in cls

def check(ip, paid):
    origin = "https://" + ip
    context = ssl.create_default_context() if ip == "aionet.ru" else ssl.create_default_context(cafile="/etc/oly/tls/ip-preview.crt")
    cookie = ""
    def request(method, path, form=None):
        nonlocal cookie
        conn = http.client.HTTPSConnection(ip, 443, context=context, timeout=150)
        headers = {"Accept": "text/html"}
        if cookie:
            headers["Cookie"] = cookie
        body = None
        if form is not None:
            body = urlencode(form)
            headers.update({"Origin": origin, "Content-Type": "application/x-www-form-urlencoded"})
        try:
            conn.request(method, path, body=body, headers=headers)
            response = conn.getresponse()
            for key, value in response.getheaders():
                if key.lower() == "set-cookie":
                    jar = SimpleCookie()
                    jar.load(value)
                    if "__Host-aionet_chat" in jar:
                        cookie = "__Host-aionet_chat=" + jar["__Host-aionet_chat"].value
            raw = response.read((2 << 20) + 1)
            if len(raw) > 2 << 20:
                raise RuntimeError("Unexpected response size")
            return response.status, response.getheader("Location"), raw.decode("utf-8")
        finally:
            conn.close()
    status, _, page = request("GET", "/ai")
    parser = ChatHTML()
    parser.feed(page)
    if status != 200 or not cookie or not re.fullmatch(r"[a-f0-9]{64}", parser.csrf) or "polza" in page.lower():
        raise RuntimeError("Public chat GET/cookie/CSRF/branding check failed")
    print("GET: HTTP 200, session and branding verified.")
    form = {"csrf": parser.csrf, "action": "send", "id": "", "q": "", "consent": "yes"}
    status, _, page = request("POST", "/ai", form)
    if status != 400 or "Введите непустой вопрос" not in page:
        raise RuntimeError(f"Empty POST validation failed: HTTP {status}")
    print("POST: empty question safely rejected, no paid request.")
    if not paid:
        print("Paid generation not requested.")
        return
    form["q"] = "Ответь одним коротким словом: готово."
    status, location, page = request("POST", "/ai", form)
    if status != 303 or not location or not re.fullmatch(r"/ai\?id=[a-f0-9]{32}", location):
        # Do not dump entire HTML or any cookies.
        notices = re.findall(r'<p[^>]*class="notice"[^>]*>([^<]{1,300})</p>', page)
        raise RuntimeError(f"Paid generation failed: HTTP {status}, {'; '.join(notices[:2])}")
    status, _, page = request("GET", location)
    parser = ChatHTML()
    parser.feed(page)
    if status != 200 or not parser.answer or not parser.user:
        raise RuntimeError("Generated conversation could not be reopened")
    print("Paid generation, storage and reopening: verified.")

if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("ip", help="Server IPv4 or aionet.ru")
    p.add_argument("--paid-test", action="store_true", help="Explicitly submit one billable generation; consumes guest quota")
    args = p.parse_args()
    host = args.ip if args.ip == "aionet.ru" else str(ipaddress.IPv4Address(args.ip))
    check(host, args.paid_test)
