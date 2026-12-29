import { EditorTitle } from '@/layouts/EditorTitle';
import { useEffect, useState } from 'react';
import {
  Alert,
  Button,
  Collapse,
  Flex,
  Input,
  InputNumber,
  Modal,
  Select,
  Space,
  Spin,
  Switch,
  Typography,
} from 'antd';
import { HttpUtil } from '@/utils';

export const api = '/panel/api/ultra/';
export const coreName = (protocol: string) => (protocol === 'wg-c' ? 'wgc' : protocol);
type Config = Record<string, unknown>;
export type Kind = { kind: string; available: boolean; why: string };
export type Draft = {
  name: string;
  out?: boolean;
  row?: {
    id: number;
    port: number;
    remark: string;
    settings: string;
    listen: string;
    enable: boolean;
  };
  tunnel?: { tag: string; remark: string; enable: boolean; via?: string; settings?: Config };
};
type Props = {
  draft: Draft;
  kinds: Kind[];
  tr: (en: string, fa: string) => string;
  close: () => void;
  saved: () => void;
};
const ports: Record<string, number> = {
  openvpn: 1194,
  l2tp: 1701,
  pptp: 1723,
  ikev2: 500,
  sstp: 443,
  openconnect: 443,
  mtproto: 8443,
  wgc: 51820,
  awg: 51821,
  gre: 0,
  ssh: 2222,
};
function outbound(kind: string): Config {
  const auth = { server: '', username: '', password: '' };
  switch (kind) {
    case 'awg':
    case 'wireguard':
      return {
        privateKey: '',
        peerPublicKey: '',
        presharedKey: '',
        endpoint: '',
        address: '',
        mtu: 1420,
      };
    case 'ssh':
      return {
        address: '',
        port: 22,
        username: '',
        authType: 'password',
        password: '',
        knownHost: '',
        privateKey: '',
        passphrase: '',
      };
    case 'openvpn':
      return { profile: '', username: '', password: '' };
    case 'gre':
      return { server: '', local: '', address: '', peer: '', ipsecEnable: false, ipsecPsk: '' };
    case 'ikev2':
      return { ...auth, authMode: 'eap-mschapv2', serverId: '', caCert: '', psk: '' };
    case 'l2tp':
      return { ...auth, ipsecPsk: '' };
    case 'openconnect':
      return { ...auth, protocol: 'anyconnect', caCert: '', serverCert: '' };
    default:
      return auth;
  }
}

function Fields({ value, change }: { value: Config; change: (v: Config) => void }) {
  return (
    <div className="vpn-fields">
      {Object.entries(value).map(([k, v]) => {
        const set = (val: unknown) => change({ ...value, [k]: val });
        if (v == null || typeof v === 'object') return null;
        const label = k.replace(/([A-Z])/g, ' $1');
        return (
          <label key={k}>
            <Typography.Text type="secondary">{label}</Typography.Text>
            {typeof v === 'boolean' ? (
              <Switch checked={v} onChange={set} />
            ) : typeof v === 'number' ? (
              <InputNumber value={v} onChange={(n) => set(n ?? 0)} />
            ) : /^(profile|caCert|certificate|cert|serverCert|tlsCrypt)$/i.test(k) ? (
              <Input.TextArea
                dir="ltr"
                rows={2}
                value={String(v)}
                onChange={(e) => set(e.target.value)}
              />
            ) : /password|secret|psk|key$|passphrase/i.test(k) ? (
              <Input.Password
                dir="ltr"
                autoComplete="new-password"
                value={String(v)}
                onChange={(e) => set(e.target.value)}
              />
            ) : (
              <Input dir="ltr" value={String(v)} onChange={(e) => set(e.target.value)} />
            )}
          </label>
        );
      })}
    </div>
  );
}

export function Editor({ draft, kinds, tr, close, saved }: Props) {
  const { row, out, tunnel } = draft;
  const [kind, setKind] = useState(draft.name);
  const [port, setPort] = useState(row?.port ?? ports[kind]);
  const [listen, setListen] = useState(row?.listen ?? '');
  const [remark, setRemark] = useState(row?.remark ?? tunnel?.remark ?? '');
  const [enable, setEnable] = useState(row?.enable ?? tunnel?.enable ?? true);
  const [tag, setTag] = useState(tunnel?.tag ?? 'ultra-');
  const [via, setVia] = useState(tunnel?.via ?? '');
  const ssh = out && kind === 'ssh';
  const [config, setConfig] = useState<Config | undefined>(() => {
    if (row) return JSON.parse(row.settings);
    if (!out) return undefined;
    const defaults = outbound(kind);
    const existing = ssh
      ? Object.fromEntries(Object.entries(tunnel ?? {}).filter(([k]) => k in defaults))
      : tunnel?.settings;
    return { ...defaults, ...existing };
  });
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);
  const [raw, setRaw] = useState<string>();
  useEffect(() => {
    if (row || out) return;
    let active = true;
    void HttpUtil.get<string>(api + 'defaults/' + kind).then((r) => {
      if (!active) return;
      if (r.success && r.obj) {
        const defaults = JSON.parse(r.obj);
        if (['wgc', 'awg'].includes(kind)) defaults.userLimit = 1;
        setConfig(defaults);
      } else setError(r.msg || 'Defaults unavailable');
    });
    return () => {
      active = false;
    };
  }, [kind, row, out]);
  const { clients: members, ...fields } = config ?? {};
  const clients = (members ?? []) as Config[];
  const save = async () => {
    if (!config) return;
    if (out && !/^ultra-[a-zA-Z0-9._-]+$/.test(tag)) {
      setError(tr('Use a unique tag beginning with ultra-', 'تگ یکتا باید با ultra- شروع شود'));
      return;
    }
    setSaving(true);
    setError('');
    const route = out
      ? 'outbound/' + (ssh ? 'ssh' : 'vpn') + '/save'
      : 'inbounds' + (row ? '/' + row.id : '');
    // vpn-ui masks saved secrets. Omitting an untouched blank field keeps it.
    const options = tunnel
      ? Object.fromEntries(
          Object.entries(config).filter(
            ([k, v]) => v !== '' || Object.hasOwn(tunnel.settings ?? {}, k),
          ),
        )
      : config;
    const payload = out
      ? {
          ...(ssh ? config : { settings: JSON.stringify(options), kind, enable }),
          tag,
          via,
          remark,
        }
      : {
          protocol: kind === 'wgc' ? 'wg-c' : kind,
          port,
          listen,
          enable,
          remark,
          settings: JSON.stringify(config),
        };
    const res = await HttpUtil.post(api + route, payload, { silent: true, timeout: 95000 });
    setSaving(false);
    if (res.success) saved();
    else setError(res.msg || 'Save failed');
  };
  const cert = async () => {
    setSaving(true);
    const result = await HttpUtil.post<Config>(api + 'certificate/' + kind);
    if (result.success) setConfig({ ...config, ...result.obj, tlsUseFile: false });
    setSaving(false);
  };
  return (
    <Modal
      title={
        <EditorTitle protocol={kind} kind={out ? 'out' : 'in'}>
          {out ? tr('Outbound', 'خروجی') : tr('Inbound', 'ورودی')}
        </EditorTitle>
      }
      open
      onCancel={close}
      width={800}
      onOk={save}
      okText={tr('Save', 'ذخیره')}
      cancelText={tr('Cancel', 'لغو')}
      okButtonProps={{ disabled: !config || raw !== undefined }}
      confirmLoading={saving}
      mask={{ closable: false }}
    >
      <Flex vertical gap={15}>
        {error && <Alert type="error" title={error} showIcon />}
        {out && !ssh && !tunnel && (
          <Select
            aria-label={tr('Protocol', 'پروتکل')}
            value={kind}
            onChange={(k) => {
              setKind(k);
              setConfig(outbound(k));
              setRaw(undefined);
            }}
            options={kinds.map((k) => ({
              value: k.kind,
              label: k.kind + (k.available ? '' : ' · ' + k.why),
              disabled: !k.available,
            }))}
          />
        )}
        {out && !ssh && kinds.find((k) => k.kind === kind && !k.available) && (
          <Alert type="warning" title={kinds.find((k) => k.kind === kind)?.why} />
        )}
        <Fields
          value={
            out
              ? { remark, via, ...(ssh ? {} : { enable }) }
              : { remark, listen, ...(kind === 'gre' ? {} : { port }), enable }
          }
          change={(v) => {
            setRemark(String(v.remark));
            if (out) setVia(String(v.via));
            else {
              setListen(String(v.listen));
              if (kind !== 'gre') setPort(Number(v.port));
            }
            if (!ssh) setEnable(!!v.enable);
          }}
        />
        {out && (
          <Input
            disabled={!!tunnel}
            aria-label="Tag"
            value={tag}
            dir="ltr"
            onChange={(e) => setTag(e.target.value)}
            prefix="Tag"
          />
        )}
        {!config && !error && <Spin />}
        {config && (
          <>
            {!out && ['openvpn', 'openconnect', 'sstp', 'ikev2'].includes(kind) && (
              <Button disabled={saving} onClick={cert}>
                {tr('Generate self-signed certificate', 'تولید گواهی خودامضا')}
              </Button>
            )}
            <Fields value={fields} change={(v) => setConfig(out ? v : { ...v, clients })} />
            {!out && (
              <Alert
                type="info"
                showIcon
                title={tr(
                  'Manage protocol access from Clients',
                  'دسترسی کاربران را از بخش کاربران مدیریت کنید',
                )}
              />
            )}
            <Collapse
              items={[
                {
                  key: 'advanced',
                  label: tr('Advanced settings · JSON', 'تنظیمات پیشرفته · JSON'),
                  children: (
                    <Flex vertical gap={8}>
                      <Input.TextArea
                        dir="ltr"
                        aria-label="JSON"
                        rows={10}
                        value={raw ?? JSON.stringify(fields, null, 2)}
                        onChange={(e) => setRaw(e.target.value)}
                      />
                      <Space>
                        <Button
                          disabled={raw === undefined}
                          onClick={() => {
                            try {
                              const next = JSON.parse(raw ?? '');
                              if (
                                !next ||
                                typeof next !== 'object' ||
                                Array.isArray(next) ||
                                (!out && 'clients' in next)
                              )
                                throw Error();
                              setConfig(out ? next : { ...next, clients });
                              setRaw(undefined);
                              setError('');
                            } catch {
                              setError('Invalid settings');
                            }
                          }}
                        >
                          {tr('Apply JSON', 'اعمال JSON')}
                        </Button>
                        <Button onClick={() => setRaw(undefined)}>
                          {tr('Discard JSON changes', 'لغو تغییرات JSON')}
                        </Button>
                      </Space>
                    </Flex>
                  ),
                },
              ]}
            />
          </>
        )}
      </Flex>
    </Modal>
  );
}
