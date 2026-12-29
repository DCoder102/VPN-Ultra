#!/usr/bin/env bash
# Native Linux build. No changes to host networking or services.
set -euo pipefail
cd "$(dirname "$0")/.."
arch=$(go env GOARCH)
[[ $(go env GOOS) == linux && "$arch" =~ ^(amd64|arm64)$ ]] || exit 2
out="$PWD/release"
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
# Source is pinned in this repository. A local cache avoids release API calls.
cache="${VPN_ULTRA_CACHE:-$out/build-cache}"
asset() {
    if [[ -f "$cache/$1" ]]; then
        cp "$cache/$1" "$work/$1"
    else
        curl -fLSs --retry 3 "$2" -o "$work/$1"
    fi
}
python3 ultra/prepare.py "$work/worker"
export CGO_ENABLED=1
if [[ ${1:-} == --check ]]; then
    (cd "$work/worker" && go test ./web/controller ./sub -run '^TestUltra' && go build -o "$work/check" .)
    exit
fi
if [[ $arch == amd64 && ${1:-} != --source ]]; then
    asset vpn-ui-amd64 https://github.com/Sir-MmD/vpn-ui/releases/download/v1.9.4/vpn-ui-amd64
    python3 ultra/bundles.py "$work/vpn-ui-amd64" "$work/worker/backend/bin/amd64"
else
    (cd "$work/worker" && git clone --no-checkout https://github.com/Sir-MmD/telemt third_party/telemt &&
        git -C third_party/telemt checkout --detach 1e6549df23136a676ef8ec36ef0f1d9af2a1083d && bash build/backend/build.sh "$arch")
fi
for asset in xl2tpd xl2tpd-control openvpn pptpd pptpctrl ocserv ocserv-worker occtl telemt pptp openconnect vpnc-script sstp-pppd-plugin.so {pppd,accel-ppp,libreswan,strongswan,sstpc}-bundle.tgz; do
    test -s "$work/worker/backend/bin/$arch/$asset" || { echo "Missing $asset" >&2; exit 1; }
done
(cd "$work/worker" && go test ./web/controller ./sub -run '^TestUltra' && go build -trimpath -ldflags="-s -w" -o "$work/ultra-worker" .)
(cd frontend && HUSKY=0 npm ci && npm run typecheck && npm run build)
go test ./internal/ultra
go test ./internal/web/service -run PublicIP
(cd "$work/worker" && go test ./web/service -run 'Ocserv|OpenVpn|Openconnect|SelfSignedServerCert|RadiusConsumers')
go build -trimpath -ldflags="-s -w" -o "$work/panel" .
base=x-ui-linux-$arch.tar.gz
asset "$base" "https://github.com/MHSanaei/3x-ui/releases/download/v3.13.0/$base"
bash ultra/sing-box.sh build "$work/sing-box-core"
asset mieru-src.tgz https://codeload.github.com/enfein/mieru/tar.gz/refs/tags/v3.41.0
python3 ultra/mieru.py "$work/mieru-src.tgz" "$work"
(cd "$work/mieru-3.41.0" && CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags="-s -w" -o "$work/mieru-core" ./cmd/mita)
asset TrustTunnel-src.tgz https://codeload.github.com/TrustTunnel/TrustTunnel/tar.gz/refs/tags/v1.3.1
echo "b9c69d0acdc61413d143a649e12d3858393e54460b1ee48ea8eff0701e437d62  $work/TrustTunnel-src.tgz" | sha256sum -c -
tar -xzf "$work/TrustTunnel-src.tgz" -C "$work"
tt="$work/TrustTunnel-1.3.1"
python3 ultra/trust_metrics.py "$tt"
(cd "$tt" && CARGO_TARGET_DIR="$tt/target" cargo build --locked --release --bin trusttunnel_endpoint)
python3 ultra/package.py "$work/$base" "$work/panel" "$work/ultra-worker" "$out" "$work/sing-box-core" "$work/mieru-core" "$tt/target/release/trusttunnel_endpoint" "$tt/LICENSE"
