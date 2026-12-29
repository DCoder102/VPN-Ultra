import { useEffect, useState } from 'react';
import {
  Button,
  Card,
  Flex,
  Popconfirm,
  Tag,
  Typography,
  Input,
  InputNumber,
  Modal,
  Alert,
} from 'antd';
import { useTranslation } from 'react-i18next';
import { HttpUtil } from '@/utils';
import { api } from './Editor';

type Core = {
  id: string;
  name: string;
  unit: string;
  state: string;
  needsConfig?: string;
  syncIssue?: string;
  boot: string;
};
export default function ServiceCores() {
  const { i18n } = useTranslation();
  const tr = (en: string, fa: string) => (i18n.language.startsWith('fa') ? fa : en);
  const [rows, setRows] = useState<Core[]>([]);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const [setup, setSetup] = useState<Core>();
  const [port, setPort] = useState<number | null>(null);
  const [host, setHost] = useState('');
  const issues: Record<string, string> = {
    listener: tr('Create or enable the inbound.', 'ورودی این هسته را بسازید یا فعال کنید.'),
    certificate: tr(
      'Check the panel TLS key and certificate. A specific DNS name or IP is required.',
      'کلید و گواهی پنل را بررسی کنید. نام دامنهٔ مشخص یا IP لازم است.',
    ),
    client: tr(
      'No active client on this inbound. Check membership, quota and expiry.',
      'کاربر مجاز روی این ورودی پیدا نشد. عضویت، حجم و انقضا را بررسی کنید.',
    ),
    write: tr(
      'Cannot write configuration. Check service group and directory permissions.',
      'نوشتن تنظیمات ممکن نیست. گروه سرویس و مجوز پوشه را بررسی کنید.',
    ),
    service: tr(
      'Service action failed. Check the systemd journal.',
      'عملیات سرویس ناموفق بود. گزارش systemd را بررسی کنید.',
    ),
  };
  const path = api + 'services';
  useEffect(() => {
    let live = true;
    void HttpUtil.get<Core[]>(path, undefined, { silent: true }).then((res) => {
      if (!live) return;
      if (res.success && Array.isArray(res.obj)) setRows(res.obj);
      else setFailed(true);
    });
    return () => {
      live = false;
    };
  }, [path]);
  useEffect(() => {
    if (busy || !rows.some((r) => r.needsConfig && ['mieru', 'trusttunnel'].includes(r.id))) return;
    let live = true;
    const timer = setInterval(async () => {
      if (document.hidden) return;
      const result = await HttpUtil.get<Core[]>(path, undefined, { silent: true });
      if (live && result.success && Array.isArray(result.obj)) setRows(result.obj);
    }, 10000);
    return () => {
      live = false;
      clearInterval(timer);
    };
  }, [busy, path, rows]);
  async function refresh(id?: string, action?: string) {
    setBusy(true);
    try {
      const result = id
        ? await HttpUtil.post<Core[]>(
            path,
            {
              id,
              action,
              ...(action === 'setup' ? { port: String(port), host: host.trim() } : {}),
            },
            { timeout: action === 'install' ? 260000 : action === 'setup' ? 70000 : 25000 },
          )
        : await HttpUtil.get<Core[]>(path);
      setFailed(!result.success);
      if (result.success && action === 'setup') setSetup(undefined);
      if (result.success && Array.isArray(result.obj)) setRows(result.obj);
    } finally {
      setBusy(false);
    }
  }
  return (
    <Card
      title={tr('System services', 'سرویس‌های سیستم')}
      extra={
        <Button loading={busy} onClick={() => void refresh()}>
          {tr('Refresh', 'بازخوانی')}
        </Button>
      }
    >
      <Flex vertical gap={14}>
        <Typography.Text type="secondary">
          {tr(
            'Panel-managed Mieru, TrustTunnel and SoftEther accounts share the client quota. Direct Nebula and Headscale connections require a device meter.',
            'حساب‌های تحت مدیریت پنل در Mieru، TrustTunnel و SoftEther سهمیهٔ مشترک دارند. برای محاسبهٔ ارتباط مستقیم Nebula و Headscale عامل سنجش را روی دستگاه نصب کنید.',
          )}
        </Typography.Text>
        {failed && (
          <Typography.Text type="danger">
            {tr('Could not confirm service state', 'وضعیت سرویس تأیید نشد')}
          </Typography.Text>
        )}
        <Modal
          title={setup?.name}
          open={!!setup}
          confirmLoading={busy}
          onCancel={() => {
            if (!busy) setSetup(undefined);
          }}
          okText={tr('Prepare configuration', 'ساخت تنظیمات')}
          okButtonProps={{
            disabled:
              !port ||
              port < 1024 ||
              port > 65535 ||
              ((setup?.id === 'headscale' || setup?.id === 'nebula') && !host.trim()),
          }}
          onOk={() => void refresh(setup?.id, 'setup')}
        >
          <Flex vertical gap={12}>
            <Alert
              type="info"
              showIcon
              title={tr(
                'This prepares an inactive service. Review its settings before starting.',
                'تنظیمات ذخیره می‌شود. پیش از شروع سرویس آن را بررسی کنید.',
              )}
            />
            {setup?.id === 'headscale' && (
              <>
                <Typography.Text>
                  {tr(
                    'The controller listens on loopback. Forward HTTPS from the public hostname.',
                    'سرویس فقط روی آدرس محلی فعال می‌شود. دامنه را از طریق پراکسی معکوس HTTPS متصل کنید.',
                  )}
                </Typography.Text>
                <Input
                  dir="ltr"
                  aria-label="Hostname"
                  placeholder="vpn.example.com"
                  value={host}
                  onChange={(e) => setHost(e.target.value)}
                />
              </>
            )}
            {setup?.id === 'nebula' && (
              <>
                <Typography.Text>
                  {tr(
                    'An empty installation creates a local CA and a discovery node. Choose an unused private subnet. Existing identities are preserved.',
                    'در نصب خالی، مرجع گواهی محلی و گره کشف همتا ساخته می‌شود. یک زیرشبکهٔ خصوصی آزاد انتخاب کنید. هویت قبلی حفظ می‌شود.',
                  )}
                </Typography.Text>
                <Input
                  aria-label="Nebula CIDR"
                  dir="ltr"
                  value={host}
                  onChange={(event) => setHost(event.target.value)}
                />
              </>
            )}
            {setup?.id === 'softether' && (
              <Typography.Text>
                {tr(
                  'TCP and UDP use this port. The administrator password is stored only on the server in /etc/vpn-ultra/softether/admin-password.',
                  'پورت برای TCP و UDP مشترک است. رمز مدیر فقط روی سرور در /etc/vpn-ultra/softether/admin-password ذخیره می‌شود.',
                )}
              </Typography.Text>
            )}
            <label>
              {tr('Port', 'پورت')}{' '}
              <InputNumber
                min={1024}
                max={65535}
                precision={0}
                aria-label="Port"
                value={port}
                onChange={setPort}
              />
            </label>
          </Flex>
        </Modal>
        <div className="vu-service-grid">
          {rows.map((row) => {
            const active = row.state === 'active';
            const ready = ['active', 'inactive', 'failed'].includes(row.state);
            return (
              <Flex
                className="vu-service"
                data-active={active}
                key={row.id}
                gap={10}
                wrap
                align="center"
                justify="space-between"
              >
                <Flex vertical gap={3}>
                  <strong>{row.name}</strong>
                  <Typography.Text type="secondary" dir="ltr" code>
                    {row.unit}
                  </Typography.Text>
                  {row.needsConfig && (
                    <Typography.Text type="warning">
                      {['mieru', 'trusttunnel'].includes(row.id)
                        ? (issues[row.syncIssue ?? ''] ??
                          tr(
                            'Configuration pending. Check enabled inbound, active client, certificate for TrustTunnel and panel logs.',
                            'تنظیمات آماده نیست. ورودی فعال، کاربر مجاز، گواهی TrustTunnel و گزارش پنل را بررسی کنید.',
                          ))
                        : tr('Configuration required', 'پیکربندی لازم است') +
                          ' · ' +
                          row.needsConfig}
                    </Typography.Text>
                  )}
                  {row.state === 'missing' && (
                    <Flex vertical>
                      <Typography.Text copyable code dir="ltr">
                        {'sudo vpn-ultra service install ' + row.id}
                      </Typography.Text>
                      <Typography.Text copyable code dir="ltr">
                        {'sudo vpn-ultra service attach ' + row.id}
                      </Typography.Text>
                    </Flex>
                  )}
                </Flex>
                <Tag color={active ? 'green' : row.state === 'failed' ? 'red' : 'default'}>
                  {row.state === 'missing' ? tr('Not configured', 'پیکربندی نشده') : row.state}
                </Tag>
                {row.state === 'missing' && row.unit === 'vpn-ultra-' + row.id + '.service' && (
                  <Popconfirm
                    title={row.name}
                    description={tr(
                      'Install an inactive service? Server configuration is required before starting.',
                      'سرویس غیرفعال نصب شود؟ پیش از شروع باید آن را روی سرور پیکربندی کنید.',
                    )}
                    onConfirm={() => refresh(row.id, 'install')}
                  >
                    <Button disabled={busy}>{tr('Install', 'نصب')}</Button>
                  </Popconfirm>
                )}
                {ready &&
                  row.needsConfig &&
                  row.state === 'inactive' &&
                  row.unit === 'vpn-ultra-' + row.id + '.service' &&
                  ['nebula', 'headscale', 'softether'].includes(row.id) && (
                    <Button
                      disabled={busy}
                      onClick={() => {
                        setHost(row.id === 'nebula' ? '10.77.0.1/24' : '');
                        setPort(
                          (
                            { nebula: 4242, headscale: 8080, softether: 5555 } as Record<
                              string,
                              number
                            >
                          )[row.id],
                        );
                        setSetup(row);
                      }}
                    >
                      {tr('Set up', 'پیکربندی')}
                    </Button>
                  )}
                {ready && (
                  <Flex gap={6} wrap>
                    {[
                      active ? 'stop' : 'start',
                      ...(!active && row.unit === 'vpn-ultra-' + row.id + '.service'
                        ? ['remove']
                        : []),
                      ...(active ? ['restart'] : []),
                      ...(['enabled', 'disabled'].includes(row.boot)
                        ? [row.boot === 'enabled' ? 'disable' : 'enable']
                        : []),
                    ].map((action) => {
                      const label: Record<string, string> = {
                        remove: tr('Uninstall', 'حذف نصب'),
                        stop: tr('Stop', 'توقف'),
                        start: tr('Start', 'شروع'),
                        restart: tr('Restart', 'راه‌اندازی مجدد'),
                        enable: tr('Enable at boot', 'شروع خودکار'),
                        disable: tr('Disable at boot', 'لغو شروع خودکار'),
                      };
                      return (
                        <Popconfirm
                          key={action}
                          title={row.name + ' · ' + label[action] + '?'}
                          onConfirm={() => refresh(row.id, action)}
                        >
                          <Button
                            danger={action === 'stop' || action === 'remove'}
                            disabled={
                              busy ||
                              Boolean(
                                row.needsConfig && ['start', 'enable', 'restart'].includes(action),
                              )
                            }
                          >
                            {label[action]}
                          </Button>
                        </Popconfirm>
                      );
                    })}
                  </Flex>
                )}
              </Flex>
            );
          })}
        </div>
      </Flex>
    </Card>
  );
}
