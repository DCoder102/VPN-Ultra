#!/usr/bin/env bash
set -euo pipefail
umask 077
[[ $EUID -eq 0 ]] || { echo "Run with sudo bash" >&2; exit 1; }
[[ $(uname -sm) == 'Linux x86_64' && -d /run/systemd/system ]] || { echo "Requires Linux amd64 with systemd" >&2; exit 1; }
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
cd "$work"
base=https://github.com/DCoder102/VPN-Ultra/releases/download/v1.3.0
for file in install.sh x-ui-linux-amd64.tar.gz; do
  curl --proto '=https' --proto-redir '=https' -fLsS --retry 4 --connect-timeout 20 "$base/$file" -o "$file"
done
echo 'b463ea5e5cb74fb7f6be9996371157e6ce7e95c07c7250cd4a1e18d2ed5bcf93  x-ui-linux-amd64.tar.gz' > x-ui-linux-amd64.tar.gz.sha256
echo 'dd978e23ea004296f2045ca4e9b0086cf2de3138915b3433f0090b85a84b09c0  install.sh' | sha256sum -c -
sha256sum -c x-ui-linux-amd64.tar.gz.sha256
bash install.sh
