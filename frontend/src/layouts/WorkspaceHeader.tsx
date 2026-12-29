import { useState, useEffect } from 'react';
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
export function WorkspaceHeader({ page, action }: { page: string; action?: React.ReactNode }) {
  const { t,i18n } = useTranslation();
  const [dense,setDense]=useState(()=>{try{return localStorage.getItem('vu:compact')==='1'}catch{return false}});
  useEffect(()=>{
    document.documentElement.classList.toggle('vu-compact',dense)
    try{localStorage.setItem('vu:compact',dense?'1':'0')}catch{/* private mode */}
  },[dense])
  const densityLabel=i18n.language.startsWith('fa')?'نمای فشرده':'Compact layout';
  const [SectionIcon, tint] = sections[page] ?? [ApiOutlined, '#6cf1d5'];
  const { open } = useCommandPalette();
  return (
    <header data-area={page} className="vu-heading" style={{ '--signal': tint } as React.CSSProperties}>
      <div className="vu-section">
        <span className="vu-symbol">
          <SectionIcon aria-hidden />
        </span>
        <div className="vu-title">
          <span dir="ltr">VPN <strong>ULTRA</strong></span>
          <div className="vu-heading-row">
            <h1>{t('menu.' + page)}</h1>
            {action}
          </div>
        </div>
      </div>
      <nav aria-label={t('commandPalette.navigation')}>
        <button className="vu-density" type="button" aria-pressed={dense} title={densityLabel} aria-label={densityLabel} onClick={()=>setDense(!dense)}>
          <svg width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.7" aria-hidden="true"><path d={dense?'M2 3H18M2 8H18M2 13H18M2 18H18':'M2 4H18M2 10H18M2 16H18'}/></svg>
        </button>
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
