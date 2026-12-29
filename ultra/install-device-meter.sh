#!/bin/bash
set -euo pipefail
umask 077
[[ $EUID == 0 && $# == 1 ]] || { echo "Run as root with a private JSON config file"; exit 1; }
for tool in nft python3 systemctl; do command -v "$tool" >/dev/null; done
dev=$(python3 - "$1" <<'PY'
import os,json,re,sys,stat
p=sys.argv[1]
s=os.lstat(p)
if not stat.S_ISREG(s.st_mode) or s.st_mode & 0o077 or s.st_uid:
    sys.exit("Use a root-owned regular file with mode 0600")
c=json.load(open(p))
d=c["interface"]
if not (re.fullmatch(r"(tailscale|nebula|vu-nebula)[0-9]{0,5}",d) and len(d)<=15 and c["url"].startswith("https://") and re.fullmatch("[a-f0-9]{64}",c["token"]) and c["id"]):
    sys.exit("Invalid configuration")
print(d)
PY
)
install -d -m700 /etc/vpn-ultra-meter
install -Dm755 "$(dirname "$0")/device-meter.py" /usr/local/lib/vpn-ultra-meter/device-meter.py
dest="/etc/vpn-ultra-meter/$dev.json"
if [[ ! "$1" -ef "$dest" ]]; then install -m600 "$1" "$dest"; fi
cat >/etc/systemd/system/vpn-ultra-meter@.service <<'UNIT'
[Unit]
Description=VPN Ultra device meter for %i
After=local-fs.target
Before=tailscaled.service nebula.service

[Service]
ExecStart=/usr/bin/python3 -I /usr/local/lib/vpn-ultra-meter/device-meter.py /etc/vpn-ultra-meter/%i.json
Restart=always
RestartSec=5
StateDirectory=vpn-ultra-meter
StateDirectoryMode=0700
CapabilityBoundingSet=CAP_NET_ADMIN
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
NoNewPrivileges=true
UMask=0077

[Install]
WantedBy=multi-user.target
UNIT
chmod 644 /etc/systemd/system/vpn-ultra-meter@.service
systemctl daemon-reload
systemctl enable "vpn-ultra-meter@$dev.service"
systemctl restart "vpn-ultra-meter@$dev.service"
systemctl is-active "vpn-ultra-meter@$dev.service"
