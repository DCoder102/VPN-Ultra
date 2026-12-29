import { expect, it } from 'vitest';
import { clientLinks } from '../pages/clients/clientLinks';
it('shows only one selected device and keeps unrelated profiles', () => {
  const list = ['wg://a', 'wireguard://b', 'WG://c', 'wg://a', 'trojan://d'];
  expect(clientLinks(list, {}).visible).toEqual(['wg://a', 'trojan://d']);
  expect(clientLinks(list, { WireGuard: 1 }).visible).toEqual(['wireguard://b', 'trojan://d']);
  expect(clientLinks(list, { WireGuard: 99 }).devices[0].count).toBe(3);
});

it('selects one key per endpoint without changing the other inbound', () => {
  const links = [51820, 51821].flatMap((port) =>
    Array.from(
      { length: 10 },
      (_, i) => 'wireguard://key' + i + '@vpn.example:' + port + '#Device' + i,
    ),
  );
  const { devices, visible } = clientLinks(links, { 'WireGuard · vpn.example:51821': 3 });
  expect(devices).toHaveLength(2);
  expect(visible).toEqual([links[0], links[13]]);
});
