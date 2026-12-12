#!/usr/bin/env python3
"""Provision dedicated AIONET ID credentials locally; never print passwords."""
import base64
import getpass
import ipaddress
import json
import os
import pathlib
import re
import secrets
import socket
import subprocess
import tempfile
import urllib.parse

ROOT=pathlib.Path("/etc/oly/secrets/id")
CONF=pathlib.Path("/etc/oly/identity.json")
DROP=pathlib.Path("/etc/systemd/system/oly-id.service.d/90-aionet-public.conf")
def write(path,data,mode):
    if path.is_symlink():raise SystemExit("Refusing symlink: "+str(path))
    fd,name=tempfile.mkstemp(dir=path.parent)
    try:
        with os.fdopen(fd,"w") as f:
            os.fchmod(f.fileno(),mode);f.write(data);f.flush();os.fsync(f.fileno())
        os.replace(name,path)
    finally:
        if os.path.exists(name):os.unlink(name)
def read(path):
    if path.is_symlink() or not path.is_file() or path.stat().st_uid!=0 or path.stat().st_mode&0o077:
        raise SystemExit("Unsafe or absent secret: "+str(path))
    return path.read_text().strip()
def sql(text):
    p=subprocess.run(["runuser","-u","postgres","--","psql","-X","-q","-p","55432","-d","aionet","-v","ON_ERROR_STOP=1"],input=text,text=True,stdout=subprocess.DEVNULL,stderr=subprocess.PIPE)
    if p.returncode:raise SystemExit("Identity database provisioning failed; inspect PostgreSQL role and schema locally.")
def main():
    import sys
    if os.geteuid()!=0:raise SystemExit("root required")
    if sys.argv[1:] not in ([],["--configured"]):raise SystemExit("Usage: configure_aionet_id.py [--configured]")
    configured=bool(sys.argv[1:])
    if CONF.exists():
        if CONF.is_symlink():raise SystemExit("Unsafe config")
        cfg=json.loads(CONF.read_text())
        if cfg.get("origin")!="https://aionet.ru" or cfg.get("listen")!="127.0.0.1:8083":raise SystemExit("Existing ID configuration differs; refusing to overwrite")
        for name in ("postgres_dsn","otp_key","smtp_password"):read(ROOT/name)
    else:
        if configured:raise SystemExit("SMTP not configured")
        if not sys.stdin.isatty():raise SystemExit("Use an interactive root terminal for SMTP setup")
        host=input("SMTP host (implicit TLS, port 465): ").strip().lower()
        sender=input("Sender email: ").strip()
        user=input("SMTP login [sender email]: ").strip() or sender
        pw=getpass.getpass("SMTP app password: ")
        if not re.fullmatch(r"[a-z0-9][a-z0-9.-]{1,251}[a-z0-9]",host) or "." not in host or ".." in host or not re.fullmatch(r"[^\s@<>]+@[^\s@<>]+",sender) or not user or not pw or any(x in user+pw+sender for x in "\r\n\x00"):
            raise SystemExit("Invalid SMTP settings")
        cfg=dict(listen="127.0.0.1:8083",origin="https://aionet.ru",postgres_role="oly_identity",postgres_dsn_file="/run/credentials/oly-id.service/postgres_dsn",otp_key_file="/run/credentials/oly-id.service/otp_key",smtp_host=host,smtp_user=user,smtp_password_file="/run/credentials/oly-id.service/smtp_password",smtp_from=sender,parallel=4)
        source=urllib.parse.urlsplit(read(pathlib.Path("/etc/oly/secrets/search/postgres_dsn")))
        if source.hostname!="127.0.0.1" or source.port!=55432 or source.path!="/aionet" or source.scheme not in ("postgres","postgresql"):raise SystemExit("Unexpected PostgreSQL target")
        ROOT.mkdir(mode=0o700,exist_ok=True)
        if ROOT.is_symlink() or ROOT.stat().st_uid!=0:raise SystemExit("Unsafe secret directory")
        os.chmod(ROOT,0o700)
        password=secrets.token_hex(32)
        if (ROOT/"postgres_dsn").exists():
            old=urllib.parse.urlsplit(read(ROOT/"postgres_dsn"))
            candidate=urllib.parse.unquote(old.password or "")
            if old.username!="oly_identity" or old.hostname!=source.hostname or old.port!=source.port or old.path!=source.path or old.query!=source.query or not re.fullmatch(r"[0-9a-f]{64}",candidate):raise SystemExit("Unexpected existing ID DSN; refusing to rotate")
            password=candidate
        # Resolve the SMTP endpoint before provisioning. A TLS hostname is still verified by Go.
        socket.getaddrinfo(host,465,type=socket.SOCK_STREAM)
        role_sql=pathlib.Path("deploy/db/identity_role.sql").read_text()
        role_sql=role_sql.replace("CREATE ROLE oly_identity NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;","DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_identity') THEN CREATE ROLE oly_identity NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS; END IF; END $$;")
        role_sql=role_sql.replace("COMMIT;","ALTER ROLE oly_identity LOGIN PASSWORD '"+password+"'; GRANT CONNECT ON DATABASE aionet TO oly_identity; COMMIT;")
        sql(role_sql)
        dsn=urllib.parse.urlunsplit((source.scheme,"oly_identity:"+password+"@127.0.0.1:55432",source.path,source.query,""))
        write(ROOT/"postgres_dsn",dsn+"\n",0o600)
        if not (ROOT/"otp_key").exists():write(ROOT/"otp_key",base64.urlsafe_b64encode(secrets.token_bytes(32)).decode().rstrip("=")+"\n",0o600)
        else:read(ROOT/"otp_key")
        write(ROOT/"smtp_password",pw+"\n",0o600)
        write(CONF,json.dumps(cfg,indent=2)+"\n",0o644)
    # Refresh the narrowly allowlisted provider addresses on every installation.
    addresses=set()
    for item in socket.getaddrinfo(cfg["smtp_host"],465,type=socket.SOCK_STREAM):
        ip=ipaddress.ip_address(item[4][0])
        if not ip.is_global:raise SystemExit("SMTP must resolve to public addresses")
        addresses.add(str(ip))
    if not addresses:raise SystemExit("SMTP DNS unavailable")
    for line in pathlib.Path("/etc/resolv.conf").read_text().splitlines():
        if line.startswith("nameserver "):
            try:addresses.add(str(ipaddress.ip_address(line.split()[1])))
            except (ValueError,IndexError):pass
    DROP.parent.mkdir(parents=True,exist_ok=True)
    write(DROP,"[Service]\n"+"".join("IPAddressAllow="+ip+"\n" for ip in sorted(addresses)),0o644)
    print("Dedicated identity configuration ready; credentials were not displayed.")
if __name__=="__main__":main()
