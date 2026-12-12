import {
  useCatalogTokenInputs,
  renderInputLimit,
  renderOutputLimit,
  renderTokenDialog,
  type CatalogModelRowCardProps,
} from './CatalogTokenLimits';
import React, { useEffect, useState } from 'react';
import {
  Trash2,
  Pencil,
  Check,
  Zap,
} from 'lucide-react';
import { canOfferFast } from '../../../domain/model/providerUtils';
import { useTranslation } from '../../../i18n';
import { usePrivacyStore } from '../../../stores/usePrivacyStore';
import { maskTextEmails } from '../../../utils/privacy';

export type { CatalogModelRowCardProps };

function CatalogModelName(props: CatalogModelRowCardProps) {
  const { config, onUpdateModelConfig } = props;

  const { s } = useTranslation();
  const [isEditingName, setIsEditingName] = useState(false);
  const [nameDraft, setNameDraft] = useState(config.name);

  useEffect(() => {
    setNameDraft(config.name);
  }, [config.name]);

  const commitNameEdit = () => {
    const trimmed = nameDraft.trim();
    const finalName = trimmed !== '' ? trimmed : config.id;
    if (finalName !== config.name) {
      onUpdateModelConfig({ ...config, name: finalName });
    }
    setIsEditingName(false);
  };
  return (
    <div className="flex min-w-0 flex-1 flex-col gap-0.5">
      {isEditingName ? (
        <div className="flex min-w-0 items-center gap-1.5" onClick={(e) => e.stopPropagation()}>
          <input
            autoFocus
            type="text"
            value={nameDraft}
            onChange={(e) => setNameDraft(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                commitNameEdit();
              } else if (e.key === 'Escape') {
                setNameDraft(config.name);
                setIsEditingName(false);
              }
            }}
            onBlur={commitNameEdit}
            placeholder={config.id}
            className="h-7 min-w-0 flex-1 rounded-md border px-2 text-[13px] font-semibold outline-none transition-colors"
            style={{
              backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
              borderColor: 'var(--md-sys-color-primary, #0284C7)',
              color: 'var(--md-sys-color-on-surface, #0F172A)',
            }}
          />
          <button
            type="button"
            onMouseDown={(e) => e.preventDefault()}
            onClick={commitNameEdit}
            className="flex h-7 w-7 shrink-0 cursor-pointer items-center justify-center rounded-md border transition-colors hover:brightness-105"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 12%, transparent)',
              borderColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 35%, transparent)',
              color: 'var(--studio-text-accent, #075985)',
            }}
            title={s.commonSave || '保存'}
          >
            <Check size={13} />
          </button>
        </div>
      ) : (
        <div className="group/name flex min-w-0 items-center gap-1.5">
          <span
            className="min-w-0 truncate text-[14px] font-semibold"
            style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
            title={config.name}
          >
            {config.name}
          </span>
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              setNameDraft(config.name);
              setIsEditingName(true);
            }}
            className="flex h-5 w-5 shrink-0 cursor-pointer items-center justify-center rounded text-[var(--studio-icon-muted)] opacity-0 transition-opacity group-hover/name:opacity-100 hover:text-[var(--studio-text-accent,#075985)]"
            title={s.providerModelNameEditTooltip || '修改模型显示名称'}
          >
            <Pencil size={12} />
          </button>
          {config.isUnavailable && (
            <span
              className="shrink-0 rounded px-1.5 py-px text-[10px] font-medium"
              style={{
                backgroundColor: 'var(--studio-badge-warning-bg, #FBF0D9)',
                color: 'var(--studio-badge-warning-fg, #78350F)',
              }}
            >
              {s.providerUnprobedCatalog}
            </span>
          )}
        </div>
      )}
      <span
        className="truncate font-mono text-[12px]"
        style={{ color: 'var(--studio-text-muted, #4B5B70)' }}
        title={config.id}
      >
        {config.id}
      </span>
    </div>
  );
}

function CatalogModelTestActions(props: CatalogModelRowCardProps) {
  const { config, isChecked, isSingleMode, onRemoveModel, onTestModel } = props;

  const { s } = useTranslation();
  return (
    <div className="flex shrink-0 items-center gap-1.5">
      {!isSingleMode && (
        <button
          type="button"
          onClick={onRemoveModel}
          className="flex h-[26px] w-[26px] shrink-0 cursor-pointer items-center justify-center rounded-md text-[var(--studio-icon-muted)] transition-colors hover:bg-[var(--studio-badge-error-bg)] hover:text-[var(--studio-text-error)]"
          title={s.commonDelete}
        >
          <Trash2 size={13} />
        </button>
      )}
      {config.isTesting ? (
        <span
          className="inline-flex h-[26px] items-center gap-1.5 rounded-md px-2 text-[10px]"
          style={{
            backgroundColor: 'var(--md-sys-color-surface-variant, #E2E8F0)',
            color: 'var(--md-sys-color-on-surface-variant, #475569)',
          }}
        >
          <span className="h-3 w-3 animate-spin rounded-full border-2 border-current border-t-transparent" />
          {s.providerTesting}
        </span>
      ) : config.testStatusText ? (
        <button
          type="button"
          disabled={!isChecked || config.isUnavailable}
          onClick={() => {
            if (config.isTestSuccess) onTestModel();
          }}
          className="inline-flex h-[26px] items-center gap-1 rounded-md px-2 text-[10px] font-semibold transition-all enabled:cursor-pointer enabled:hover:brightness-[1.04] disabled:cursor-default"
          style={{
            backgroundColor: config.isTestSuccess
              ? 'var(--studio-badge-success-bg, #E6F2EC)'
              : 'var(--studio-badge-error-bg, #FDECEC)',
            color: config.isTestSuccess
              ? 'var(--studio-badge-success-fg, #064E3B)'
              : 'var(--studio-badge-error-fg, #7F1D1D)',
          }}
        >
          <span
            className="h-1.5 w-1.5 rounded-full"
            style={{
              backgroundColor: config.isTestSuccess
                ? 'var(--studio-badge-success-dot, #065F46)'
                : 'var(--studio-badge-error-dot, #B91C1C)',
            }}
          />
          {config.testStatusText}
        </button>
      ) : (
        <button
          type="button"
          disabled={!isChecked || config.isUnavailable}
          onClick={onTestModel}
          className="h-[26px] rounded-md border px-2.5 text-[12px] transition-colors enabled:cursor-pointer enabled:hover:bg-black/5 disabled:cursor-not-allowed disabled:opacity-40 dark:enabled:hover:bg-white/10"
          style={{
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 80%, transparent)',
            color: 'var(--studio-text-accent, #075985)',
          }}
        >
          {s.providerTestBtn}
        </button>
      )}
    </div>
  );
}

function CatalogCapabilityControls(props: CatalogModelRowCardProps) {
  const { config, protocol, onConfigureReasoning, onUpdateModelConfig } = props;

  const { s } = useTranslation();
  const reasoningLabel = (() => {
    if (!config.isReasoning) return s.modelsReasoningConfig;
    const ordered = (['LOW', 'MEDIUM', 'HIGH', 'X_HIGH', 'MAX', 'ADAPTIVE'] as const).filter((level) =>
      config.reasoningDraft.levels.includes(level),
    );
    const levelsStr =
      ordered.length > 0
        ? ordered
            .map((level) =>
              level === 'X_HIGH' ? 'X-High' : level.charAt(0) + level.slice(1).toLowerCase(),
            )
            .join(' · ')
        : config.reasoningDraft.customValue ?? null;
    return levelsStr ? `${s.modelsReasoning} · ${levelsStr}` : s.modelsReasoning;
  })();
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      <button
        type="button"
        disabled={config.visionLocked}
        onClick={() => onUpdateModelConfig({ ...config, isVision: !config.isVision })}
        className="h-6 cursor-pointer rounded-md border px-2 text-[10px] transition-all hover:brightness-[1.04]"
        style={{
          backgroundColor: config.isVision
            ? 'var(--studio-feature-vision-bg, #F0F6FA)'
            : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 40%, transparent)',
          borderColor: config.isVision
            ? 'var(--studio-feature-border, #CBD5E1)'
            : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
          color: config.isVision
            ? 'var(--studio-feature-vision-fg, #075985)'
            : 'var(--studio-text-muted, #4B5B70)',
          fontWeight: config.isVision ? 600 : 400,
        }}
      >
        {s.modelsVision}
      </button>

      <button
        type="button"
        onClick={() => onUpdateModelConfig({ ...config, isTools: !config.isTools })}
        className="h-6 cursor-pointer rounded-md border px-2 text-[10px] transition-all hover:brightness-[1.04]"
        style={{
          backgroundColor: config.isTools
            ? 'var(--studio-feature-tools-bg, #F0F7F6)'
            : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 40%, transparent)',
          borderColor: config.isTools
            ? 'var(--studio-feature-border, #CBD5E1)'
            : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
          color: config.isTools
            ? 'var(--studio-feature-tools-fg, #115E59)'
            : 'var(--studio-text-muted, #4B5B70)',
          fontWeight: config.isTools ? 600 : 400,
        }}
      >
        {s.modelsTools}
      </button>

      <button
        type="button"
        onClick={onConfigureReasoning}
        className="h-6 cursor-pointer rounded-md border px-2 text-[10px] transition-all hover:brightness-[1.04]"
        style={{
          backgroundColor: config.isReasoning
            ? 'var(--studio-feature-reasoning-bg, #F7F3FA)'
            : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 40%, transparent)',
          borderColor: config.isReasoning
            ? 'var(--studio-feature-border, #CBD5E1)'
            : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
          color: config.isReasoning
            ? 'var(--studio-feature-reasoning-fg, #6B21A8)'
            : 'var(--studio-text-muted, #4B5B70)',
          fontWeight: config.isReasoning ? 600 : 400,
        }}
        title={protocol}
      >
        {reasoningLabel}
      </button>
      {canOfferFast(protocol, config) && (
        <button
          type="button"
          aria-pressed={!!config.showFast}
          title={s.modelsFastHint}
          onClick={() => onUpdateModelConfig({ ...config, showFast: !config.showFast })}
          className="inline-flex h-6 cursor-pointer items-center gap-1 rounded-md border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-variant)]/40 px-2 text-[10px] text-[var(--studio-text-muted)] transition-colors hover:brightness-[1.04] aria-pressed:border-[var(--md-sys-color-primary)]/40 aria-pressed:bg-[var(--md-sys-color-primary-container)] aria-pressed:font-semibold aria-pressed:text-[var(--md-sys-color-on-primary-container)]"
        >
          <Zap size={12} aria-hidden />
          {s.modelsShowFast}
        </button>
      )}
    </div>
  );
}

export const CatalogModelRowCard: React.FC<CatalogModelRowCardProps> = (props) => {
  const { config, isChecked, isSingleMode, onToggleCheck } = props;

  const tokens = useCatalogTokenInputs(props);
  const isPrivacyMode = usePrivacyStore((state) => state.isPrivacyMode);
  return (
    <div
      className="flex w-full flex-col gap-2.5 rounded-xl border px-3.5 py-3 transition-colors duration-150"
      style={{
        backgroundColor: isChecked
          ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 4%, transparent)'
          : 'var(--md-sys-color-surface, #FFFFFF)',
        borderColor: isChecked
          ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 45%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
      }}
    >
      {/* 顶行 */}
      <div className="flex w-full items-center justify-between gap-2.5">
        <div className="flex min-w-0 flex-1 items-center gap-2.5">
          {!isSingleMode && (
            <button
              type="button"
              onClick={onToggleCheck}
              className="flex h-[22px] w-[22px] shrink-0 cursor-pointer items-center justify-center rounded-lg border-2 transition-all"
              style={{
                backgroundColor: isChecked ? 'var(--md-sys-color-primary, #0284C7)' : 'var(--md-sys-color-surface, #FFFFFF)',
                borderColor: isChecked
                  ? 'var(--md-sys-color-primary, #0284C7)'
                  : 'color-mix(in srgb, var(--md-sys-color-outline, #94A3B8) 75%, transparent)',
                borderWidth: isChecked ? 1 : 2,
              }}
              aria-label={config.name}
            >
              {isChecked && <span className="text-[12px] font-bold leading-none" style={{ color: 'var(--md-sys-color-on-primary, #FFFFFF)' }}>✓</span>}
            </button>
          )}

          {config.vendor && config.vendor.trim() !== '' && (
            <span
              className="h-[26px] shrink-0 truncate rounded-lg border px-2 text-[10px] leading-[24px] font-medium"
              style={{
                backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 60%, transparent)',
                borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
                color: 'var(--md-sys-color-on-surface-variant, #475569)',
                maxWidth: 120,
              }}
            >
              {config.vendor}
            </span>
          )}

          <CatalogModelName {...props} />
        </div>

        {/* 测试状态 / 测试按钮 / 删除 */}
        <CatalogModelTestActions {...props} />
      </div>

      {config.testErrorMessage && (
        <p role="status" className="line-clamp-3 break-words text-xs text-[var(--studio-text-error)]">
          {maskTextEmails(config.testErrorMessage, isPrivacyMode)}
        </p>
      )}

      {/* 底行：Token 上限 + 能力开关 */}
      <div className="flex w-full flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-1.5">
          {/* 上下文上限 */}
          {renderInputLimit(props, tokens)}

          {/* 输出上限 */}
          {renderOutputLimit(props, tokens)}
        </div>

        {/* 能力开关 */}
        <CatalogCapabilityControls {...props} />
      </div>

      {config.showFast && canOfferFast(props.protocol, config) && (
        <p className="text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">{tokens.s.modelsFastHint}</p>
      )}
      {renderTokenDialog(props, tokens)}
    </div>
  );
};
