import React, { useEffect, useRef, useState } from 'react';
import { Timer } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { StudioSwitch } from '../../../components/StudioSwitch';
import { TranslationParams, I18nKey, useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';

import { QuotaIntervalField, type IntervalPreset } from './QuotaIntervalField';

export interface QuotaRefreshConfigDialogProps {
  open: boolean;
  onClose: () => void;
  enabled: boolean;
  activeIntervalSeconds: number;
  backgroundIntervalSeconds: number;
  onSave: (config: {
    enabled: boolean;
    activeIntervalSeconds: number;
    backgroundIntervalSeconds: number;
  }) => Promise<void>;
  isDark: boolean;
}

const getActivePresets = (t: (key: string) => string): IntervalPreset[] => [
  { label: '30 秒', seconds: 30, desc: t('quotaRefreshActiveDesc30s') || '快速感知' },
  { label: '1 分钟', seconds: 60, desc: t('quotaRefreshActiveDesc1m') || '推荐' },
  { label: '5 分钟', seconds: 300, desc: t('quotaRefreshActiveDesc5m') || '偶有延迟' },
  { label: '15 分钟', seconds: 900, desc: t('quotaRefreshActiveDesc15m') || '延迟明显' },
  { label: '30 分钟', seconds: 1800, desc: t('quotaRefreshActiveDesc30m') || '极少同步' },
];

const getBackgroundPresets = (t: (key: string) => string): IntervalPreset[] => [
  { label: '30 秒', seconds: 30, desc: t('quotaRefreshBgDesc30s') || '过频易限流' },
  { label: '1 分钟', seconds: 60, desc: t('quotaRefreshBgDesc1m') || '偏频' },
  { label: '5 分钟', seconds: 300, desc: t('quotaRefreshBgDesc5m') || '偏快' },
  { label: '15 分钟', seconds: 900, desc: t('quotaRefreshBgDesc15m') || '平稳' },
  { label: '30 分钟', seconds: 1800, desc: t('quotaRefreshBgDesc30m') || '推荐' },
];

export const QuotaRefreshConfigDialog: React.FC<QuotaRefreshConfigDialogProps> = ({
  open,
  onClose,
  enabled: initialEnabled,
  activeIntervalSeconds: initialActive,
  backgroundIntervalSeconds: initialBg,
  onSave,
  isDark,
}) => {
  const { t } = useTranslation();
  const [enabled, setEnabled] = useState(initialEnabled);
  const [activeSeconds, setActiveSeconds] = useState(initialActive || 60);
  const [bgSeconds, setBgSeconds] = useState(initialBg > 0 ? initialBg : 1800);
  const [saving, setSaving] = useState(false);
  const savingRef = useRef(false);

  const activePresets = getActivePresets(t as (key: string) => string);
  const backgroundPresets = getBackgroundPresets(t as (key: string) => string);

  useEffect(() => {
    if (!open || savingRef.current) return;
    setEnabled(initialEnabled);
    setActiveSeconds(initialActive || 60);
    setBgSeconds(initialBg > 0 ? initialBg : 1800);
  }, [open, initialEnabled, initialActive, initialBg]);

  if (!open) return null;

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
        activeIntervalSeconds: activeSeconds,
        backgroundIntervalSeconds: bgSeconds,
      });
      onClose();
    } catch (err: unknown) {
      notify.error(`${t('commonError')}: ${err instanceof Error ? err.message : String(err)}`);
    } finally {
      savingRef.current = false;
      setSaving(false);
    }
  };

  return (
    <StudioDialogScaffold
      title={t('quotaRefreshConfigTitle' as never) || '配额自动刷新设置'}
      subtitle={t('quotaRefreshDialogCardDesc' as never) || '分别配置活跃账号与备用账号的自动同步频率'}
      icon={<Timer size={18} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />}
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
            {t('commonCancel' as never) || '取消'}
          </StudioButton>
          <StudioButton
            type="button"
            loading={saving}
            disabled={saving}
            size="sm"
            onClick={handleSave}
          >
            {t('commonSave' as never) || '保存配置'}
          </StudioButton>
        </div>
      }
    >
      <div className="space-y-5 py-1">
        {/* 全局开关 */}
        {renderAutoRefreshToggle(isDark, t, enabled, setEnabled)}

        {enabled && (
          <>
            {/* 活跃账号刷新频率 */}
            <QuotaIntervalField
              title={t('quotaRefreshActiveTitle') || '活跃服务中账号同步间隔'}
              description={t('quotaRefreshActiveSectionDesc') || '当前正在执行会话的账号。刷新越快，额度用尽时自动切号越平滑，但上游查额度请求也更频繁。'}
              seconds={activeSeconds} presets={activePresets} onChange={setActiveSeconds} />

            {/* 备用账号刷新频率 */}
            <QuotaIntervalField className="space-y-2 pt-1"
              title={t('quotaRefreshBackgroundTitle') || '其他账号同步间隔'}
              description={t('quotaRefreshBackgroundSectionDesc') || '当前无会话的闲置账号。平时无额度消耗，主要用于等待 5 小时周期恢复，建议保持较长间隔避免被限流。'}
              seconds={bgSeconds} presets={backgroundPresets} onChange={setBgSeconds} />
          </>
        )}
      </div>
    </StudioDialogScaffold>
  );
};

function renderAutoRefreshToggle(isDark: boolean, t: (key: I18nKey, params?: TranslationParams) => string, enabled: boolean, setEnabled: React.Dispatch<React.SetStateAction<boolean>>) {
  return <div
    className="flex items-center justify-between p-3.5 rounded-xl border transition-colors"
    style={{
      backgroundColor: isDark
        ? 'color-mix(in srgb, var(--md-sys-color-surface-container, #111827) 70%, transparent)'
        : 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #F8FAFC) 80%, transparent)',
      borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
    }}
  >
    <div>
      <div className="text-xs font-semibold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]">
        {t('quotaRefreshAutoToggle' as never) || '启用后台配额自动轮询'}
      </div>
      <div className="text-[11px] text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)] mt-0.5">
        {t('quotaRefreshToggleHint' as never) || '关闭后需手动点击刷新按钮同步配额'}
      </div>
    </div>
    <StudioSwitch
      checked={enabled}
      onChange={setEnabled} />
  </div>;
}
