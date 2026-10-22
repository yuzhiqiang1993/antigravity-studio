import React, { useEffect, useRef, useState } from 'react';
import { Timer } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { StudioSwitch } from '../../../components/StudioSwitch';
import { useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';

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

const PRESET_INTERVALS = [
  { label: '30 秒', seconds: 30, desc: '最灵敏' },
  { label: '1 分钟', seconds: 60, desc: '推荐' },
  { label: '5 分钟', seconds: 300, desc: '平衡' },
  { label: '15 分钟', seconds: 900, desc: '省资源' },
  { label: '30 分钟', seconds: 1800, desc: '极省' },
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
  const [bgSeconds, setBgSeconds] = useState(initialBg || 600);
  const [saving, setSaving] = useState(false);
  const savingRef = useRef(false);

  useEffect(() => {
    if (!open || savingRef.current) return;
    setEnabled(initialEnabled);
    setActiveSeconds(initialActive);
    setBgSeconds(initialBg);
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
        <div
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
            onChange={setEnabled}
          />
        </div>

        {enabled && (
          <>
            {/* 活跃账号刷新频率 */}
            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <span className="text-xs font-semibold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]">
                  {t('quotaRefreshActiveTitle' as never) || '活跃服务中账号同步间隔'}
                </span>
                <span className="text-[11px] font-mono text-[var(--md-sys-color-primary,#0284C7)] font-semibold">
                  {PRESET_INTERVALS.find((p) => p.seconds === activeSeconds)?.label || `${activeSeconds} 秒`}
                </span>
              </div>
              <p className="text-[11px] text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]">
                {t('quotaRefreshActiveSectionDesc' as never) || 'IDE 与代理当前正在使用的账号'}
              </p>
              <div className="grid grid-cols-5 gap-1.5 pt-1">
                {PRESET_INTERVALS.map((p) => {
                  const isSel = p.seconds === activeSeconds;
                  return (
                    <button
                      key={p.seconds}
                      type="button"
                      onClick={() => setActiveSeconds(p.seconds)}
                      className={`flex flex-col items-center justify-center py-2 px-1 rounded-xl border text-xs transition-all cursor-pointer ${
                        isSel
                          ? 'bg-[var(--md-sys-color-primary-container)] border-[var(--md-sys-color-primary)] text-[var(--md-sys-color-primary)] font-semibold shadow-xs'
                          : 'border-[var(--md-sys-color-outline-variant,rgba(148,163,184,0.3))] hover:bg-[var(--md-sys-color-surface-container)] text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]'
                      }`}
                    >
                      <span>{p.label}</span>
                      <span className="text-[10px] text-[var(--studio-text-muted,#64748B)] mt-0.5">{p.desc}</span>
                    </button>
                  );
                })}
              </div>
            </div>

            {/* 备用账号刷新频率 */}
            <div className="space-y-2 pt-1">
              <div className="flex items-center justify-between">
                <span className="text-xs font-semibold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]">
                  {t('quotaRefreshBackgroundTitle' as never) || '备用候选账号同步间隔'}
                </span>
                <span className="text-[11px] font-mono text-[var(--md-sys-color-primary,#0284C7)] font-semibold">
                  {PRESET_INTERVALS.find((p) => p.seconds === bgSeconds)?.label || `${bgSeconds} 秒`}
                </span>
              </div>
              <p className="text-[11px] text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]">
                {t('quotaRefreshBackgroundSectionDesc' as never) || '备用账号池，保持额度数据最新以备接力'}
              </p>
              <div className="grid grid-cols-5 gap-1.5 pt-1">
                {PRESET_INTERVALS.map((p) => {
                  const isSel = p.seconds === bgSeconds;
                  return (
                    <button
                      key={p.seconds}
                      type="button"
                      onClick={() => setBgSeconds(p.seconds)}
                      className={`flex flex-col items-center justify-center py-2 px-1 rounded-xl border text-xs transition-all cursor-pointer ${
                        isSel
                          ? 'bg-[var(--md-sys-color-primary-container)] border-[var(--md-sys-color-primary)] text-[var(--md-sys-color-primary)] font-semibold shadow-xs'
                          : 'border-[var(--md-sys-color-outline-variant,rgba(148,163,184,0.3))] hover:bg-[var(--md-sys-color-surface-container)] text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]'
                      }`}
                    >
                      <span>{p.label}</span>
                      <span className="text-[10px] text-[var(--studio-text-muted,#64748B)] mt-0.5">{p.desc}</span>
                    </button>
                  );
                })}
              </div>
            </div>
          </>
        )}
      </div>
    </StudioDialogScaffold>
  );
};
