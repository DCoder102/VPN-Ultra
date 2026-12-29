# VPN Ultra managed Linux devices

Use a dedicated TUN interface per managed account. Install Python 3.9+, systemd and nftables. Keep console access independent of this interface. The panel must be reachable over direct HTTPS outside the mesh with a trusted certificate. A reverse proxy or shared NAT can collapse several device addresses into one.

1. Open Clients → Client information → Device meters. Register each device separately under Nebula or Headscale. Save the one-time JSON as /root/meter.json owned by root with mode 0600. Set interface to the actual dedicated interface such as nebula0 or tailscale0. For a private CA set the optional ca field to an absolute PEM file under /etc.
2. Extract both scripts together and run `sudo bash install-device-meter.sh /root/meter.json` on that device. Protect the original token or remove the extra copy after installation.
3. Check `systemctl status vpn-ultra-meter@nebula0` and refresh the device list. Substitute the actual interface name. Verify byte deltas with test traffic before enabling user access.

Reports run roughly every five seconds. A missing renewal expires after 15 seconds. The agent counts interface TX and RX, including background traffic. Two metered endpoints on one account both contribute. The first reading sets a baseline. Preserve /var/lib/vpn-ultra-meter across upgrades. For new enrollment stop the instance and archive the previous interface JSON state outside this directory first.

Revoking the device prevents renewal. Stopping the service leaves a blocking rule in place until the dedicated nftables table is removed or the host reboots. To retire a device, disconnect the mesh first, revoke the token and disable the instance with systemctl disable --now. Remove only its own table (for nebula0 use nft delete table inet vu_meter_nebula0). Protect the host firewall from ruleset flushes and ensure the agent is up before granting mesh access.

This is cooperative endpoint accounting. A device administrator can bypass it. It does not enroll mesh peers, enforce unmanaged devices, or count unique packets across endpoints.
