#!/usr/bin/env bash
# The client daemon needs its own XFRM stack, PID file and control sockets.
set -eu
umask 077
script=$(realpath "$0")
cd /root
test -f ultra-disposable
if [[ $(ip netns identify $$) != dial ]]; then
  target=$(getent ahostsv4 deb.debian.org | head -1 | cut -d" " -f1)
  export target
  exec ip netns exec dial unshare --mount --propagation private bash "$script"
fi
test -n "$target"
mount -t tmpfs -o mode=0755 tmpfs /run
bin=/usr/libexec/vpn-ui-strongswan/sbin
mkdir -p /run/lab/{x509,x509ca,x509ocsp,x509aa,x509ac,x509crl,pubkey,private,rsa,ecdsa,bliss,pkcs8,pkcs12}
cp /etc/swanctl/x509/ikev2-*-server.pem /run/lab/x509/server.pem
cat >/run/lab/strongswan.conf <<'EOF'
charon {
  user = root
  group = root
  load_modular = yes
  plugins {
    include /usr/libexec/vpn-ui-strongswan/share/strongswan/strongswan.d/charon/*.conf
  }
}
EOF
user=$(head -1 login)
cat >/run/lab/swanctl.conf <<EOF
connections {
  lab {
    version = 2
    remote_addrs = 10.0.2.15
    vips = 0.0.0.0
    local {
      auth = eap-mschapv2
      id = $user
      eap_id = $user
    }
    remote {
      auth = pubkey
      id = 10.0.2.15
      certs = server.pem
    }
    children {
      labnet {
        remote_ts = 0.0.0.0/0
      }
    }
  }
}
secrets {
  eap-lab {
    id = $user
    secret = "$(tail -1 login)"
  }
}
EOF
export STRONGSWAN_CONF=/run/lab/strongswan.conf
export SWANCTL_DIR=/run/lab
"$bin/charon" >/root/ike-client.log 2>&1 &
pid=$!
trap 'kill -TERM "$pid" 2>/dev/null || true; wait "$pid" || true' EXIT
sleep 2
"$bin/swanctl" --load-all --file /run/lab/swanctl.conf
"$bin/swanctl" --initiate --child labnet --timeout 15 >/root/ike-init.log 2>&1
addr=$(ip -4 -o a show labpeer | awk '/inet / && $4 !~ /^172[.]/ {split($4,a,"/");print a[1];exit}')
test -n "$addr"
curl --resolve "deb.debian.org:443:$target" --interface "$addr" -4 -fsS --max-time 15 -o ike.readme https://deb.debian.org/debian/README
grep -iq debian ike.readme
"$bin/swanctl" --list-sas | grep 'bytes'
echo "PASS ikev2"
