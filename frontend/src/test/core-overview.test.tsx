import { MemoryRouter } from 'react-router';
import { screen, within } from '@testing-library/react';
import { expect, vi, test, afterEach } from 'vitest';
import { CoreOverview } from '@/pages/index/CoreOverview';
import { HttpUtil } from '@/utils';
import { renderWithProviders } from './test-utils';
afterEach(() => vi.restoreAllMocks());
test('shows independent service states without counting an unavailable worker as stopped', async () => {
  vi.spyOn(HttpUtil, 'get').mockImplementation(async (path) => ({
    success: !path.endsWith('overview'),
    msg: '',
    obj: path.endsWith('services')
      ? [
          { id: 'nebula', name: 'Nebula', state: 'failed' },
          { id: 'missing', name: 'Absent', state: 'missing' },
        ]
      : { running: true, installed: true },
  }));
  renderWithProviders(
    <MemoryRouter>
      <CoreOverview xray="running" />
    </MemoryRouter>,
  );
  await screen.findByText('Some core states unavailable');
  expect(screen.queryByText('Absent')).toBeNull();
  expect(within(screen.getByText('Nebula').closest('li')!).getByText('Failed')).toBeTruthy();
  expect(screen.getAllByText('Running')).toHaveLength(2);
});
