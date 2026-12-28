import { fireEvent, screen, within } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { HttpUtil } from '@/utils';
import ServiceCores from '@/pages/vpn/ServiceCores';
import { renderWithProviders } from './test-utils';

afterEach(() => vi.restoreAllMocks());

test('only dedicated units can be removed and a missing config blocks starting', async () => {
  const rows = [
    {
      id: 'headscale',
      name: 'Headscale',
      unit: 'vpn-ultra-headscale.service',
      state: 'inactive',
      boot: 'disabled',
      needsConfig: '/etc/vpn-ultra/headscale/config.yaml',
    },
    { id: 'nebula', name: 'Nebula', unit: 'nebula.service', state: 'inactive', boot: 'disabled' },
    { id: 'mieru', name: 'Mieru', unit: 'vpn-ultra-mieru.service', state: 'missing', boot: '' },
  ];
  vi.spyOn(HttpUtil, 'get').mockResolvedValue({ success: true, obj: rows, msg: '' });
  renderWithProviders(<ServiceCores />);
  const head = await screen.findByText('Headscale');
  const headRow = within(head.parentElement!.parentElement!);
  expect(headRow.getByRole('button', { name: 'Start' }).hasAttribute('disabled')).toBe(true);
  expect(headRow.getByRole('button', { name: 'Uninstall' })).toBeTruthy();
  const neb = within(screen.getByText('Nebula').parentElement!.parentElement!);
  expect(neb.queryByRole('button', { name: 'Uninstall' })).toBeNull();
  expect(neb.getByRole('button', { name: 'Start' }).hasAttribute('disabled')).toBe(false);
  expect(screen.getAllByRole('button', { name: 'Install' })).toHaveLength(1);
  fireEvent.click(headRow.getByRole('button', { name: 'Set up' }));
  const modal = within(await screen.findByRole('dialog'));
  const prepare = modal.getByRole('button', { name: 'Prepare configuration' });
  expect(prepare.hasAttribute('disabled')).toBe(true);
  fireEvent.change(modal.getByRole('textbox'), { target: { value: 'control.example.org' } });
  expect(prepare.hasAttribute('disabled')).toBe(false);
});
