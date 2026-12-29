import { useMemo, useState } from 'react';
import { useLocation, Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import type { MenuProps } from 'antd';
import { useAllSettings } from '@/api/queries/useAllSettings';
import {
  ApartmentOutlined,
  CloudServerOutlined,
  ClusterOutlined,
  CodeOutlined,
  DatabaseOutlined,
  DiscordOutlined,
  MailOutlined,
  SafetyOutlined,
  SettingOutlined,
  TelegramFilled,
  WechatOutlined,
} from '@ant-design/icons';
export function useSections() {
  const { t } = useTranslation();
  const { allSetting } = useAllSettings();
  const showSubFormats = !!(allSetting.subJsonEnable || allSetting.subClashEnable);
  const showSubBalancers = !!allSetting.subJsonEnable;
  const settingsChildren = useMemo<NonNullable<MenuProps['items']>>(() => {
    const children: NonNullable<MenuProps['items']> = [
      {
        key: '/settings#general',
        icon: <SettingOutlined aria-hidden />,
        label: t('pages.settings.panelSettings'),
      },
      {
        key: '/settings#security',
        icon: <SafetyOutlined aria-hidden />,
        label: t('pages.settings.securitySettings'),
      },
      {
        key: '/settings#telegram',
        icon: <TelegramFilled aria-hidden />,
        label: t('pages.settings.TGBotSettings'),
      },
      {
        key: '/settings#email',
        icon: <MailOutlined aria-hidden />,
        label: t('pages.settings.emailSettings'),
      },
      {
        key: '/settings#discord',
        icon: <DiscordOutlined aria-hidden />,
        label: t('pages.settings.discordSettings'),
      },
      {
        key: '/settings#wechat',
        icon: <WechatOutlined aria-hidden />,
        label: t('pages.settings.wechatSettings'),
      },
      {
        key: '/settings#subscription',
        icon: <CloudServerOutlined aria-hidden />,
        label: t('pages.settings.subSettings'),
      },
    ];
    if (showSubFormats) {
      children.push({
        key: '/settings#subscription-formats',
        icon: <CodeOutlined aria-hidden />,
        label: t('menu.subFormats'),
      });
    }
    if (showSubBalancers) {
      children.push({
        key: '/settings#subscription-balancers',
        icon: <ApartmentOutlined aria-hidden />,
        label: t('pages.settings.subBalancers.menu'),
      });
    }
    return children;
  }, [t, showSubFormats, showSubBalancers]);

  const xrayChildren = useMemo<NonNullable<MenuProps['items']>>(
    () => [
      {
        key: '/xray#basic',
        icon: <SettingOutlined aria-hidden />,
        label: t('pages.xray.basicTemplate'),
      },
      {
        key: '/xray#balancer',
        icon: <ClusterOutlined aria-hidden />,
        label: t('pages.xray.Balancers'),
      },
      { key: '/xray#dns', icon: <DatabaseOutlined aria-hidden />, label: 'DNS' },
      {
        key: '/xray#advanced',
        icon: <CodeOutlined aria-hidden />,
        label: t('pages.xray.advancedTemplate'),
      },
    ],
    [t],
  );

  return { settingsChildren, xrayChildren };
}
export function Sections() {
  const { pathname, hash } = useLocation();
  const { settingsChildren, xrayChildren } = useSections();
  const [query, setQuery] = useState('');
  const {t}=useTranslation();
  const settings = pathname === '/settings';
  if (!settings && pathname !== '/xray') return null;
  const selected = pathname + (hash || (settings ? '#general' : '#basic'));
  return (
    <div className="vu-sections">
      {settings && <input className="ul-find" type="search" value={query} aria-label={t('commandPalette.search')} placeholder={t('commandPalette.search')} onChange={event=>setQuery(event.target.value)} />}
      {(settings ? settingsChildren : xrayChildren).filter(item=>!settings || !query.trim() || (item && 'label' in item && String(item.label).toLocaleLowerCase().includes(query.trim().toLocaleLowerCase()))).map((item) =>
        item && 'label' in item && typeof item.key === 'string' ? (
          <Link
            key={item.key}
            to={item.key}
            aria-current={item.key === selected ? 'page' : undefined}
          >
            {'icon' in item && item.icon}
            {item.label}
          </Link>
        ) : null,
      )}
    </div>
  );
}
