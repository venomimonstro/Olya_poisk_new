#!/usr/bin/env python3
"""Provision only the dedicated reviewed aggregate query role if not configured."""
import json
import os
import pathlib
import secrets
import subprocess
import tempfile
import urllib.parse
from crawl_performance_profile import update

CONFIG=pathlib.Path("/etc/oly/search.json")
SECRET=pathlib.Path("/etc/oly/secrets/keystat/postgres_dsn")
DROP=pathlib.Path("/etc/systemd/system/oly-search.service.d/98-keystat.conf")
def write(path,text,mode):
    if path.is_symlink():raise ValueError("unexpected symlink")
    fd,tmp=tempfile.mkstemp(dir=path.parent)
    try:
        with os.fdopen(fd,"w") as out:
            os.fchmod(out.fileno(),mode);out.write(text);out.flush();os.fsync(out.fileno())
        os.replace(tmp,path)
    finally:
        if os.path.exists(tmp):os.unlink(tmp)
def main():
    if os.geteuid()!=0:raise SystemExit("root required")
    config=json.loads(CONFIG.read_text())
    if config.get("wordstat_dsn_file"):
        print("KeyStat: preserving existing configured runtime credential")
        return
    source=urllib.parse.urlsplit(pathlib.Path("/etc/oly/secrets/search/postgres_dsn").read_text().strip())
    if source.hostname!="127.0.0.1" or source.port!=55432 or source.path!="/aionet" or source.scheme not in ("postgres","postgresql"):
        raise SystemExit("Unexpected database target")
    SECRET.parent.mkdir(mode=0o700,exist_ok=True)
    if SECRET.parent.is_symlink() or SECRET.parent.stat().st_uid!=0:raise SystemExit("Unsafe secret directory")
    os.chmod(SECRET.parent,0o700)
    password=secrets.token_hex(32)
    if SECRET.exists() and not SECRET.is_symlink():
        old=urllib.parse.urlsplit(SECRET.read_text().strip())
        if old.username=="oly_wordstat_runtime" and old.hostname==source.hostname and old.port==source.port and old.path==source.path and old.query==source.query:
            candidate=urllib.parse.unquote(old.password or "")
            if len(candidate)==64 and all(x in "0123456789abcdef" for x in candidate):password=candidate
    sql="ALTER ROLE oly_wordstat_runtime LOGIN PASSWORD '"+password+"'; GRANT CONNECT ON DATABASE aionet TO oly_wordstat_runtime;"
    subprocess.run(["runuser","-u","postgres","--","psql","-X","-q","-p","55432","-d","aionet","-v","ON_ERROR_STOP=1"],input=sql,text=True,check=True)
    dsn=urllib.parse.urlunsplit((source.scheme,"oly_wordstat_runtime:"+password+"@127.0.0.1:55432",source.path,source.query,""))
    write(SECRET,dsn+"\n",0o600)
    DROP.parent.mkdir(mode=0o755,exist_ok=True)
    write(DROP,"[Service]\nLoadCredential=wordstat_dsn:"+str(SECRET)+"\n",0o644)
    update(CONFIG,{"wordstat_dsn_file":"/run/credentials/oly-search.service/wordstat_dsn"})
    print("KeyStat credential configured; restart search via installer.")
if __name__=="__main__":main()
