#!/usr/bin/env bash
# Independent deployment: does not stop search, crawl or admin. No SMTP secrets in arguments.
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]]
case "$#:$*" in "0:"|"1:--configured"|"1:--from-admin");;*) exit 2;;esac
exec 8>/run/lock/aionet-id-install.lock
flock -n 8
export PAGER=cat SYSTEMD_PAGER=cat GOTOOLCHAIN=local GOWORK=off GOENV=off GOFLAGS=-mod=readonly
VHOST=/etc/nginx/conf.d/aionet-domain-https.conf
ZONE=/etc/nginx/conf.d/aionet-public-id-zones.conf
ROUTES=/etc/nginx/aionet-id-enabled/public-id.conf
UNIT=/etc/systemd/system/oly-id.service
BIN=/opt/oly/bin/oly-id
[[ -f "$VHOST" && ! -L "$VHOST" ]]
for p in "$ZONE" "$ROUTES" "$UNIT" "$BIN";do [[ ! -L "$p" ]];done
if [[ "${1:-}" != --from-admin ]];then go test -count=1 ./internal/identity ./internal/runtimecfg;fi
BUILD=$(mktemp -d)
backup_base=/root
if [[ "${1:-}" == --from-admin ]];then
 backup_base=/var/lib/oly-mail-control
 [[ -d "$backup_base" && ! -L "$backup_base" ]]
fi
BACKUP="$backup_base/aionet-id-backup-$(date +%Y%m%d-%H%M%S)-$$"
mkdir -m 700 "$BACKUP"
old_active=0
if systemctl is-active --quiet oly-id.service;then old_active=1;fi
for p in "$VHOST" "$ZONE" "$ROUTES" "$UNIT" "$BIN";do
 if [[ -f "$p" ]];then cp -a "$p" "$BACKUP/$(basename "$p")";fi
done
changed=0
finish(){
 rc=$?
 trap - EXIT
 if ((rc!=0 && changed));then
  set +e
  systemctl stop oly-id.service
  for p in "$VHOST" "$ZONE" "$ROUTES" "$UNIT" "$BIN";do
   if [[ -f "$BACKUP/$(basename "$p")" ]];then cp -a "$BACKUP/$(basename "$p")" "$p";else rm -f "$p";fi
  done
  systemctl daemon-reload
  if ((old_active));then systemctl restart oly-id.service;fi
  nginx -t && systemctl reload nginx
  echo "ID deployment rolled back; backup: $BACKUP" >&2
 fi
 rm -rf "$BUILD"
 exit "$rc"
}
trap finish EXIT
if [[ "${1:-}" == --from-admin ]];then
 [[ "$PWD" == /opt/oly/mail-control && -f bin/oly-id && ! -L bin/oly-id ]]
 install -m 0555 bin/oly-id "$BUILD/oly-id"
else
 go build -trimpath -o "$BUILD/oly-id" ./cmd/oly-id
fi
getent group oly-id >/dev/null || groupadd --system oly-id
id -u oly-id >/dev/null 2>&1 || useradd --system --gid oly-id --no-create-home --shell /usr/sbin/nologin oly-id
python3 scripts/configure_aionet_id.py "$@"
changed=1
install -d -m 0755 /etc/nginx/aionet-id-enabled
install -m 0555 "$BUILD/oly-id" "$BIN.new"
mv -f "$BIN.new" "$BIN"
install -m 0644 deploy/systemd/oly-id.service "$UNIT"
systemctl daemon-reload
systemctl reset-failed oly-id.service || true
systemctl restart oly-id.service
ready=0
for n in $(seq 1 15);do
 if curl --noproxy '*' --max-time 3 -fsS http://127.0.0.1:8083/login -o "$BUILD/login" && grep -q 'name="email"' "$BUILD/login";then ready=1;break;fi
 sleep 1
done
[[ $ready == 1 ]] || { echo 'Identity runtime failed; inspect journalctl -u oly-id.service (no SMTP credentials).' >&2;exit 1; }
pid=$(systemctl show -p MainPID --value oly-id.service)
cmp -s "/proc/$pid/exe" "$BIN"
# Patch only the existing managed TLS host. Do not request a new certificate.
python3 - "$VHOST" "$BUILD/vhost" <<'PY'
import pathlib,sys
sys.path.insert(0,"scripts")
from repair_public_ai_proxy import public_blocks
src,dst=map(pathlib.Path,sys.argv[1:]);text=src.read_text()
blocks=list(public_blocks(text,"aionet.ru"))
if len(blocks)!=1:raise SystemExit("Expected one reviewed AIONET TLS host")
start,end,body=blocks[0]
marker="include /etc/nginx/aionet-id-enabled/*.conf;"
if marker not in body:body+="\n    "+marker+"\n"
dst.write_text(text[:start+1]+body+text[end:])
PY
install -m 0644 "$BUILD/vhost" "$VHOST"
install -m 0644 deploy/nginx/aionet-public-id-zones.conf "$ZONE"
install -m 0644 deploy/nginx/aionet-public-id-routes.conf "$ROUTES"
nginx -t
systemctl reload nginx
curl --noproxy '*' --resolve aionet.ru:443:127.0.0.1 --max-time 10 -fsS https://aionet.ru/login -o "$BUILD/public-login"
grep -q 'name="email"' "$BUILD/public-login"
curl --noproxy '*' --resolve aionet.ru:443:127.0.0.1 --max-time 10 -fsS https://aionet.ru/ -o "$BUILD/search"
grep -q 'search-form' "$BUILD/search"
systemctl enable oly-id.service
echo 'Identity routes and database-backed runtime ready. Actual SMTP delivery and code verification require a real mailbox test.'
