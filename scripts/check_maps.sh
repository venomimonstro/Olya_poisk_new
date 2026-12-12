#!/usr/bin/env bash
set -Eeuo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d);trap 'rm -rf "$tmp"' EXIT
curl --noproxy '*' -fsS --max-time 10 'http://127.0.0.1:8080/maps?q=кафе&city=moscow' -o "$tmp/maps" || curl --noproxy '*' -fsS --max-time 10 'http://127.0.0.1:8080/maps?q=cafe&city=moscow' -o "$tmp/maps"
grep -q 'AIONET Карты' "$tmp/maps"
curl --noproxy '*' -fsS --max-time 5 http://127.0.0.1:8080/assets/maps.js -o "$tmp/js"
grep -q 'tile.openstreetmap.org' "$tmp/js"
runuser -u postgres -- psql -X -p 55432 -d aionet -v ON_ERROR_STOP=1 -Atqc "SELECT has_function_privilege('oly_search','business.map_nearby(double precision,double precision,integer,text,text,integer)','EXECUTE') AND NOT has_function_privilege('oly_search','business.map_import_batch(bigint,text,text,jsonb)','EXECUTE') AND has_function_privilege('oly_source_admin','business.map_api_start(bigint,text,text)','EXECUTE')" | grep -qx t
python3 - "$1" <<'PY'
import base64,http.client,pathlib,ssl,sys
auth="Basic "+base64.b64encode(("operator:"+pathlib.Path("/etc/oly/secrets/source-admin/ui_password").read_text().strip()).encode()).decode()
ctx=ssl.create_default_context(cafile="/etc/oly/tls/ip-preview.crt")
c=http.client.HTTPSConnection(sys.argv[1],8443,context=ctx,timeout=15)
c.request("GET","/maps-admin",headers={"Authorization":auth})
r=c.getresponse();body=r.read(1048577)
assert r.status==200 and "Импорт JSON из Parser2GIS".encode() in body and "Запустить загрузку".encode() in body, "Maps admin failed"
c.close()
PY
echo "Maps routes and permissions verified; no API request made."
