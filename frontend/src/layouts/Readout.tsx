import { useTranslation } from 'react-i18next';

interface Props {
  label: string;
  amount: number;
  total: number;
  kind: 'clients' | 'nodes' | 'hosts' | 'traffic';
}
export function Readout({ label, amount, total, kind }: Props) {
  const { i18n } = useTranslation();
  const share = total > 0 ? Math.min(1, Math.max(0, amount / total)) : 0;
  const text = total > 0 ? new Intl.NumberFormat(i18n.language, {style:'percent',maximumFractionDigits:1}).format(share) : '—';
  return (
    <div className={'ul-readout ul-' + kind}>
      <span>{label}</span>
      <div className="ul-track" aria-hidden="true">
        <div style={{inlineSize: share * 100 + '%'}} />
      </div>
      <bdi>{text}</bdi>
    </div>
  );
}
