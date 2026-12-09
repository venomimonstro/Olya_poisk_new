#!/usr/bin/env python3
"""Initialize a fresh, dedicated authenticated Manticore RT index.
Requires reviewed Manticore >=27.1.5 with SSL/auth and Russian morphology.
Never modifies vendor config, existing data, or public listeners.
"""
import argparse
import base64
import http.client as http_client
import json
import os
import pathlib
import re
import secrets
import socket
import subprocess
import sys
import time

sys.path.insert(0,str(pathlib.Path(__file__).resolve().parent))
import bootstrap
import provision
import index_probe

UNIT='oly-index.service'
CONF=pathlib.Path('/etc/oly/manticore.conf')
DATA=pathlib.Path('/var/lib/oly-index')
LOG=pathlib.Path('/var/log/oly-index')
BIN='/usr/bin/searchd'
ADMIN=pathlib.Path('/etc/oly/secrets/index/admin_password')
USERS={'oly_search':'search','oly_index_writer':'worker','oly_api_search':'api'}
CONFIG=b"""searchd {
 listen = 127.0.0.1:9308:http
 data_dir = /var/lib/oly-index
 pid_file = /run/oly-index/searchd.pid
 log = /var/log/oly-index/searchd.log
 auth = 1
 auth_password_policy = MEDIUM
 auth_password_min_length = 32
 auth_log_level = warning
}
"""
def command(*args, data=None, timeout=60):
    return provision.run(list(args),data=data,timeout=timeout)
def password():
    # Safe SQL literal alphabet and mandatory complexity, 256 random bits.
    return 'Aa1!'+secrets.token_hex(32)
def http(path,body,cred=None,content_type='application/json'):
    c=http_client.HTTPConnection('127.0.0.1',9308,timeout=5)
    headers={'Content-Type':content_type}
    if cred:
        headers['Authorization']='Basic '+base64.b64encode(cred.encode()).decode()
    try:
        c.request('POST',path,body,headers)
        r=c.getresponse();raw=r.read((128<<10)+1)
        if len(raw)>128<<10:raise ValueError('engine response limit')
        return r.status,raw
    finally:c.close()
def sql_error(raw):
    text=raw.decode(errors='replace')[:1024].replace('\n',' ').strip()
    try:
        obj=json.loads(raw)
        if isinstance(obj,dict):text=str(obj.get('error') or obj.get('message') or text)
        elif isinstance(obj,list) and obj and isinstance(obj[0],dict):
            text=str(obj[0].get('error') or obj[0].get('message') or text)
    except (ValueError,TypeError):
        pass
    text=re.sub(r'[^\x20-\x7e\u0400-\u04ff]+',' ',text)[:400].strip()
    return text or 'no response detail'

def sql(statement,cred):
    # The raw HTTP SQL endpoint expects a single statement without a
    # statement terminator (unlike the mysql command-line client).
    statement=statement.strip()
    if statement.endswith(';'):statement=statement[:-1].rstrip()
    if not statement:raise ValueError('empty engine SQL statement')
    code,raw=http('/sql?mode=raw',statement.encode(),cred,'text/plain')
    if code!=200:raise ValueError('engine SQL HTTP '+str(code)+': '+sql_error(raw))
    result=json.loads(raw)
    if not isinstance(result,list) or len(result)!=1 or not isinstance(result[0],dict):
        raise ValueError('invalid engine SQL acknowledgment')
    item=result[0]
    if item.get('warning'):raise ValueError('engine SQL warning')
    if item.get('error'):
        msg=str(item.get('error',''))[:240].replace('\n',' ')
        raise ValueError('engine SQL error: '+msg)
    return item
def query(cred):
    return http('/search',index_probe.body(),cred)
def verify(users,admin):
    for who in (None,'oly_search:invalid-password'):
        code,_=query(who)
        if code!=401:raise ValueError('engine anonymous/invalid authentication not denied')
    for name,pw in users.items():
        code,raw=query(name+':'+pw)
        index_probe.check(code,raw)
    # Fresh empty table only. A harmless nonexistent ID tests actual write
    # denial and writer permission without creating a visible document.
    for name,pw in users.items():
        code,raw=http('/delete',json.dumps({'table':'oly_web','id':1}),name+':'+pw)
        if name=='oly_index_writer':
            if code!=200:raise ValueError('writer delete permission missing')
            obj=json.loads(raw)
            if not isinstance(obj,dict) or obj.get('error') or obj.get('warning'):raise ValueError('writer response invalid')
        elif code!=403:raise ValueError('read-only account can write')
    # The empty index is not yet serving users. A failed permission probe
    # stops setup even if a misconfigured account created an empty probe table.
    for name,pw in users.items():
        info=sql("SHOW PERMISSIONS FOR '"+name+"'",admin)
        if 'data' not in info:raise ValueError('permission inspection missing')
        for stmt in ('CREATE TABLE oly_permission_probe (title text)', 'SHOW USERS'):
            code,_=http('/sql?mode=raw',stmt.encode(),name+':'+pw,'text/plain')
            if code!=403:raise ValueError('runtime schema/admin permission not denied')
def read_index_owned(path,limit=64<<10):
    import pwd,stat
    st=path.lstat();uid=pwd.getpwnam('oly-index').pw_uid
    if not stat.S_ISREG(st.st_mode) or st.st_uid!=uid or st.st_mode&0o077 or st.st_size>limit:
        raise ValueError('invalid index-owned state file')
    fd=os.open(path,os.O_RDONLY|os.O_NOFOLLOW)
    try:
        fst=os.fstat(fd)
        if fst.st_dev!=st.st_dev or fst.st_ino!=st.st_ino or fst.st_uid!=uid or not stat.S_ISREG(fst.st_mode) or fst.st_mode&0o077:
            raise ValueError('index state changed while opening')
        raw=os.read(fd,limit+1)
    finally:os.close(fd)
    if len(raw)>limit:raise ValueError('index state file limit')
    return raw

def auth_store_state(path):
    try:raw=read_index_owned(path).strip()
    except (OSError,KeyError,ValueError):return 'invalid'
    if not raw:return 'empty'
    try:obj=json.loads(raw)
    except (ValueError,TypeError):return 'invalid'
    if obj=={}:return 'empty'
    if not isinstance(obj,dict):return 'invalid'
    if 'version' in obj and (type(obj['version']) is not int or obj['version']<1):return 'invalid'
    # Version-only is Manticore 32.x's pristine store. Any additional
    # persisted field means bootstrap changed the store and must be verified
    # by authenticating with the saved administrator rather than parsed here.
    return 'empty' if set(obj)<= {'version'} else 'nonempty'

def recoverable_prebootstrap_state():
    # Return a fixed diagnostic label only; never expose auth material.
    if not DATA.is_dir() or DATA.is_symlink():return False,'data-dir'
    if not LOG.is_dir() or LOG.is_symlink():return False,'log-dir'
    import pwd
    uid=pwd.getpwnam('oly-index').pw_uid
    for d,label in ((DATA,'data-permissions'),(LOG,'log-permissions')):
        st=d.stat()
        if st.st_uid!=uid or st.st_mode&0o077:return False,label
    # The earlier create-table phase may already have succeeded. Resume
    # permits only the dedicated local index, never an unrelated table.
    try:
        meta=json.loads(read_index_owned(DATA/'manticore.json'))
    except (ValueError,TypeError,OSError,KeyError):return False,'index-metadata-invalid'
    if not isinstance(meta,dict) or meta.get('clusters')!={} or not isinstance(meta.get('indexes'),dict):
        return False,'index-metadata-invalid'
    indexes=meta['indexes']
    if set(indexes)-{'oly_web'}:return False,'unexpected-index'
    allowed={'auth.json','binlog','manticore.json','state.sql'}
    if 'oly_web' in indexes:
        table=DATA/'oly_web'
        if not table.is_dir() or table.is_symlink() or table.stat().st_uid!=uid:
            return False,'index-directory-invalid'
        allowed.add('oly_web')
    extra=set(p.name for p in DATA.iterdir())-allowed
    if extra:return False,'unexpected-data-entry'
    state=DATA/'state.sql'
    if state.exists() and (not state.is_file() or state.stat().st_size!=0):return False,'state-sql-nonempty'
    auth=auth_store_state(DATA/'auth.json')
    if auth=='invalid':return False,'auth-store-invalid'
    return True,'auth-'+auth

def ensure_free(resume=False):
    if resume:
        if pathlib.Path('/run/oly-index').exists():
            raise ValueError('resume blocked: runtime-dir-present')
        ok,reason=recoverable_prebootstrap_state()
        if not ok:raise ValueError('resume blocked: '+reason)
        return reason
    for p in (CONF,DATA,LOG,pathlib.Path('/run/oly-index'),pathlib.Path('/etc/systemd/system')/UNIT,ADMIN):
        if p.exists() or p.is_symlink():raise ValueError('existing or partial index setup')
    # Any listener on the target port (including wildcard) is incompatible.
    with socket.socket(socket.AF_INET,socket.SOCK_STREAM) as s:
        s.bind(('127.0.0.1',9308))
    # Do not touch the packaged daemon; require the operator to stop it.
    for name in ('manticore.service','manticoresearch.service',UNIT):
        result=subprocess.run(['/usr/bin/systemctl','show','-p','ActiveState','-p','LoadState',name],
            env=bootstrap.ENV,stdin=subprocess.DEVNULL,stdout=subprocess.PIPE,stderr=subprocess.DEVNULL,timeout=10,text=True)
        values=dict(line.split('=',1) for line in result.stdout.splitlines() if '=' in line)
        if values.get('ActiveState')!='inactive' or values.get('LoadState') not in ('loaded','not-found') or result.returncode and values.get('LoadState')!='not-found':
            raise ValueError('index daemon not confirmed inactive')
def setup(payload):
    bootstrap.stopped()
    ensure_free()
    ddl=load_schema(payload)
    # Dedicated system identity, refuse preexisting accounts with unsafe groups.
    return prepare(payload,ddl)

def load_schema(payload):
    schema=bootstrap.read(payload/'db/manticore/001_web.sql').decode()
    ddl='\n'.join(line for line in schema.splitlines() if not line.lstrip().startswith('--')).strip()
    if not ddl.startswith('CREATE TABLE IF NOT EXISTS oly_web (') or ddl.count(';')!=1 or not ddl.endswith(';'):
        raise ValueError('unexpected index schema')
    if 'title text stored indexed' not in ddl or 'title text indexed stored' in ddl:
        raise ValueError('invalid Manticore text option order')
    if "morphology='stem_enru'" not in ddl:
        raise ValueError('portable built-in morphology required')
    return ddl

def prepare(payload,ddl):
    import pwd,grp
    try:g=grp.getgrnam('oly-index')
    except KeyError:
        command('/usr/sbin/groupadd','--system','oly-index');g=grp.getgrnam('oly-index')
    try:u=pwd.getpwnam('oly-index')
    except KeyError:
        command('/usr/sbin/useradd','--system','--no-create-home','--home-dir','/nonexistent','--shell','/usr/sbin/nologin','--gid','oly-index','oly-index')
        u=pwd.getpwnam('oly-index')
    if not 0<u.pw_uid<1000 or not 0<g.gr_gid<1000 or u.pw_gid!=g.gr_gid or u.pw_shell not in ('/usr/sbin/nologin','/sbin/nologin','/bin/false'):
        raise ValueError('unsafe index identity')
    for name,path in USERS.items():
        dest=pathlib.Path('/etc/oly/secrets')/path/'index_password'
        if dest.exists() or dest.is_symlink():raise ValueError('existing index credential')
    bootstrap.atomic(CONF,CONFIG,0o644)
    bootstrap.atomic(pathlib.Path('/etc/systemd/system')/UNIT,bootstrap.read(payload/'deploy/systemd'/UNIT),0o644)
    command('/usr/bin/systemctl','daemon-reload')
    admin_pw=password();users={n:password() for n in USERS}
    provision.private_secret(ADMIN,(admin_pw+'\n').encode())
    for name,pw in users.items():
        provision.private_secret(pathlib.Path('/etc/oly/secrets')/USERS[name]/'index_password',(pw+'\n').encode())
    return initialize(ddl,admin_pw,users)

def saved_password(path):
    bootstrap.secure_dir(path.parent)
    raw=bootstrap.read(path,256)
    if path.stat().st_mode&0o077 or not re.fullmatch(rb'Aa1![0-9a-f]{64}\n',raw):
        raise ValueError('invalid saved index credential')
    return raw.decode().strip()

def reset_index_failed():
    # systemd garbage-collects inactive units. Querying the unit loads its
    # definition; an inactive unit has no failed state to reset.
    result=subprocess.run(['/usr/bin/systemctl','show','--property=LoadState','--property=ActiveState',UNIT],
        env=bootstrap.ENV,stdin=subprocess.DEVNULL,stdout=subprocess.PIPE,stderr=subprocess.PIPE,
        timeout=10,check=True,text=True)
    state=dict(line.split('=',1) for line in result.stdout.splitlines() if '=' in line)
    if state.get('LoadState')!='loaded':
        raise ValueError('index unit definition not loaded')
    if state.get('ActiveState')=='failed':
        command('/usr/bin/systemctl','reset-failed',UNIT)
    elif state.get('ActiveState')!='inactive':
        raise ValueError('index unit not inactive')

def reconcile_unit(unit_path,expected):
    current=bootstrap.read(unit_path)
    if current==expected:
        reset_index_failed()
        return
    text=current.decode(errors='strict')
    required=(
        'Description=AIONET dedicated private Manticore index',
        'User=oly-index',
        'Group=oly-index',
        'ExecStart=/usr/bin/searchd --config /etc/oly/manticore.conf --nodetach',
        'StateDirectory=oly-index',
        'RuntimeDirectory=oly-index',
        'LogsDirectory=oly-index',
        'NoNewPrivileges=yes',
        'ProtectSystem=strict',
        'InaccessiblePaths=/etc/oly/secrets',
        'IPAddressDeny=any',
        'IPAddressAllow=localhost',
    )
    if any(x not in text for x in required):
        raise ValueError('existing index unit is not a trusted AIONET unit')
    exec_lines=[line for line in text.splitlines() if line.startswith('Exec')]
    if exec_lines!=['ExecStart=/usr/bin/searchd --config /etc/oly/manticore.conf --nodetach']:
        raise ValueError('unexpected executable directive in index unit')
    bootstrap.atomic(unit_path,expected,0o644)
    command('/usr/bin/systemctl','daemon-reload')
    reset_index_failed()

def resume(payload):
    phase='stopped-services'
    try:
        bootstrap.stopped()
        phase='recoverable-state'
        state=ensure_free(resume=True)
        # Recovery is intentionally driven by the currently reviewed checkout
        # containing this script, not by the previously activated payload that
        # caused the interrupted first install.
        recovery_root=pathlib.Path(__file__).resolve().parents[1]
        phase='recovery-root'
        bootstrap.secure_dir(recovery_root)
        phase='config-match'
        if bootstrap.read(CONF)!=CONFIG:raise ValueError('prepared index config differs')
        expected_unit=bootstrap.read(recovery_root/'deploy/systemd'/UNIT)
        phase='unit-migrate'
        unit_path=pathlib.Path('/etc/systemd/system')/UNIT
        reconcile_unit(unit_path,expected_unit)
        phase='saved-admin-credential'
        admin_pw=saved_password(ADMIN)
        phase='saved-runtime-credentials'
        users={name:saved_password(pathlib.Path('/etc/oly/secrets')/path/'index_password') for name,path in USERS.items()}
        phase='schema-load'
        ddl=load_schema(recovery_root)
        phase='initialize'
        return initialize(ddl,admin_pw,users,auth_state=state)
    except (ValueError,OSError,KeyError,subprocess.SubprocessError) as e:
        msg=str(e)
        if msg.startswith('resume blocked:'):print(msg,file=sys.stderr,flush=True)
        else:print('Index resume failed at: '+phase,file=sys.stderr,flush=True)
        raise

def bootstrap_admin(admin_pw):
    data=('oly_admin\n'+admin_pw+'\n'+admin_pw+'\n').encode()
    try:
        p=subprocess.run(['/usr/sbin/runuser','-u','oly-index','--',BIN,'--config',str(CONF),'--auth-non-interactive'],
            input=data,stdout=subprocess.PIPE,stderr=subprocess.PIPE,timeout=30,check=False,env=bootstrap.ENV)
    except subprocess.TimeoutExpired:
        return False
    if p.returncode:
        raw=(p.stderr+b'\n'+p.stdout).decode(errors='replace').replace(admin_pw,'[REDACTED]')
        if raw.strip():print('Manticore bootstrap returned nonzero; verifying persisted auth after restart.',file=sys.stderr,flush=True)
        return False
    return True

def admin_ready(admin):
    try:
        result=sql("SHOW USERS",admin)
        return isinstance(result,dict) and 'data' in result
    except (ValueError,OSError,http_client.HTTPException,json.JSONDecodeError):
        return False


def flatten_strings(value):
    out=[]
    if isinstance(value,str):out.append(value)
    elif isinstance(value,dict):
        for v in value.values():out.extend(flatten_strings(v))
    elif isinstance(value,list):
        for v in value:out.extend(flatten_strings(v))
    return out

def validate_show_create(result):
    strings=flatten_strings(result)
    ddl=next((s for s in strings if 'create table' in s.lower() and 'oly_web' in s.lower()),None)
    if not ddl:raise ValueError('SHOW CREATE TABLE did not return oly_web definition')
    normalized=' '.join(ddl.lower().replace('`','').replace('\n',' ').split())
    fields=('document_id','site_id','host','active_hint','revision_digest','title','headings','body','url','snippet')
    missing=[name for name in fields if not re.search(r'(^|[ ( ,])'+re.escape(name)+r'([ ,)])',normalized)]
    if missing:raise ValueError('SHOW CREATE TABLE missing required fields')
    if 'title text' not in normalized or 'headings text' not in normalized or 'body text' not in normalized:
        raise ValueError('SHOW CREATE TABLE missing required indexed text columns')
    if 'url text' not in normalized or 'snippet text' not in normalized:
        raise ValueError('SHOW CREATE TABLE missing required stored text columns')
    return True

def validate_table_settings(result):
    data=result.get('data') if isinstance(result,dict) else None
    if not isinstance(data,list) or not data:raise ValueError('SHOW TABLE SETTINGS returned no data')
    values=[]
    for row in data:
        if not isinstance(row,dict):raise ValueError('invalid SHOW TABLE SETTINGS row')
        lower={str(k).lower():v for k,v in row.items()}
        if str(lower.get('variable_name','')).lower()=='settings':values.append(str(lower.get('value','')))
    if len(values)!=1:raise ValueError('SHOW TABLE SETTINGS missing settings row')
    settings='\n'.join(values).lower()
    compact=re.sub(r'\s*=\s*','=',settings)
    compact=re.sub(r'[ \t]+',' ',compact)
    if not re.search(r'(^|\n)morphology=(stem_enru|stem_en\s*,\s*stem_ru)(\n|$)',compact):
        raise ValueError('runtime morphology setting missing')
    if not re.search(r'(^|\n)index_exact_words=1(\n|$)',compact):
        raise ValueError('runtime exact-word setting missing')
    if not re.search(r'(^|\n)index_field_lengths=1(\n|$)',compact):
        raise ValueError('runtime field-length setting missing')
    return True
def initialize(ddl,admin_pw,users,auth_state='auth-empty'):
    phase='start-service'
    try:
        command('/usr/bin/systemctl','start',UNIT)
        phase='wait-authenticated-listener'
        deadline=time.monotonic()+30
        while True:
            try:
                code,_=query(None)
                if code==401:break
                raise ValueError('engine started without authentication')
            except (OSError,http_client.HTTPException):
                if time.monotonic()>=deadline:raise ValueError('engine readiness timeout')
                time.sleep(.5)
        admin='oly_admin:'+admin_pw
        phase='detect-administrator'
        ready=admin_ready(admin)
        if auth_state=='auth-nonempty':
            if not ready:raise ValueError('existing auth store does not accept saved administrator')
        elif auth_state=='auth-empty':
            if ready:raise ValueError('empty auth state unexpectedly accepts administrator')
            phase='bootstrap-administrator'
            # Native bootstrap: password is passed exclusively through stdin.
            acknowledged=bootstrap_admin(admin_pw)
            # Manticore 32 can persist auth successfully but time out waiting
            # for the daemon reload acknowledgement under systemd. Always
            # verify persisted state; restart is safe before any index exists.
            if not acknowledged or not admin_ready(admin):
                command('/usr/bin/systemctl','restart',UNIT)
                deadline=time.monotonic()+20
                while time.monotonic()<deadline and not admin_ready(admin):time.sleep(.5)
                if not admin_ready(admin):raise ValueError('administrator unavailable after bootstrap/restart')
        else:raise ValueError('invalid recovery auth state')
        phase='create-index-schema'
        # SHOW TABLES uses the live engine, not merely the on-disk files.
        tables=sql('SHOW TABLES',admin).get('data')
        if not isinstance(tables,list) or any(not isinstance(row,dict) for row in tables):
            raise ValueError('invalid table inventory')
        names={str(row.get('Index',row.get('Table',row.get('index',row.get('table',''))))) for row in tables}
        if names-{'oly_web'}:raise ValueError('unexpected tables in dedicated index')
        if 'oly_web' not in names:
            try:sql(ddl,admin)
            except ValueError as e:
                print(str(e),file=sys.stderr,flush=True)
                raise
        phase='verify-index-schema'
        try:
            validate_show_create(sql('SHOW CREATE TABLE oly_web',admin))
            validate_table_settings(sql('SHOW TABLE oly_web SETTINGS',admin))
            code,raw=query(admin)
            if code!=200:raise ValueError('index search probe HTTP '+str(code)+': '+sql_error(raw))
            if index_probe.check(code,raw)!=0:raise ValueError('initial installation requires an empty index')
        except ValueError as e:
            print(str(e),file=sys.stderr,flush=True)
            raise
        phase='create-runtime-users'
        for name,pw in users.items():
            try:sql("CREATE USER '"+name+"' IDENTIFIED BY '"+pw+"'",admin)
            except ValueError as e:
                if 'already exists' not in str(e).lower():raise
            sql("GRANT read ON 'oly_web' TO '"+name+"'",admin)
            if name=='oly_index_writer':sql("GRANT write ON 'oly_web' TO '"+name+"'",admin)
        phase='verify-permissions'
        verify(users,admin)
        return {'index':'oly_web','authenticated':True,'reader_write_denied':True,'index_started':True,'public_access_enabled':False}
    except BaseException as e:
        # Do not log SQL containing passwords or raw tokens. Fixed phase and
        # exception class are safe for other stages.
        print('Index stage error type: '+type(e).__name__,file=sys.stderr,flush=True)
        # Preserve partial data and secrets for diagnosis.
        try:command('/usr/bin/systemctl','stop',UNIT)
        except (OSError,ValueError,subprocess.SubprocessError):pass
        print('Index initialization failed at: '+phase,file=sys.stderr,flush=True)
        raise
def main():
    os.umask(0o077)
    a=argparse.ArgumentParser(description=__doc__)
    a.add_argument('mode',choices=('plan','setup','resume'))
    args=a.parse_args()
    if os.geteuid()!=0:raise ValueError('root required')
    p=bootstrap.payload()
    version=command(BIN,'--version').decode(errors='replace')
    m=re.search(r'Manticore\s+([0-9]+)\.([0-9]+)\.([0-9]+)',version)
    if not m or tuple(map(int,m.groups()))<(27,1,5):raise ValueError('native authentication requires supported engine version')
    if args.mode=='plan':
        print(json.dumps({'version':m.group(0),'listen':'127.0.0.1:9308','users':list(USERS),'applied':False}));return
    provision.confirm('REVIEWED_EMPTY_LOCAL_AUTHENTICATED_INDEX')
    fd=os.open(p.parent.parent/'.install.lock',os.O_CREAT|os.O_RDWR|os.O_NOFOLLOW,0o600)
    try:
        bootstrap.fcntl.flock(fd,bootstrap.fcntl.LOCK_EX|bootstrap.fcntl.LOCK_NB)
        if bootstrap.payload()!=p:raise ValueError('active release changed')
        print(json.dumps(resume(p) if args.mode=='resume' else setup(p)))
    finally:os.close(fd)
if __name__=='__main__':
    try:main()
    except (ValueError,OSError,KeyError,TypeError,subprocess.SubprocessError,http_client.HTTPException):
        print('Index setup refused or incomplete; inspect protected host state.',file=sys.stderr);sys.exit(1)
