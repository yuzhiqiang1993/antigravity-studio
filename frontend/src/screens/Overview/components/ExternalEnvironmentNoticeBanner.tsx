import React from 'react';
import { AlertTriangle, ArrowRightLeft } from 'lucide-react';
import { useTranslation } from '../../../i18n';

export interface ExternalEnvironmentNoticeBannerProps {
  endpoint: string;
  onMigrate: () => void;
  isDark?: boolean;
  className?: string;
}

/**
 * 外部共享环境警告横幅 (ExternalEnvironmentNoticeBanner)
 * 1:1 对齐 CMP ExternalEnvironmentNoticeBanner：
 * 检测到系统残留环境变量（如 CLOUD_CODE_URL）时置顶提示，并支持一键迁移清除。
 */
export const ExternalEnvironmentNoticeBanner: React.FC<ExternalEnvironmentNoticeBannerProps> = ({
  endpoint,
  onMigrate,
  isDark = false,
  className,
}) => {
  const { s } = useTranslation();

  const noticeText = (
    s.hostExternalEnvironmentNotice ||
    '检测到系统环境变量残留 CLOUD_CODE_URL=$endpoint。从系统直接打开的 Antigravity 2.0 与 Antigravity CLI 仍会被强制走此代理，在 Studio 里关掉也无法覆盖。'
  ).replace('$endpoint', endpoint);

  const btnText = s.hostMigrateSharedEnvironment || '迁移至当前环境';

  return (
    <div
      className={`w-full rounded-xl border px-4 py-3 flex items-center justify-between gap-4 transition-all duration-200 ${
        isDark
          ? 'bg-amber-500/12 border-amber-500/35 text-amber-200'
          : 'bg-amber-50/90 border-amber-200 text-amber-900'
      } ${className ?? ''}`}
    >
      <div className="flex items-center gap-3 min-w-0">
        <AlertTriangle
          size={18}
          className="shrink-0 text-amber-500 dark:text-amber-400"
        />
        <p className="text-xs leading-relaxed font-medium">
          {noticeText}
        </p>
      </div>

      <button
        type="button"
        onClick={onMigrate}
        className="shrink-0 flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-amber-500/50 hover:border-amber-500 bg-amber-500/10 hover:bg-amber-500/20 text-xs font-semibold text-amber-600 dark:text-amber-400 transition-colors cursor-pointer"
      >
        <ArrowRightLeft size={13} />
        <span>{btnText}</span>
      </button>
    </div>
  );
};

