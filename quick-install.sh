#!/usr/bin/env bash
set -euo pipefail
umask 077
[[ $EUID -eq 0 ]] || { echo "Run with sudo bash" >&2; exit 1; }
[[ $(uname -sm) == 'Linux x86_64' && -d /run/systemd/system ]] || { echo "Requires Linux amd64 with systemd" >&2; exit 1; }
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
cd "$work"
base=https://github.com/DCoder102/VPN-Ultra/releases/download/v1.4.0
for file in install.sh x-ui-linux-amd64.tar.gz; do
  curl --proto '=https' --proto-redir '=https' -fLsS --retry 4 --connect-timeout 20 "$base/$file" -o "$file"
done
echo '94ce5b4a4df38991d9ad064f7105ae66ed2ac3b1e62be42abe221232de527780  x-ui-linux-amd64.tar.gz' > x-ui-linux-amd64.tar.gz.sha256
echo '9986b5a3ce9f9bb7752e7b01fa5265562e271e089b7d97d7a8005059cef896e1  install.sh' | sha256sum -c -
sha256sum -c x-ui-linux-amd64.tar.gz.sha256
bash install.sh
