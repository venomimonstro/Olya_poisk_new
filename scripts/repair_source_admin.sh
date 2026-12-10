#!/usr/bin/env bash
# Recover only the operator UI; leave the search, crawler and AI services untouched.
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]] || { echo "Run as root" >&2; exit 1; }
IP=$(python3 -c 'import ipaddress,sys; print(ipaddress.IPv4Address(sys.argv[1]))' "${1:?usage: repair_source_admin.sh SERVER_IPV4}")
export GOTOOLCHAIN=local GOWORK=off GOENV=off CGO_ENABLED=1 GOFLAGS=-mod=readonly SYSTEMD_PAGER=cat
CERT=/etc/oly/tls/ip-preview.crt
BIN=/opt/oly/bin/oly-source
UNIT=oly-source-admin.service
test -f "$CERT" && test -f "$BIN" && test -f /etc/oly/secrets/source-admin/ui_password
openssl x509 -in "$CERT" -noout -checkip "$IP"
openssl x509 -in "$CERT" -noout -checkend 0
BUILD=$(mktemp -d)
BACKUP="/root/aionet-source-backup-$(date +%Y%m%d-%H%M%S)-$$"
mkdir -m 700 "$BACKUP"
CHANGED=0
SUCCESS=0
STARTED=$(date '+%Y-%m-%d %H:%M:%S')
restore(){
  rc=$?
  trap - EXIT
  if [[ $SUCCESS == 0 && $CHANGED == 1 ]]; then
    set +e
    echo "Admin upgrade failed; restoring previous binary. See current unit journal:" >&2
    journalctl -u "$UNIT" --since "$STARTED" -n 40 --no-pager >&2
    if install -o root -g root -m 0555 "$BACKUP/oly-source" "$BIN.restore" && mv -f "$BIN.restore" "$BIN"; then
      systemctl reset-failed "$UNIT"
      systemctl restart "$UNIT"
    else
      echo "Rollback failed; restore $BACKUP/oly-source manually." >&2
    fi
  fi
  rm -rf "$BUILD"
  exit "$rc"
}
trap restore EXIT
echo "=== BUILD AND TEST SOURCE ADMIN ==="
go test -count=1 -tags olyzstd ./internal/sourceadmin ./internal/runtimecfg
go build -trimpath -tags olyzstd -o "$BUILD/oly-source" ./cmd/oly-source
cp -a "$BIN" "$BACKUP/oly-source"
CHANGED=1
install -o root -g root -m 0555 "$BUILD/oly-source" "$BIN.new"
mv -f "$BIN.new" "$BIN"
install -m 0644 deploy/systemd/oly-catalog.service /etc/systemd/system/oly-catalog.service
install -m 0644 deploy/systemd/oly-catalog.timer /etc/systemd/system/oly-catalog.timer
systemctl daemon-reload
systemctl reset-failed "$UNIT" oly-catalog.service oly-catalog.timer
systemctl restart "$UNIT"
# The catalog queue is durable, but it does not progress unless the timer is
# enabled. Wake one step immediately so a newly queued job cannot sit at page 1.
systemctl enable --now oly-catalog.timer
systemctl start oly-catalog.service
if systemctl is-failed --quiet oly-catalog.service; then
  echo "Catalog first step failed:" >&2
  journalctl -u oly-catalog.service -n 60 --no-pager >&2
  exit 1
fi
echo "=== VERIFY AUTHENTICATED HTTPS GET AND CSRF POST ==="
python3 - "$IP" "$CERT" <<'PY'
import base64, html.parser, pathlib, subprocess, sys, time
ip, cert = sys.argv[1:]
secret = pathlib.Path('/etc/oly/secrets/source-admin/ui_password').read_text().rstrip('\r\n')
auth = base64.b64encode(('operator:' + secret).encode()).decode()
origin = 'https://' + ip + ':8443'
class Form(html.parser.HTMLParser):
    token = None
    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if tag == 'input' and a.get('name') == 'csrf':
            self.token = a.get('value')
def call(path, token=None):
    config = 'header = "Authorization: Basic ' + auth + '"\n'
    if token is not None:
        config += 'header = "Origin: ' + origin + '"\n'
        config += 'data = "csrf=' + token + '"\n'
    p = subprocess.run(['curl','--noproxy','*','--connect-timeout','2','--max-time','5',
        '--cacert',cert,'--resolve',ip+':8443:127.0.0.1','-fsS','--config','-',
        '--write-out','\n%{http_code}',origin+path],
        input=config,text=True,capture_output=True)
    if p.returncode:
        raise RuntimeError('HTTPS request failed: '+path+' (curl '+str(p.returncode)+')')
    body,code=p.stdout.rsplit('\n',1)
    return body,int(code)
for n in range(15):
    try:
        page,code = call('/')
        parser=Form();parser.feed(page)
        token=parser.token or ''
        if code!=200 or len(token)!=64 or any(c not in '0123456789abcdef' for c in token):
            raise RuntimeError('Invalid operator form')
        _,code=call('/check-form',token)
        if code!=204:
            raise RuntimeError('Operator form check failed')
        print('GET / 200; POST /check-form 204')
        break
    except (RuntimeError,ValueError) as e:
        if n==14:
            raise SystemExit(str(e))
        time.sleep(2)
PY
systemctl is-active --quiet "$UNIT"
systemctl is-active --quiet oly-catalog.timer
SUCCESS=1
echo "Admin restored. Existing policies and crawl jobs were not modified."
echo "Open https://$IP:8443/ and reload the old form once."
echo "Backup: $BACKUP"
