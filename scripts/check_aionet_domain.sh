#!/usr/bin/env bash
# Read-only public acceptance, with normal CA and exact SNI validation.
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
IP=$(python3 -c 'import ipaddress,sys; print(ipaddress.IPv4Address(sys.argv[1]))' "$1")
BUILD=$(mktemp -d)
trap 'rm -rf "$BUILD"' EXIT
[[ -f /etc/nginx/conf.d/aionet-domain-https.conf ]]
for addr in 127.0.0.1 "$IP";do
  for path in / '/search?q=BMW' '/search?type=products&q=BMW' '/ai?q=BMW' /ai/chat.js /ai/style.css /favicon.svg;do
    if [[ "$path" == /favicon.svg && "${AIONET_SKIP_FAVICON_CHECK:-0}" == 1 ]];then continue;fi
    curl --noproxy '*' --resolve "aionet.ru:443:$addr" --connect-timeout 3 --max-time 12 -fsS "https://aionet.ru$path" -o "$BUILD/response" || { echo "Domain TLS $addr $path FAILED" >&2;exit 1; }
    case "$path" in
      /|'/search?q=BMW') grep -Fq 'formaction="https://aionet.ru/ai"' "$BUILD/response";;
      '/search?type=products&q=BMW') grep -q 'name="type" value="products"' "$BUILD/response";;
      '/ai?q=BMW') grep -q 'name="consent"' "$BUILD/response";grep -Eq '<textarea[^>]*name="q"[^>]*>BMW</textarea>' "$BUILD/response";;
      *) [[ -s "$BUILD/response" ]] && ! grep -qi '<!doctype html' "$BUILD/response";;
    esac
    echo "Domain TLS $addr $path OK"
  done
  for private in /ai-admin /index-stats /diagnostic-report /candidate-import /maps-admin;do
    code=$(curl --noproxy '*' --resolve "aionet.ru:443:$addr" --connect-timeout 3 --max-time 10 -sS -o /dev/null -w '%{http_code}' "https://aionet.ru$private")
    [[ "$code" == 403 || "$code" == 404 ]] || { echo "Private route $private exposed: HTTP $code" >&2;exit 1; }
  done
done
python3 scripts/check_olya_ai_dialog.py aionet.ru
echo "Canonical domain verified from VPS; no paid generation."
