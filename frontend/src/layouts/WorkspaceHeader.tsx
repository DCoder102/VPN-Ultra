import { useTranslation } from 'react-i18next';
import {
  AppstoreOutlined,
  ImportOutlined,
  TeamOutlined,
  SafetyCertificateOutlined,
  SearchOutlined,
  ApartmentOutlined,
  ClusterOutlined,
  GlobalOutlined,
  ApiOutlined,
  SettingOutlined,
  BranchesOutlined,
  ExportOutlined,
  CodeOutlined,
  UsergroupAddOutlined,
} from '@ant-design/icons';
import { withBasePath } from '@/api/http-init';
import { useCommandPalette } from '@/components/command-palette/useCommandPalette';
import './WorkspaceHeader.css';

const shortcuts = [
  ['dashboard', '', AppstoreOutlined],
  ['vpn', 'vpn', SafetyCertificateOutlined],
  ['inbounds', 'inbounds', ImportOutlined],
  ['clients', 'clients', TeamOutlined],
] as const;
const sections: Record<string, [typeof AppstoreOutlined, string]> = {
  dashboard: [AppstoreOutlined, '#6cf1d5'],
  vpn: [SafetyCertificateOutlined, '#7bdcff'],
  clients: [TeamOutlined, '#c7b5ff'],
  groups: [UsergroupAddOutlined, '#ffb29c'],
  inbounds: [ImportOutlined, '#71f3bc'],
  outbounds: [ExportOutlined, '#ffd191'],
  routing: [BranchesOutlined, '#c7b5ff'],
  xray: [ApartmentOutlined, '#8dcfff'],
  nodes: [ClusterOutlined, '#9deabf'],
  hosts: [GlobalOutlined, '#8dcfff'],
  apiDocs: [CodeOutlined, '#eab3ff'],
  settings: [SettingOutlined, '#ffd191'],
};
function SignalLines() {
  return (
    <svg
      className="vu-signal"
      viewBox="0 0 640 140"
      preserveAspectRatio="none"
      fill="none"
      aria-hidden="true"
    >
      {Array.from({ length: 22 }, (_, n) => (
        <path
          key={n}
          stroke="currentColor"
          strokeOpacity={0.19 + n / 70}
          strokeWidth="1"
          d={[
            'M0',
            80 + n * 3,
            'C180',
            -140 + n * 14,
            '250',
            240 - n * 10,
            '400',
            65 + n * 3,
            'S550',
            -60 + n * 12,
            '640',
            42 + n * 5,
          ].join(' ')}
        />
      ))}
    </svg>
  );
}
export function WorkspaceHeader({ page, action }: { page: string; action?: React.ReactNode }) {
  const { t } = useTranslation();
  const [SectionIcon, tint] = sections[page] ?? [ApiOutlined, '#6cf1d5'];
  const { open } = useCommandPalette();
  return (
    <header className="vu-heading" style={{ '--signal': tint } as React.CSSProperties}>
      <SignalLines />
      <div className="vu-section">
        <span className="vu-symbol">
          <SectionIcon aria-hidden />
        </span>
        <div className="vu-title">
          <span dir="ltr">VPN ULTRA</span>
          <div className="vu-heading-row">
            <h1>{t('menu.' + page)}</h1>
            {action}
          </div>
        </div>
      </div>
      <nav aria-label={t('commandPalette.navigation')}>
        {shortcuts.map(([key, path, Icon]) => (
          <a
            key={key}
            href={withBasePath('/panel/' + path)}
            aria-current={page === key ? 'page' : undefined}
            aria-label={t('menu.' + key)}
            title={t('menu.' + key)}
          >
            <Icon aria-hidden />
            <span>{t('menu.' + key)}</span>
          </a>
        ))}
        <button
          type="button"
          onClick={open}
          aria-label={t('commandPalette.search')}
          title={t('commandPalette.search')}
        >
          <SearchOutlined aria-hidden />
        </button>
      </nav>
    </header>
  );
}
