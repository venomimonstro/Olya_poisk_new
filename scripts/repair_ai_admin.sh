#!/usr/bin/env bash
# Repair the private Olya AI admin runtime without replacing the search/nginx stack.
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]] || { echo "Run as root" >&2; exit 1; }
IP=$(python3 -c 'import ipaddress,sys; print(ipaddress.IPv4Address(sys.argv[1]))' "${1:?usage: repair_ai_admin.sh SERVER_IPV4}")
export GOTOOLCHAIN=local GOWORK=off GOENV=off CGO_ENABLED=1 GOFLAGS=-mod=readonly SYSTEMD_PAGER=cat
CERT=/etc/oly/tls/ip-preview.crt
test -f "$CERT"
test -f /etc/oly/secrets/source-admin/ui_password
test -f /etc/oly/secrets/source-admin/postgres_dsn
openssl x509 -in "$CERT" -noout -checkip "$IP"
BUILD=$(mktemp -d)
BACKUP="/root/aionet-ai-admin-backup-$(date +%Y%m%d-%H%M%S)-$$"
mkdir -m 700 "$BACKUP"
SUCCESS=0
restore(){
 rc=$?
 trap - EXIT
 if [[ $SUCCESS == 0 ]]; then
   set +e
   echo "AI admin repair failed." >&2
   journalctl -u oly-chat.service -u oly-source-admin.service -n 80 --no-pager >&2
   if [[ -f "$BACKUP/aionet-ip.conf" ]]; then
     cp -a "$BACKUP/aionet-ip.conf" /etc/nginx/conf.d/aionet-ip.conf
     nginx -t && systemctl reload nginx
   fi
   if [[ -f "$BACKUP/oly-chat" ]]; then
     install -o root -g root -m 0555 "$BACKUP/oly-chat" /usr/local/lib/aionet/oly-chat
     systemctl restart oly-chat.service
   fi
 fi
 rm -rf "$BUILD"
 exit "$rc"
}
trap restore EXIT
echo "=== TEST AND BUILD OLYA AI ==="
go test -count=1 -tags olyzstd ./internal/olychat ./internal/ai ./internal/runtimecfg ./internal/sourceadmin
go build -trimpath -tags olyzstd -o "$BUILD/oly-chat" ./cmd/oly-chat
echo "=== ENSURE CHAT SCHEMA ==="
NEED=$(runuser -u postgres -- psql -X -p 55432 -d aionet -Atqc "SELECT CASE WHEN to_regclass('ai.chat_settings') IS NOT NULL AND EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_chat') THEN 0 ELSE 1 END")
if [[ "$NEED" == "1" ]]; then
  runuser -u postgres -- pg_dump -h /var/run/postgresql -p 55432 -d aionet -Fc > "$BACKUP/aionet.dump"
  pg_restore --list "$BACKUP/aionet.dump" >/dev/null
  env -i PATH=/usr/local/bin:/usr/bin:/bin LANG=C.UTF-8 \
    PGSERVICE=aionet_admin PGSERVICEFILE=/etc/oly/secrets/postgres-admin.conf \
    OLY_MIGRATION_CONFIRM=REVIEWED_BACKUP_AND_MAINTENANCE python3 scripts/migrate.py --apply
fi
if ! id oly-chat >/dev/null 2>&1; then
  useradd --system --user-group --no-create-home --shell /usr/sbin/nologin oly-chat
fi
install -d -o root -g root -m 0700 /etc/oly/secrets/chat
python3 - <<'PY'
import os,pathlib,secrets,subprocess,tempfile,urllib.parse
src=urllib.parse.urlsplit(pathlib.Path('/etc/oly/secrets/source-admin/postgres_dsn').read_text().strip())
if src.hostname!='127.0.0.1' or src.port!=55432 or src.path!='/aionet':
    raise SystemExit('Unexpected PostgreSQL target')
p=pathlib.Path('/etc/oly/secrets/chat/postgres_dsn')
password=''
if p.exists():
    cur=urllib.parse.urlsplit(p.read_text().strip())
    if cur.username=='oly_chat' and cur.hostname==src.hostname and cur.port==src.port and cur.path==src.path and cur.query==src.query:
        password=urllib.parse.unquote(cur.password or '')
if len(password)!=64 or any(c not in '0123456789abcdef' for c in password):
    password=secrets.token_hex(32)
sql="BEGIN; ALTER ROLE oly_chat LOGIN PASSWORD '"+password+"'; GRANT CONNECT ON DATABASE aionet TO oly_chat; COMMIT;\n"
subprocess.run(['runuser','-u','postgres','--','psql','-X','-q','-p','55432','-d','aionet','-v','ON_ERROR_STOP=1'],input=sql,text=True,check=True)
dsn=urllib.parse.urlunsplit((src.scheme,'oly_chat:'+password+'@'+src.hostname+':'+str(src.port),src.path,src.query,''))
fd,tmp=tempfile.mkstemp(dir=p.parent)
try:
    with os.fdopen(fd,'w') as f:
        os.fchmod(f.fileno(),0o600);f.write(dsn+'\n');f.flush();os.fsync(f.fileno())
    os.replace(tmp,p)
finally:
    if os.path.exists(tmp): os.unlink(tmp)
PY
install -d -o root -g root -m 0755 /usr/local/lib/aionet
if [[ -f /usr/local/lib/aionet/oly-chat ]]; then cp -a /usr/local/lib/aionet/oly-chat "$BACKUP/oly-chat"; fi
install -o root -g root -m 0555 "$BUILD/oly-chat" /usr/local/lib/aionet/oly-chat.new
mv -f /usr/local/lib/aionet/oly-chat.new /usr/local/lib/aionet/oly-chat
printf 'CHAT_ORIGIN=https://%s\nCHAT_ADMIN_ORIGIN=https://%s:8443\n' "$IP" "$IP" > /etc/oly/chat-preview.env
chmod 0600 /etc/oly/chat-preview.env
install -m 0644 deploy/systemd/oly-chat.service /etc/systemd/system/oly-chat.service
systemctl daemon-reload
for unit in oly-chat.service oly-source-admin.service; do
  if systemctl is-failed --quiet "$unit"; then systemctl reset-failed "$unit"; fi
done
systemctl enable oly-chat.service
systemctl restart oly-chat.service
systemctl restart oly-source-admin.service
echo "=== REPAIR EXACT PRIVATE NGINX ROUTES ==="
CONF=/etc/nginx/conf.d/aionet-ip.conf
if [[ -f "$CONF" ]]; then
 cp -a "$CONF" "$BACKUP/aionet-ip.conf"
 python3 scripts/repair_ai_proxy.py "$IP" "$CONF" "$BUILD/aionet-ip.conf"
 install -m 0644 "$BUILD/aionet-ip.conf" "$CONF"
 nginx -t
 systemctl reload nginx
fi
echo "=== VERIFY LOCAL AND HTTPS AI ADMIN ==="
python3 - "$IP" "$CERT" <<'PY'
import base64,http.client,pathlib,ssl,sys,time
ip,cert=sys.argv[1:]
auth="Basic "+base64.b64encode(("operator:"+pathlib.Path("/etc/oly/secrets/source-admin/ui_password").read_text().strip()).encode()).decode()
def verify(local,path,marker):
    conn=(http.client.HTTPConnection("127.0.0.1",8092,timeout=15) if local else
          http.client.HTTPSConnection(ip,8443,timeout=15,context=ssl.create_default_context(cafile=cert)))
    try:
        conn.request("GET",path,headers={"Host":ip+":8443","Authorization":auth})
        res=conn.getresponse()
        body=res.read(2*1024*1024)
        valid=res.status==200 and marker.encode() in body
        if path=="/ai-admin":valid=valid and all(x in body for x in (b'<select name="model"',b'<select name="lite_model"',b'<select name="pro_model"',b'id="model-filter"',b'value="save_prompt"'))
        return valid,res.status
    finally:
        conn.close()
for local in (True,False):
    for path,marker in (("/ai-admin","Polza AI"),("/ai-admin/history","История диалогов"),("/ai/chat.js","model-filter")):
        status="unavailable"
        for attempt in range(12):
            try:
                ok,status=verify(local,path,marker)
                if ok:
                    print(("local" if local else "HTTPS"),path,status)
                    break
            except (OSError,http.client.HTTPException) as exc:
                status=type(exc).__name__
            time.sleep(1)
        else:
            raise SystemExit(f"AI route not verified: local={local} path={path} status={status}")
PY
systemctl is-active --quiet oly-chat.service
systemctl is-active --quiet oly-source-admin.service
SUCCESS=1
echo "Olya AI admin is available: https://$IP:8443/ai-admin"
echo "Backup: $BACKUP"
