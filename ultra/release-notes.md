# VPN Ultra 1.1.0-rc.1

Private test build for Linux amd64 with systemd. Verify SHA256SUMS, extract the Linux ZIP and run the local installer from the extracted directory.

- Select Xray and VPN inbounds for one client, including VPN-only accounts.
- Persist VPN state in the main database and reconcile disabled and deleted accounts.
- Manage services and SQLite backups with vpn-ultra.
- Pass the worker database path to OpenVPN authentication hooks.
- Remove panel advertising and configure the panel update repository explicitly.

Keep a backup before upgrading. Existing separate users need manual review. Traffic totals remain separate across engines. Protocol, kernel and full machine recovery testing is incomplete. See README.md and docs/ultra-integration.md before use.
