#!/usr/bin/env python3
"""Download the fixed CC release via its published HTTPS endpoints."""
import pathlib
import shutil
import subprocess
import sys
import time

FILENAME = "cc-main-2026-sep-oct-nov-domain-vertices.txt.gz"
KEY = "projects/hyperlinkgraph/cc-main-2026-sep-oct-nov/domain/" + FILENAME
MIRRORS = ("https://data.commoncrawl.org/", "https://ds5q9oxwqwsfj.cloudfront.net/")
MIN_SIZE = 900 * (1 << 20)
MAX_SIZE = 1_300_000_000
TRANSIENT = {408, 500, 502, 503, 504}
NETWORK = {5, 6, 7, 18, 28, 52, 55, 56, 92}

def validate(path):
    if path.is_symlink() or not path.is_file() or not MIN_SIZE <= path.stat().st_size <= MAX_SIZE:
        raise ValueError("Unexpected archive file or size")
    with path.open("rb") as src:
        if src.read(2) != b"\x1f\x8b":
            raise ValueError("Not a gzip archive")
    subprocess.run(["nice", "-n", "15", "gzip", "-t", str(path)], check=True, timeout=1800)

def transfer(url, part):
    # Keep partial transfers separate by endpoint. Never append bytes
    # from a different mirror to an unverified partial transfer.
    if part.is_symlink() or (part.exists() and not part.is_file()):
        raise ValueError("Unexpected partial file")
    if part.exists() and part.stat().st_size > MAX_SIZE:
        raise ValueError("Partial file exceeds size limit")
    command = ["curl", "--disable", "--fail", "--show-error", "--silent",
               "--proto", "=https", "--connect-timeout", "15",
               "--max-time", "7200", "--speed-limit", "1024", "--speed-time", "60",
               "--max-filesize", str(MAX_SIZE), "--continue-at", "-",
               "--output", str(part), "--write-out", "%{http_code}", url]
    result = subprocess.run(command, stdout=subprocess.PIPE, text=True, timeout=7260)
    status = int(result.stdout.strip()) if result.stdout.strip().isdigit() else 0
    return result.returncode, status

def download(archive):
    archive = pathlib.Path(archive)
    if archive.name != FILENAME or archive.is_symlink():
        raise ValueError("Unexpected archive name or symlink")
    if archive.exists():
        validate(archive)
        print("Verified existing archive:", archive, flush=True)
        return
    if shutil.disk_usage(archive.parent).free < 4 * (1 << 30):
        raise ValueError("At least 4 GiB free disk required before download")
    for index, base in enumerate(MIRRORS):
        part = archive.with_name(archive.name + ".mirror-" + str(index) + ".part")
        for attempt in range(2):
            if part.exists() and part.stat().st_size >= MIN_SIZE:
                # A transfer may have finished before its process was stopped.
                try:
                    validate(part)
                except (ValueError, subprocess.CalledProcessError):
                    pass
                else:
                    part.replace(archive)
                    print("Recovered verified archive:", archive, flush=True)
                    return
            print(f"Download {index+1}/{len(MIRRORS)}, attempt {attempt+1}: {base}", flush=True)
            code, status = transfer(base + KEY, part)
            print(f"curl={code} HTTP={status}", flush=True)
            if code == 0 and status in (200, 206):
                validate(part)
                part.replace(archive)
                print("Verified archive:", archive, flush=True)
                return
            if status in (401, 403, 429):
                raise RuntimeError(f"Provider access/rate restriction HTTP {status}; stop and respect provider policy")
            if status == 416 or code == 33:
                # An invalid resume offset: do not retry against a different
                # object or silently discard a partial file.
                raise RuntimeError(f"Resume rejected; inspect partial file {part}")
            if status not in TRANSIENT and not (status in (0, 200, 206) and code in NETWORK):
                raise RuntimeError(f"Unexpected download failure: curl={code} HTTP={status}")
            if attempt == 0:
                time.sleep(15)
        # A transient outage may affect one published endpoint only.
        if index + 1 < len(MIRRORS):
            print("Temporary endpoint failure; trying official alternate URL.", flush=True)
            time.sleep(15)
    raise RuntimeError("All official endpoints temporarily unavailable; partial files retained. Retry later or copy the official archive to " + str(archive))

if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit("Usage: download_commoncrawl_ru.py ARCHIVE")
    try:
        download(sys.argv[1])
    except (ValueError, OSError, RuntimeError, subprocess.SubprocessError) as exc:
        raise SystemExit(str(exc))
