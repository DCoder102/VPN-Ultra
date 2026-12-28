import { useState } from 'react';
import { Alert, Button, Flex, Modal, QRCode, Select, Space, Typography } from 'antd';
import { nativeProfile } from './nativeProfile';
import { withBasePath } from '@/api/http-init';
import { HttpUtil } from '@/utils';

type Listener = { enable?: boolean; id: number; remark: string; protocol: string; port: number };
type Credential = { tuicId?: string; login: string; password: string };

export function ConnectionProfiles({
  rows,
  profile,
  fa,
}: {
  rows: Listener[];
  profile: Credential;
  fa: boolean;
}) {
  const [detail, setDetail] = useState<{ name: string; files: string[] }>();
  const [device, setDevice] = useState(0);
  const root = '/panel/api/ultra/profile/';
  async function show(row: Listener) {
    setDevice(0);
    const protocol = row.protocol === 'wg-c' ? 'wgc' : row.protocol;
    const name = protocol + '-' + row.id;
    if (['wgc', 'awg'].includes(protocol)) {
      const result = await HttpUtil.get<{ config: string }[]>(root + row.id + '/' + protocol, {
        email: profile.login,
      });
      if (!result.success) return;
      setDetail({
        name,
        files: [...new Set((result.obj ?? []).map((item) => item.config).filter(Boolean))],
      });
      return;
    }
    const host = window.location.hostname;
    const endpoint = host + (row.port ? ':' + row.port : '');
    const credentials =
      encodeURIComponent(profile.login) + ':' + encodeURIComponent(profile.password);
    const native = nativeProfile(protocol, host, row.port, profile);
    if (native) {
      const alt =
        protocol === 'TrustTunnel'
          ? nativeProfile(protocol, host, row.port, profile, 'http3')
          : null;
      setDetail({ name, files: alt ? [native, alt] : [native] });
      return;
    }
    if (protocol === 'TUIC') {
      if (!profile.tuicId) {
        setDetail({ name, files: [] });
        return;
      }
      const uri =
        'tuic://' +
        profile.tuicId +
        ':' +
        encodeURIComponent(profile.password) +
        '@' +
        endpoint +
        '?alpn=h3&sni=' +
        encodeURIComponent(host) +
        '#' +
        encodeURIComponent(row.remark);
      setDetail({ name, files: [uri] });
      return;
    }
    const value = ['AnyTLS', 'Trojan', 'Hysteria2'].includes(protocol)
      ? protocol.toLowerCase() +
        '://' +
        encodeURIComponent(profile.password) +
        '@' +
        endpoint +
        '?security=tls&sni=' +
        encodeURIComponent(host)
      : protocol === 'NaiveProxy'
        ? 'naive+https://' + credentials + '@' + endpoint
        : protocol === 'ssh'
          ? 'ssh://' + credentials + '@' + endpoint
          : [
              protocol,
              endpoint,
              'Username: ' + profile.login,
              'Password: ' + profile.password,
            ].join('\n');
    setDetail({ name, files: [value] });
  }
  return (
    <Flex vertical gap={8}>
      {rows.map((row) => (
        <Flex key={row.id} align="center" justify="space-between" wrap gap={6}>
          <Typography.Text>
            {row.remark} · {row.protocol} {row.port || ''}
          </Typography.Text>
          {row.protocol === 'openvpn' ? (
            <Space>
              {['udp', 'tcp'].map((proto) => (
                <Button
                  key={proto}
                  size="small"
                  href={withBasePath(root + row.id + '/ovpn/' + proto)}
                  download
                >
                  {proto.toUpperCase()} .ovpn
                </Button>
              ))}
            </Space>
          ) : row.protocol === 'mtproto' || row.protocol === 'gre' ? (
            <Button href={withBasePath('/panel/vpn')}>
              {fa ? 'تنظیمات ورودی' : 'Inbound settings'}
            </Button>
          ) : (
            <Button size="small" onClick={() => void show(row)}>
              {fa ? 'مشخصات اتصال' : 'Connection details'}
            </Button>
          )}
        </Flex>
      ))}
      <Modal
        open={!!detail}
        title={detail?.name}
        onCancel={() => setDetail(undefined)}
        footer={null}
        destroyOnHidden
      >
        {detail?.files.length === 0 && (
          <Alert type="warning" title={fa ? 'کانفیگی موجود نیست' : 'No configuration available'} />
        )}
        {detail && detail.files.length > 1 && (
          <Select
            style={{ width: '100%' }}
            aria-label={detail.name.startsWith('TrustTunnel-') ? 'HTTP' : fa ? 'دستگاه' : 'Device'}
            value={device}
            options={detail.files.map((_, i) => ({
              value: i,
              label: detail.name.startsWith('TrustTunnel-')
                ? ['HTTP/2 · TCP', 'HTTP/3 · UDP'][i]
                : (fa ? 'دستگاه ' : 'Device ') + (i + 1),
            }))}
            onChange={setDevice}
          />
        )}
        {detail?.files.map(
          (value, i) =>
            i === device && (
              <Flex vertical gap={12} key={i} style={{ marginBlock: 16 }}>
                <Typography.Paragraph
                  dir="ltr"
                  copyable
                  style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}
                >
                  {value}
                </Typography.Paragraph>
                <Button
                  download={
                    detail.name +
                    '-' +
                    (i + 1) +
                    (detail.name.startsWith('Mieru-')
                      ? '.json'
                      : detail.name.startsWith('TrustTunnel-')
                        ? '.toml'
                        : /^\[Interface\]/.test(value)
                          ? '.conf'
                          : '.txt')
                  }
                  href={'data:text/plain;charset=utf-8,' + encodeURIComponent(value)}
                >
                  {fa ? 'دانلود' : 'Download'}
                </Button>
                {new TextEncoder().encode(value).length < 1200 && (
                  <QRCode value={value} size={232} />
                )}
              </Flex>
            ),
        )}
      </Modal>
    </Flex>
  );
}

export function SavedProfiles({ email, fa }: { email: string; fa: boolean }) {
  const [data, setData] = useState<{ rows: Listener[]; profile: Credential }>();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  async function load() {
    setBusy(true);
    try {
      const root = '/panel/api/ultra/';
      const [access, list, box] = await Promise.all([
        HttpUtil.get<Credential & { inbounds: number[] }>(root + 'access', { email }),
        HttpUtil.get<Listener[]>(root + 'inbounds'),
        HttpUtil.get<Listener[]>(root + 'sing-box/inbounds'),
      ]);
      if (
        !access?.success ||
        !list?.success ||
        !access.obj ||
        !Array.isArray(access.obj.inbounds)
      ) {
        setFailed(true);
        return;
      }
      const rows = Array.isArray(list.obj) ? [...list.obj] : [];
      if (box?.success && Array.isArray(box.obj)) rows.push(...box.obj);
      const profile = access.obj;
      setData({
        profile,
        rows: rows.filter((r) => r.enable !== false && profile.inbounds.includes(r.id)),
      });
    } catch {
      setFailed(true);
    } finally {
      setBusy(false);
    }
  }
  if (!data)
    return (
      <Button loading={busy} onClick={() => void load()}>
        {failed
          ? fa
            ? 'تلاش دوباره'
            : 'Retry'
          : fa
            ? 'پروفایل‌های اتصال VPN'
            : 'VPN connection profiles'}
      </Button>
    );
  return data.rows.length ? (
    <ConnectionProfiles {...data} fa={fa} />
  ) : (
    <Typography.Text type="secondary">
      {fa ? 'ورودی VPN ندارد' : 'No VPN listeners assigned'}
    </Typography.Text>
  );
}
