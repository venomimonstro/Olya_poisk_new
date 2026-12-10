#!/usr/bin/env python3
"""Real HTTPS form verification and optional explicit reviewed-source activation."""
import argparse
import base64
import html.parser
import ipaddress
import pathlib
import ssl
import subprocess
import time
import urllib.parse
import urllib.request
import urllib.error


class Fields(html.parser.HTMLParser):
    def __init__(self):
        super().__init__()
        self.token = ""
        self.visible = []

    def handle_starttag(self, tag, attrs):
        if tag != "input":
            return
        d = dict(attrs)
        if d.get("name") == "csrf" and d.get("value"):
            if self.token and self.token != d["value"]:
                raise ValueError("inconsistent form tokens")
            self.token = d["value"]
        if d.get("name") == "visible":
            self.visible.append(d.get("value", ""))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("ip", type=ipaddress.IPv4Address)
    parser.add_argument("--reviewed-ids", type=int, nargs="+", default=[])
    args = parser.parse_args()
    ids = args.reviewed_ids
    if len(ids) > 50 or len(set(ids)) != len(ids) or any(i < 1 for i in ids):
        parser.error("select up to 50 distinct reviewed source IDs")
    origin = f"https://{args.ip}:8443"
    secret = pathlib.Path("/etc/oly/secrets/source-admin/ui_password").read_text().strip()
    auth = base64.b64encode(("operator:" + secret).encode()).decode()
    ctx = ssl.create_default_context(cafile="/etc/oly/tls/ip-preview.crt")
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), urllib.request.HTTPSHandler(context=ctx))

    def request(path, values=None):
        data = None if values is None else urllib.parse.urlencode(values).encode()
        headers = {"Authorization": "Basic " + auth, "Cache-Control": "no-cache"}
        if data is not None:
            headers.update({"Origin": origin, "Content-Type": "application/x-www-form-urlencoded"})
        req = urllib.request.Request(origin + path, data=data, headers=headers)
        try:
            with opener.open(req, timeout=30) as r:
                body = r.read(524289)
                if len(body) > 524288:
                    raise SystemExit("Admin response too large")
                print(f"{req.get_method()} {path}: HTTP {r.status}", flush=True)
                return r.status, body.decode()
        except urllib.error.HTTPError as e:
            print(f"{req.get_method()} {path}: HTTP {e.code}: {e.read(1024).decode(errors='replace')}", flush=True)
            raise SystemExit(1) from None

    _, body = request("/")
    fields = Fields()
    fields.feed(body)
    if not fields.token:
        raise SystemExit("Admin form token not found")
    status, _ = request("/check-form", [("csrf", fields.token)])
    if status != 204:
        raise SystemExit("POST verification failed")
    if not ids:
        print("Admin form verified; no source policy was changed.")
        return
    selected = []
    for i in ids:
        request("/source?id=" + str(i))
        candidates = [v for v in fields.visible if v.split(":", 1)[0] == str(i)]
        if len(candidates) != 1:
            raise SystemExit(f"Source {i} is not on the first admin page")
        selected.append(candidates[0])
    payload = [("csrf", fields.token), ("action", "start_selected"), ("limit", "100"),
               ("reason", "Reviewed by operator; crawl preview"), ("reviewed", "yes")]
    payload += [("visible", v) for v in fields.visible] + [("selected", v) for v in selected]
    request("/bulk", payload)
    query = """
SELECT o.id,o.origin,o.allowed,o.index_approved,
 (SELECT count(*) FROM crawl.jobs j WHERE j.origin_id=o.id),
 (SELECT count(*) FROM crawl.jobs j WHERE j.origin_id=o.id AND j.state='queued'),
 (SELECT count(*) FROM crawl.jobs j WHERE j.origin_id=o.id AND j.state='leased'),
 (SELECT count(*) FROM crawl.jobs j WHERE j.origin_id=o.id AND j.state='failed'),
 (SELECT count(*) FROM corpus.documents d WHERE d.origin_id=o.id),
 (SELECT count(*) FROM corpus.documents d JOIN corpus.revisions r ON r.id=d.published_revision_id
    WHERE d.origin_id=o.id AND d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved
    AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version)
FROM crawl.origins o WHERE o.id IN (""" + ",".join(map(str, ids)) + ") ORDER BY o.id"

    def snapshot():
        raw = subprocess.check_output(["runuser", "-u", "postgres", "--", "psql", "-XAt",
                                       "-p", "55432", "-d", "aionet", "-F", "|", "-v", "ON_ERROR_STOP=1",
                                       "-c", query], text=True)
        rows = [line.split("|") for line in raw.splitlines() if line]
        print("ID | origin | crawl | index | jobs | queued | leased | failed | docs | published", flush=True)
        print(raw.strip(), flush=True)
        return rows

    rows = snapshot()
    if len(rows) != len(ids) or any(r[2:4] != ["t", "t"] or int(r[4]) == 0 for r in rows):
        raise SystemExit("Activation incomplete: source not approved or no jobs. Check admin journal.")
    for _ in range(12):
        if all(int(r[9]) > 0 for r in rows):
            print("Each reviewed source has a current published document. Search ranking still requires a query test.")
            return
        time.sleep(5)
        rows = snapshot()
    print("Queue confirmed, but publication is not confirmed for every source.")
    subprocess.run(["journalctl", "-u", "oly-crawl", "-u", "oly-worker", "--since", "2 minutes ago", "-n", "30", "--no-pager"], check=False)
    raise SystemExit(2)


if __name__ == "__main__":
    main()
