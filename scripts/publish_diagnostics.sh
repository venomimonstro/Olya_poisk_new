#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
cd "$(dirname "$0")/.."
[[ $# == 1 && -f "$1" ]]
report=$(realpath "$1")
[[ "$report" == /var/log/aionet/diagnostics/*/report.json ]]
[[ $(stat -c %s "$report") -le 2097152 ]]
remote=$(git remote get-url origin)
case "$remote" in
 https://github.com/venomimonstro/Olya_poisk_new|https://github.com/venomimonstro/Olya_poisk_new.git|git@github.com:venomimonstro/Olya_poisk_new.git|ssh://git@github.com/venomimonstro/Olya_poisk_new.git);;
 *) echo "Unexpected remote; refusing publication";exit 1;;
esac
export GIT_TERMINAL_PROMPT=0 GCM_INTERACTIVE=never
export GIT_SSH_COMMAND='ssh -o BatchMode=yes -o ConnectTimeout=10'
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
# Reuse existing credential helper through the original checkout's config.
git -C "$tmp" init -q
git -C "$tmp" config user.name 'AIONET diagnostic runner'
git -C "$tmp" config user.email 'diagnostics@aionet.ru'
helper=$(git config --local --get credential.helper || true)
if [[ -n "$helper" ]];then git -C "$tmp" config credential.helper "$helper";fi
# No force push, no modification of main.
if timeout 25 git ls-remote --exit-code --heads "$remote" refs/heads/aionet-diagnostics > "$tmp/ref";then
 timeout 35 git -C "$tmp" fetch --depth=1 "$remote" refs/heads/aionet-diagnostics
 git -C "$tmp" checkout -q --detach FETCH_HEAD
else
 rc=$?
 [[ $rc == 2 ]] || exit "$rc"
 git -C "$tmp" checkout -q --orphan aionet-diagnostics
fi
cp "$report" "$tmp/report.json"
git -C "$tmp" add -- report.json
if git -C "$tmp" diff --cached --quiet;then exit 0;fi
git -C "$tmp" commit -qm 'AIONET automated synthetic SERP diagnostic'
timeout 35 git -C "$tmp" push "$remote" HEAD:refs/heads/aionet-diagnostics
