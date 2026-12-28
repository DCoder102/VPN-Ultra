# VPN Ultra 1.4.0 preview

Linux amd64 with systemd. Test on a disposable server first. Back up the database, certificates and service configuration before updating.

- Search and sort Xray, sing-box and worker inbounds together. The advanced Xray tools remain available.
- Manage individual sing-box listeners and select a WireGuard device in client profiles.
- Add TUIC, Mieru and TrustTunnel controls. Prepare separate SoftEther, Nebula and Headscale services without starting them.
- Refresh the sign-in page, dashboard, navigation and service cards.

## Limits

SoftEther, Nebula and Headscale maintain separate accounts. Shared quota and IP enforcement across all engines are incomplete. Initial configuration requires administrator review. See ultra/services.md.

The isolated network tests used temporary peers. An in-place upgrade of a live deployment has not been validated.

## Test this build

```bash
sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/DCoder102/VPN-Ultra/v1.4.0/quick-install.sh)"
```
