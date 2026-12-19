import React, { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { dialogRoot } from '../../../components/lib/dialogRoot';
import { Check, RotateCcw, Shield } from 'lucide-react';
import { StudioSegmented, type StudioSegmentedOption } from '../../../components/ui/StudioSegmented';
import { useTranslation, type I18nKey } from '../../../i18n';
import {
  countEnabledCardModules,
  isAccountCardViewModified,
  type AccountCardDensity,
  type AccountCardFeatureModelsMode,
  type AccountCardModuleKey,
  type AccountCardNoteMode,
  type AccountCardQuotaStyle,
  type AccountCardResetTimeMode,
  type AccountCardViewConfig,
} from '../../../domain/quota/cardViewConfig';

interface AccountCardViewPopoverProps {
  open: boolean;
  onClose: () => void;
  triggerRef: React.RefObject<HTMLButtonElement | null>;
  toolbarRef: React.RefObject<HTMLDivElement | null>;
  config: AccountCardViewConfig;
  isDebugMode: boolean;
  isDark: boolean;
  onUpdateConfig: (patch: Partial<AccountCardViewConfig>) => void;
  onResetConfig: () => void;
}

interface PopoverPos {
  top: number;
  left: number;
  width: number;
  maxHeight: number;
}

const MODULE_ITEMS: ReadonlyArray<{
  key: AccountCardModuleKey;
  labelKey: I18nKey;
  devOnly?: boolean;
}> = [
  { key: 'showTierBadge', labelKey: 'accountsCardViewModuleTier' },
  { key: 'showRuntimeRow', labelKey: 'accountsCardViewModuleRuntime' },
  { key: 'showCustomTags', labelKey: 'accountsCardViewModuleTags' },
  { key: 'showProxy', labelKey: 'accountsCardViewModuleProxy' },
  { key: 'showBankedReset', labelKey: 'accountsCardViewModuleTickets' },
  { key: 'showSyncTime', labelKey: 'accountsCardViewModuleSyncTime' },
  { key: 'showDiagnostics', labelKey: 'accountsCardViewModuleDiagnostics', devOnly: true },
];

function computePopoverRect(
  triggerEl: HTMLElement | null,
  toolbarEl: HTMLElement | null,
  popoverEl: HTMLElement | null,
): PopoverPos | null {
  if (!triggerEl || typeof window === 'undefined') return null;
  const triggerRect = triggerEl.getBoundingClientRect();
  const rightRef = toolbarEl ? toolbarEl.getBoundingClientRect().right : triggerRect.right;
  const vw = window.innerWidth;
  const vh = window.innerHeight;
  const width = vw <= 1040 ? 316 : 344;
  const gap = 8;
  const margin = 12;
  const measuredHeight = popoverEl?.offsetHeight || 420;
  const left = Math.max(margin, Math.min(rightRef - width, vw - width - margin));
  const spaceBelow = vh - triggerRect.bottom - gap - margin;
  const spaceAbove = triggerRect.top - gap - margin;
  const placeAbove = spaceBelow < Math.min(measuredHeight, 360) && spaceAbove > spaceBelow;
  const maxHeight = Math.max(240, Math.min(620, placeAbove ? spaceAbove : spaceBelow));
  const top = placeAbove
    ? Math.max(margin, triggerRect.top - gap - Math.min(measuredHeight, maxHeight))
    : triggerRect.bottom + gap;
  return { top: Math.round(top), left: Math.round(left), width, maxHeight: Math.round(maxHeight) };
}

function usePopoverLifecycle(
  open: boolean,
  onClose: () => void,
  triggerRef: React.RefObject<HTMLButtonElement | null>,
  toolbarRef: React.RefObject<HTMLDivElement | null>,
  popoverRef: React.RefObject<HTMLDivElement | null>,
) {
  const [pos, setPos] = useState<PopoverPos | null>(null);
  const [visible, setVisible] = useState(false);

  const syncPosition = useCallback(() => {
    setPos(computePopoverRect(triggerRef.current, toolbarRef.current, popoverRef.current));
  }, [triggerRef, toolbarRef, popoverRef]);

  useLayoutEffect(() => {
    if (!open) {
      setVisible(false);
      return;
    }
    syncPosition();
    const raf = window.requestAnimationFrame(() => {
      syncPosition();
      setVisible(true);
      const firstFocusable = popoverRef.current?.querySelector<HTMLElement>('button:not(:disabled)');
      firstFocusable?.focus({ preventScroll: true });
    });
    return () => window.cancelAnimationFrame(raf);
  }, [open, syncPosition, popoverRef]);

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (e: PointerEvent) => {
      const target = e.target as Node;
      if (popoverRef.current?.contains(target) || triggerRef.current?.contains(target)) return;
      onClose();
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.stopPropagation();
        onClose();
        triggerRef.current?.focus({ preventScroll: true });
      }
    };
    document.addEventListener('pointerdown', onPointerDown);
    document.addEventListener('keydown', onKeyDown, true);
    window.addEventListener('resize', syncPosition);
    return () => {
      document.removeEventListener('pointerdown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown, true);
      window.removeEventListener('resize', syncPosition);
    };
  }, [open, onClose, triggerRef, popoverRef, syncPosition]);

  return { pos, visible };
}

function SegmentedSettingRow<T extends string>({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: T;
  options: StudioSegmentedOption<T>[];
  onChange: (next: T) => void;
}) {
  return (
    <div className="flex items-center justify-between gap-2.5">
      <span
        className="w-[68px] shrink-0 truncate text-[12px] font-medium"
        style={{ color: 'var(--studio-text-secondary)' }}
      >
        {label}
      </span>
      <StudioSegmented
        size="xs"
        equalWidth
        height={30}
        aria-label={label}
        options={options}
        value={value}
        onChange={onChange}
        className="min-w-0 flex-1 rounded-[9px]"
      />
    </div>
  );
}

function ModuleToggleChip({
  label,
  checked,
  isDark,
  onToggle,
}: {
  label: string;
  checked: boolean;
  isDark: boolean;
  onToggle: () => void;
}) {
  return (
    <button
      type="button"
      aria-pressed={checked}
      onClick={onToggle}
      className="flex h-8 min-w-0 cursor-pointer items-center gap-2 rounded-lg border px-2.5 text-left text-[12px] font-medium transition-[background-color,border-color,color,transform] duration-150 active:scale-[0.98]"
      style={{
        backgroundColor: checked
          ? isDark
            ? 'color-mix(in srgb, var(--md-sys-color-primary-container) 30%, var(--md-sys-color-surface-variant))'
            : 'color-mix(in srgb, var(--md-sys-color-primary-container) 36%, var(--md-sys-color-surface))'
          : 'transparent',
        borderColor: checked
          ? 'color-mix(in srgb, var(--md-sys-color-primary) 34%, var(--md-sys-color-outline-variant))'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
        color: checked ? 'var(--md-sys-color-on-surface)' : 'var(--studio-text-secondary)',
      }}
    >
      <span
        aria-hidden="true"
        className="flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded-[4px] border transition-colors"
        style={{
          backgroundColor: checked ? 'var(--md-sys-color-primary)' : 'transparent',
          borderColor: checked ? 'var(--md-sys-color-primary)' : 'var(--md-sys-color-outline)',
          color: 'var(--md-sys-color-on-primary)',
        }}
      >
        {checked && <Check size={10} strokeWidth={3} />}
      </span>
      <span className="truncate">{label}</span>
    </button>
  );
}

function renderSegmentedSection(
  config: AccountCardViewConfig,
  onUpdateConfig: (patch: Partial<AccountCardViewConfig>) => void,
  t: (key: I18nKey) => string,
) {
  const densityOpts: StudioSegmentedOption<AccountCardDensity>[] = [
    { value: 'compact', label: t('accountsCardViewDensityCompact') },
    { value: 'standard', label: t('accountsCardViewDensityStandard') },
  ];
  const quotaOpts: StudioSegmentedOption<AccountCardQuotaStyle>[] = [
    { value: 'ring', label: t('accountsCardViewQuotaRing') },
    { value: 'bar', label: t('accountsCardViewQuotaBar') },
  ];
  const resetOpts: StudioSegmentedOption<AccountCardResetTimeMode>[] = [
    { value: 'hidden', label: t('accountsCardViewResetHidden') },
    { value: 'countdown', label: t('accountsCardViewResetCountdown') },
    { value: 'full', label: t('accountsCardViewResetFull') },
  ];
  const modelOpts: StudioSegmentedOption<AccountCardFeatureModelsMode>[] = [
    { value: 'hidden', label: t('accountsCardViewFeatureHidden') },
    { value: 'summary', label: t('accountsCardViewFeatureSummary') },
    { value: 'all', label: t('accountsCardViewFeatureAll') },
  ];
  const noteOpts: StudioSegmentedOption<AccountCardNoteMode>[] = [
    { value: 'hidden', label: t('accountsCardViewNoteHidden') },
    { value: 'filled', label: t('accountsCardViewNoteFilled') },
    { value: 'always', label: t('accountsCardViewNoteAlways') },
  ];

  return (
    <div className="flex flex-col gap-2">
      <SegmentedSettingRow
        label={t('accountsCardViewDensity')}
        value={config.density}
        options={densityOpts}
        onChange={(density) => onUpdateConfig({ density })}
      />
      <SegmentedSettingRow
        label={t('accountsCardViewQuotaStyle')}
        value={config.quotaStyle}
        options={quotaOpts}
        onChange={(quotaStyle) => onUpdateConfig({ quotaStyle })}
      />
      <SegmentedSettingRow
        label={t('accountsCardViewResetTime')}
        value={config.resetTime}
        options={resetOpts}
        onChange={(resetTime) => onUpdateConfig({ resetTime })}
      />
      <SegmentedSettingRow
        label={t('accountsCardViewFeatureModels')}
        value={config.featureModels}
        options={modelOpts}
        onChange={(featureModels) => onUpdateConfig({ featureModels })}
      />
      <SegmentedSettingRow
        label={t('accountsCardViewNoteMode')}
        value={config.noteMode}
        options={noteOpts}
        onChange={(noteMode) => onUpdateConfig({ noteMode })}
      />
    </div>
  );
}

/**
 * 账号卡片灵活显示配置浮层（非模态 `role="dialog"`）。
 *
 * 贴齐工具栏右缘展开、不加全屏暗幕，滚动背后网格不自动关闭，支持实时预览与一键恢复默认。
 */
export const AccountCardViewPopover: React.FC<AccountCardViewPopoverProps> = ({
  open,
  onClose,
  triggerRef,
  toolbarRef,
  config,
  isDebugMode,
  isDark,
  onUpdateConfig,
  onResetConfig,
}) => {
  const { t } = useTranslation();
  const popoverRef = useRef<HTMLDivElement | null>(null);
  const { pos, visible } = usePopoverLifecycle(open, onClose, triggerRef, toolbarRef, popoverRef);

  const portalTarget = dialogRoot();

  if (!open || !portalTarget || !pos) return null;

  const modified = isAccountCardViewModified(config, isDebugMode);
  const dividerColor = 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)';

  return createPortal(
    <div
      ref={popoverRef}
      role="dialog"
      aria-modal="false"
      aria-label={t('accountsCardViewTitle')}
      data-app-region="no-drag"
      className="fixed z-[9998] flex flex-col gap-3 overflow-y-auto rounded-[14px] border p-3.5 select-none"
      style={{
        top: pos.top,
        left: pos.left,
        width: pos.width,
        maxHeight: pos.maxHeight,
        backgroundColor: 'var(--md-sys-color-surface-container-high)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 90%, transparent)',
        boxShadow: isDark
          ? '0 20px 44px -8px rgba(0, 0, 0, 0.58), 0 0 0 1px rgba(148, 163, 184, 0.14)'
          : '0 18px 40px -8px rgba(15, 23, 42, 0.2), 0 0 0 1px rgba(15, 23, 42, 0.06)',
        opacity: visible ? 1 : 0,
        transform: visible ? 'scale(1) translateY(0)' : 'scale(0.96) translateY(-4px)',
        transformOrigin: 'top right',
        transition: 'opacity 150ms cubic-bezier(0.2, 0.9, 0.25, 1), transform 170ms cubic-bezier(0.2, 0.9, 0.25, 1)',
      }}
      onPointerDown={(e) => e.stopPropagation()}
    >
      <div className="flex items-center justify-between gap-2">
        <span className="text-[13.5px] font-bold" style={{ color: 'var(--md-sys-color-on-surface)' }}>
          {t('accountsCardViewTitle')}
        </span>
        <button
          type="button"
          disabled={!modified}
          onClick={onResetConfig}
          className="inline-flex h-6.5 cursor-pointer items-center gap-1 rounded-md px-2 text-[12px] font-semibold transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_70%,transparent)] disabled:cursor-not-allowed disabled:opacity-45"
          style={{ color: modified ? 'var(--studio-text-accent)' : 'var(--studio-text-muted)' }}
        >
          <RotateCcw size={12} />
          <span>{t('accountsCardViewReset')}</span>
        </button>
      </div>

      <div className="h-px w-full shrink-0" style={{ backgroundColor: dividerColor }} />

      {renderSegmentedSection(config, onUpdateConfig, t)}

      <div className="h-px w-full shrink-0" style={{ backgroundColor: dividerColor }} />

      <CardModuleControls
        config={config}
        isDebugMode={isDebugMode}
        isDark={isDark}
        onUpdateConfig={onUpdateConfig}
      />

      <div className="h-px w-full shrink-0" style={{ backgroundColor: dividerColor }} />

      <div className="flex items-center gap-1.5 text-[11.5px]" style={{ color: 'var(--studio-text-muted)' }}>
        <Shield size={13} className="shrink-0" />
        <span className="truncate">{t('accountsCardViewSafetyFooter')}</span>
      </div>
    </div>,
    portalTarget,
  );
};

function CardModuleControls({ config, isDebugMode, isDark, onUpdateConfig }: Pick<
  AccountCardViewPopoverProps, 'config' | 'isDebugMode' | 'isDark' | 'onUpdateConfig'
>) {
  const { t } = useTranslation();
  const { enabled, total } = countEnabledCardModules(config, isDebugMode);
  const visibleModules = MODULE_ITEMS.filter((item) => !item.devOnly || isDebugMode);
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-2">
        <span className="text-[11.5px] font-semibold" style={{ color: 'var(--studio-text-muted)' }}>
          {t('accountsCardViewModulesSection')}
        </span>
        <span className="font-mono text-[11px] font-semibold tabular-nums" style={{ color: 'var(--studio-text-muted)' }}>
          {enabled}/{total}
        </span>
      </div>
      <div className="grid grid-cols-2 gap-1.5">
        {visibleModules.map((mod) => (
          <ModuleToggleChip
            key={mod.key}
            label={t(mod.labelKey)}
            checked={config[mod.key]}
            isDark={isDark}
            onToggle={() => onUpdateConfig({ [mod.key]: !config[mod.key] })}
          />
        ))}
      </div>
    </div>
  );
}
