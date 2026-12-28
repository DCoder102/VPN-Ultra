import { expect, it } from 'vitest';
import { clientLinks } from '../pages/clients/clientLinks';
it('shows only one selected device and keeps unrelated profiles', () => {
  const list = ['wg://a', 'wireguard://b', 'WG://c', 'wg://a', 'trojan://d'];
  expect(clientLinks(list, 0).visible).toEqual(['wg://a', 'trojan://d']);
  expect(clientLinks(list, 1).visible).toEqual(['wireguard://b', 'trojan://d']);
  expect(clientLinks(list, 99).devices).toHaveLength(3);
});
