import type { ReactNode } from 'react';
import { ImportOutlined, ExportOutlined, UserOutlined } from '@ant-design/icons';
export function EditorTitle({
  children,
  protocol,
  kind = 'in',
}: {
  children: ReactNode;
  protocol?: string;
  kind?: 'in' | 'out' | 'user';
}) {
  const Icon = kind === 'user' ? UserOutlined : kind === 'out' ? ExportOutlined : ImportOutlined;
  return (
    <span className="vu-editor-title">
      <Icon aria-hidden />
      <span>{children}</span>
      {protocol && <bdi aria-hidden="true">{protocol}</bdi>}
    </span>
  );
}
