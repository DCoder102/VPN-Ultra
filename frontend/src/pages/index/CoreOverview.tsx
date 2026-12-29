import { useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { HttpUtil } from '@/utils';
import { useState } from 'react';
import { Button } from 'antd';
type Health = 'running' | 'stopped' | 'failed' | 'unknown';
type Row = { id: string; name: string; state: Health };
type Overview = {
  catalog: { name: string; title: string; installed: boolean }[];
  status: { name: string; state: string }[];
  disabled?: string[];
};
type Service = { id: string; name: string; state: string };
function health(value?: string): Health {
  switch (value?.toLowerCase()) {
    case 'active':
    case 'running':
      return 'running';
    case 'disabled':
    case 'inactive':
    case 'stop':
    case 'stopped':
      return 'stopped';
    case 'failed':
    case 'error':
      return 'failed';
    default:
      return 'unknown';
  }
}
function useSource<T>(path: string) {
  return useQuery({
    queryKey: ['ultra', 'overview', path],
    queryFn: async () => {
      const result = await HttpUtil.get<T>('/panel/api/ultra/' + path, undefined, { silent: true });
      if (!result.success || !result.obj) throw new Error('Unavailable');
      return result.obj;
    },
    retry: false,
    refetchInterval: 30000,
    staleTime: 15000,
  });
}
export function CoreOverview({ xray }: { xray: string }) {
  const { t, i18n } = useTranslation();
  const fa = i18n.language.startsWith('fa');
  const [expanded, setExpanded] = useState(false);
  const worker = useSource<Overview>('overview');
  const box = useSource<{ installed: boolean; running: boolean }>('sing-box/status');
  const services = useSource<Service[]>('services');
  const labels = {
    running: fa ? 'در حال اجرا' : 'Running',
    stopped: fa ? 'متوقف' : 'Stopped',
    failed: fa ? 'خطا' : 'Failed',
    unknown: fa ? 'نامشخص' : 'Unknown',
  };
  const rows: Row[] = [{ id: 'xray', name: 'Xray', state: health(xray) }];
  if (box.isSuccess && box.data.installed)
    rows.push({
      id: 'sing-box',
      name: 'sing-box',
      state: box.data.running ? 'running' : 'stopped',
    });
  if (worker.isSuccess && Array.isArray(worker.data.catalog)) {
    const data = worker.data;
    for (const item of data.catalog)
      if (item.installed)
        rows.push({
          id: item.name,
          name: item.title,
          state: data.disabled?.includes(item.name)
            ? 'stopped'
            : health(data.status?.find((entry) => entry.name === item.name)?.state),
        });
  }
  if (services.isSuccess && Array.isArray(services.data))
    for (const item of services.data) {
      if (item.state !== 'missing' && !rows.some((row) => row.id === item.id))
        rows.push({ id: item.id, name: item.name, state: health(item.state) });
    }
  const pending = [worker, box, services].some((q) => q.isPending);
  const incomplete = [worker, box, services].some((q) => q.isError);
  const priority = { failed: 0, unknown: 1, stopped: 2, running: 3 };
  rows.sort((a, b) => priority[a.state] - priority[b.state]);
  return (
    <section className="fleet" aria-label={t('menu.vpn')}>
      <header>
        <Link to="/vpn">{t('menu.vpn')} ↗</Link>
        <span>
          {pending
            ? t('loading')
            : incomplete
              ? fa
                ? 'وضعیت بعضی هسته‌ها در دسترس نیست'
                : 'Some core states unavailable'
              : labels.running +
                ' · ' +
                rows.filter((row) => row.state === 'running').length +
                ' / ' +
                rows.length}
        </span>
        {rows.length > 6 && (
          <Button
            size="small"
            type="text"
            aria-expanded={expanded}
            onClick={() => setExpanded(!expanded)}
          >
            {expanded ? (fa ? 'کمتر' : 'Less') : '+' + (rows.length - 6)}
          </Button>
        )}
      </header>
      <ul>
        {rows.slice(0, expanded ? undefined : 6).map((row) => (
          <li key={row.id} data-health={row.state}>
            <bdi>{row.name}</bdi>
            <small>{labels[row.state]}</small>
          </li>
        ))}
      </ul>
    </section>
  );
}
