import { ConnectionProfiles } from './ConnectionProfiles';
import { selectTagRender } from '@/components/form';
import { useEffect, useState } from 'react';
import { Alert, Button, Flex, Form, Input, Select, Space, Tag, Typography } from 'antd';
import { SafetyCertificateOutlined } from '@ant-design/icons';
import { useTranslation } from 'react-i18next';
import { HttpUtil } from '@/utils';
import './VpnAccess.css';

type Inbound = { id: number; remark: string; protocol: string; port: number; enable: boolean };
type Profile = { inbounds: number[]; login: string; password: string };
const path = '/panel/api/ultra/';
export function useVpnAccess(open: boolean, email?: string) {
  const { i18n } = useTranslation();
  const fa = i18n.language.startsWith('fa');
  const [ids, setIds] = useState<number[]>([]);
  const [rows, setRows] = useState<Inbound[]>([]);
  const [profile, setProfile] = useState<Profile>();
  const [status, setStatus] = useState<'pending' | 'ready' | 'error'>('pending');
  const [dirty, setDirty] = useState(false);
  useEffect(() => {
    if (!open) return;
    let live = true;
    const init = async () => {
      setIds([]);
      setProfile(undefined);
      setDirty(false);
      setRows([]);
      setStatus('pending');
      const [list, box, saved] = await Promise.all([
        HttpUtil.get<Inbound[]>(path + 'inbounds', undefined, { silent: true }),
        HttpUtil.get<boolean>(path + 'sing-box', undefined, { silent: true }),
        email
          ? HttpUtil.get<Profile>(path + 'access', { email }, { silent: true })
          : Promise.resolve(null),
      ]);
      if (!live) return;
      if (
        !list?.success ||
        (list.obj != null && !Array.isArray(list.obj)) ||
        (email && !saved?.success)
      ) {
        setStatus('error');
        return;
      }
      setProfile(saved?.obj ?? undefined);
      setIds(saved?.obj?.inbounds ?? []);
      const items = [...(list.obj ?? [])];
      if (box.obj)
        items.push(
          { id: 2147483646, protocol: 'AnyTLS', remark: 'sing-box', port: 10443, enable: true },
          { id: 2147483647, protocol: 'NaiveProxy', remark: 'sing-box', port: 11443, enable: true },
        );
      setRows(items);
      setStatus('ready');
    };
    void init();
    return () => {
      live = false;
    };
  }, [open, email]);
  async function saveAccess(name: string) {
    if (!dirty || status !== 'ready') return '';
    const res = await HttpUtil.post<Profile>(
      path + 'access',
      { email: name, ids: JSON.stringify(ids) },
      { silent: true, timeout: 95000 },
    );
    return res.success ? '' : res.msg || 'VPN access was not saved';
  }
  const options = rows.map((r) => ({
    value: r.id,
    label: [
      r.protocol === 'openconnect' ? 'Cisco / OpenConnect' : r.protocol.toUpperCase(),
      r.remark,
      r.port || '',
      !r.enable ? (fa ? 'متوقف' : 'paused') : '',
    ]
      .filter(Boolean)
      .join(' · '),
  }));
  const field = (
    <Form.Item className="vpn-assignment">
      <Flex vertical gap={10}>
        <Flex justify="space-between" align="center" wrap gap={4}>
          <Space>
            <SafetyCertificateOutlined aria-hidden />
            <Typography.Text strong>{fa ? 'دسترسی‌های VPN' : 'VPN access'}</Typography.Text>
            <Tag color="blue">{ids.length}</Tag>
          </Space>
          <Button
            type="link"
            size="small"
            disabled={!rows.length}
            onClick={() => {
              setIds(rows.filter((r) => r.enable).map((r) => r.id));
              setDirty(true);
            }}
          >
            {fa ? 'انتخاب همهٔ فعال‌ها' : 'Select all active'}
          </Button>
        </Flex>
        {status === 'error' ? (
          <Alert
            type="warning"
            title={
              fa
                ? 'سرویس VPN در دسترس نیست. انتخاب قبلی حفظ می‌شود.'
                : 'VPN service unavailable. Existing selection will be kept.'
            }
          />
        ) : (
          <>
            <Select
              tagRender={selectTagRender}
              aria-label="VPN access"
              mode="multiple"
              options={options}
              value={ids}
              optionFilterProp="label"
              loading={status === 'pending'}
              disabled={status !== 'ready'}
              allowClear
              onChange={(v: number[]) => {
                setIds(v);
                setDirty(true);
              }}
              placeholder={fa ? 'پروتکل‌ها و ورودی‌های دلخواه' : 'Choose protocols and inbounds'}
            />
            <Typography.Text type="secondary">
              {fa
                ? 'اول ورودی را در بخش VPN بسازید. پس از ذخیره، اطلاعات اتصال همین‌جا در دسترس است.'
                : 'Create a listener in VPN first. Reopen this account after saving to see connection details.'}
            </Typography.Text>
            {profile?.login && ids.length > 0 && (
              <Flex vertical gap={6}>
                <Typography.Text dir="ltr" copyable>
                  {profile.login}
                </Typography.Text>
                <Input.Password
                  readOnly
                  dir="ltr"
                  aria-label="VPN password"
                  value={profile.password}
                  autoComplete="off"
                />
                {!dirty && (
                  <ConnectionProfiles
                    rows={rows.filter((row) => profile.inbounds.includes(row.id))}
                    profile={profile}
                    fa={fa}
                  />
                )}
              </Flex>
            )}
          </>
        )}
      </Flex>
    </Form.Item>
  );
  return { field, ids, saveAccess };
}
