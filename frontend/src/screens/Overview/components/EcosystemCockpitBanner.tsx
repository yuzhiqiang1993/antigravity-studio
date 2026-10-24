import React, { useState } from 'react';
import { Blocks, X } from 'lucide-react';
import { useTranslation } from '../../../i18n';

export interface EcosystemCockpitBannerProps {
  isDark?: boolean;
  className?: string;
}

/**
 * 生态驾驶舱横幅卡片 (EcosystemCockpitBanner)
 * 1:1 对齐 CMP EcosystemCockpitBanner.kt：
 * 仅在用户已安装 IDE 且未安装 Cockpit 插件时温和呈现引导提示。
 */
export const EcosystemCockpitBanner: React.FC<EcosystemCockpitBannerProps> = ({
  isDark = false,
  className,
}) => {
  const { s } = useTranslation();
  const [isDismissed, setIsDismissed] = useState(false);

  if (isDismissed) return null;

  const features = [
    s.ecosystemCockpitFeature1 || '状态栏实时额度',
    s.ecosystemCockpitFeature2 || 'IDE 内快捷切号',
    s.ecosystemCockpitFeature3 || '与 Studio 本地协同',
  ];

  return (
    <div
      className={`w-full rounded-2xl border p-4.5 flex items-center justify-between gap-4 transition-all duration-200 shadow-2xs bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_45%,transparent)] border-[color-mix(in_srgb,var(--md-sys-color-primary)_25%,transparent)] text-[var(--md-sys-color-on-surface)] ${className ?? ''}`}
    >
      <div className="flex items-center gap-3.5 min-w-0">
        <div className="w-10 h-10 rounded-xl bg-[color-mix(in_srgb,var(--md-sys-color-primary)_12%,transparent)] border border-[color-mix(in_srgb,var(--md-sys-color-primary)_25%,transparent)] flex items-center justify-center shrink-0 text-[var(--studio-text-accent)]">
          <Blocks size={20} />
        </div>

        <div className="min-w-0">
          <h3 className="text-sm font-semibold text-slate-900 dark:text-slate-100 truncate">
            {s.ecosystemCockpitTitle ||
              '推荐安装 Antigravity Cockpit 插件，在编辑器状态栏实时查看配额与切号'}
          </h3>
          <p className="text-xs text-[var(--studio-text-muted)] truncate mt-0.5">
            {s.ecosystemCockpitSubtitle ||
              'IDE 扩展插件，在底部状态栏直接显示账号余量与 Token 消耗，支持快捷切号，并与 Studio 保持同步。'}
          </p>

          <div className="flex items-center gap-2 mt-2">
            {features.map((feature) => (
              <span
                key={feature}
                className="inline-flex items-center px-2 py-0.5 rounded-full text-[10px] font-semibold bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] text-[var(--studio-text-accent)] border border-[color-mix(in_srgb,var(--md-sys-color-primary)_20%,transparent)]"
              >
                {feature}
              </span>
            ))}
          </div>
        </div>
      </div>

      <div className="flex items-center gap-2 shrink-0">
        <a
          href="https://open-vsx.org/extension/yuzhiqiang/antigravity-ide-cockpit"
          target="_blank"
          rel="noreferrer"
          className="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 text-xs font-medium text-slate-700 dark:text-slate-300 transition-colors cursor-pointer"
        >
          <span>{s.ecosystemCockpitOpenVsxBtn || 'Open VSX 市场 ↗'}</span>
        </a>

        <a
          href="https://agycockpit.com/"
          target="_blank"
          rel="noreferrer"
          className="inline-flex items-center gap-1 px-3.5 py-1.5 rounded-lg bg-[var(--md-sys-color-primary)] hover:brightness-95 text-[var(--md-sys-color-on-primary)] text-xs font-bold shadow-2xs transition-colors cursor-pointer"
        >
          <span>{s.ecosystemCockpitWebsiteBtn || '官方网站 ↗'}</span>
        </a>

        <button
          type="button"
          onClick={() => setIsDismissed(true)}
          className="p-1 rounded-md text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 transition-colors cursor-pointer ml-1"
          title={s.commonClose || '关闭'}
          aria-label={s.commonClose || '关闭'}
        >
          <X size={16} />
        </button>
      </div>
    </div>
  );
};
