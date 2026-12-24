import React, { useEffect, useState } from 'react';
import { Layers, SlidersHorizontal } from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../../i18n';
import type { ComposerHUDConfig } from '../../types/ipc';
import { resolvePoolSidebarConfig } from '../../domain/host/cdpLogic';
import { StudioSwitch } from '../ui/StudioSwitch';
import { StudioTooltip } from '../ui/StudioTooltip';
import type { SaveComposerConfigPatch } from './HostOptimizeSettingsDialog';
import { HostPoolQuotaDialog } from './HostPoolQuotaDialog';

export interface HostPoolQuotaSettingRowProps {
  config: ComposerHUDConfig;
  isSavingConfig: boolean;
  withLeadingIcon?: boolean;
  onSaveConfigPatch: SaveComposerConfigPatch;
}

/** 生成紧凑摘要，放于右侧设置芯片竖线分隔后，与「提示词与上下文」「外观与节奏」保持一致。 */
export function buildPoolQuotaSummaryMeta(
  config: ComposerHUDConfig,
  labels: {
    collapsed: string;
    expanded: string;
    poolBoth: string;
    poolFollow: string;
    hostOnly: string;
  },
): string {
  const sidebar = resolvePoolSidebarConfig(config);
  const stateLabel = sidebar.expanded ? labels.expanded : labels.collapsed;
  if (!sidebar.show_pool_quota) return `${stateLabel} · ${labels.hostOnly}`;
  const familyLabel = sidebar.pool_family === 'both'
    ? labels.poolBoth
    : sidebar.pool_family === 'gemini'
      ? 'Gemini'
      : sidebar.pool_family === 'claude'
        ? 'Claude'
        : labels.poolFollow;
  return `${stateLabel} · ${familyLabel}`;
}

function PoolRowLeadingIcon({ active }: { active: boolean }) {
  return (
    <span
      aria-hidden="true"
      className={clsx(
        'mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border transition-colors duration-150',
        active
          ? 'border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)]'
          : 'border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface-container-low)] text-[var(--studio-text-secondary)]',
      )}
    >
      <Layers size={14} />
    </span>
  );
}

/** 左侧额度卡片偏好主行：视觉与「提示词优化模型」「输入框精灵」对齐，点击弹出卡片专属配置弹窗。 */
export const HostPoolQuotaSettingRow: React.FC<HostPoolQuotaSettingRowProps> = ({
  config,
  isSavingConfig,
  withLeadingIcon = false,
  onSaveConfigPatch,
}) => {
  const { s } = useTranslation();
  const [dialogOpen, setDialogOpen] = useState(false);

  const enabled = !config.hide_pool_quota;
  const canConfigure = enabled && !isSavingConfig;
  const summaryMeta = buildPoolQuotaSummaryMeta(config, {
    collapsed: s.composerHudPoolCardCollapse,
    expanded: s.composerHudPoolCardExpand,
    poolBoth: s.composerHudPoolBothFamilies,
    poolFollow: s.composerHudPoolFollow,
    hostOnly: s.composerHudPoolItemHostAccount,
  });

  useEffect(() => {
    if (!enabled) setDialogOpen(false);
  }, [enabled]);

  const triggerBtn = (
    <button
      type="button"
      data-testid="pool-quota-settings-trigger"
      aria-haspopup="dialog"
      disabled={!canConfigure}
      onClick={() => setDialogOpen(true)}
      className={clsx(
        'inline-flex h-8 shrink-0 items-center gap-1.5 rounded-[10px] border px-2.5 text-[12px] font-semibold transition-colors',
        canConfigure
          ? 'cursor-pointer border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)] hover:bg-[var(--studio-badge-active-hover-bg)]'
          : 'cursor-not-allowed border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface-container-low)] text-[var(--studio-text-muted)] opacity-60',
      )}
    >
      <SlidersHorizontal size={12.5} className="shrink-0" />
      <span className="whitespace-nowrap">{s.composerHudPoolCustomize}</span>
      {enabled && (
        <>
          <span aria-hidden="true" className="h-3 w-px bg-current opacity-25" />
          <span className="whitespace-nowrap font-mono text-[11px] font-medium tabular-nums opacity-90">{summaryMeta}</span>
        </>
      )}
    </button>
  );

  return (
    <>
      <div
        className={clsx(
          'flex flex-wrap items-center justify-between gap-3',
          withLeadingIcon ? 'py-3' : 'border-t border-[var(--md-sys-color-outline-variant)]/55 pt-2.5',
        )}
      >
        <div className="flex min-w-0 flex-1 items-start gap-2.5">
          {withLeadingIcon && <PoolRowLeadingIcon active={enabled} />}
          <div className="min-w-0 flex-1">
            <span className="block text-[13px] font-semibold text-[var(--studio-text-primary)]">
              {s.composerHudPoolTitle}
            </span>
            <p className="mt-0.5 text-[11.5px] leading-relaxed text-[var(--studio-text-muted)]">
              {enabled ? s.composerHudPoolDesc : s.composerHudPoolHidden}
            </p>
          </div>
        </div>

        <div className={clsx('flex shrink-0 items-center gap-2.5', withLeadingIcon && 'pl-[38px] @2xl:pl-0')}>
          {enabled ? (
            triggerBtn
          ) : (
            <StudioTooltip text={s.composerHudPoolTurnOnFirstHint} position="above" delay={180}>
              <span className="inline-flex">{triggerBtn}</span>
            </StudioTooltip>
          )}
          <StudioSwitch
            ariaLabel={s.composerHudPoolTitle}
            checked={enabled}
            disabled={isSavingConfig}
            onChange={(checked) => void onSaveConfigPatch({ hide_pool_quota: !checked })}
          />
        </div>
      </div>

      {dialogOpen && (
        <HostPoolQuotaDialog
          config={config}
          isSavingConfig={isSavingConfig}
          onSaveConfigPatch={onSaveConfigPatch}
          onDismiss={() => setDialogOpen(false)}
        />
      )}
    </>
  );
};
