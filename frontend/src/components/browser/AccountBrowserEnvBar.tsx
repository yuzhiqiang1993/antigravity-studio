import React, { useEffect } from 'react';
import { Globe } from 'lucide-react';
import { useTranslation } from '../../i18n';
import { usePrivacyStore } from '../../stores/usePrivacyStore';
import { maskTextEmails } from '../../utils/privacy';
import { useBrowserProfileStore } from '../../stores/useBrowserProfileStore';
import {
  resolveAccountBindingTarget,
  resolveEffectiveTarget,
  resolveTargetDisplay,
} from '../../domain/browser/targetDisplay';
import { BrowserBrandIcon } from './BrowserBrandIcon';
import { BrowserLoginWarningBanner } from './BrowserCustomProxyFields';

interface AccountBrowserEnvBarProps {
  accountId: string;
  accountEmail?: string;
  onConfigureBrowser?: (() => void) | null;
}

/** 异常详情等弹窗内的单行打开环境状态条（附带错号/未登录预警），点击右侧直接切换或绑定。 */
export const AccountBrowserEnvBar: React.FC<AccountBrowserEnvBarProps> = ({
  accountId,
  accountEmail = '',
  onConfigureBrowser,
}) => {
  const { s } = useTranslation();
  const privacy = usePrivacyStore((st) => st.isPrivacyMode);
  const snapshot = useBrowserProfileStore((st) => st.snapshot);
  const ensureLoaded = useBrowserProfileStore((st) => st.ensureLoaded);

  useEffect(() => {
    void ensureLoaded();
  }, [ensureLoaded]);

  const hasExplicitBinding = Boolean(resolveAccountBindingTarget(snapshot, accountId));
  const effectiveTarget = resolveEffectiveTarget(snapshot, accountId);
  const display = resolveTargetDisplay(snapshot, effectiveTarget, s.browserSystemDefault);

  return (
    <div className="flex flex-col gap-1.5">
      <div
        className="flex items-center justify-between gap-2 rounded-xl border px-3 py-2 text-[11.5px]"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 36%, transparent)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)',
        }}
      >
        <div className="flex min-w-0 items-center gap-2">
          <span className="shrink-0 text-[var(--studio-text-muted)]">{s.browserAnomalyEnvLabel}</span>
          {display.kind === 'system_default' ? (
            <Globe size={13} className="shrink-0 text-[var(--studio-text-muted)]" />
          ) : (
            <BrowserBrandIcon browserId={display.browserId} size={13} />
          )}
          <span className="truncate font-medium text-[var(--studio-text-primary)]">
            {snapshot ? maskTextEmails(display.label, privacy) : s.browserPendingTarget}
          </span>
        </div>
        {onConfigureBrowser && (
          <button
            type="button"
            onClick={onConfigureBrowser}
            className="shrink-0 cursor-pointer rounded-md px-2 py-1 text-[11px] font-semibold text-[var(--studio-text-accent)] transition-colors hover:bg-black/5 dark:hover:bg-white/10"
          >
            {hasExplicitBinding ? s.browserAnomalyEnvSwitch : s.browserAnomalyEnvBind}
          </button>
        )}
      </div>
      {accountEmail && (
        <BrowserLoginWarningBanner
          snapshot={snapshot}
          target={effectiveTarget}
          accountEmail={accountEmail}
          hasExplicitBinding={hasExplicitBinding}
        />
      )}
    </div>
  );
};
