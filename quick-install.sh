#!/usr/bin/env bash
set -euo pipefail
umask 077
[[ $EUID -eq 0 ]] || { echo "Run with sudo bash" >&2; exit 1; }
[[ $(uname -sm) == 'Linux x86_64' && -d /run/systemd/system ]] || { echo "Requires Linux amd64 with systemd" >&2; exit 1; }
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
cd "$work"
base=https://github.com/DCoder102/VPN-Ultra/releases/download/v1.2.0
for file in install.sh x-ui-linux-amd64.tar.gz; do
  curl --proto '=https' --proto-redir '=https' -fLsS --retry 4 --connect-timeout 20 "$base/$file" -o "$file"
done
echo '8a46b0c5c5db5fe38dc6ecb9654d95b08cd130f4679ee6da76590b82a6844c89  x-ui-linux-amd64.tar.gz' > x-ui-linux-amd64.tar.gz.sha256
echo '76f4feb84f26d64a9db7f8b7ce0e9ba565848d769ff992cbc88a5b043b4c35f7  install.sh' | sha256sum -c -
sha256sum -c x-ui-linux-amd64.tar.gz.sha256
bash install.sh
