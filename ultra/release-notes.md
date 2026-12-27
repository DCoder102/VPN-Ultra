# VPN Ultra 1.1.0

Release for Linux amd64 with systemd. Verify SHA256SUMS, extract the Linux ZIP and run the local installer from the extracted directory.

- Select Xray and VPN inbounds for one client, including VPN-only accounts.
- Persist VPN state in the main database and reconcile disabled and deleted accounts.
- Manage services and SQLite backups with vpn-ultra.
- Pass the worker database path to OpenVPN authentication hooks.
- Remove panel advertising and configure the panel update repository explicitly.

Keep a backup before upgrading. Existing separate users need manual review. Traffic totals remain separate across engines. Tested on Debian 12 amd64 with SQLite. The OpenConnect client in AnyConnect mode passed. The proprietary Cisco client was not tested. Telegram MTProto timed out. PostgreSQL recovery and other kernels need validation. See README.md and docs/ultra-integration.md before use.
