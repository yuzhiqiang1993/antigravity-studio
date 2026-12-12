import React from 'react';
import { AlertTriangle, ArrowRightLeft } from 'lucide-react';
import { useTranslation } from '../../../i18n';

export interface ExternalEnvironmentNoticeBannerProps {
  endpoint: string;
  onMigrate: () => void;
  className?: string;
}

/**
 * 外部共享环境警告横幅 (ExternalEnvironmentNoticeBanner)
 * 检测到系统残留环境变量（如 CLOUD_CODE_URL）时置顶提示，并支持一键迁移清除。
 */
export const ExternalEnvironmentNoticeBanner: React.FC<ExternalEnvironmentNoticeBannerProps> = ({
  endpoint,
  onMigrate,
  className,
}) => {
  const { s, t } = useTranslation();

  return (
    <div
      className={`w-full rounded-xl border px-4 py-3 flex items-center justify-between gap-4 transition-all duration-200 studio-badge-warning ${className ?? ''}`}
    >
      <div className="flex items-center gap-3 min-w-0">
        <AlertTriangle
          size={18}
          className="shrink-0 text-[var(--studio-badge-warning-fg)]"
        />
        <p className="text-xs leading-relaxed font-medium">
          {t('hostExternalEnvironmentNotice', { endpoint })}
        </p>
      </div>

      <button
        type="button"
        onClick={onMigrate}
        className="shrink-0 flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-[var(--studio-badge-warning-border)] bg-[color-mix(in_srgb,var(--studio-badge-warning-hover-bg)_85%,var(--md-sys-color-surface-container-lowest))] hover:bg-[var(--studio-badge-warning-hover-bg)] text-xs font-semibold text-[var(--studio-badge-warning-fg)] transition-colors cursor-pointer shadow-2xs"
      >
        <ArrowRightLeft size={13} />
        <span>{s.hostMigrateSharedEnvironment}</span>
      </button>
    </div>
  );
};

