#!/usr/bin/env bash
set -euo pipefail
umask 077
[[ $EUID -eq 0 ]] || { echo "Run with sudo bash" >&2; exit 1; }
[[ $(uname -sm) == 'Linux x86_64' && -d /run/systemd/system ]] || { echo "Requires Linux amd64 with systemd" >&2; exit 1; }
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
cd "$work"
base=https://github.com/DCoder102/VPN-Ultra/releases/download/v1.5.0
for file in install.sh x-ui-linux-amd64.tar.gz; do
  curl --proto '=https' --proto-redir '=https' -fLsS --retry 4 --connect-timeout 20 "$base/$file" -o "$file"
done
echo '5f5ce511c8a467ac75094d723d6fe13949c9b702f1f7400f5dc78a01ce5b8e55  x-ui-linux-amd64.tar.gz' > x-ui-linux-amd64.tar.gz.sha256
echo 'ef224edbdf7176b58413d7f824b4043716dc9cb55bbb744fc0f993cd2daba6ef  install.sh' | sha256sum -c -
sha256sum -c x-ui-linux-amd64.tar.gz.sha256
bash install.sh
