import React from 'react';
import { Plus } from 'lucide-react';
import { useTranslation } from '../../../i18n';

export interface AddHostDiscoveryCardProps {
  onClick: () => void;
  className?: string;
}

/**
 * 接入更多客户端探索卡片 (AddHostDiscoveryCard):
 * 1:1 对齐 CMP `ui/.../overview/AddHostDiscoveryCard.kt`。
 * - 在未安装齐 4 个客户端时与已有宿主卡片并排呈现，保持 2 列网格视觉平衡；
 * - 采用虚线微描边与轻量通透质感，提供一键探索生态向导。
 */
export const AddHostDiscoveryCard: React.FC<AddHostDiscoveryCardProps> = ({
  onClick,
  className,
}) => {
  const { s } = useTranslation();

  return (
    <div
      onClick={onClick}
      className={`rounded-2xl border-2 border-dashed border-slate-300 dark:border-slate-800 hover:border-[color-mix(in_srgb,var(--md-sys-color-primary)_50%,transparent)] bg-slate-50/50 dark:bg-slate-900/40 hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_35%,transparent)] p-6 flex flex-col items-center justify-center text-center cursor-pointer transition-all duration-200 hover:-translate-y-0.5 shadow-2xs hover:shadow-xs group ${
        className ?? ''
      }`}
      style={{ minHeight: 250 }}
    >
      <div className="w-12 h-12 rounded-full bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] group-hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_16%,transparent)] text-[var(--studio-text-accent)] flex items-center justify-center transition-colors mb-3">
        <Plus size={24} className="stroke-[2.5]" />
      </div>

      <h4 className="text-sm font-bold text-slate-800 dark:text-slate-100 group-hover:text-[var(--studio-text-accent)] transition-colors">
        {(s as any).hostDiscoverMoreTitle || '接入更多开发工具'}
      </h4>

      <p className="text-xs text-[var(--studio-text-muted)] mt-1 max-w-[260px] leading-relaxed">
        {(s as any).hostDiscoverMoreSubtitle || '一键探索并连接 Antigravity 丰富客户端生态'}
      </p>

      <div className="mt-4 px-3.5 py-1.5 rounded-xl border border-[color-mix(in_srgb,var(--md-sys-color-primary)_25%,transparent)] bg-[var(--md-sys-color-surface)] group-hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_50%,transparent)] text-xs font-semibold text-[var(--studio-text-accent)] shadow-2xs transition-colors">
        {(s as any).hostDiscoverMoreButton || '浏览客户端生态'}
      </div>
    </div>
  );
};
