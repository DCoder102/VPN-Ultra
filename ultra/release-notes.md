# VPN Ultra 1.3.0

Linux amd64 with systemd. Tested on Ubuntu 24.04 and 26.04 in disposable VMs. Take a database backup and copy certificates and settings before updating.

- Fixed the AmneziaWG kernel build on Ubuntu 7.0.0-48-generic. Verified actual tunnel traffic for AmneziaWG, WireGuard, OpenVPN UDP/TCP and OpenConnect in AnyConnect mode.
- Added sing-box controls, AnyTLS and NaiveProxy assignments, and synchronization with the panel certificate.
- Added a VPN tab to Inbounds, grouped device profiles and removed synthetic Trojan cards from the combined subscription.
- Preserved VPN usage on database migrations. Added conflict checks for enabled local listeners and an experimental SQLite import into an empty installation.
- The public CLI is vpn-ultra. Existing internal service and storage names remain for upgrade compatibility.

## Install

```bash
sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/DCoder102/VPN-Ultra/v1.3.0/quick-install.sh)"
```

## Limitations

Accounting polls counters periodically and may miss traffic across restarts. A simultaneous IP limit across every core is not guaranteed. Only sing-box automatically follows the panel certificate in this integration. Other protocols may require separate credentials or PKI. MTProto end-to-end behavior, all protocol combinations and cross-engine PostgreSQL restore have not been verified. The import tool does not merge existing accounts or transfer remote node settings.
