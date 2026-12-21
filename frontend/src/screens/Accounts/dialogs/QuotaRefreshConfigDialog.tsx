import React, { useEffect, useRef, useState } from 'react';
import { Timer } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';
import { DEFAULT_ACTIVE_INTERVAL_SECONDS, DEFAULT_BACKGROUND_INTERVAL_SECONDS } from '../../../domain/quota/refreshInterval';
import { type I18nDictionary, useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';

import { QuotaIntervalField } from './QuotaIntervalField';

interface QuotaRefreshConfigDialogProps {
  onClose: () => void;
  enabled: boolean;
  backgroundEnabled: boolean;
  activeIntervalSeconds: number;
  backgroundIntervalSeconds: number;
  onSave: (config: {
    enabled: boolean;
    backgroundEnabled: boolean;
    activeIntervalSeconds: number;
    backgroundIntervalSeconds: number;
  }) => Promise<void>;
  isDark: boolean;
}

export const QuotaRefreshConfigDialog: React.FC<QuotaRefreshConfigDialogProps> = ({
  onClose,
  enabled: initialEnabled,
  backgroundEnabled: initialBackgroundEnabled,
  activeIntervalSeconds: initialActive,
  backgroundIntervalSeconds: initialBg,
  onSave,
  isDark,
}) => {
  const { s } = useTranslation();
  const [enabled, setEnabled] = useState(initialEnabled);
  const [backgroundEnabled, setBackgroundEnabled] = useState(initialBackgroundEnabled);
  const [activeSeconds, setActiveSeconds] = useState(initialActive || DEFAULT_ACTIVE_INTERVAL_SECONDS);
  const [bgSeconds, setBgSeconds] = useState(initialBg > 0 ? initialBg : DEFAULT_BACKGROUND_INTERVAL_SECONDS);
  const [saving, setSaving] = useState(false);
  const savingRef = useRef(false);

  useEffect(() => {
    if (savingRef.current) return;
    setEnabled(initialEnabled);
    setBackgroundEnabled(initialBackgroundEnabled);
    setActiveSeconds(initialActive || DEFAULT_ACTIVE_INTERVAL_SECONDS);
    setBgSeconds(initialBg > 0 ? initialBg : DEFAULT_BACKGROUND_INTERVAL_SECONDS);
  }, [initialEnabled, initialBackgroundEnabled, initialActive, initialBg]);

  const dismiss = () => {
    if (!savingRef.current) onClose();
  };
  const handleSave = async () => {
    if (savingRef.current) return;
    savingRef.current = true;
    setSaving(true);
    try {
      await onSave({
        enabled,
        backgroundEnabled,
        activeIntervalSeconds: activeSeconds,
        backgroundIntervalSeconds: bgSeconds,
      });
      onClose();
    } catch (err: unknown) {
      notify.error(`${s.commonError}: ${err instanceof Error ? err.message : String(err)}`);
    } finally {
      savingRef.current = false;
      setSaving(false);
    }
  };

  return (
    <StudioDialogScaffold
      title={s.quotaRefreshConfigTitle}
      subtitle={s.quotaRefreshDialogCardDesc}
      icon={<Timer size={18} style={{ color: 'var(--md-sys-color-primary)' }} />}
      maxWidth={520}
      onDismiss={dismiss}
      actions={
        <div className="flex items-center justify-end gap-2.5">
          <StudioButton
            type="button"
            variant="outlined"
            size="sm"
            disabled={saving}
            onClick={dismiss}
          >
            {s.commonCancel}
          </StudioButton>
          <StudioButton
            type="button"
            loading={saving}
            disabled={saving}
            size="sm"
            onClick={handleSave}
          >
            {s.commonSave}
          </StudioButton>
        </div>
      }
    >
      <div className="space-y-5 py-1">
        {renderAutoRefreshToggle(isDark, s, enabled, setEnabled)}
        {enabled && (
          <>
            <QuotaIntervalField s={s} kind="active" seconds={activeSeconds} onChange={setActiveSeconds} />
            <QuotaIntervalField
              s={s}
              kind="background"
              enabled={backgroundEnabled}
              onEnabledChange={setBackgroundEnabled}
              seconds={bgSeconds}
              onChange={setBgSeconds}
              className="space-y-2 pt-1"
            />
          </>
        )}
      </div>
    </StudioDialogScaffold>
  );
};

function renderAutoRefreshToggle(isDark: boolean, s: I18nDictionary, enabled: boolean, setEnabled: React.Dispatch<React.SetStateAction<boolean>>) {
  return <div
    className="flex items-center justify-between p-3.5 rounded-xl border transition-colors"
    style={{
      backgroundColor: isDark
        ? 'color-mix(in srgb, var(--md-sys-color-surface-container) 70%, transparent)'
        : 'color-mix(in srgb, var(--md-sys-color-surface-container-low) 80%, transparent)',
      borderColor: 'var(--md-sys-color-outline-variant)',
    }}
  >
    <div>
      <div className="text-xs font-semibold text-[var(--studio-text-primary)] dark:text-[var(--studio-text-primary)]">
        {s.quotaRefreshAutoToggle}
      </div>
      <div className="text-[11px] text-[var(--studio-text-secondary)] dark:text-[var(--studio-text-secondary)] mt-0.5">
        {s.quotaRefreshToggleHint}
      </div>
    </div>
    <StudioSwitch ariaLabel={s.quotaRefreshAutoToggle} checked={enabled} onChange={setEnabled} />
  </div>;
}
