#!/usr/bin/env bash
# Install recurring analytics and exact public routes. No CA requests.
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]]
IP=$(python3 -c 'import ipaddress,sys;print(ipaddress.IPv4Address(sys.argv[1]))' "$1")
export PAGER=cat PSQL_PAGER=cat SYSTEMD_PAGER=cat
exec 5>/run/lock/aionet-project-analytics.lock
flock -n 5 || { echo 'Another analytics install is running';exit 1; }
runuser -u postgres -- psql -X -p 55432 -d aionet -v ON_ERROR_STOP=1 -Atqc "SELECT 1 WHERE to_regclass('project.settings') IS NOT NULL AND has_table_privilege('oly_search','project.public_counter','SELECT') AND NOT has_table_privilege('oly_search','project.settings','SELECT') AND has_table_privilege('oly_source_admin','project.traffic','SELECT')" | grep -qx 1
BACKUP="/root/aionet-project-analytics-$(date +%Y%m%d-%H%M%S)-$$"
mkdir -m 700 "$BACKUP"
cp -a /etc/oly/search.json "$BACKUP/search.json"
DROP=/etc/systemd/system/oly-search.service.d/98-keystat.conf
if [[ -f "$DROP" ]];then cp -a "$DROP" "$BACKUP/98-keystat.conf";fi
changed=0
success=0
restore(){
 rc=$?
 trap - EXIT
 if ((changed && !success));then
  set +e
  cp -a "$BACKUP/search.json" /etc/oly/search.json
  if [[ -f "$BACKUP/98-keystat.conf" ]];then cp -a "$BACKUP/98-keystat.conf" "$DROP";else rm -f "$DROP";fi
  for file in aionet-domain-https.conf aionet-ip.conf aionet-public-recovery.conf;do
   if [[ -f "$BACKUP/$file" ]];then cp -a "$BACKUP/$file" "/etc/nginx/conf.d/$file";fi
  done
  systemctl daemon-reload
  systemctl restart oly-search.service
  nginx -t && systemctl reload nginx
  echo "Analytics route/config rollback: $BACKUP" >&2
 fi
 exit "$rc"
}
trap restore EXIT
changed=1
python3 scripts/enable_keystat.py
systemctl daemon-reload
systemctl restart oly-search.service
ready=0
for n in $(seq 1 20);do
 if curl --noproxy '*' --max-time 5 -fsS http://127.0.0.1:8080/keystat -o "$BACKUP/keystat.html" && grep -q 'KeyStat' "$BACKUP/keystat.html";then ready=1;break;fi
 sleep 1
done
[[ $ready == 1 ]]
for file in aionet-domain-https.conf aionet-ip.conf aionet-public-recovery.conf;do
 p="/etc/nginx/conf.d/$file"
 [[ -f "$p" ]] || continue
 [[ ! -L "$p" ]] || exit 1
 host="$IP";if [[ "$file" == aionet-domain-https.conf ]];then host=aionet.ru;fi
 # Existing aionet-ip.conf can contain only the private 8443 block.
 # Do not patch a vhost unless it has the exact reviewed public listener.
 if ! python3 - "$p" "$host" <<'PY'
import pathlib,sys
sys.path.insert(0,"scripts")
from repair_public_ai_proxy import public_blocks
raise SystemExit(0 if list(public_blocks(pathlib.Path(sys.argv[1]).read_text(),sys.argv[2])) else 1)
PY
 then continue;fi
 cp -a "$p" "$BACKUP/$file"
 python3 scripts/patch_project_routes.py "$host" "$p" "$BACKUP/$file.patched"
 install -m 0644 "$BACKUP/$file.patched" "$p"
done
nginx -t
systemctl reload nginx
if [[ -f /etc/nginx/conf.d/aionet-domain-https.conf ]];then
 curl --noproxy '*' --resolve aionet.ru:443:127.0.0.1 --max-time 10 -fsS https://aionet.ru/keystat -o "$BACKUP/domain-key.html"
 grep -q 'KeyStat' "$BACKUP/domain-key.html"
 for path in /internal/project-traffic /project /project-settings;do
  status=$(curl --noproxy '*' --resolve aionet.ru:443:127.0.0.1 --max-time 10 -sS -o /dev/null -w '%{http_code}' "https://aionet.ru$path")
  [[ "$status" == 403 || "$status" == 404 ]]
 done
fi
install -o root -g root -m 0555 scripts/collect_project_stats.py /usr/local/lib/aionet/collect_project_stats.py
install -m 0644 deploy/systemd/oly-project-stats.service deploy/systemd/oly-project-stats.timer /etc/systemd/system/
systemctl daemon-reload
systemctl start oly-project-stats.service
systemctl enable --now oly-project-stats.timer
# Authenticated UI acceptance without printing secrets.
python3 - "$IP" <<'PY'
import base64,http.client,pathlib,ssl,sys
ip=sys.argv[1]
auth="Basic "+base64.b64encode(("operator:"+pathlib.Path("/etc/oly/secrets/source-admin/ui_password").read_text().strip()).encode()).decode()
context=ssl.create_default_context(cafile="/etc/oly/tls/ip-preview.crt")
for path,marker in (("/project","Аналитика бизнеса"),("/project-settings","Код внешней аналитики")):
    conn=http.client.HTTPSConnection(ip,8443,context=context,timeout=15)
    try:
        conn.request("GET",path,headers={"Authorization":auth})
        r=conn.getresponse();body=r.read(524289)
        if r.status!=200 or marker.encode() not in body:raise SystemExit(f"Admin route {path}: HTTP {r.status}")
        print(path,"HTTP 200")
    finally:conn.close()
PY
success=1
echo "Project analytics and KeyStat installed; backup: $BACKUP"
