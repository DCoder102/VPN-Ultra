# Optional Linux services

These adapters target Linux amd64 with systemd. The dedicated installer downloads a pinned release over HTTPS and verifies SHA-256 before extraction. It needs curl, tar and basic system utilities. SoftEther additionally requires GCC and the system C development files.

## Lifecycle

Install a dedicated unit from the panel's Cores page or use one of the following commands. Installation leaves it stopped. To start, confirm the selected ports and configuration, then use the service controls in the panel. Autostart and the current running state are separate controls.

```sh
sudo vpn-ultra service install trusttunnel
sudo vpn-ultra service install mieru
sudo vpn-ultra service install nebula
sudo vpn-ultra service install headscale
sudo vpn-ultra service install softether
```

For an already managed distribution package, use `sudo vpn-ultra service attach NAME` instead. This delegates service control to the panel. It does not import users or change the service configuration. Use `sudo vpn-ultra service detach NAME` to revoke control. Dedicated and attached units cannot be used together for the same core.

| Name | Dedicated version | Supported distribution unit | Configuration |
| --- | --- | --- | --- |
| trusttunnel | 1.3.1 | trusttunnel.service | Generated HTTP/2 and HTTP/3 endpoint and credentials |
| mieru | 3.41.0 | mita.service | Generated TCP and UDP endpoint |
| nebula | 1.12.0 | nebula.service | /etc/vpn-ultra/nebula/nebula.yml |
| headscale | 0.29.9 | headscale.service | /etc/vpn-ultra/headscale/config.yaml |
| softether | 4.44-9807-rtm | softether-vpnserver.service | /etc/vpn-ultra/softether/vpn_server.config |

## Managed client profiles

In Inbounds, select the VPN tab and create one Mieru or TrustTunnel listener per dedicated service. Assign it to an enabled client and wait for reconciliation before the first start. The service reloads through a restart when its active client set changes, which can interrupt connections. Removing the last active user stops the service. Start it again after reassigning users. An expired or disabled account is excluded at the next successful reconciliation. Usage from these two services is not yet metered. Do not rely on panel quotas or IP limits to cap their traffic.

TrustTunnel needs a current panel TLS key pair. The service receives a group-readable copy of the key under its private configuration directory. Use a single certificate name matching the actual client endpoint and a trusted certificate chain. The downloaded TOML is an endpoint profile for the client setup wizard. Mieru provides a JSON profile for its client. Both exports use the browser hostname. Check the hostname if the panel is behind a reverse proxy.

## Separately managed networks

Nebula can use an existing identity or initialize a new discovery network. Keep the CA signing key offline. Headscale requires a public URL, network prefixes, a database and an enrollment policy. Use /var/lib/vpn-ultra-headscale for writable state and /run/vpn-ultra-headscale for its socket. SoftEther requires a server configuration with explicit listeners, a protected admin account and a virtual hub. The initial file is copied once to /var/lib/vpn-ultra-softether. Later changes are maintained there.

For these three services, make the config and required keys readable by the corresponding dedicated service group (vu-nebula, vu-headscale or vu-softether) without granting public access. Their accounts and usage remain independent. Check their ports separately. Panel database backup does not include separate service state, keys or configuration.

Stop a dedicated core and remove its managed inbounds before uninstalling. Removal preserves its service account, configuration and state. For diagnostics, inspect the specific unit with journalctl on the host. Keep logs and profiles private.

## Prepare a service in the panel

Install the dedicated service first. With the service stopped and its configuration absent, choose Prepare configuration and a port from 1024 through 65535. Review the generated files before starting the service separately.

- Headscale listens on loopback. Configure an HTTPS reverse proxy for the public hostname. Review UDP 3478 for STUN.
- Nebula preserves a complete ca.crt, host.crt and host.key in /etc/vpn-ultra/nebula. On an empty installation choose an unused private host CIDR. Setup creates a discovery node and stores the CA key in /etc/vpn-ultra/nebula-authority/ca.key. Move this key to secure offline storage. Peer certificates and explicit traffic rules are still required.
- SoftEther stores the generated administrator password in /etc/vpn-ultra/softether/admin-password. Keep it private and configure the hub and accounts before exposing any listener.

These services use separate identities. Panel quotas and IP limits do not cover their clients.
