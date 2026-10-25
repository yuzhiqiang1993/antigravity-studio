import React, { useState } from 'react';
import {
  Sparkles,
  Wrench,
  Brain,
  Braces,
  Eye,
  EyeOff,
  MoreVertical,
  Info,
  Pencil,
  Trash2,
  Gauge,
  CheckCircle2,
  RefreshCw,
  AlertCircle,
} from 'lucide-react';
import { ActionSquareIcon } from './ActionSquareIcon';
import { ModelBrandChip, MODEL_BRANDS } from './ModelBrand';
import { StudioTooltip } from '../../../components/StudioTooltip';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuDivider,
} from '../../../components/StudioMenu';
import { useTranslation } from '../../../i18n';
import { fillTemplate } from '../providerUtils';
import type { ModelTestStatus, UniversalModelCardUiState } from '../types';

export interface UniversalModelCardProps {
  state: UniversalModelCardUiState;
  /** 测试状态（由卡片状态携带，单独传入便于外部订阅） */
  testStatus?: ModelTestStatus | null;
  className?: string;
}

/** 能力胶囊（1:1 对齐 CMP `CapabilityPill`）。 */
interface CapabilityPillProps {
  icon: React.ReactNode;
  label: string;
  fgVar: string;
  bgVar: string;
  onClick?: (() => void) | null;
}

const CapabilityPill: React.FC<CapabilityPillProps> = ({ icon, label, fgVar, bgVar, onClick }) => {
  const interactive = typeof onClick === 'function';
  return (
    <button
      type="button"
      disabled={!interactive}
      onClick={interactive ? onClick! : undefined}
      className={`inline-flex shrink-0 items-center gap-1.5 rounded-lg border px-2 py-1 text-xs font-medium transition-all duration-150 ${
        interactive ? 'cursor-pointer hover:brightness-[1.04] active:scale-[0.98]' : 'cursor-default'
      }`}
      style={{
        backgroundColor: bgVar,
        borderColor: 'var(--studio-feature-border, #CBD5E1)',
        color: fgVar,
      }}
    >
      <span className="flex shrink-0 items-center justify-center">{icon}</span>
      <span className="whitespace-nowrap">{label}</span>
    </button>
  );
};

/** 通用模型卡片：模型与操作 → 能力和规格 → 推理档位 → 上下文配置。 */
export const UniversalModelCard: React.FC<UniversalModelCardProps> = ({ state, testStatus, className }) => {
  const { s } = useTranslation();
  const [menuOpen, setMenuOpen] = useState(false);
  const [isHovered, setIsHovered] = useState(false);

  const effectiveTestStatus = testStatus ?? state.testStatus ?? null;
  const isTesting = effectiveTestStatus?.status === 'PENDING';
  const brand = MODEL_BRANDS[state.brand] ?? MODEL_BRANDS.CUSTOM;
  const hasMoreActions = Boolean(state.onOpenInfoDetail || state.onEdit || state.onDelete || state.onTest);

  const testMeta = (() => {
    switch (effectiveTestStatus?.status) {
      case 'SUCCESS': {
        const latency = `${effectiveTestStatus.latencyMs ?? 0}ms`;
        return {
          icon: <CheckCircle2 size={13} />,
          label: latency,
          color: 'var(--studio-status-success, #047857)',
          bg: 'color-mix(in srgb, var(--studio-status-success, #047857) 10%, transparent)',
          border: 'color-mix(in srgb, var(--studio-status-success, #047857) 30%, transparent)',
          tooltip: fillTemplate(s.modelsTestSuccess, { latency }),
        };
      }
      case 'PENDING':
        return {
          icon: <RefreshCw size={13} className="animate-spin" />,
          label: s.modelsTesting,
          color: 'var(--studio-status-warning, #92400E)',
          bg: 'color-mix(in srgb, var(--studio-status-warning, #92400E) 10%, transparent)',
          border: 'color-mix(in srgb, var(--studio-status-warning, #92400E) 30%, transparent)',
          tooltip: s.modelsTesting,
        };
      case 'ERROR':
        return {
          icon: <AlertCircle size={13} />,
          label: s.modelsTestFailed,
          color: 'var(--md-sys-color-error, #B91C1C)',
          bg: 'color-mix(in srgb, var(--md-sys-color-error, #B91C1C) 10%, transparent)',
          border: 'color-mix(in srgb, var(--md-sys-color-error, #B91C1C) 30%, transparent)',
          tooltip: effectiveTestStatus.error ?? s.modelsTestFailed,
        };
      default:
        return null;
    }
  })();

  const contextLabel = state.outputLimitText
    ? `${state.contextLimitText} · ${state.outputLimitText}`
    : state.contextLimitText;

  // 1:1 对齐 CMP：hover 时高亮为对应品牌的 accent 颜色 (50%)
  const borderColor = (() => {
    if (!state.isEnabled) {
      return 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)';
    }
    if (isHovered) {
      return `color-mix(in srgb, ${brand.colorVar} 50%, transparent)`;
    }
    return 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 80%, transparent)';
  })();

  return (
    <div
      onMouseEnter={() => setIsHovered(true)}
      onMouseLeave={() => setIsHovered(false)}
      className={`relative flex min-w-0 w-full flex-col gap-3.5 rounded-2xl border p-4 transition-all duration-200 ${
        state.isEnabled
          ? isHovered
            ? '-translate-y-0.5 shadow-[0_4px_16px_rgba(15,23,42,0.06)]'
            : 'shadow-none'
          : 'opacity-55'
      } ${className ?? ''}`}
      style={{
        backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
        borderColor,
        color: 'var(--studio-text-primary, #0F172A)',
      }}
    >
      {/* 1. Header：品牌图标 + 标题/副标题 + 右侧动作栏 */}
      <div className="flex items-start justify-between gap-3">
        <div className="flex min-w-0 flex-1 items-center gap-2.5">
          <ModelBrandChip brand={state.brand} size={36} />

          <div className="flex min-w-0 flex-col gap-0.5">
            <span className="min-w-0 truncate text-[15px] font-semibold leading-snug" title={state.title}>
              {state.title}
            </span>
            {state.subtitle && state.subtitle !== state.title && (
              <span
                className="truncate font-mono text-xs leading-snug"
                style={{ color: 'var(--studio-text-tertiary, #475569)' }}
                title={state.subtitle}
              >
                {state.subtitle}
              </span>
            )}
          </div>
        </div>

        <div className="flex shrink-0 items-center gap-1.5">
          <ActionSquareIcon
            icon={state.isEnabled ? <Eye size={16} /> : <EyeOff size={16} />}
            contentDescription={state.isEnabled ? s.modelsEnabledDesc : s.modelsDisabledDesc}
            tint={
              state.isEnabled
                ? 'var(--md-sys-color-primary, #0284C7)'
                : 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 40%, transparent)'
            }
            containerColor={
              state.isEnabled
                ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 8%, transparent)'
                : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 35%, transparent)'
            }
            borderColor={
              state.isEnabled
                ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 30%, transparent)'
                : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 40%, transparent)'
            }
            onClick={state.onToggleEnabled}
          />

          {hasMoreActions && (
            <div className="relative">
              <ActionSquareIcon
                icon={<MoreVertical size={16} />}
                contentDescription={s.modelsSpecsDesc}
                tint="var(--md-sys-color-on-surface-variant, #475569)"
                onClick={() => setMenuOpen((open) => !open)}
              />

              <StudioDropdownMenu
                open={menuOpen}
                onClose={() => setMenuOpen(false)}
                align="right"
                minWidth={176}
              >
                {state.onTest && (
                  <StudioDropdownMenuItem
                    leadingIcon={
                      isTesting ? (
                        <RefreshCw size={14} className="animate-spin text-[var(--studio-status-warning,#92400E)]" />
                      ) : (
                        <Gauge size={14} style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }} />
                      )
                    }
                    text={isTesting ? s.modelsTesting : s.modelsTestConnection}
                    disabled={isTesting}
                    onClick={() => {
                      setMenuOpen(false);
                      state.onTest!();
                    }}
                  />
                )}
                {state.onOpenInfoDetail && (
                  <StudioDropdownMenuItem
                    leadingIcon={<Info size={14} style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }} />}
                    text={s.modelsSpecsDesc}
                    onClick={() => {
                      setMenuOpen(false);
                      state.onOpenInfoDetail!();
                    }}
                  />
                )}
                {state.onEdit && (
                  <StudioDropdownMenuItem
                    leadingIcon={<Pencil size={14} style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }} />}
                    text={s.modelsEditModel}
                    onClick={() => {
                      setMenuOpen(false);
                      state.onEdit!();
                    }}
                  />
                )}
                {state.onDelete && (
                  <>
                    <StudioMenuDivider />
                    <StudioDropdownMenuItem
                      isDestructive
                      leadingIcon={<Trash2 size={14} />}
                      text={s.modelsDeleteModel}
                      onClick={() => {
                        setMenuOpen(false);
                        state.onDelete!();
                      }}
                    />
                  </>
                )}
              </StudioDropdownMenu>
            </div>
          )}
        </div>
      </div>

      {/* 2. 能力胶囊行 */}
      <div className="flex flex-wrap items-center gap-2">
        {testMeta && (
          <StudioTooltip text={testMeta.tooltip} position="above">
            <button
              type="button"
              disabled={isTesting || !state.onTest}
              onClick={state.onTest ?? undefined}
              className={`inline-flex shrink-0 items-center gap-1.5 rounded-lg border px-2 py-1 text-xs font-medium transition-all duration-150 ${
                state.onTest && !isTesting ? 'cursor-pointer hover:brightness-[1.04] active:scale-[0.98]' : 'cursor-default'
              }`}
              style={{
                backgroundColor: testMeta.bg,
                borderColor: testMeta.border,
                color: testMeta.color,
              }}
            >
              <span className="flex shrink-0 items-center justify-center">{testMeta.icon}</span>
              <span className="whitespace-nowrap font-mono">{testMeta.label}</span>
            </button>
          </StudioTooltip>
        )}
        {state.supportsVision && (
          <CapabilityPill
            icon={<Sparkles size={14} />}
            label={s.modelsVision}
            fgVar="var(--studio-feature-vision-fg, #0369A1)"
            bgVar="var(--studio-feature-vision-bg, #F0F6FA)"
            onClick={state.onOpenVisionDetail}
          />
        )}
        {state.supportsTools && (
          <CapabilityPill
            icon={<Wrench size={14} />}
            label={s.modelsTools}
            fgVar="var(--studio-feature-tools-fg, #0F766E)"
            bgVar="var(--studio-feature-tools-bg, #F0F7F6)"
            onClick={null}
          />
        )}
        {state.supportsReasoning && state.reasoningVariants.length === 0 && (
          <CapabilityPill
            icon={<Brain size={14} />}
            label={s.modelsReasoning}
            fgVar="var(--studio-feature-reasoning-fg, #6B21A8)"
            bgVar="var(--studio-feature-reasoning-bg, #F7F3FA)"
            onClick={state.onOpenReasoningDetail}
          />
        )}
        {contextLabel && (
          <CapabilityPill
            icon={<Braces size={14} />}
            label={contextLabel}
            fgVar="var(--studio-feature-info-fg, #475569)"
            bgVar="var(--studio-feature-info-bg, #F1F5F9)"
            onClick={state.onOpenInfoDetail}
          />
        )}
      </div>

      {state.reasoningVariants.length > 0 && (
        <button
          type="button"
          onClick={state.onOpenReasoningDetail ?? undefined}
          disabled={!state.onOpenReasoningDetail}
          className="flex w-fit max-w-full flex-wrap items-center gap-x-3 gap-y-1 rounded-md text-left text-[13px] text-[var(--md-sys-color-on-surface-variant)] transition-colors enabled:cursor-pointer enabled:hover:text-[var(--studio-text-accent)]"
        >
          <span className="inline-flex shrink-0 items-center gap-1.5">
            <Brain size={14} />
            {s.modelsReasoning}
          </span>
          <span className="font-medium">{state.reasoningVariants.join(' / ')}</span>
        </button>
      )}

      {/* 4. Footer：压缩策略入口 */}
      <div
        className="mt-auto flex flex-wrap items-center justify-between gap-2 border-t pt-3"
        style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)' }}
      >
        <span
          className="text-[12px] font-medium"
          style={{
            color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 85%, transparent)',
          }}
        >
          {s.modelSpecsContextWindow}
        </span>

        <StudioTooltip text={s.modelsCompressionPolicyLabel} position="above">
          <button
            type="button"
            onClick={state.onEditCompressionPolicy}
            aria-label={`${s.modelsCompressionPolicyLabel}: ${state.compressionLabel}`}
            className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border px-2.5 py-1 text-[12px] transition-all duration-150 hover:brightness-[1.05] active:scale-[0.98]"
            style={{
              backgroundColor: state.isCompressionCustom
                ? 'color-mix(in srgb, var(--md-sys-color-primary-container, #E0F2FE) 70%, transparent)'
                : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 60%, transparent)',
              borderColor: state.isCompressionCustom
                ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 35%, transparent)'
                : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
              color: state.isCompressionCustom
                ? 'var(--md-sys-color-primary, #0284C7)'
                : 'var(--md-sys-color-on-surface-variant, #475569)',
              fontWeight: state.isCompressionCustom ? 600 : 500,
            }}
          >
            <span>{state.compressionLabel}</span>
            <Pencil size={12} />
          </button>
        </StudioTooltip>
      </div>
    </div>
  );
};
