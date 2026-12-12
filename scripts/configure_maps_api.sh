#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
[[ $EUID == 0 ]]
install -d -o root -g root -m 0700 /etc/oly/secrets/maps
read -r -s -p '2GIS API key: ' key;echo
[[ ${#key} -ge 8 && ${#key} -le 256 && "$key" =~ ^[a-zA-Z0-9_-]+$ ]] || { echo 'Invalid key';exit 2; }
temp=$(mktemp /etc/oly/secrets/maps/.key.XXXXXXXX)
trap 'rm -f "$temp"' EXIT
printf '%s\n' "$key" > "$temp"
chmod 0600 "$temp"
mv -fT "$temp" /etc/oly/secrets/maps/2gis_key
unset key
systemctl enable --now oly-maps-import.timer
echo 'Key saved; start or resume jobs in /maps-admin.'
