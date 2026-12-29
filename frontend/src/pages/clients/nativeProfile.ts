export function nativeProfile(
  protocol: string,
  host: string,
  port: number,
  profile: { login: string; password: string },
  transport: 'http2' | 'http3' = 'http2',
) {
  const address = host.replace(/^\[|\]$/g, '');
  if (protocol === 'SoftEther') {
    return ['SoftEther VPN Client', 'Host: ' + address, 'Port: ' + port, 'Virtual Hub: DEFAULT', 'Username: ' + profile.login, 'Password: ' + profile.password].join('\n');
  }
  if (protocol === 'Mieru') {
    const server = {
      ...(address.includes(':') || /^\d+\.\d+\.\d+\.\d+$/.test(address)
        ? { ipAddress: address }
        : { domainName: address }),
      portBindings: ['TCP', 'UDP'].map((protocol) => ({ protocol, port })),
    };
    return JSON.stringify(
      {
        profiles: [
          {
            profileName: 'VPN Ultra',
            user: { name: profile.login, password: profile.password },
            servers: [server],
          },
        ],
        activeProfile: 'VPN Ultra',
        rpcPort: 8964,
        socks5Port: 1080,
        socks5ListenLAN: false,
      },
      null,
      2,
    );
  }
  if (protocol === 'TrustTunnel') {
    const values = {
      hostname: address,
      addresses: [host + ':' + port],
      custom_sni: '',
      has_ipv6: false,
      username: profile.login,
      password: profile.password,
      client_random_prefix: '',
      client_random_auth_key: '',
      skip_verification: false,
      certificate: '',
      upstream_protocol: transport,
      anti_dpi: false,
      name: 'VPN Ultra',
      dns_upstreams: [],
    };
    return (
      Object.entries(values)
        .map(([k, v]) => k + ' = ' + JSON.stringify(v))
        .join('\n') + '\n'
    );
  }
  return null;
}
