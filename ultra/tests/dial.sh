#!/usr/bin/env bash
# Run only on the isolated VM after lab.py. One client at a time.
set -eu
umask 077
cd /root
test -f ultra-disposable
if ! ip netns list | grep -qw dial; then
  ip netns add dial
  ip link add labhost type veth peer name labpeer
  ip link set labpeer netns dial
  ip addr add 172.30.0.1/24 dev labhost
  ip link set labhost up
  ip -n dial addr add 172.30.0.2/24 dev labpeer
  ip -n dial link set labpeer up
  ip -n dial link set lo up
  ip -n dial route add default via 172.30.0.1
fi
kind=$1
case "$kind" in oc|udp|tcp|wg|awg|ssh|gre|pptp|sstp|l2tp|init) ;; *) exit 2 ;; esac
[[ "$kind" != init ]] || exit 0
log="/root/$kind.log"
iface=tunlab
target=$(getent ahostsv4 deb.debian.org | head -1 | cut -d" " -f1)
test -n "$target"
url=https://deb.debian.org/debian/README
cleanup(){
  if [[ -n "${pid:-}" ]]; then kill -TERM "$pid" 2>/dev/null || true; wait "$pid" || true; fi
  if [[ "$kind" == gre ]]; then ip -n dial link del dialgre || true; fi
  if [[ "$kind" == awg ]]; then ip -n dial link del dialawg || true; fi
  if [[ "$kind" == wg ]]; then ip -n dial link del dialwg || true; rm -f /etc/wireguard/dialwg.conf; fi
}
trap cleanup EXIT
case "$kind" in
gre)
  iface=dialgre
  ip -n dial link add dialgre type gre local 172.30.0.2 remote 10.0.2.15 ttl 64
  ip -n dial addr add 10.9.0.16/32 peer 10.9.0.1 dev dialgre
  ip -n dial link set dialgre mtu 1476 up ;;
l2tp)
  iface=ppp0
  printf 'user "%s"\npassword "%s"\n' "$(head -1 login)" "$(tail -1 login)" > /root/lab.ppp
  echo 'noauth nodefaultroute refuse-eap refuse-pap refuse-chap refuse-mschap' >> /root/lab.ppp
  cat >/root/lab.l2tp <<'EOF'
[global]
port = 21701
[lac localtest]
lns = 172.30.0.1
pppoptfile = /root/lab.ppp
autodial = yes
EOF
  ip netns exec dial /var/lib/vpn-ultra/bin/xl2tpd -D -c /root/lab.l2tp -p /root/lab-l2tp.pid -C /root/lab-l2tp.fifo >"$log" 2>&1 &
  pid=$! ;;
pptp|sstp)
  iface=ppp0
  printf 'user "%s"\npassword "%s"\n' "$(head -1 login)" "$(tail -1 login)" > /root/lab.ppp
  if [[ "$kind" == pptp ]]; then
    extra=(pty "pptp 172.30.0.1 --nolaunchpppd" require-mppe-128)
  else
    extra=(pty "sstpc --ca-cert /root/sstp.pem --nolaunchpppd --ipparam testvpn 10.0.2.15:4444" ipparam testvpn plugin sstp-pppd-plugin.so sstp-sock /run/sstpc/sstpc-testvpn)
  fi
  ip netns exec dial pppd "${extra[@]}" file /root/lab.ppp noauth nodefaultroute refuse-eap refuse-pap refuse-chap refuse-mschap nodetach >"$log" 2>&1 &
  pid=$! ;;
oc)
  fp=$(openssl x509 -in oc.pem -pubkey -noout | openssl pkey -pubin -outform DER | openssl dgst -sha256 -binary | openssl base64)
  tail -n 1 login | ip netns exec dial openconnect --non-inter --protocol=anyconnect --servercert="pin-sha256:$fp" --user="$(head -1 login)" --passwd-on-stdin --interface=tunlab https://172.30.0.1:4443 >"$log" 2>&1 &
  pid=$! ;;
udp|tcp)
  ip netns exec dial openvpn --config "client-$kind.ovpn" --auth-user-pass /root/login --auth-nocache --dev tunlab --dev-type tun --connect-retry-max 1 --verb 3 </dev/null >"$log" 2>&1 &
  pid=$! ;;
awg)
  iface=dialawg
  ip -n dial link add dialawg type amneziawg
  ip netns exec dial ./awg-client <awg.conf
  ip -n dial address add "$(awk '/^Address/ {print $3; exit}' awg.conf)" dev dialawg
  ip -n dial link set dialawg mtu 1360 up ;;
wg)
  iface=dialwg
  ip -n dial link add dialwg type wireguard
  # Ubuntu's wg AppArmor profile permits configuration under /etc/wireguard.
  install -d -m 700 /etc/wireguard
  install -m 600 /root/wg.conf /etc/wireguard/dialwg.conf
  ip netns exec dial wg setconf dialwg /etc/wireguard/dialwg.conf
  ip -n dial address add "$(cat wg-addr)" dev dialwg
  ip -n dial link set dialwg mtu 1380 up ;;
ssh)
  export SSHPASS="$(tail -n1 login)"
  ip netns exec dial sshpass -e ssh -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile=/root/known -o ConnectTimeout=5 -p 2222 -D 127.0.0.1:10108 -N "$(head -1 login)@172.30.0.1" >"$log" 2>&1 &
  pid=$!
  unset SSHPASS
  sleep 3
  ip netns exec dial curl --socks5-hostname 127.0.0.1:10108 -fsS --max-time 15 "$url" -o ssh.readme
  grep -iq debian ssh.readme
  echo "PASS ssh"
  exit 0 ;;
esac
for n in {1..32}; do
  if ip -n dial -4 a show dev "$iface" 2>/dev/null | grep -q 'inet '; then
    sleep 1
    ip -n dial -4 -br a show dev "$iface"
    ip -n dial route replace "$target"/32 dev "$iface"
    ip netns exec dial curl --interface "$iface" --noproxy '*' -4 --resolve "deb.debian.org:443:$target" -o "/root/$kind.readme" -fsS --max-time 15 "$url"
    grep -iq debian "/root/$kind.readme"
    wc -c "/root/$kind.readme"
    echo "PASS $kind"
    exit 0
  fi
  if [[ -n "${pid:-}" ]]; then kill -0 "$pid" 2>/dev/null || break; fi
  sleep 0.6
done
exit 1
