import React, { useState } from 'react';
import { Globe, Power } from 'lucide-react';
import { useBrowserProfileStore } from '../../stores/useBrowserProfileStore';
import { notify } from '../../stores/useNotificationStore';
import { readErrorMessage } from '../../utils/errorMessage';
import { useTranslation } from '../../i18n';
import { StudioTooltip } from '../ui/StudioTooltip';

interface BrowserProfilesEntryPillProps {
  isDark: boolean;
  onOpenManage: () => void;
}

/** 账号页页头右侧的浏览器配置管理入口胶囊；有运行中实例时在右侧内联显示一键关闭按钮。 */
export const BrowserProfilesEntryPill: React.FC<BrowserProfilesEntryPillProps> = ({
  isDark,
  onOpenManage,
}) => {
  const { s, t } = useTranslation();
  const managedCount = useBrowserProfileStore((st) => st.snapshot?.managed_profiles.length ?? 0);
  const runningCount = useBrowserProfileStore((st) => {
    const list = st.snapshot?.managed_profiles;
    if (!list?.length) return 0;
    let count = 0;
    for (const p of list) {
      if (p.is_running) count += 1;
    }
    return count;
  });
  const [closing, setClosing] = useState(false);

  const borderColor = isDark
    ? 'rgba(255, 255, 255, 0.12)'
    : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)';
  const bgColor = isDark
    ? 'color-mix(in srgb, var(--md-sys-color-surface-container) 82%, transparent)'
    : 'color-mix(in srgb, var(--md-sys-color-surface-container-lowest) 92%, var(--md-sys-color-surface-variant))';

  const handleCloseAll = () => {
    if (closing || runningCount <= 0) return;
    setClosing(true);
    void useBrowserProfileStore
      .getState()
      .closeAllManagedProfiles()
      .then((closed) => notify.success(t('browserToastClosedAll', { count: closed })))
      .catch((err: unknown) =>
        notify.error(t('browserToastActionFailed', { error: readErrorMessage(err) || s.commonUnknownError })),
      )
      .finally(() => setClosing(false));
  };

  return (
    <div
      className="inline-flex h-9 shrink-0 items-center overflow-hidden rounded-xl border shadow-2xs"
      style={{ backgroundColor: bgColor, borderColor }}
    >
      <StudioTooltip text={s.browserEntryPillTooltip} position="below" className="h-full">
        <button
          type="button"
          onClick={onOpenManage}
          className="inline-flex h-full cursor-pointer items-center gap-1.5 px-3 text-xs font-semibold text-[var(--studio-text-primary)] transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_5%,transparent)] active:scale-[0.98]"
        >
          <Globe size={14} className="shrink-0 text-[var(--studio-text-accent)]" />
          <span className="whitespace-nowrap">{s.browserEntryPillLabel}</span>
          {managedCount > 0 && (
            <span
              className="rounded-md px-1.5 py-0.5 font-mono text-[10.5px] font-semibold leading-none tabular-nums"
              style={{
                backgroundColor: isDark
                  ? 'rgba(255, 255, 255, 0.08)'
                  : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 72%, transparent)',
                color: 'var(--studio-text-secondary)',
              }}
            >
              {managedCount}
            </span>
          )}
        </button>
      </StudioTooltip>

      {runningCount > 0 && (
        <>
          <span aria-hidden="true" className="h-4 w-px shrink-0" style={{ backgroundColor: borderColor }} />
          <StudioTooltip text={t('browserTopBarCloseAllTooltip', { count: runningCount })} position="below" className="h-full">
            <button
              type="button"
              disabled={closing}
              aria-busy={closing}
              aria-label={t('browserTopBarCloseAllTooltip', { count: runningCount })}
              onClick={handleCloseAll}
              className="inline-flex h-full cursor-pointer items-center gap-1 px-2.5 font-mono text-[11px] font-semibold tabular-nums transition-colors hover:bg-[color-mix(in_srgb,var(--studio-status-warning)_12%,transparent)] disabled:opacity-50"
              style={{ color: 'var(--studio-status-warning)' }}
            >
              <Power size={13} className="shrink-0" />
              <span>{runningCount}</span>
            </button>
          </StudioTooltip>
        </>
      )}
    </div>
  );
};
