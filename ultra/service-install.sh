#!/usr/bin/env bash
# Install dedicated, inactive Linux amd64 units. Configuration remains operator-owned.
set -euo pipefail
umask 077
name=${1:-}
case "$name" in
 trusttunnel)
   asset=TrustTunnel/TrustTunnel/releases/download/v1.3.1/trusttunnel-v1.3.1-linux-x86_64.tar.gz
   digest=29fd330eafab37eb8ab668dcbd57aa8f99b46e26b268e5dc9b416a483fadca97
   exe=trusttunnel_endpoint
   config=vpn.toml
   args='vpn.toml hosts.toml'
   ;;
 mieru)
   asset=enfein/mieru/releases/download/v3.41.0/mita_3.41.0_linux_amd64.tar.gz
   digest=a6bc657c41135d576bb1d07cdfdcdf806c4185ee0256a0cff12c30adc384b2d5
   exe=mita
   config=mita.json
   args=run
   ;;
 nebula)
   asset=slackhq/nebula/releases/download/v1.12.0/nebula-linux-amd64.tar.gz
   digest=44bf6ae565cf7e5391ca49e8c5f9e3b825755c385eacf79a1f0d28a0b7d3fe51
   exe=nebula
   config=nebula.yml
   args='-config nebula.yml'
   ;;
 headscale)
   asset=juanfont/headscale/releases/download/v0.29.9/headscale_0.29.9_linux_amd64
   digest=b40becb5d94675a05fa7ec11a5ccd0c5c92ecaf03aee80afd3b0c05ef1cfe746
   exe=headscale
   config=config.yaml
   args='serve -c config.yaml'
   ;;
 softether)
   asset=SoftEtherVPN/SoftEtherVPN_Stable/releases/download/v4.44-9807-rtm/softether-vpnserver-v4.44-9807-rtm-2025.04.16-linux-x64-64bit.tar.gz
   digest=e423e7f94a9f1f97a77b6dd425ba54505f69978964ff97843c90cc619fb70599
   exe=vpnserver
   config=vpn_server.config
   args=execsvc
   ;;
 *) echo 'Choose trusttunnel, mieru, softether, nebula or headscale.' >&2; exit 2 ;;
esac
[[ $(uname -sm) == 'Linux x86_64' ]] || exit 1
service=vpn-ultra-$name
unit=/etc/systemd/system/$service.service
bin=/opt/vpn-ultra/$name
etc=/etc/vpn-ultra/$name
user=vu-$name
if [[ $name == mieru ]]; then user=mita; fi
stamp=/etc/vpn-ultra/service-owners/$name
case "${2:-}" in
 remove)
   [[ $EUID -eq 0 && -f $stamp && ! -L $bin && -f $unit && ! -L $unit ]] || exit 1
   [[ ! -e /etc/vpn-ultra/managed-services/$name ]] || exit 1
   [[ $(sha256sum "$unit") == "$(cat "$stamp")" ]] || { echo 'Unit changed. Preserving installation.' >&2; exit 1; }
   systemctl disable --now "$service.service"
   rm -- "$unit"
   systemctl daemon-reload
   rm -f -- "$bin/$exe"
   case "$name" in
     softether) rm -f -- "$bin/vpncmd" "$bin/hamcore.se2" ;;
     nebula) rm -f -- "$bin/nebula-cert" ;;
     mieru|trusttunnel) rm -f -- "/etc/vpn-ultra/managed/$name/.panel" ;;
   esac
   rmdir -- "$bin"
   echo 'Removed dedicated binaries and unit. Preserved service account, data and settings.'
   exit 0 ;;
 ""|install|verify) ;;
 *) exit 2 ;;
esac
if [[ ${2:-} != verify ]]; then
 [[ $EUID -eq 0 && -d /run/systemd/system ]] || exit 1
 if [[ -e $unit || -L $unit || -e $bin || -L $bin || -e /etc/vpn-ultra/managed-services/$name ]]; then
   echo 'Existing installation or attached service detected. No changes made.' >&2; exit 1
 fi
 if getent passwd "$user" >/dev/null && [[ ! -f $stamp ]]; then echo "Existing account $user: use service attach instead." >&2; exit 1; fi
fi
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
cd "$work"
if [[ $name == mieru && -x /usr/local/x-ui/mieru-core ]]; then
 cp /usr/local/x-ui/mieru-core mita-custom
elif [[ $name == trusttunnel && -x /usr/local/x-ui/trusttunnel-core ]]; then
 cp /usr/local/x-ui/trusttunnel-core trust-custom
else
curl --proto '=https' --proto-redir '=https' -fsSL --retry 3 --max-time 180 "https://github.com/$asset" -o pkg
echo "$digest  pkg" | sha256sum -c -
fi
mkdir stage
case "$name" in
 headscale) cp pkg stage/headscale ;;
 trusttunnel) if [[ -f trust-custom ]]; then cp trust-custom stage/trusttunnel_endpoint; else tar -xOf pkg trusttunnel-v1.3.1-linux-x86_64/trusttunnel_endpoint >stage/trusttunnel_endpoint; fi ;;
 nebula) tar -xzf pkg -C stage nebula nebula-cert ;;
 mieru) if [[ -f mita-custom ]]; then cp mita-custom stage/mita; else tar -xOf pkg mita >stage/mita; fi ;;
 softether)
   tar -xzf pkg
   for tool in vpnserver vpncmd; do
     gcc "vpnserver/code/$tool.a" -fPIE -O2 -fsigned-char -pthread -m64 -lm -lrt -lpthread vpnserver/lib/lib{ssl,crypto,iconv,charset,edit,ncurses,z,intelaes}.a -ldl -o "stage/$tool"
   done
   cp vpnserver/hamcore.se2 stage/
   ;;
esac
chmod 0755 stage/*
test -s "stage/$exe"
case "$name" in
 mieru|trusttunnel) etc=/etc/vpn-ultra/managed/$name ;;
esac
cat >unit <<EOF
[Unit]
Description=VPN Ultra $name
After=network-online.target
ConditionFileNotEmpty=$etc/$config
[Service]
User=$user
Group=$user
RuntimeDirectory=$service
RuntimeDirectoryMode=0700
StateDirectory=$service
StateDirectoryMode=0700
WorkingDirectory=$etc
ExecStart=$bin/$exe $args
Restart=on-failure
RestartSec=10
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
UMask=0077
EOF
case "$name" in
 trusttunnel) echo "AmbientCapabilities=CAP_NET_BIND_SERVICE" >> unit ;;
 mieru) echo "AmbientCapabilities=CAP_NET_BIND_SERVICE" >> unit
        echo "Environment=MITA_CONFIG_JSON_FILE=$etc/$config MITA_UDS_PATH=/run/$service/mita.sock" >> unit ;;
 nebula) echo 'AmbientCapabilities=CAP_NET_ADMIN' >>unit ;;
 softether)
   # SoftEther stores its writable configuration next to the executable.
   sed -i "s|^ExecStart=.*|ExecStart=/var/lib/$service/vpnserver execsvc|" unit
   cat >>unit <<EOF
ExecStartPre=/usr/bin/install -m 0700 $bin/vpnserver /var/lib/$service/vpnserver
ExecStartPre=/usr/bin/install -m 0600 $bin/hamcore.se2 /var/lib/$service/hamcore.se2
ExecStartPre=/usr/bin/cp --no-clobber $etc/$config /var/lib/$service/$config
AmbientCapabilities=CAP_NET_BIND_SERVICE
EOF
   ;;
esac
printf '\n[Install]\nWantedBy=multi-user.target\n' >>unit
if [[ ${2:-} == verify ]]; then
  sed 's|^ExecStart=.*|ExecStart=/usr/bin/true|' unit >"$service.service"
  systemd-analyze verify --man=no "$work/$service.service"
  echo "$name verified"
  exit 0
fi
getent passwd "$user" >/dev/null || useradd --system --user-group --home-dir "/var/lib/$service" --shell /usr/sbin/nologin "$user"
[[ ! -L /opt/vpn-ultra ]]
install -d -m 0711 /opt/vpn-ultra
install -d -m 0755 "$bin"
install -m 0755 stage/* "$bin/"
install -d -m 0750 -g "$user" "$etc"
case "$name" in
 mieru|trusttunnel) chmod 2750 "$etc"; install -m 0600 /dev/null "$etc/.panel" ;;
esac
install -m 0644 unit "$unit"
install -d -m 0700 /etc/vpn-ultra/service-owners
sha256sum "$unit" >"$stamp"
systemctl daemon-reload
echo "Installed inactive. Configure $etc/$config for $user, check ports and credentials, then start from VPN Ultra."
