#!/usr/bin/env python3
"""Dedicated Debian PostgreSQL cluster bootstrap, loopback TLS only."""
import argparse
import json
import os
import pathlib
import re
import secrets
import subprocess
import sys
sys.path.insert(0,str(pathlib.Path(__file__).resolve().parent))
import bootstrap
import provision
BASE=pathlib.Path('/etc/oly')
PORT=55432
def run(*args,data=None,timeout=120):
    return provision.run(list(args),data=data,timeout=timeout)
def setup(version):
    bootstrap.stopped()
    import pwd,grp
    user=pwd.getpwnam('postgres')
    config=pathlib.Path('/etc/postgresql')/version/'aionet'
    data=pathlib.Path('/var/lib/postgresql')/version/'aionet'
    tls=BASE/'postgres-tls'
    admin=BASE/'secrets'/'postgres-admin.conf'
    if any(x.exists() or x.is_symlink() for x in (config,data,tls,admin)):
        raise ValueError('existing cluster or partial setup: inspect manually')
    bootstrap.secure_dir(BASE)
    bootstrap.secure_dir(BASE/'secrets')
    tls.mkdir(mode=0o755)
    os.chmod(tls,0o755)
    key=tls/'server.key';cert=tls/'server.crt'
    run('/usr/bin/openssl','req','-x509','-newkey','rsa:3072','-nodes','-days','365','-subj','/CN=127.0.0.1','-addext','subjectAltName=IP:127.0.0.1','-addext','basicConstraints=critical,CA:TRUE','-keyout',str(key),'-out',str(cert))
    os.chown(key,0,user.pw_gid);os.chmod(key,0o640);os.chmod(cert,0o644)
    run('/usr/bin/pg_createcluster','--port',str(PORT),'--start-conf=manual',version,'aionet','--','--auth-local=peer','--auth-host=scram-sha-256',timeout=300)
    # Cluster config is normally postgres-owned; verify exact owner and no symlinks.
    for d in (config,config/'conf.d'):
        st=d.lstat()
        if not __import__('stat').S_ISDIR(st.st_mode) or st.st_uid not in (0,user.pw_uid) or st.st_mode&0o022:raise ValueError('unsafe cluster config directory')
    conf=config/'conf.d'
    def config_write(path,raw):
        import tempfile
        fd,tmp=tempfile.mkstemp(dir=path.parent,prefix='.aionet-')
        try:
            with os.fdopen(fd,'wb') as out:
                os.fchown(out.fileno(),user.pw_uid,user.pw_gid);os.fchmod(out.fileno(),0o640);out.write(raw);out.flush();os.fsync(out.fileno())
            os.replace(tmp,path)
        finally:
            if os.path.exists(tmp):os.unlink(tmp)
    raw=f"""listen_addresses = '127.0.0.1'
port = {PORT}
ssl = on
ssl_cert_file = '{cert}'
ssl_key_file = '{key}'
password_encryption = 'scram-sha-256'
shared_buffers = '128MB'
work_mem = '4MB'
maintenance_work_mem = '64MB'
max_connections = 60
log_statement = 'none'
log_min_error_statement = 'panic'
""".encode()
    config_write(conf/'99-aionet.conf',raw)
    config_write(config/'pg_hba.conf',b'local all postgres peer\nlocal all all reject\nhostssl aionet all 127.0.0.1/32 scram-sha-256\nhost all all 0.0.0.0/0 reject\nhost all all ::/0 reject\n')
    password=secrets.token_hex(32)
    profile=f'[aionet_admin]\nhost=127.0.0.1\nport={PORT}\ndbname=aionet\nuser=postgres\npassword={password}\nsslmode=verify-full\nsslrootcert={cert}\nconnect_timeout=5\n'.encode()
    provision.private_secret(admin,profile)
    run('/usr/bin/pg_ctlcluster',version,'aionet','start',timeout=90)
    try:
        cmd=['/usr/sbin/runuser','-u','postgres','--','/usr/bin/psql','-X','-p',str(PORT),'-d','postgres','-v','ON_ERROR_STOP=1']
        run(*cmd,data=("ALTER ROLE postgres PASSWORD '"+password+"';\nCREATE DATABASE aionet;\n").encode())
        env,_,_=provision.admin_profile(str(admin),'aionet_admin')
        result=provision.run(['/usr/bin/psql','-XAt','--no-password','--dbname=service=aionet_admin','-c',"SELECT current_database()||'|'||ssl::text FROM pg_stat_ssl WHERE pid=pg_backend_pid()"],env=env)
        if result.strip()!=b'aionet|true':raise ValueError('TLS probe failed')
    except BaseException:
        run('/usr/bin/pg_ctlcluster',version,'aionet','stop',timeout=90)
        raise
    return {'cluster':'aionet','port':PORT,'admin_profile':str(admin),'tls_verified':True,'public_access_enabled':False}
def main():
    os.umask(0o077)
    a=argparse.ArgumentParser(description=__doc__)
    a.add_argument('mode',choices=('plan','setup'))
    a.add_argument('--version',required=True)
    args=a.parse_args()
    if os.geteuid()!=0 or not re.fullmatch(r'[1-9][0-9]?',args.version):raise ValueError('root and explicit PostgreSQL major required')
    p=bootstrap.payload()
    if not pathlib.Path('/usr/lib/postgresql',args.version,'bin','postgres').is_file():raise ValueError('PostgreSQL major not installed')
    if args.mode=='plan':
        print(json.dumps({'cluster':'aionet','version':args.version,'port':PORT,'listen':'127.0.0.1','applied':False}));return
    provision.confirm('REVIEWED_DEDICATED_POSTGRES_CLUSTER')
    fd=os.open(p.parent.parent/'.install.lock',os.O_CREAT|os.O_RDWR|os.O_NOFOLLOW,0o600)
    try:
        bootstrap.fcntl.flock(fd,bootstrap.fcntl.LOCK_EX|bootstrap.fcntl.LOCK_NB)
        if bootstrap.payload()!=p:raise ValueError('release changed')
        print(json.dumps(setup(args.version)))
    finally:os.close(fd)
if __name__=='__main__':
    try:main()
    except (ValueError,OSError,KeyError,subprocess.SubprocessError):
        print('Cluster setup refused or incomplete; inspect private host state.',file=sys.stderr);sys.exit(1)
