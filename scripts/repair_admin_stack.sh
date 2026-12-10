#!/usr/bin/env bash
# One command to repair the operator admin, Olya AI admin and catalog discovery.
set -Eeuo pipefail
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]] || { echo "Run as root" >&2; exit 1; }
IP="${1:?usage: repair_admin_stack.sh SERVER_IPV4}"
echo "=== REPOSITORY ==="
git rev-parse HEAD
git log -1 --pretty=%s
echo "=== SOURCE ADMIN ==="
bash scripts/repair_source_admin.sh "$IP"
echo "=== OLYA AI ADMIN ==="
bash scripts/repair_ai_admin.sh "$IP"
echo "=== CATALOG DISCOVERY ==="
bash scripts/repair_catalog.sh
echo "=== FINAL CHECK ==="
AUTH=$(printf 'operator:%s' "$(cat /etc/oly/secrets/source-admin/ui_password)" | base64 -w0)
CERT=/etc/oly/tls/ip-preview.crt
curl --noproxy '*' --connect-timeout 2 --max-time 8 --cacert "$CERT" --resolve "$IP:8443:127.0.0.1" \
  -fsS -H "Authorization: Basic $AUTH" "https://$IP:8443/" -o /tmp/aionet-admin.html
curl --noproxy '*' --connect-timeout 2 --max-time 8 --cacert "$CERT" --resolve "$IP:8443:127.0.0.1" \
  -fsS -H "Authorization: Basic $AUTH" "https://$IP:8443/ai-admin" -o /tmp/aionet-ai-admin.html
grep -q 'Источники' /tmp/aionet-admin.html
grep -q 'Polza AI' /tmp/aionet-ai-admin.html
runuser -u postgres -- psql -X -p 55432 -d aionet \
  -c "SELECT count(*) AS sources FROM crawl.origins;" \
  -c "SELECT id,origin,allowed,index_approved FROM crawl.origins ORDER BY id DESC LIMIT 20;"
echo "Admin: https://$IP:8443/"
echo "Olya AI: https://$IP:8443/ai-admin"
echo "All requested admin routes verified."
