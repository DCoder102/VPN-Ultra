import { fireEvent, screen, within } from '@testing-library/react';
import { expect, vi, test, afterEach } from 'vitest';
import VpnPage from '@/pages/vpn/VpnPage';
import { HttpUtil } from '@/utils';
import { renderWithProviders } from './test-utils';
afterEach(() => vi.restoreAllMocks());
test('unifies protocols and routes identical IDs to the correct editor', async () => {
  const edit = vi.fn();
  const add = vi.fn();
  const base = { id: 1, enable: true, remark: 'edge' };
  const fixtures: Record<string, unknown> = {
    overview: {
      catalog: [{ title: 'OpenVPN', name: 'openvpn', backend: 'OpenVPN', installed: true }],
      system: {},
      status: [],
    },
    inbounds: [{ ...base, protocol: 'openvpn', port: 1194, settings: '{}' }],
    'sing-box/status': { enabled: true },
    'sing-box/inbounds': [{ ...base, protocol: 'AnyTLS', port: 443 }],
    progress: { install: { running: false }, uninstall: { running: false } },
    outbounds: { vpn: [], ssh: [], kinds: [] },
  };
  vi.spyOn(HttpUtil, 'get').mockImplementation(async (url) => ({
    success: true,
    msg: '',
    obj: fixtures[url.replace('/panel/api/ultra/', '')],
  }));
  renderWithProviders(
    <VpnPage embedded addXray={add} xray={[{ ...base, protocol: 'vless', port: 8443, edit }]} />,
  );
  await screen.findByText('AnyTLS');
  await screen.findByText('openvpn');
  fireEvent.click(screen.getByRole('button', { name: /add inbound/i }));
  const menu = await screen.findByRole('menu');
  expect(within(menu).queryByRole('menuitem', { name: 'Xray' })).toBeNull();
  expect(within(menu).getAllByText(/tuic/i)).toHaveLength(1);
  fireEvent.click(within(menu).getByText('VLESS'));
  expect(add).toHaveBeenCalledWith('vless');
  const manage = (re: RegExp) =>
    fireEvent.click(
      within(screen.getByRole('row', { name: re })).getByRole('button', { name: 'Manage' }),
    );
  manage(/vless/);
  expect(edit).toHaveBeenCalledTimes(1);
  fireEvent.change(screen.getByRole('textbox'), { target: { value: 'sing-box' } });
  expect(screen.queryByText('vless')).toBeNull();
  expect(screen.queryByText('openvpn')).toBeNull();
  manage(/AnyTLS/);
  expect(
    within(await screen.findByRole('dialog')).getByRole('switch', { name: 'AnyTLS 443' }),
  ).toBeTruthy();
  expect(edit).toHaveBeenCalledTimes(1);
});
