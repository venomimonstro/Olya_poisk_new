#!/usr/bin/env bash
# Explicit, root-only upgrade of the existing IP preview. No CI or remote execution.
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]] || { echo "Run as root"; exit 1; }
IP=$(python3 -c 'import ipaddress,sys; print(ipaddress.IPv4Address(sys.argv[1]))' "${1:?usage: update_chat_preview.sh SERVER_IPV4}")
export GOTOOLCHAIN=local GOWORK=off GOENV=off CGO_ENABLED=1 GOFLAGS=-mod=readonly
export SYSTEMD_PAGER=cat
CERT=/etc/oly/tls/ip-preview.crt
KEY=/etc/oly/tls/ip-preview.key
CONF=/etc/nginx/conf.d/aionet-ip.conf
test -f "$CERT" && test -f "$KEY" && test -f "$CONF"
test -f /etc/oly/secrets/postgres-admin.conf
openssl x509 -in "$CERT" -noout -checkip "$IP"
openssl x509 -in "$CERT" -noout -checkend 86400
BUILD=$(mktemp -d)
BACKUP="/root/aionet-chat-backup-$(date +%Y%m%d-%H%M%S)-$$"
mkdir -m 700 "$BACKUP"
STARTED=$(date '+%Y-%m-%d %H:%M:%S')
CHANGED=0
SUCCESS=0
CATALOG=0
CHAT_WAS_ACTIVE=0
if systemctl is-active --quiet oly-catalog.timer; then CATALOG=1; fi
if systemctl is-active --quiet oly-chat.service; then CHAT_WAS_ACTIVE=1; fi
restore(){
  rc=$?
  trap - EXIT
  if [[ $SUCCESS == 0 && $CHANGED == 1 ]]; then
    set +e
    echo "Upgrade failed; restoring previous binaries and preview proxy. Additive DB migration, if applied, is retained." >&2
    systemctl show -p ActiveState -p SubState -p Result -p ExecMainStatus oly-search.service oly-chat.service oly-source-admin.service oly-crawl.service oly-worker.service >&2
    journalctl -u oly-search -u oly-chat -u oly-source-admin -u oly-crawl -u oly-worker --since "$STARTED" -n 80 --no-pager >&2
    systemctl stop oly-chat.service oly-search.service oly-worker.service oly-crawl.service oly-source-admin.service
    for name in oly-service oly-source; do
      install -o root -g root -m 0555 "$BACKUP/$name" "/opt/oly/bin/$name.restore"
      mv -f "/opt/oly/bin/$name.restore" "/opt/oly/bin/$name"
    done
    if [[ -f "$BACKUP/oly-chat" ]]; then
      install -m 0555 "$BACKUP/oly-chat" /usr/local/lib/aionet/oly-chat
    fi
    cp -a "$BACKUP/aionet-ip.conf" "$CONF"
    if [[ -f "$BACKUP/chat-preview.env" ]]; then cp -a "$BACKUP/chat-preview.env" /etc/oly/chat-preview.env; fi
    if [[ -f "$BACKUP/oly-chat.service" ]]; then cp -a "$BACKUP/oly-chat.service" /etc/systemd/system/oly-chat.service; else systemctl disable oly-chat.service; rm -f /etc/systemd/system/oly-chat.service; fi
    systemctl daemon-reload
    nginx -t && systemctl reload nginx
    systemctl start oly-worker.service oly-crawl.service oly-search.service oly-source-admin.service
    if [[ $CATALOG == 1 ]]; then systemctl start oly-catalog.timer; fi
    if [[ $CHAT_WAS_ACTIVE == 1 ]]; then systemctl start oly-chat.service; fi
    echo "Backup: $BACKUP" >&2
  fi
  rm -rf "$BUILD"
  exit "$rc"
}
trap restore EXIT
echo "=== BUILD AND TEST ==="
go test -count=1 -tags olyzstd ./internal/ai ./internal/olychat ./internal/websearch ./internal/sourceadmin ./internal/runtimecfg
for name in oly-service oly-source oly-chat; do
  go build -trimpath -tags olyzstd -o "$BUILD/$name" "./cmd/$name"
done
python3 scripts/migrate.py --plan >/dev/null
for name in oly-service oly-source; do cp -a "/opt/oly/bin/$name" "$BACKUP/$name"; done
cp -a "$CONF" "$BACKUP/aionet-ip.conf"
for item in /usr/local/lib/aionet/oly-chat /etc/oly/chat-preview.env /etc/systemd/system/oly-chat.service; do
  if [[ -f "$item" ]]; then cp -a "$item" "$BACKUP/"; fi
done
echo "=== BACKUP DATABASE ==="
runuser -u postgres -- pg_dump -h /var/run/postgresql -p 55432 -d aionet -Fc > "$BACKUP/aionet.dump"
pg_restore --list "$BACKUP/aionet.dump" >/dev/null
CHANGED=1
if [[ $CATALOG == 1 ]]; then systemctl stop oly-catalog.timer; systemctl stop oly-catalog.service; fi
if [[ $CHAT_WAS_ACTIVE == 1 ]]; then systemctl stop oly-chat.service; fi
systemctl stop oly-source-admin.service oly-search.service oly-worker.service oly-crawl.service
echo "=== MIGRATE AND PROVISION CHAT ==="
env -i PATH=/usr/local/bin:/usr/bin:/bin LANG=C.UTF-8 \
  PGSERVICE=aionet_admin PGSERVICEFILE=/etc/oly/secrets/postgres-admin.conf \
  OLY_MIGRATION_CONFIRM=REVIEWED_BACKUP_AND_MAINTENANCE python3 scripts/migrate.py --apply
if ! id oly-chat >/dev/null 2>&1; then
  useradd --system --user-group --no-create-home --shell /usr/sbin/nologin oly-chat
fi
install -d -o root -g root -m 0700 /etc/oly/secrets/chat
python3 - <<'PY'
import os, pathlib, secrets, subprocess, urllib.parse, tempfile
p=pathlib.Path('/etc/oly/secrets/chat/postgres_dsn')
src=urllib.parse.urlsplit(pathlib.Path('/etc/oly/secrets/source-admin/postgres_dsn').read_text().strip())
if src.hostname!='127.0.0.1' or src.port!=55432 or src.path!='/aionet':
    raise SystemExit('Unexpected PostgreSQL target')
if p.exists():
    current=urllib.parse.urlsplit(p.read_text().strip())
    if current.username!='oly_chat' or current.hostname!=src.hostname or current.port!=src.port or current.path!=src.path or current.query!=src.query:
        raise SystemExit('Existing chat DSN differs from reviewed target')
    password=urllib.parse.unquote(current.password or '')
else:
    password=secrets.token_hex(32)
if len(password)!=64 or any(c not in '0123456789abcdef' for c in password):
    raise SystemExit('Unexpected chat password format')
# The generated hex password is passed only via stdin. Never print it.
subprocess.run(['runuser','-u','postgres','--','psql','-X','-q','-h','/var/run/postgresql','-p','55432','-d','aionet','-v','ON_ERROR_STOP=1'],
    input="BEGIN; ALTER ROLE oly_chat LOGIN PASSWORD '"+password+"'; GRANT CONNECT ON DATABASE aionet TO oly_chat; COMMIT;\n",text=True,check=True)
dsn=urllib.parse.urlunsplit((src.scheme,'oly_chat:'+password+'@'+src.hostname+':'+str(src.port),src.path,src.query,''))
fd,tmp=tempfile.mkstemp(dir=p.parent)
try:
    with os.fdopen(fd,'w') as f:
        os.fchmod(f.fileno(),0o600)
        f.write(dsn+'\n');f.flush();os.fsync(f.fileno())
    os.replace(tmp,p)
finally:
    if os.path.exists(tmp):os.unlink(tmp)
PY
install -d -o root -g root -m 0755 /usr/local/lib/aionet
install -o root -g root -m 0555 "$BUILD/oly-chat" /usr/local/lib/aionet/oly-chat.new
mv -f /usr/local/lib/aionet/oly-chat.new /usr/local/lib/aionet/oly-chat
for name in oly-service oly-source; do
  install -o root -g root -m 0555 "$BUILD/$name" "/opt/oly/bin/$name.new"
  mv -f "/opt/oly/bin/$name.new" "/opt/oly/bin/$name"
done
printf 'CHAT_ORIGIN=https://%s\nCHAT_ADMIN_ORIGIN=https://%s:8443\n' "$IP" "$IP" > /etc/oly/chat-preview.env
chmod 0600 /etc/oly/chat-preview.env
install -m 0644 deploy/systemd/oly-chat.service /etc/systemd/system/oly-chat.service
echo "=== CONFIGURE TLS PREVIEW ==="
# Only the dedicated AIONET preview file is replaced; other virtual hosts
# are untouched. Fixed hosts prevent user-controlled upstream Host headers.
python3 - "$IP" "$BUILD/aionet-ip.conf" <<'PY'
import pathlib,sys
ip,path=sys.argv[1:]
config=r'''
limit_req_zone $binary_remote_addr zone=aionet_chat_preview:1m rate=30r/m;
server {
    listen 80;
    server_name @IP@;
    return 308 https://@IP@$request_uri;
}
server {
    listen 443 ssl;
    server_name @IP@;
    ssl_certificate /etc/oly/tls/ip-preview.crt;
    ssl_certificate_key /etc/oly/tls/ip-preview.key;
    ssl_protocols TLSv1.2 TLSv1.3;
    client_max_body_size 64k;
    location = /ai {
        limit_req zone=aionet_chat_preview burst=10 nodelay;
        limit_req_status 429;
        access_log off;
        proxy_pass http://127.0.0.1:8092;
        proxy_set_header Host @IP@;
        proxy_set_header X-Aionet-Client-IP $remote_addr;
        proxy_set_header Authorization "";
        proxy_read_timeout 145s;
    }
    location = /ai/chat.js {
        proxy_pass http://127.0.0.1:8092;
        proxy_set_header Host @IP@;
        proxy_set_header Authorization "";
    }
    location = /ai/style.css {
        proxy_pass http://127.0.0.1:8092;
        proxy_set_header Host @IP@;
        proxy_set_header Authorization "";
    }
    location ~ ^/(search|about|help|privacy|account|ask|business|maps|wordstat|keystat|assets/project-analytics\.js|assets/search\.css|assets/maps\.css|assets/maps\.js)?$ {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host @IP@;
        proxy_set_header X-Aionet-Edge "";
        proxy_set_header Authorization "";
        access_log off;
    }
    location / { return 404; }
}
server {
    listen 8443 ssl;
    server_name @IP@;
    ssl_certificate /etc/oly/tls/ip-preview.crt;
    ssl_certificate_key /etc/oly/tls/ip-preview.key;
    ssl_protocols TLSv1.2 TLSv1.3;
    client_max_body_size 128k;
    access_log off;
    location ~ ^/(ai-admin(/history)?|ai/style\.css)$ {
        proxy_pass http://127.0.0.1:8092;
        proxy_set_header Host @IP@:8443;
        proxy_set_header Authorization $http_authorization;
        proxy_read_timeout 145s;
    }
    location / {
        proxy_pass http://127.0.0.1:8090;
        proxy_set_header Host @IP@:8443;
        proxy_set_header Forwarded "";
        proxy_set_header X-Forwarded-For "";
        proxy_set_header X-Forwarded-Host "";
        proxy_set_header X-Forwarded-Proto "";
        proxy_set_header X-Real-IP "";
        proxy_set_header X-Aionet-Edge "";
        proxy_set_header Authorization $http_authorization;
    }
}
'''
pathlib.Path(path).write_text(config.replace('@IP@',ip))
PY
install -m 0644 "$BUILD/aionet-ip.conf" "$CONF"
nginx -t
mkdir -p /etc/systemd/system/oly-source-admin.service.d
# Preserve the separately installed proxy origin; no new privileges.
cat > /etc/systemd/system/oly-source-admin.service.d/proxy.conf <<EOF
[Service]
Environment=AIONET_ADMIN_HTTPS_ORIGIN=https://$IP:8443
EOF
systemctl daemon-reload
systemctl reset-failed oly-worker.service oly-crawl.service oly-search.service oly-source-admin.service oly-chat.service
systemctl start oly-worker.service oly-crawl.service oly-search.service oly-source-admin.service oly-chat.service
systemctl reload nginx
echo "=== VERIFY LOCAL AND HTTPS ROUTES ==="
READY=0
for n in $(seq 1 30); do
  if curl --noproxy '*' --connect-timeout 2 --max-time 5 -fsS http://127.0.0.1:8080/readyz >/dev/null 2>&1 && \
     curl --noproxy '*' --connect-timeout 2 --max-time 5 --cacert "$CERT" --resolve "$IP:443:127.0.0.1" -fsS "https://$IP/ai" -o "$BUILD/chat.html" 2>/dev/null && \
     grep -q 'Оля AI' "$BUILD/chat.html"; then READY=1; break; fi
  sleep 2
done
if [[ $READY != 1 ]]; then
  echo 'Search or AI readiness failed; individual endpoint status:' >&2
  curl --noproxy '*' --max-time 5 -sS -o /dev/null -w 'search readyz: %{http_code}\n' http://127.0.0.1:8080/readyz || true
  curl --noproxy '*' --max-time 5 -sS -o /dev/null -w 'chat local: %{http_code}\n' -H "Host: $IP" -H 'X-Aionet-Client-IP: 127.0.0.1' http://127.0.0.1:8092/ai || true
  curl --noproxy '*' --max-time 5 --cacert "$CERT" --resolve "$IP:443:127.0.0.1" -sS -o /dev/null -w 'chat HTTPS: %{http_code}\n' "https://$IP/ai" || true
  exit 1
fi
curl --noproxy '*' --cacert "$CERT" --resolve "$IP:443:127.0.0.1" -fsS "https://$IP/" -o "$BUILD/search.html"
grep -q 'formaction="/ai"' "$BUILD/search.html"
python3 - "$IP" <<'PY'
import base64,pathlib,ssl,sys,urllib.request
ip=sys.argv[1]
key=pathlib.Path('/etc/oly/secrets/source-admin/ui_password').read_text().strip()
auth=base64.b64encode(('operator:'+key).encode()).decode()
ctx=ssl.create_default_context(cafile='/etc/oly/tls/ip-preview.crt')
opener=urllib.request.build_opener(urllib.request.ProxyHandler({}),urllib.request.HTTPSHandler(context=ctx))
for path,marker in [('/ai-admin','Polza AI'),('/ai-admin/history','История диалогов'),('/','Источники')]:
    req=urllib.request.Request('https://'+ip+':8443'+path,headers={'Authorization':'Basic '+auth})
    with opener.open(req,timeout=15) as response:
        assert response.status==200 and marker in response.read().decode()
        print(path, response.status)
PY
systemctl enable oly-chat.service
if [[ $CATALOG == 1 ]]; then systemctl start oly-catalog.timer; fi
for unit in oly-search.service oly-worker.service oly-crawl.service oly-source-admin.service oly-chat.service; do
  systemctl is-active --quiet "$unit" || { echo "$unit is not active" >&2; exit 1; }
done
systemctl is-active oly-search.service oly-worker.service oly-crawl.service oly-source-admin.service oly-chat.service
SUCCESS=1
echo "Preview upgraded. AI starts disabled until a reviewed provider key and budget are configured."
echo "Search: https://$IP/"
echo "Chat: https://$IP/ai"
echo "AI settings: https://$IP:8443/ai-admin"
echo "Backup: $BACKUP"
