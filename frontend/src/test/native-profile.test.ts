import { it, expect } from 'vitest';
import { nativeProfile } from '../pages/clients/nativeProfile';
const user = { login: 'lab', password: 'fake-password' };
it('exports both Mieru transports and respects endpoint type', () => {
  for (const [host, key] of [
    ['example.net', 'domainName'],
    ['127.0.0.1', 'ipAddress'],
    ['[::1]', 'ipAddress'],
  ]) {
    const cfg = JSON.parse(nativeProfile('Mieru', host, 4567, user)!);
    expect(cfg.socks5ListenLAN).toBe(false);
    expect(cfg.profiles[0].servers[0][key]).toBe(host.replace('[', '').replace(']', ''));
    expect(cfg.profiles[0].servers[0].portBindings).toEqual([
      { protocol: 'TCP', port: 4567 },
      { protocol: 'UDP', port: 4567 },
    ]);
  }
});
it('exports TrustTunnel with TLS verification enabled', () => {
  const cfg = nativeProfile('TrustTunnel', 'example.net', 4443, user);
  expect(cfg).toContain('skip_verification = false');
  expect(nativeProfile('TrustTunnel', 'example.net', 4443, user, 'http3')).toContain(
    'upstream_protocol = "http3"',
  );
  expect(cfg).toContain('addresses = ["example.net:4443"]');
  expect(nativeProfile('TUIC', 'example.net', 123, user)).toBeNull();
});
