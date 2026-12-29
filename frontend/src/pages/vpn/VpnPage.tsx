import { EditorTitle } from '@/layouts/EditorTitle';
import { Protocols } from '@/schemas/primitives';
import ServiceCores from './ServiceCores';
import { WorkspaceHeader } from '@/layouts/WorkspaceHeader';
import { useEffect, useState, useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Input,
  InputNumber,
  Select,
  Alert,
  Button,
  Card,
  ConfigProvider,
  Flex,
  Layout,
  Modal,
  Popconfirm,
  Space,
  Spin,
  Switch,
  Table,
  Dropdown,
  Tag,
  Typography,
} from 'antd';
import { PlusOutlined, ReloadOutlined } from '@ant-design/icons';
import { HttpUtil } from '@/utils';
import { withBasePath } from '@/api/http-init';
import AppSidebar from '@/layouts/AppSidebar';
import { useTheme } from '@/hooks/useTheme';
import { Editor, type Draft, type Kind, api, coreName } from './Editor';
import './vpn.css';

type Core = {
  name: string;
  title: string;
  backend: string;
  installed: boolean;
  builtin: boolean;
  inbounds: number;
  shares?: string[];
  conflicts?: { what: string; detail: string }[];
};
type Overview = {
  catalog: Core[];
  disabled: string[] | null;
  status: { name: string; state: string; detail: string }[];
  system: { ipForward: boolean; nftables: boolean; iproute: boolean; modulesOk: boolean };
};
type Run = {
  running: boolean;
  done: boolean;
  steps: { name: string; msg: string; ok: boolean; warn?: boolean; log?: string }[];
  kept?: string[];
  rebootRequired?: boolean;
};
type Progress = { install: Run; uninstall: Run };
type Inbound = {
  id: number;
  protocol: string;
  port: number;
  enable: boolean;
  remark: string;
  settings: string;
  listen: string;
  up: number;
  down: number;
};
type Tunnel = {
  tag: string;
  kind: string;
  settings?: Record<string, unknown>;
  enable: boolean;
  remark: string;
  via?: string;
};
type Tunnels = { vpn: Tunnel[]; ssh: Tunnel[]; kinds: Kind[] };

type Entry = { id: number; protocol: string; port: number; remark: string; enable: boolean };
export default function VpnPage({
  embedded = false,
  outboundView = false,
  xray = [],
  addXray,
  refreshXray,
  children,
}: {
  embedded?: boolean;
  outboundView?: boolean;
  children?: (mixed: boolean) => React.ReactNode;
  refreshXray?: () => void;
  xray?: (Entry & { edit: () => void })[];
  addXray?: (protocol: string) => void;
} = {}) {
  const [query, setQuery] = useState('');
  const [selection, setSelection] = useState('');

  const { i18n, t } = useTranslation();
  const tr = (en: string, fa: string) => (i18n.language.startsWith('fa') ? fa : en);
  const { isDark, isUltra, antdThemeConfig } = useTheme();
  const [data, setData] = useState<Overview>();
  const [ins, setIns] = useState<Inbound[]>([]);
  const [outs, setOuts] = useState<Tunnels>();
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(true);
  const [draft, setDraft] = useState<Draft>();
  const [detail, setDetail] = useState('');
  const [run, setRun] = useState<Run>();
  const [job, setJob] = useState<keyof Progress>();
  const [modal, holder] = Modal.useModal();
  const refresh = useCallback(async () => {
    const [ov, rows, tunnels, p] = await Promise.all([
      HttpUtil.get<Overview>(api + 'overview', undefined, { silent: true }),
      HttpUtil.get<Inbound[]>(api + 'inbounds', undefined, { silent: true }),
      HttpUtil.get<Tunnels>(api + 'outbounds', undefined, { silent: true }),
      HttpUtil.get<Progress>(api + 'progress', undefined, { silent: true }),
    ]);
    setBusy(false);
    const failed = [ov, rows, tunnels, p].find((v) => !v.success);
    if (failed || !ov.obj || !Array.isArray(ov.obj.catalog) || !Array.isArray(rows.obj)) {
      setData(undefined);
      setError(failed?.msg || 'VPN Ultra worker unavailable');
      return;
    }
    setError('');
    setData(ov.obj);
    setIns(rows.obj ?? []);
    setOuts(tunnels.obj ?? undefined);
    if (p.obj?.install?.running) setJob('install');
    else if (p.obj?.uninstall?.running) setJob('uninstall');
  }, []);
  useEffect(() => {
    const timer = window.setTimeout(refresh, 0);
    return () => window.clearTimeout(timer);
  }, [refresh]);
  useEffect(() => {
    if (!job) return;
    let active = true;
    let timer: number;
    const poll = async () => {
      const state = await HttpUtil.get<Progress>(api + 'progress', undefined, { silent: true });
      if (!active) return;
      if (!state.success || !state.obj) {
        setError(state.msg);
        setJob(undefined);
        return;
      }
      const current = state.obj[job];
      setRun(current);
      if (!current.running) {
        setJob(undefined);
        void refresh();
        return;
      }
      timer = window.setTimeout(poll, 1500);
    };
    void poll();
    return () => {
      active = false;
      window.clearTimeout(timer);
    };
  }, [job, refresh]);
  const locked = busy || !!job;
  const mutate = async (path: string, body: Record<string, string> = {}, op?: keyof Progress) => {
    setBusy(true);
    const result = await HttpUtil.post(api + path, body, { timeout: 95000 });
    setBusy(false);
    if (result.success && op) {
      setRun(undefined);
      setJob(op);
    } else await refresh();
  };
  const action = (item: Core, op: string, label: string) => {
    const install = op === 'install';
    const warning = install
      ? tr(
          'This may install packages, change host networking, firewall rules and kernel modules. Review existing services first.',
          'ممکن است بسته‌ها، شبکه، فایروال و ماژول‌های کرنل تغییر کنند. سرویس‌های موجود را بررسی کنید.',
        )
      : tr('Active connections may be interrupted.', 'ممکن است اتصال‌های فعال قطع شوند.');
    modal.confirm({
      title: label + ' · ' + item.title,
      content: (
        <>
          <p>{warning}</p>
          {install &&
            item.conflicts?.map((c) => (
              <Alert key={c.what} type="warning" title={c.what} description={c.detail} />
            ))}
          {op === 'uninstall' && item.shares?.length ? (
            <p>
              {tr('Shared with', 'مشترک با')} {item.shares.join(', ')}
            </p>
          ) : null}
        </>
      ),
      okText: label,
      cancelText: tr('Cancel', 'لغو'),
      okButtonProps: { danger: op === 'uninstall' },
      onOk: () =>
        mutate(
          'core/' + item.name + '/' + op,
          { confirm: 'yes' },
          op === 'install' || op === 'uninstall' ? op : undefined,
        ),
    });
  };
  const available =
    data?.catalog.filter((c) => c.installed && !data.disabled?.includes(c.name)) ?? [];
  const getDetail = async (path: string, email?: string) => {
    const result = await HttpUtil.get(api + path, email ? { email } : undefined);
    if (result.success)
      setDetail(
        typeof result.obj === 'string' ? result.obj || '—' : JSON.stringify(result.obj, null, 2),
      );
  };
  const [filter, setFilter] = useState<'all' | 'installed' | 'available'>('all');
  const installed = data?.catalog.filter((c) => c.installed).length ?? 0;
  const [box, setBox] = useState<{
    installed: boolean;
    enabled: boolean;
    running: boolean;
    bundled: boolean;
    mieru: boolean;
    trusttunnel: boolean;
    certificate: boolean;
  }>();
  type Listener = { enable: boolean; id: number; protocol: string; port: number; remark: string };
  const [listeners, setListeners] = useState<Listener[]>([]);
  const [protocol, setProtocol] = useState('AnyTLS');
  const [port, setPort] = useState<number | null>(null);
  const [remark, setRemark] = useState('');
  const [pending, setPending] = useState(false);
  const loadBox = useCallback(async () => {
    const response = await HttpUtil.get<NonNullable<typeof box>>(
      api + 'sing-box/status',
      undefined,
      { silent: true },
    );
    if (response.success && response.obj) setBox(response.obj);
    const list = await HttpUtil.get<Listener[]>(api + 'sing-box/inbounds', undefined, {
      silent: true,
    });
    if (list.success && Array.isArray(list.obj)) setListeners(list.obj);
  }, []);
  useEffect(() => {
    if (outboundView) return;
    const initial = setTimeout(() => void loadBox(), 0);
    const timer = setInterval(() => void loadBox(), 15000);
    return () => {
      clearTimeout(initial);
      clearInterval(timer);
    };
  }, [loadBox, outboundView]);
  const changeBox = async (action: string) => {
    setPending(true);
    try {
      await HttpUtil.post(api + 'sing-box/' + action, {});
      await loadBox();
    } finally {
      setPending(false);
    }
  };
  const totalCores = 1 + Number(!!box) + (data?.catalog.length ?? 0);
  const installedCores = 1 + Number(!!box?.installed) + installed;
  const coreCards = !embedded && (
    <Flex vertical gap={18}>
      <Flex className="vpn-summary" align="center" justify="space-between" gap={12} wrap>
        <div>
          <Typography.Title level={4}>
            {tr('Protocol management', 'مدیریت پروتکل‌ها')}
          </Typography.Title>
          <Typography.Text type="secondary">
            {tr(
              'Assign one or more protocols to each account in Clients.',
              'برای هر حساب، پروتکل‌های دلخواه را در بخش کاربران انتخاب کنید.',
            )}
          </Typography.Text>
        </div>
        <Button href={withBasePath('/panel/clients')} type="primary">
          {tr('Manage clients', 'مدیریت کاربران')}
        </Button>
      </Flex>
      <Space wrap>
        {(['all', 'installed', 'available'] as const).map((value, i) => (
          <Button
            key={value}
            type={filter === value ? 'primary' : 'default'}
            onClick={() => setFilter(value)}
          >
            {[tr('All', 'همه'), tr('Installed', 'نصب‌شده'), tr('Available', 'قابل نصب')][i]} ·{' '}
            {[totalCores, installedCores, totalCores - installedCores][i]}
          </Button>
        ))}
      </Space>
      <div className="vpn-grid">
        {' '}
        {filter !== 'available' && (
          <Card
            size="small"
            title={
              <Space>
                <span className="vpn-mark">XR</span>Xray
              </Space>
            }
            extra={<Tag color="blue">{tr('Built in', 'داخلی')}</Tag>}
          >
            <Space wrap>
              <Button href={withBasePath('/panel/inbounds')}>{t('menu.inbounds')}</Button>
              <Button href={withBasePath('/panel/xray')}>{t('menu.xray')}</Button>
              <Button onClick={() => void HttpUtil.post('/panel/api/server/restartXrayService')}>
                {tr('Restart', 'راه‌اندازی مجدد')}
              </Button>
              <Popconfirm
                title={tr('Stop Xray?', 'توقف Xray؟')}
                onConfirm={() => HttpUtil.post('/panel/api/server/stopXrayService')}
              >
                <Button danger>{tr('Stop', 'توقف')}</Button>
              </Popconfirm>
            </Space>
          </Card>
        )}
        {box && (filter === 'all' || (filter === 'installed') === box.installed) && (
          <Card
            size="small"
            title={
              <Space>
                <span className="vpn-mark">SB</span>sing-box
              </Space>
            }
            extra={
              <Tag color={box.running ? 'green' : 'default'}>
                {box.running
                  ? tr('Running', 'فعال')
                  : box.enabled
                    ? tr('Enabled, waiting for service or users', 'در انتظار سرویس یا کاربر')
                    : tr('Inactive', 'غیرفعال')}
              </Tag>
            }
          >
            <Flex vertical gap={12}>
              <Typography.Text>AnyTLS · NaiveProxy · Trojan · Hysteria2 / TUIC</Typography.Text>
              {!box.certificate && (
                <Alert
                  type="warning"
                  title={tr(
                    'Set a valid panel TLS certificate first.',
                    'ابتدا گواهی معتبر پنل را تنظیم کنید.',
                  )}
                />
              )}
              <Space wrap>
                {box.installed ? (
                  <>
                    <Switch
                      checked={box.enabled}
                      loading={pending}
                      aria-label="sing-box"
                      onChange={(on) => void changeBox(on ? 'enable' : 'disable')}
                    />
                    <Popconfirm
                      title={tr('Remove sing-box?', 'حذف sing-box؟')}
                      onConfirm={() => changeBox('remove')}
                    >
                      <Button danger disabled={pending}>
                        {tr('Remove', 'حذف')}
                      </Button>
                    </Popconfirm>
                  </>
                ) : (
                  <Button
                    type="primary"
                    loading={pending}
                    disabled={!box.certificate || !box.bundled}
                    onClick={() => void changeBox('install')}
                  >
                    {tr('Install', 'نصب')}
                  </Button>
                )}
              </Space>
            </Flex>
          </Card>
        )}
        {data?.catalog
          .filter((c) => filter === 'all' || (filter === 'installed' ? c.installed : !c.installed))
          .map((item) => {
            const live = data.status.find((c) => c.name === item.name);
            const off = data.disabled?.includes(item.name);
            const state = off ? 'disabled' : (live?.state ?? 'unknown');
            return (
              <Card
                key={item.name}
                size="small"
                title={
                  <Space>
                    <span className="vpn-mark">{item.name.slice(0, 2).toUpperCase()}</span>
                    {item.name === 'openconnect' ? 'Cisco / OpenConnect' : item.title}
                  </Space>
                }
                extra={
                  <Tag
                    color={
                      state === 'running'
                        ? 'green'
                        : state === 'error'
                          ? 'red'
                          : state === 'idle'
                            ? 'blue'
                            : 'default'
                    }
                  >
                    {state.replaceAll('_', ' ')}
                  </Tag>
                }
              >
                <Flex vertical gap={12}>
                  <Flex justify="space-between" gap={4}>
                    <Typography.Text type="secondary">
                      {item.backend.replace(' (vpn-ui)', '')}
                    </Typography.Text>
                    {item.installed && (
                      <Switch
                        checked={!off}
                        disabled={locked}
                        aria-label={item.title}
                        onChange={() =>
                          action(
                            item,
                            off ? 'enable' : 'disable',
                            off ? tr('Enable', 'فعال‌سازی') : tr('Disable', 'غیرفعال‌سازی'),
                          )
                        }
                      />
                    )}
                  </Flex>
                  {item.installed && (
                    <Typography.Text>
                      {item.inbounds} {tr('inbounds', 'ورودی')} · {live?.detail}
                    </Typography.Text>
                  )}
                  {item.name === 'pptp' && (
                    <Typography.Text type="warning">
                      {tr('Legacy protocol', 'پروتکل قدیمی')}
                    </Typography.Text>
                  )}
                  <Space wrap>
                    {item.installed ? (
                      <>
                        <Button
                          size="small"
                          disabled={locked || off}
                          onClick={() => setDraft({ name: item.name })}
                          icon={<PlusOutlined aria-hidden />}
                        >
                          {tr('Inbound', 'ورودی')}
                        </Button>
                        <Button
                          size="small"
                          disabled={locked || off}
                          onClick={() => action(item, 'restart', tr('Restart', 'راه‌اندازی مجدد'))}
                        >
                          {tr('Restart', 'راه‌اندازی مجدد')}
                        </Button>
                        <Button size="small" onClick={() => getDetail('logs/' + item.name)}>
                          {tr('Logs', 'گزارش')}
                        </Button>
                        {!item.builtin && (
                          <Button
                            size="small"
                            danger
                            disabled={locked || off || item.inbounds > 0}
                            onClick={() => action(item, 'uninstall', tr('Uninstall', 'حذف هسته'))}
                          >
                            {tr('Uninstall', 'حذف هسته')}
                          </Button>
                        )}
                      </>
                    ) : (
                      <Button
                        type="primary"
                        disabled={locked}
                        onClick={() => action(item, 'install', tr('Install', 'نصب'))}
                      >
                        {tr('Install', 'نصب')}
                      </Button>
                    )}
                  </Space>
                </Flex>
              </Card>
            );
          })}
      </div>
      <ServiceCores />
    </Flex>
  );
  async function saveBox(id?: number, action = 'delete') {
    setPending(true);
    try {
      const result = await HttpUtil.post(
        api + 'sing-box/inbounds',
        id ? { action, id: String(id) } : { protocol, port: String(port), remark },
      );
      if (result.success) {
        if (!id) {
          setPort(null);
          setSelection('');
          setRemark('');
        }
        await loadBox();
      }
    } finally {
      setPending(false);
    }
  }
  const availableProtocols = [
    ...(box?.enabled ? ['AnyTLS', 'NaiveProxy', 'Trojan', 'Hysteria2', 'TUIC'] : []),
    ...(box?.mieru ? ['Mieru'] : []),
    ...(box?.trusttunnel ? ['TrustTunnel'] : []),
  ];
  const editor = availableProtocols.length > 0 && (
    <Card title={tr('Managed inbounds', 'ورودی‌های مدیریت‌شده')}>
      <Flex vertical gap={12}>
        <Flex wrap gap={8}>
          <Select
            aria-label="Protocol"
            value={availableProtocols.includes(protocol) ? protocol : undefined}
            placeholder={tr('Protocol', 'پروتکل')}
            onChange={setProtocol}
            style={{ width: 155 }}
            options={availableProtocols.map((value) => ({
              value,
              label: value,
            }))}
          />
          <InputNumber
            min={1}
            max={65535}
            precision={0}
            aria-label="Port"
            placeholder="Port"
            value={port}
            onChange={setPort}
          />
          <Input
            style={{ width: 175 }}
            aria-label="Remark"
            placeholder="Remark"
            maxLength={32}
            value={remark}
            onChange={(e) => setRemark(e.target.value)}
          />
          <Button
            type="primary"
            icon={<PlusOutlined aria-hidden="true" />}
            disabled={pending || !port || !availableProtocols.includes(protocol)}
            onClick={() => void saveBox()}
          >
            {tr('Add inbound', 'افزودن ورودی')}
          </Button>
        </Flex>
        <Typography.Text type="secondary">
          {tr(
            'Assign a client first. Start Mieru or TrustTunnel from Cores after configuration sync.',
            'ابتدا کاربر اختصاص دهید. پس از همگام‌سازی، Mieru یا TrustTunnel را از بخش هسته‌ها اجرا کنید.',
          )}
        </Typography.Text>
      </Flex>
    </Card>
  );
  const workerControls = (row: Inbound) => {
    const name = coreName(row.protocol);
    const clients: { email: string; subId?: string }[] = JSON.parse(row.settings).clients ?? [];
    const disabled = locked || !available.some((c) => c.name === name);
    return (
      <Card
        size="small"
        key={row.id}
        title={row.remark || row.protocol}
        extra={
          <Tag color={row.enable ? 'green' : 'default'}>
            {row.protocol} · {row.port}
          </Tag>
        }
      >
        <Flex vertical gap={12}>
          <Typography.Text copyable>{'ultra-' + row.protocol + '-' + row.id}</Typography.Text>
          <Space wrap>
            <Switch
              aria-label={row.remark || row.protocol}
              checked={row.enable}
              disabled={disabled}
              onChange={(v) =>
                mutate('inbounds/' + row.id, { protocol: row.protocol, enable: String(v) })
              }
            />
            <Button disabled={disabled} onClick={() => setDraft({ name, row })}>
              {tr('Edit inbound', 'ویرایش ورودی')} ({clients.length})
            </Button>
            {name === 'openvpn' &&
              ['tcp', 'udp'].map((proto) => (
                <Button
                  key={proto}
                  href={withBasePath(api + 'profile/' + row.id + '/ovpn/' + proto)}
                >
                  {proto}.ovpn
                </Button>
              ))}
            <Popconfirm
              title={tr('Delete this inbound?', 'ورودی حذف شود؟')}
              onConfirm={() => mutate('delete/' + row.id)}
            >
              <Button danger disabled={locked}>
                {tr('Delete', 'حذف')}
              </Button>
            </Popconfirm>
          </Space>
          {['wgc', 'awg', 'gre', 'ssh'].includes(name) && (
            <Space wrap>
              {clients.map((c) => (
                <Button
                  size="small"
                  key={c.email}
                  onClick={() => getDetail('profile/' + row.id + '/' + name, c.email)}
                >
                  {c.email} · {tr('Profile', 'پروفایل')}
                </Button>
              ))}
            </Space>
          )}
        </Flex>
      </Card>
    );
  };
  const boxControls = (row: Listener) => (
    <Flex key={row.id} justify="space-between" align="center" gap={8}>
      <Switch
        aria-label={row.protocol + ' ' + row.port}
        checked={row.enable}
        disabled={pending}
        onChange={(v) => void saveBox(row.id, v ? 'enable' : 'disable')}
      />
      <span>
        {row.remark} · {row.protocol} · {row.port}
      </span>
      <Popconfirm title={tr('Delete inbound?', 'ورودی حذف شود؟')} onConfirm={() => saveBox(row.id)}>
        <Button danger disabled={pending}>
          {tr('Delete', 'حذف')}
        </Button>
      </Popconfirm>
    </Flex>
  );
  const allRows = [
    ...xray.map((row) => ({ ...row, engine: 'Xray', key: 'x:' + row.id, open: row.edit })),
    ...listeners.map((row) => ({
      ...row,
      engine: ['mieru', 'trusttunnel'].includes(row.protocol.toLowerCase())
        ? row.protocol
        : 'sing-box',
      key: 's:' + row.id,
      open: () => setSelection('s:' + row.id),
    })),
    ...ins.map((row) => ({
      ...row,
      engine:
        data?.catalog.find((item) => item.name === coreName(row.protocol))?.title ??
        coreName(row.protocol),
      key: 'w:' + row.id,
      open: () => setSelection('w:' + row.id),
    })),
  ].sort((a, b) => a.port - b.port || a.key.localeCompare(b.key));
  const match = query.trim().toLowerCase();
  const selectedBox = listeners.find((row) => 's:' + row.id === selection);
  const selectedWorker = ins.find((row) => 'w:' + row.id === selection);
  const refreshButton = (
    <Button
      icon={<ReloadOutlined aria-hidden />}
      loading={busy}
      onClick={() => {
        setBusy(true);
        void refresh();
        if (!outboundView) void loadBox();
        refreshXray?.();
      }}
    >
      {tr('Refresh', 'به‌روزرسانی')}
    </Button>
  );
  const choices = [
    ...Object.values(Protocols).map((protocol) => ({
      protocol,
      source: 'Xray',
      key: 'x:' + protocol,
      disabled: !addXray,
      onClick: () => addXray?.(protocol),
    })),
    ...availableProtocols.map((protocol) => ({
      protocol,
      source: ['Mieru', 'TrustTunnel'].includes(protocol) ? protocol : 'sing-box',
      key: 's:' + protocol,
      disabled: pending,
      onClick: () => {
        setProtocol(protocol);
        setSelection('create');
      },
    })),
    ...available.map((item) => ({
      protocol:
        ({ wgc: 'WireGuard', awg: 'AmneziaWG', mtproto: 'MTProto' } as Record<string, string>)[
          item.name
        ] ?? item.title,
      source: item.title,
      key: 'w:' + item.name,
      disabled: locked,
      onClick: () => setDraft({ name: item.name }),
    })),
  ];
  const grouped = new Map<string, typeof choices>();
  for (const choice of choices) {
    const key = choice.protocol.toLowerCase().replace(/[^a-z0-9]/g, '');
    const group = grouped.get(key) ?? [];
    group.push(choice);
    grouped.set(key, group);
  }
  const protocolMenu = Array.from(grouped.entries())
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([key, providers]) => {
      const label =
        providers.find((item) => item.protocol !== item.protocol.toLowerCase())?.protocol ??
        providers[0].protocol.toUpperCase();
      const items = providers.map(({ onClick, disabled, source, key: id }) => ({
        key: id,
        label: source,
        onClick,
        disabled,
      }));
      return items.length > 1 ? { key, label, children: items } : { ...items[0], label };
    });
  const inbounds = (
    <Card size="small">
      <Flex vertical gap={12}>
        <Flex wrap gap={10} align="center">
          <Dropdown
            trigger={['click']}
            styles={{ root: { maxHeight: '70dvh', overflowY: 'auto' } }}
            menu={{
              items: protocolMenu,
            }}
          >
            <Button type="primary" icon={<PlusOutlined aria-hidden />}>
              {t('pages.inbounds.addInbound')}
            </Button>
          </Dropdown>
          <Input
            allowClear
            style={{ maxWidth: 360, flex: '1 1 190px' }}
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            aria-label={t('search')}
            placeholder={t('search')}
          />
          <Tag>{allRows.length}</Tag>
          {refreshButton}
        </Flex>
        <Table
          size="small"
          rowKey="key"
          scroll={{ x: 640 }}
          pagination={{ defaultPageSize: 15, hideOnSinglePage: true }}
          dataSource={allRows.filter((row) =>
            [row.engine, row.remark, row.protocol, row.port]
              .join(' ')
              .toLowerCase()
              .includes(match),
          )}
          columns={[
            {
              title: tr('Protocol', 'پروتکل'),
              render: (_, row) => (
                <Tag color={row.enable ? 'green' : 'default'}>{row.protocol}</Tag>
              ),
            },
            { title: tr('Port', 'پورت'), dataIndex: 'port', sorter: (a, b) => a.port - b.port },
            { title: tr('Core', 'هسته'), dataIndex: 'engine' },
            { title: tr('Name', 'نام'), dataIndex: 'remark' },
            {
              title: tr('Status', 'وضعیت'),
              render: (_, row) => (row.enable ? tr('Enabled', 'فعال') : tr('Disabled', 'غیرفعال')),
            },
            {
              title: '',
              fixed: 'right',
              width: 100,
              render: (_, row) => (
                <Button size="small" onClick={row.open}>
                  {tr('Manage', 'مدیریت')}
                </Button>
              ),
            },
          ]}
        />
      </Flex>
      <Modal
        open={selection === 'create' || !!selectedBox || !!selectedWorker}
        onCancel={() => setSelection('')}
        footer={null}
        destroyOnHidden
        title={
          <EditorTitle protocol={selectedBox?.protocol ?? selectedWorker?.protocol ?? protocol}>
            {t('menu.inbounds')}
          </EditorTitle>
        }
      >
        {selection === 'create' && editor}
        {selectedBox && boxControls(selectedBox)}
        {selectedWorker && workerControls(selectedWorker)}
      </Modal>
    </Card>
  );
  const tunnels = (
    <Flex vertical gap={12}>
      <Space wrap>
        <Button
          type="primary"
          disabled={locked}
          onClick={() => setDraft({ name: 'openvpn', out: true })}
        >
          {tr('Add VPN outbound', 'افزودن خروجی VPN')}
        </Button>
        <Button disabled={locked} onClick={() => setDraft({ name: 'ssh', out: true })}>
          + SSH
        </Button>
      </Space>
      <Typography.Text type="secondary">
        {tr(
          'Connect this server to another server, then select the outbound tag in routing rules.',
          'برای ارسال ترافیک از طریق سرور دیگر، اتصال بسازید و تگ خروجی را در قوانین مسیریابی انتخاب کنید.',
        )}
      </Typography.Text>
      {[...(outs?.vpn ?? []), ...(outs?.ssh ?? []).map((o) => ({ ...o, kind: 'ssh' }))].map(
        (row) => {
          const route = 'outbound/' + (row.kind === 'ssh' ? 'ssh' : 'vpn') + '/';
          return (
            <Card
              key={row.tag}
              size="small"
              title={<Typography.Text copyable>{row.tag}</Typography.Text>}
              extra={row.kind}
            >
              <Space wrap>
                <Button
                  disabled={locked}
                  onClick={() => setDraft({ name: row.kind, out: true, tunnel: row })}
                >
                  {tr('Edit', 'ویرایش')}
                </Button>
                <Button
                  onClick={async () => {
                    const res = await HttpUtil.post(api + route + 'status', { tag: row.tag });
                    if (res.success) setDetail(JSON.stringify(res.obj, null, 2));
                  }}
                >
                  {tr('Status', 'وضعیت')}
                </Button>
                <Popconfirm
                  title={tr('Delete tunnel?', 'تونل حذف شود؟')}
                  onConfirm={() => mutate(route + 'delete', { tag: row.tag })}
                >
                  <Button disabled={locked} danger>
                    {tr('Delete', 'حذف')}
                  </Button>
                </Popconfirm>
              </Space>
            </Card>
          );
        },
      )}
    </Flex>
  );
  const mixed = !outboundView;
  const content = (
    <>
      {holder}
      <Flex vertical gap={16}>
        {embedded && !outboundView && mixed && inbounds}
        {error && <Alert type="error" showIcon title={error} />}
        {!embedded && data && (
          <Space wrap>
            {Object.entries(data.system)
              .filter(([, v]) => typeof v === 'boolean')
              .map(([key, v]) => (
                <Tag key={key} color={v ? 'green' : 'gold'}>
                  {key} {v ? '✓' : '–'}
                </Tag>
              ))}
            {data.status
              .filter((s) => ['ipsec', 'radius'].includes(s.name))
              .map((s) => (
                <Tag key={s.name}>
                  {s.name} · {s.state}
                </Tag>
              ))}
          </Space>
        )}
        {job && <Spin />}
        {run && (
          <Card
            size="small"
            title={tr('Operation log', 'گزارش عملیات')}
            extra={
              !job && (
                <Button type="text" onClick={() => setRun(undefined)}>
                  ×
                </Button>
              )
            }
          >
            {run.steps?.map((s, i) => (
              <div key={i}>
                <Tag color={s.warn ? 'gold' : s.ok ? 'green' : 'red'}>{s.name}</Tag>
                {s.msg}
                {s.log && (
                  <details>
                    <summary>Log</summary>
                    <pre>{s.log}</pre>
                  </details>
                )}
              </div>
            ))}
            {run.kept?.map((k) => (
              <p key={k}>{k}</p>
            ))}
            {run.rebootRequired && (
              <Alert
                type="warning"
                title={tr('Host reboot required', 'نیاز به راه‌اندازی مجدد سرور')}
              />
            )}
          </Card>
        )}
        {!embedded && coreCards}
        {outboundView && (
          <Card
            size="small"
            title={tr('VPN and SSH outbounds', 'خروجی‌های VPN و SSH')}
            extra={refreshButton}
          >
            {tunnels}
          </Card>
        )}
      </Flex>
      {draft && (
        <Editor
          draft={draft}
          kinds={outs?.kinds ?? []}
          tr={tr}
          close={() => setDraft(undefined)}
          saved={() => {
            setDraft(undefined);
            void refresh();
          }}
        />
      )}
      <Modal open={!!detail} onCancel={() => setDetail('')} footer={null} width={760}>
        <Typography.Paragraph copyable>
          <pre dir="ltr" style={{ maxHeight: '65vh', overflow: 'auto', whiteSpace: 'pre-wrap' }}>
            {detail}
          </pre>
        </Typography.Paragraph>
      </Modal>
    </>
  );
  if (embedded)
    return (
      <div
        className={['vpn-page', isDark && 'is-dark', isUltra && 'is-ultra']
          .filter(Boolean)
          .join(' ')}
      >
        {content}
        {children?.(mixed)}
      </div>
    );
  return (
    <ConfigProvider theme={antdThemeConfig}>
      <Layout
        className={['vpn-page', isDark ? 'is-dark' : '', isUltra ? 'is-ultra' : ''].join(' ')}
      >
        <AppSidebar />
        <Layout className="content-shell">
          <Layout.Content className="content-area">
            <WorkspaceHeader page="vpn" action={refreshButton} />
            {content}
          </Layout.Content>
        </Layout>
      </Layout>
    </ConfigProvider>
  );
}
