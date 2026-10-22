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
      className={`rounded-2xl border-2 border-dashed border-slate-300 dark:border-slate-800 hover:border-sky-500/70 dark:hover:border-sky-500/50 bg-slate-50/50 dark:bg-slate-900/40 hover:bg-sky-50/30 dark:hover:bg-sky-950/20 p-6 flex flex-col items-center justify-center text-center cursor-pointer transition-all duration-200 hover:-translate-y-0.5 shadow-2xs hover:shadow-xs group ${
        className ?? ''
      }`}
      style={{ minHeight: 250 }}
    >
      <div className="w-12 h-12 rounded-full bg-sky-500/10 dark:bg-sky-500/20 group-hover:bg-sky-500/20 dark:group-hover:bg-sky-500/30 text-sky-600 dark:text-sky-400 flex items-center justify-center transition-colors mb-3">
        <Plus size={24} className="stroke-[2.5]" />
      </div>

      <h4 className="text-sm font-bold text-slate-800 dark:text-slate-100 group-hover:text-sky-700 dark:group-hover:text-sky-300 transition-colors">
        {(s as any).hostDiscoverMoreTitle || '接入更多开发工具'}
      </h4>

      <p className="text-xs text-slate-500 dark:text-slate-400 mt-1 max-w-[260px] leading-relaxed">
        {(s as any).hostDiscoverMoreSubtitle || '一键探索并连接 Antigravity 丰富客户端生态'}
      </p>

      <div className="mt-4 px-3.5 py-1.5 rounded-xl border border-sky-200 dark:border-sky-800/80 bg-white dark:bg-slate-800 group-hover:bg-sky-50 dark:group-hover:bg-sky-950/40 text-xs font-semibold text-sky-600 dark:text-sky-400 shadow-2xs transition-colors">
        {(s as any).hostDiscoverMoreButton || '浏览客户端生态'}
      </div>
    </div>
  );
};
