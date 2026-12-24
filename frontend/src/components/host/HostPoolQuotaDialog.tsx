import React, { useEffect, useState } from 'react';
import { Check, Layers, RotateCcw } from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../../i18n';
import type { ComposerHUDConfig, ComposerHUDSidebarConfig } from '../../types/ipc';
import {
  DEFAULT_POOL_SIDEBAR_CONFIG,
  hasAnySidebarContent,
  isDefaultPoolLayout,
  normalizePoolSidebarConfig,
  resolvePoolSidebarConfig,
} from '../../domain/host/cdpLogic';
import { StudioButton } from '../ui/StudioButton';
import { StudioDialogScaffold } from '../ui/StudioDialogScaffold';
import { StudioSegmented } from '../ui/StudioSegmented';
import type { SaveComposerConfigPatch } from './HostOptimizeSettingsDialog';
import { SidebarQuotaPreviewStage } from './HostPoolQuotaPreview';

function readDraft(config: ComposerHUDConfig): ComposerHUDSidebarConfig {
  return resolvePoolSidebarConfig(config);
}

function draftSignature(sidebar: ComposerHUDSidebarConfig): string {
  return JSON.stringify(normalizePoolSidebarConfig(sidebar));
}

function ContentCheckOption({ label, active, disabled, onClick }: {
  label: string; active: boolean; disabled: boolean; onClick: () => void;
}) {
  return (
    <button
      type="button"
      aria-pressed={active}
      disabled={disabled}
      onClick={onClick}
      className={clsx(
        'inline-flex h-8 w-full cursor-pointer items-center justify-center gap-1.5 rounded-lg border px-2 text-[12px] font-medium transition-[background-color,border-color,color] duration-150 disabled:cursor-not-allowed disabled:opacity-45',
        active
          ? 'border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)] hover:bg-[var(--studio-badge-active-hover-bg)]'
          : 'border-[var(--md-sys-color-outline-variant)]/75 bg-transparent text-[var(--studio-text-secondary)] hover:border-[var(--md-sys-color-outline)] hover:bg-[var(--md-sys-color-surface-container-low)] hover:text-[var(--studio-text-primary)]',
      )}
    >
      <span
        aria-hidden="true"
        className={clsx(
          'inline-flex size-3.5 shrink-0 items-center justify-center rounded-[4px] border transition-colors duration-150',
          active
            ? 'border-transparent bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)]'
            : 'border-[var(--md-sys-color-outline)]/60 text-transparent',
        )}
      >
        <Check size={10} strokeWidth={2.6} />
      </span>
      <span className="truncate">{label}</span>
    </button>
  );
}

function SettingControlRow({ label, hint, children }: {
  label: string; hint?: string; children: React.ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2.5">
      <div className="min-w-0">
        <span className="block text-[12px] font-medium text-[var(--studio-text-primary)]">{label}</span>
        {hint && <span className="mt-0.5 block text-[11px] text-[var(--studio-text-muted)]">{hint}</span>}
      </div>
      <div className="shrink-0">{children}</div>
    </div>
  );
}

export interface HostPoolQuotaDialogProps {
  config: ComposerHUDConfig;
  isSavingConfig: boolean;
  onSaveConfigPatch: SaveComposerConfigPatch;
  onDismiss: () => void;
}

export interface HostPoolQuotaDialogBodyProps {
  sidebar: ComposerHUDSidebarConfig;
  hasAnyVisible: boolean;
  isSavingConfig: boolean;
  onUpdateSidebar: (patch: Partial<ComposerHUDSidebarConfig>) => void;
  onRestoreDefault: () => void;
}

function SidebarPoolDetailControls({ sidebar, disabled, onUpdate }: {
  sidebar: ComposerHUDSidebarConfig;
  disabled: boolean;
  onUpdate: (patch: Partial<ComposerHUDSidebarConfig>) => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex flex-col gap-2.5 py-3">
      <SettingControlRow label={s.composerHudPoolFamily}>
        <StudioSegmented
          size="xs"
          aria-label={s.composerHudPoolFamily}
          value={sidebar.pool_family || ''}
          onChange={(pool_family) => onUpdate({ pool_family })}
          options={[
            { value: 'both', label: s.composerHudPoolBothFamilies, disabled },
            { value: '', label: s.composerHudPoolFollow, disabled },
            { value: 'gemini', label: 'Gemini', disabled },
            { value: 'claude', label: 'Claude', disabled },
          ]}
        />
      </SettingControlRow>

      <SettingControlRow label={s.composerHudPoolWindow}>
        <StudioSegmented
          size="xs"
          aria-label={s.composerHudPoolWindow}
          value={sidebar.pool_window || ''}
          onChange={(pool_window) => onUpdate({ pool_window })}
          options={[
            { value: '', label: s.composerHudPoolBoth, disabled },
            { value: '5h', label: '5h', disabled },
            { value: 'weekly', label: s.composerHudPoolWeek, disabled },
          ]}
        />
      </SettingControlRow>

      <SettingControlRow label={s.composerHudPoolMembers}>
        <StudioSegmented
          size="xs"
          aria-label={s.composerHudPoolMembers}
          value={sidebar.show_pool_members ? 'show' : 'hide'}
          onChange={(v) => onUpdate({ show_pool_members: v === 'show' })}
          options={[
            { value: 'show', label: s.composerHudPoolShow, disabled },
            { value: 'hide', label: s.composerHudPoolHide, disabled },
          ]}
        />
      </SettingControlRow>
    </div>
  );
}

/** 左侧额度卡片配置弹窗主结构：顶部固定实时预览 + 底部无嵌套发丝线配置区（导出便于无 Portal SSR 验证）。 */
export const HostPoolQuotaDialogBody: React.FC<HostPoolQuotaDialogBodyProps> = ({
  sidebar, hasAnyVisible, isSavingConfig, onUpdateSidebar, onRestoreDefault,
}) => {
  const { s } = useTranslation();
  const contentItems: Array<{ key: keyof ComposerHUDSidebarConfig; label: string }> = [
    { key: 'show_pool_quota', label: s.composerHudPoolItemPoolQuota },
    { key: 'show_host_account', label: s.composerHudPoolItemHostAccount },
    { key: 'show_account_quota', label: s.composerHudPoolItemAccountQuota },
  ];

  return (
    <>
      <div className="shrink-0 border-b border-[var(--md-sys-color-outline-variant)]/55 pb-3.5" data-testid="pool-quota-pinned-preview">
        <SidebarQuotaPreviewStage
          sidebar={sidebar}
          onToggleExpand={() => {
            if (!isSavingConfig) onUpdateSidebar({ expanded: !sidebar.expanded });
          }}
          onRestoreDefault={() => {
            if (!isSavingConfig) onRestoreDefault();
          }}
        />
      </div>

      <div className="flex min-h-0 flex-1 flex-col divide-y divide-[var(--md-sys-color-outline-variant)]/45 overflow-y-auto pr-0.5" data-testid="pool-quota-scroll-controls">
        <div className="py-3">
          <SettingControlRow label={s.composerHudPoolDefaultStateLabel} hint={s.composerHudPoolSidebarDesc}>
            <StudioSegmented
              size="xs"
              aria-label={s.composerHudPoolDefaultStateLabel}
              value={sidebar.expanded ? 'expanded' : 'collapsed'}
              onChange={(mode) => onUpdateSidebar({ enabled: true, expanded: mode === 'expanded' })}
              options={[
                { value: 'collapsed', label: s.composerHudPoolCardCollapse, disabled: isSavingConfig },
                { value: 'expanded', label: s.composerHudPoolCardExpand, disabled: isSavingConfig },
              ]}
            />
          </SettingControlRow>
        </div>

        <div className="flex flex-col gap-2 py-3">
          <span className="text-[12px] font-medium text-[var(--studio-text-primary)]">{s.composerHudPoolSidebarItemsLabel}</span>
          <div className="grid grid-cols-3 gap-2">
            {contentItems.map((item) => {
              const active = Boolean(sidebar[item.key]);
              return (
                <ContentCheckOption
                  key={item.key}
                  label={item.label}
                  active={active}
                  disabled={isSavingConfig}
                  onClick={() => onUpdateSidebar({ enabled: true, [item.key]: !active })}
                />
              );
            })}
          </div>
        </div>

        {sidebar.show_pool_quota && (
          <SidebarPoolDetailControls sidebar={sidebar} disabled={isSavingConfig} onUpdate={onUpdateSidebar} />
        )}

        {!hasAnyVisible && (
          <div className="py-3">
            <p className="rounded-lg border border-[var(--studio-badge-warning-border)] bg-[var(--studio-badge-warning-bg)] px-3 py-2 text-[11.5px] text-[var(--studio-badge-warning-fg)]">
              {s.composerHudPoolEmptySaveHint}
            </p>
          </div>
        )}
      </div>
    </>
  );
};

/** 左侧额度卡片统一配置弹窗（只负责左侧卡片自身，零 Toggle，实时预览固定置顶）。 */
export const HostPoolQuotaDialog: React.FC<HostPoolQuotaDialogProps> = ({ config, isSavingConfig, onSaveConfigPatch, onDismiss }) => {
  const { s } = useTranslation();
  const [sidebar, setSidebar] = useState<ComposerHUDSidebarConfig>(() => readDraft(config));
  const savedSig = draftSignature(readDraft(config));
  useEffect(() => { setSidebar(readDraft(config)); }, [savedSig]);

  const isDirty = draftSignature(sidebar) !== savedSig;
  const isDefault = isDefaultPoolLayout(sidebar);
  const hasAnyVisible = sidebar.enabled && hasAnySidebarContent(sidebar);

  const updateSidebar = (patch: Partial<ComposerHUDSidebarConfig>) => {
    setSidebar((prev) => normalizePoolSidebarConfig({ ...prev, ...patch }) ?? { ...DEFAULT_POOL_SIDEBAR_CONFIG });
  };

  const restoreDefault = () => setSidebar({ ...DEFAULT_POOL_SIDEBAR_CONFIG });

  const handleSave = async () => {
    const patch: Partial<ComposerHUDConfig> = hasAnyVisible
      ? {
          hide_pool_quota: false,
          pool_sidebar: isDefault ? undefined : normalizePoolSidebarConfig(sidebar),
        }
      : { hide_pool_quota: true };
    const result = await onSaveConfigPatch(patch);
    if (result !== false) onDismiss();
  };

  return (
    <StudioDialogScaffold
      title={s.composerHudPoolDialogTitle}
      subtitle={s.composerHudPoolDialogSubtitle}
      icon={<Layers size={17} className="text-[var(--studio-text-accent)]" />}
      maxWidth={510}
      maxHeight="86vh"
      zIndex={9995}
      contentClassName="flex min-h-0 flex-col !overflow-hidden !pb-0"
      onDismiss={onDismiss}
      actionsClassName="justify-between"
      actions={
        <>
          <StudioButton size="xs" variant="text" icon={<RotateCcw size={12} />} disabled={isSavingConfig || isDefault} onClick={restoreDefault}>
            {s.composerHudOptimizeResetBtn}
          </StudioButton>
          <div className="flex items-center gap-2">
            <StudioButton size="xs" variant="outlined" disabled={isSavingConfig} onClick={onDismiss}>{s.commonCancel}</StudioButton>
            <StudioButton size="xs" variant="primary" loading={isSavingConfig} disabled={isSavingConfig || !isDirty} onClick={() => void handleSave()}>
              {isSavingConfig ? s.composerHudOptimizeSavingBtn : hasAnyVisible ? s.composerHudOptimizeSaveBtn : s.composerHudPoolSaveAndHideBtn}
            </StudioButton>
          </div>
        </>
      }
    >
      <HostPoolQuotaDialogBody
        sidebar={sidebar}
        hasAnyVisible={hasAnyVisible}
        isSavingConfig={isSavingConfig}
        onUpdateSidebar={updateSidebar}
        onRestoreDefault={restoreDefault}
      />
    </StudioDialogScaffold>
  );
};
