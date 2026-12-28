import { useTranslation } from 'react-i18next';
import {
  AppstoreOutlined,
  ImportOutlined,
  TeamOutlined,
  SafetyCertificateOutlined,
  SearchOutlined,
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
export function WorkspaceHeader({ page }: { page: string }) {
  const { t } = useTranslation();
  const { open } = useCommandPalette();
  return (
    <header className="vu-heading">
      <div className="vu-title">
        <span dir="ltr">VPN ULTRA</span>
        <h1>{t('menu.' + page)}</h1>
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
