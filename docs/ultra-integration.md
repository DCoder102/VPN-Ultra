# VPN Ultra 1.4.0 administration

## Services

The systemd installer expects the archive, checksum and install.sh together. Run it from a trusted directory. Use `vpn-ultra` for the management menu or `vpn-ultra help` for individual commands. The compatibility service x-ui hosts the web panel, Xray and subscriptions. The vpn-ultra worker runs privileged protocol operations on a local socket under /run/vpn-ultra. Restrict panel administration to trusted operators. Core provisioning can change packages, firewall rules, routes, kernel modules and listeners.

The VPN catalog includes OpenVPN, OpenConnect (AnyConnect protocol), SSH, WireGuard (wg-c), AmneziaWG, GRE, MTProto, SSTP, PPTP, L2TP and IKEv2. Kernel support and available packages vary. Some transports have no per-user authentication. An inbound in the catalog does not demonstrate a working client connection. Use a disposable VM with console access to evaluate each deployment.

## Identity and data

The primary clients table owns the account. vpn_access stores the selected VPN inbounds, generated login credentials and a private mapping key. The server checks the primary subscription before routing a request to its VPN profile. Treat every subscription link as a secret. The VPN profile path appends /vpn to the original subscription URL. Different clients may require different import formats. VPN-only users are created via the Clients page. For mixed users the panel saves the main record before VPN assignment. If the second step fails, reopen the saved user and retry the VPN selection. A background job reconciles changes and revocations. The panel adds traffic deltas from the VPN worker and optional sing-box API to the primary traffic row. A restart between polls can drop usage. Keep TCP port 19867 private on the local host.

The worker maintains an ephemeral SQLite working copy in /run. The vpn_runtime row stores a snapshot inside the panel database after writes, periodically and during normal shutdown. Unflushed changes can be lost on abrupt shutdown. Legacy worker data is imported at first startup if no snapshot exists. Review legacy users and reassign them manually. Matching names alone do not link accounts. Retain the old database until migration is verified.

Use `vpn-ultra backup` and `vpn-ultra restore FILE` with SQLite. These commands stop services temporarily and validate the database and runtime snapshot. Restore first backs up the current database in the database directory. Use an owner-only directory and encrypted offline storage. Back up /etc/x-ui, /var/lib/vpn-ultra, external credentials, TLS keys, protocol configuration, node identities and system network settings separately. For PostgreSQL stop both units, use native database backup and restore, then start both. After web database replacement restart both units and check that all memberships are current. Test recovery in isolation before production use.

## Network access

Set XUI_SERVER_IP for installation behind NAT. Public IP discovery uses HTTPS to ipify and discloses the contacting IP to that provider. VPN_ULTRA_LOCAL_IP_ONLY=1 skips the automatic public lookup. Set service environment variables in the systemd environment file as well as in the installer shell. Online panel update checks require VPN_ULTRA_ONLINE_UPDATES=1 and a configured VPN_ULTRA_REPO in owner/repository form. The default release repository is DCoder102/VPN-Ultra. No repository token is bundled. Xray and geodata downloads, certificates, system packages, configured bots, nodes and external subscription sources have their own network requirements.

## Build and verification

Run `bash ultra/build.sh` in a clean Linux build environment with Go, CGO, a C compiler, Node.js, npm, Python 3, Git, curl and standard archive tools. Use the exact dependencies in go.mod and frontend/package-lock.json. The build verifies the pinned base archive and assembles the CLI, web panel and worker. See NOTICE.md for source and license information. The packaged target is Linux amd64. Other architectures and PostgreSQL recovery require separate validation.

Run the scripts under ultra/tests only inside a dedicated disposable Debian VM. They create real accounts and privileged network interfaces. Never use them on a production host.
