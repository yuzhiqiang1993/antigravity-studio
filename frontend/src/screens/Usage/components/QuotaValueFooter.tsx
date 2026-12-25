import React, { useState } from 'react';
import { Settings } from 'lucide-react';
import type { QuotaValueCommunityMeta } from '../../../types/ipc';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { useConfigStore } from '../../../stores/useConfigStore';
import { notify } from '../../../stores/useNotificationStore';
import { readErrorMessage } from '../../../utils/errorMessage';
import { useTranslation } from '../../../i18n';

interface QuotaValueFooterProps {
  communityMeta: QuotaValueCommunityMeta;
  onShareToggled: () => Promise<void>;
  onOpenDataSettings?: () => void;
}

export const QuotaValueFooter: React.FC<QuotaValueFooterProps> = ({
  communityMeta,
  onShareToggled,
  onOpenDataSettings,
}) => {
  const { s } = useTranslation();
  const configShareEnabled = useConfigStore(
    (st) => st.config?.community_quota_benchmark_share_enabled,
  );
  const [saving, setSaving] = useState(false);

  const shareEnabled =
    configShareEnabled !== undefined
      ? configShareEnabled
      : communityMeta.share_enabled !== false;
  const showOffline = !communityMeta.available || communityMeta.offline_fallback;

  const handleToggleShare = async () => {
    if (saving) return;
    const next = !shareEnabled;
    setSaving(true);
    try {
      await useConfigStore
        .getState()
        .patchAndSave({ community_quota_benchmark_share_enabled: next });
      notify.success(next ? s.quotaValueShareEnabledNotice : s.quotaValueShareDisabledNotice);
      await onShareToggled();
    } catch (err: unknown) {
      notify.error(readErrorMessage(err) || s.commonError);
    } finally {
      setSaving(false);
    }
  };

  return (
    <footer className="flex flex-wrap items-center justify-between gap-2 px-0.5 pt-0.5 text-xs text-[var(--studio-text-muted)]">
      <div className="flex flex-wrap items-center gap-x-1.5 gap-y-0.5 min-w-0">
        <span>{s.quotaValueFooterPrinciple}</span>
        {showOffline && <span>· {s.quotaValueFooterOffline}</span>}
      </div>

      <div className="flex shrink-0 items-center gap-2">
        <StudioTooltip text={s.quotaValueShareToggleTooltip} position="above" maxWidth={300}>
          <button
            type="button"
            disabled={saving}
            onClick={() => void handleToggleShare()}
            className="inline-flex items-center gap-1.5 rounded px-1 py-0.5 text-xs font-medium transition-colors duration-150 cursor-pointer hover:text-[var(--studio-text-primary)] disabled:opacity-55"
            style={{
              color: shareEnabled ? 'var(--studio-text-secondary)' : 'var(--studio-text-muted)',
            }}
          >
            <span
              aria-hidden="true"
              className="h-1.5 w-1.5 shrink-0 rounded-full transition-colors duration-150"
              style={
                shareEnabled
                  ? { backgroundColor: '#10B981' }
                  : {
                      border: '1.5px solid currentColor',
                      opacity: 0.65,
                    }
              }
            />
            <span>{shareEnabled ? s.quotaValueShareOn : s.quotaValueShareOff}</span>
          </button>
        </StudioTooltip>

        {onOpenDataSettings && (
          <>
            <span aria-hidden="true">·</span>
            <button
              type="button"
              onClick={onOpenDataSettings}
              className="inline-flex items-center gap-1 rounded px-1 py-0.5 text-xs text-[var(--studio-text-muted)] transition-colors duration-150 cursor-pointer hover:text-[var(--studio-text-primary)]"
            >
              <Settings size={12} />
              <span>{s.quotaValueShareSettingsLink}</span>
            </button>
          </>
        )}
      </div>
    </footer>
  );
};
