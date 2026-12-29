#!/usr/bin/env bash
set -euo pipefail
umask 077
dir=/etc/vpn-ultra/sing-box
bin=/usr/local/bin/vpn-ultra-sing-box
unit=vpn-ultra-sing-box.service
build_core() {
  command -v go >/dev/null || { echo "Install Go 1.26 or newer for the sing-box build" >&2; exit 1; }
  name=sing-box-1.14.11
  curl --proto '=https' --proto-redir '=https' -fsSL --retry 4 https://codeload.github.com/SagerNet/sing-box/tar.gz/refs/tags/v1.14.11 -o "$work/archive"
  echo "908c737fe93e1c30c68ab3603cb0967db2b29f87027c072ca5fc26ca607336be  $work/archive" | sha256sum -c -
  tar -xzf "$work/archive" -C "$work"
  python3 - "$work/$name/experimental/v2rayapi/stats.go" <<'PY'
from pathlib import Path
import sys
path = Path(sys.argv[1])
body = path.read_text()
def replace(marker, value):
    global body
    if body.count(marker) != 1:
        raise SystemExit("Unexpected sing-box statistics source")
    body = body.replace(marker, value)
replace("type StatsService struct {", "type StatsService struct {\n live map[string]int64")
for kind, args in [("Conn", "readCounter, writeCounter"), ("PacketConn", "readCounter, nil, writeCounter, nil")]:
    call = f"bufio.NewInt64Counter{kind}(conn, {args})"
    replace("return "+call, f"""wrapped:={call}
    if countUser && metadata.Source.Addr.IsValid() {{
        return &live{kind}{{{kind}:wrapped, release:s.track(user+">>>"+inbound+">>>"+metadata.Source.Addr.Unmap().String())}}
    }}
    return wrapped""")
    interface="net.Conn" if kind=="Conn" else "N.PacketConn"
    body+=f"""
type live{kind} struct {{ {interface}; once sync.Once; release func() }}
func (c *live{kind}) Close() error {{
 c.once.Do(c.release)
 return c.{kind}.Close()
}}
"""
replace("if len(request.Patterns) == 0 {", """if len(request.Patterns) == 0 {
    for k,n:=range s.live {response.Stat=append(response.Stat,&Stat{Name:"live>>>"+k,Value:n})}""")
body+="""
func (s *StatsService) track(key string) func(){
 s.access.Lock()
 if s.live==nil {s.live=make(map[string]int64)}
 s.live[key]++
 s.access.Unlock()
 return func(){
 s.access.Lock()
 defer s.access.Unlock()
 s.live[key]--
 if s.live[key]==0 {delete(s.live,key)}
 }
}
"""
path.write_text(body)
PY
  (cd "$work/$name" && go mod edit -require=github.com/klauspost/compress@v1.21.0 &&
   printf '%s\n' 'github.com/klauspost/compress v1.21.0 h1:sGk6j2IOVftytfzKQhHFlCqk29knNsn5S4tp4k0vNGw=' 'github.com/klauspost/compress v1.21.0/go.mod h1:LUdAzn7YLVvxLpc7y3V1m40wESHTgc1422pwwBSKYuI=' >>go.sum &&
   CGO_ENABLED=0 go build -mod=readonly -trimpath -tags "with_v2ray_api,with_quic,with_utls,with_clash_api,badlinkname,tfogo_checklinkname0" -ldflags="-s -w -checklinkname=0" -o sing-box ./cmd/sing-box)
}

case "${1:-status}" in
 build)
  work=$(mktemp -d)
  trap 'rm -rf -- "$work"' EXIT
  build_core
  install -m 755 "$work/$name/sing-box" "${2:?Output binary required}" ;;
 install)
  [[ $(uname -m) == x86_64 && -s "${2:-}" && -s "${3:-}" ]] || { echo "Usage: vpn-ultra sing-box install FULLCHAIN.pem KEY.pem (amd64)" >&2; exit 1; }
  work=$(mktemp -d)
  trap 'rm -rf -- "$work"' EXIT
  openssl x509 -in "$2" -noout -checkend 0
  openssl x509 -in "$2" -noout -pubkey >"$work/cert"
  openssl pkey -in "$3" -pubout -passin pass: >"$work/key"
  cmp "$work/cert" "$work/key"
  core=/usr/local/x-ui/sing-box-core
  if [[ ! -x "$core" ]]; then
    build_core
    core="$work/$name/sing-box"
  fi
  install -d -m 700 "$dir"
  install -m 600 "$2" "$dir/cert.pem"
  install -m 600 "$3" "$dir/key.pem"
  install -m 755 "$core" "$bin"
  cat >"/etc/systemd/system/$unit" <<'UNIT'
[Unit]
After=network-online.target x-ui.service
PartOf=x-ui.service
[Service]
ExecStart=/usr/local/bin/vpn-ultra-sing-box run -c /etc/vpn-ultra/sing-box/config.json
Restart=on-failure
RestartSec=5
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
CapabilityBoundingSet=
UMask=0077
UNIT
  systemctl daemon-reload
  rm -f "$dir/config.json"
  touch "$dir/enabled"
  echo "Assign AnyTLS (10443) or NaiveProxy (11443) from Clients." ;;
 enable)
  test -x "$bin"
  rm -f "$dir/config.json"
  touch "$dir/enabled" ;;
 disable|remove)
  rm -f "$dir/enabled"
  systemctl stop "$unit"
  rm -f "$dir/config.json"
  if [[ "$1" == remove ]]; then
   rm -f "$bin" "/etc/systemd/system/$unit" "$dir/cert.pem" "$dir/key.pem"
   systemctl daemon-reload
  fi ;;
 status) systemctl status "$unit" --no-pager ;;
 *) echo "Use install, enable, disable, status or remove"; exit 1 ;;
esac
