# VPN Ultra software notices

VPN Ultra modifications (c) 2026 DCoder102 and contributors. Modified on 2026-12-28.
Published by DCoder102 with development assistance from OpenAI Codex and ChatGPT.
Distributed under GNU GPL version 3. See LICENSE. No warranty is provided.

The original copyrights and license notices remain with the respective authors.

- [MHSanaei/3x-ui v3.13.0](https://github.com/MHSanaei/3x-ui/tree/522ad1e4b1da642e3acb3c22af0e920b585ca5ce), GPLv3. The panel, UI, installer, service and update scripts have been modified for VPN Ultra.
- [Sir-MmD/vpn-ui v1.9.4](https://github.com/Sir-MmD/vpn-ui/tree/8044e0ad45c60149439546ea0fd99371a4d3c03d), GPLv3. The source archive under ultra/vendor, the transformation in ultra/prepare.py and the Go files under ultra/_worker together define the VPN worker. Its web server, startup sequence, service management, SSH listener and public entry points have been changed.
- The panel source, worker source, dependency manifests, integration tests and build scripts accompany tag v1.2.0 in the release repository.

The GPL notice for this project does not replace the licenses of independently
distributed programs, data files or libraries. The x-ui/bin folder carries the
upstream Xray license and README. The release includes the upstream mtg
executable, geodata, and an embedded set of protocol daemons and tools. These
include OpenVPN, ocserv, OpenConnect, xl2tpd, PPTP, PPP, SSTP, accel-ppp,
strongSwan, Libreswan and telemt. Their build inputs and upstream references
are described in the pinned worker source under build/backend, the telemt
revision in ultra/build.sh, and the 3x-ui release at the revision above.
Go and JavaScript dependency versions are recorded in the corresponding
go.mod, go.sum and package-lock.json files.

Before redistributing the binaries, review each
component's redistribution requirements, notices and corresponding source.
No affiliation with or endorsement by the upstream projects or Cisco is implied.

The full build includes [sing-box 1.14.11](https://github.com/SagerNet/sing-box/tree/v1.14.11), copyright 2022 nekohasekai, GPLv3 or later. Dependency changes and reproducible build instructions are in ultra/sing-box.sh.

The full build includes a modified [Mieru 3.41.0](https://github.com/enfein/mieru/tree/v3.41.0) server under GPLv3. The pinned source, session reporting changes and dependency adjustment are documented in ultra/mieru.py and ultra/build.sh.

The bundled [TrustTunnel 1.3.1](https://github.com/TrustTunnel/TrustTunnel/tree/v1.3.1) endpoint is modified to report distinct active client IPs by ultra/trust_metrics.py. Its Apache 2.0 license is included as TrustTunnel-LICENSE.
