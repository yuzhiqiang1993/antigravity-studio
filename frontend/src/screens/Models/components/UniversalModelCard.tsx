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
  Activity,
  RotateCw,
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
import { formatDuration } from '../../../utils/format';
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

/** 计算可用上下文占模型物理总窗的刻度百分比（返回 null 表示不显示比例条填充）。 */
function computeAllocationRatio(state: UniversalModelCardUiState): number | null {
  const total = state.contextTokens;
  const effective = state.effectiveContextTokens;
  if (!total || total <= 0 || !effective || effective <= 0) return null;
  const pct = Math.round((effective / total) * 100);
  return Math.max(6, Math.min(100, pct));
}

/** 生成自适应主题的双色渐变进度条样式。 */
function getAllocationBarStyle(ratio: number, isCustom: boolean): React.CSSProperties {
  return {
    width: `${ratio}%`,
    background: isCustom
      ? 'linear-gradient(90deg, var(--md-sys-color-primary, #2563EB) 0%, color-mix(in srgb, var(--md-sys-color-primary, #0EA5E9) 46%, var(--md-sys-color-tertiary, #06B6D4)) 100%)'
      : 'linear-gradient(90deg, color-mix(in srgb, var(--md-sys-color-primary, #0EA5E9) 54%, var(--md-sys-color-secondary, #64748B)) 0%, color-mix(in srgb, var(--md-sys-color-tertiary, #14B8A6) 42%, var(--md-sys-color-primary, #38BDF8)) 100%)',
    boxShadow: isCustom
      ? '0 0 8px color-mix(in srgb, var(--md-sys-color-primary, #2563EB) 32%, transparent)'
      : undefined,
  };
}

/** 通用模型卡片：模型与操作 → 能力和规格 → 推理档位 → 上下文配置。 */
export const UniversalModelCard: React.FC<UniversalModelCardProps> = ({ state, testStatus, className }) => {
  const { s } = useTranslation();
  const [menuOpen, setMenuOpen] = useState(false);
  const [isHovered, setIsHovered] = useState(false);

  const effectiveTestStatus = testStatus ?? state.testStatus ?? null;
  const isTesting = effectiveTestStatus?.status === 'PENDING';
  const hasConnectivitySlot = Boolean(state.onTest || effectiveTestStatus);
  const brand = MODEL_BRANDS[state.brand] ?? MODEL_BRANDS.CUSTOM;
  const hasMoreActions = Boolean(state.onOpenInfoDetail || state.onEdit || state.onDelete || state.onTest);

  const renderConnectivityControl = () => {
    if (!hasConnectivitySlot) return null;

    switch (effectiveTestStatus?.status) {
      case 'PENDING':
        return (
          <StudioTooltip text={s.modelsTesting} position="above">
            <span
              className="inline-flex h-[26px] shrink-0 items-center gap-1.5 rounded-lg border px-2 text-xs font-medium select-none"
              style={{
                backgroundColor: 'var(--studio-badge-warning-bg, #FBF0D9)',
                borderColor: 'var(--studio-badge-warning-border)',
                color: 'var(--studio-badge-warning-fg, #78350F)',
              }}
            >
              <RefreshCw size={12} className="animate-spin shrink-0" />
              <span className="whitespace-nowrap">{s.modelsTesting}</span>
            </span>
          </StudioTooltip>
        );
      case 'SUCCESS': {
        const latencyMs = effectiveTestStatus.latencyMs ?? 0;
        const rawLatency = `${latencyMs}ms`;
        const formattedLatency = formatDuration(latencyMs);
        const tooltip = state.onTest
          ? fillTemplate(s.modelsTestClickToRetest, { latency: rawLatency })
          : fillTemplate(s.modelsTestSuccess, { latency: rawLatency });
        return (
          <StudioTooltip text={tooltip} position="above">
            <button
              type="button"
              disabled={!state.onTest}
              onClick={state.onTest ?? undefined}
              aria-label={tooltip}
              className={`group/test inline-flex h-[26px] shrink-0 items-center gap-1.5 rounded-lg border px-2 text-xs font-medium transition-all duration-150 ${
                state.onTest
                  ? 'cursor-pointer hover:bg-[var(--studio-badge-success-hover-bg)] active:scale-[0.98]'
                  : 'cursor-default'
              }`}
              style={{
                backgroundColor: 'var(--studio-badge-success-bg, #E6F2EC)',
                borderColor: 'var(--studio-badge-success-border)',
                color: 'var(--studio-badge-success-fg, #064E3B)',
              }}
            >
              {state.onTest ? (
                <>
                  <CheckCircle2 size={12.5} className="shrink-0 group-hover/test:hidden group-focus-visible/test:hidden" />
                  <RotateCw size={12.5} className="hidden shrink-0 group-hover/test:block group-focus-visible/test:block" />
                </>
              ) : (
                <CheckCircle2 size={12.5} className="shrink-0" />
              )}
              <span className="whitespace-nowrap font-mono tabular-nums">{formattedLatency}</span>
            </button>
          </StudioTooltip>
        );
      }
      case 'ERROR': {
        const statusCode = effectiveTestStatus.statusCode;
        const errorLabel =
          statusCode && statusCode > 0 ? `${statusCode} ${s.providerTestFailed}` : s.modelsTestFailed;
        const primaryAction = state.onOpenTestFailure ?? state.onTest ?? null;
        const primaryTooltip = state.onOpenTestFailure
          ? fillTemplate(s.modelsTestClickForDetails, {
              error: effectiveTestStatus.error ?? s.modelsTestFailed,
            })
          : effectiveTestStatus.error ?? s.modelsTestFailed;
        const showSplitRetry = Boolean(state.onOpenTestFailure && state.onTest);

        return (
          <div
            className="inline-flex h-[26px] shrink-0 items-center overflow-hidden rounded-lg border"
            style={{
              backgroundColor: 'var(--studio-badge-error-bg, #FDECEC)',
              borderColor: 'var(--studio-badge-error-border)',
              color: 'var(--studio-badge-error-fg, #7F1D1D)',
            }}
          >
            <StudioTooltip text={primaryTooltip} position="above">
              <button
                type="button"
                disabled={!primaryAction}
                onClick={primaryAction ?? undefined}
                aria-label={primaryTooltip}
                className={`inline-flex h-full items-center gap-1.5 px-2 text-xs font-medium transition-colors ${
                  primaryAction
                    ? 'cursor-pointer hover:bg-[var(--studio-badge-error-hover-bg)] active:brightness-95'
                    : 'cursor-default'
                }`}
              >
                <AlertCircle size={12.5} className="shrink-0" />
                <span className="whitespace-nowrap">{errorLabel}</span>
              </button>
            </StudioTooltip>

            {showSplitRetry && (
              <>
                <span
                  aria-hidden="true"
                  className="h-3.5 w-px shrink-0"
                  style={{ backgroundColor: 'var(--studio-badge-error-border)' }}
                />
                <StudioTooltip text={s.modelsRetrySingleTooltip} position="above">
                  <button
                    type="button"
                    onClick={state.onTest!}
                    aria-label={s.modelsRetrySingleTooltip}
                    className="inline-flex h-full w-6 cursor-pointer items-center justify-center transition-colors hover:bg-[var(--studio-badge-error-hover-bg)] active:brightness-95"
                  >
                    <RotateCw size={12} />
                  </button>
                </StudioTooltip>
              </>
            )}
          </div>
        );
      }
      default:
        return state.onTest ? (
          <StudioTooltip text={s.modelsTestConnection} position="above">
            <button
              type="button"
              onClick={state.onTest}
              aria-label={s.modelsTestConnection}
              className="inline-flex h-[26px] shrink-0 cursor-pointer items-center gap-1 rounded-lg border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant,#CBD5E1)_70%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant,#E2E8F0)_35%,transparent)] px-2 text-xs font-medium text-[var(--studio-text-secondary,#334155)] transition-all duration-150 hover:border-[var(--studio-badge-active-border)] hover:bg-[var(--studio-badge-active-bg)] hover:text-[var(--studio-badge-active-fg)] active:scale-[0.98]"
            >
              <Activity size={12.5} className="shrink-0" />
              <span className="whitespace-nowrap">{s.providerTestBtn}</span>
            </button>
          </StudioTooltip>
        ) : null;
    }
  };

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
                ? 'var(--studio-text-accent, #075985)'
                : 'var(--studio-icon-muted, #4B5B70)'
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
                contentDescription={s.accountsMoreActionsTooltip}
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

      {/* 4. Footer：可用上下文标签 + 配置按钮 + 美化渐变进度条（BYOK 保留连通性操作） */}
      {(() => {
        const ratio = computeAllocationRatio(state);
        const trackBg =
          'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 9%, color-mix(in srgb, var(--md-sys-color-on-surface, #0F172A) 9%, transparent))';
        const contextLabelNode = (
          <span
            className="truncate text-[11.5px] font-medium"
            style={{ color: 'var(--studio-text-tertiary, #475569)' }}
          >
            {s.modelsContextLimitLabel}
          </span>
        );
        const policyBadge = (
          <span
            className="inline-flex h-[24px] shrink-0 items-center gap-1 rounded-md border px-2 text-[11.5px] tabular-nums transition-all duration-150 group-hover/policy:brightness-[1.05]"
            style={{
              backgroundColor: state.isCompressionCustom
                ? 'var(--studio-badge-active-bg)'
                : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 60%, transparent)',
              borderColor: state.isCompressionCustom
                ? 'var(--studio-badge-active-border)'
                : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
              color: state.isCompressionCustom
                ? 'var(--studio-badge-active-fg)'
                : 'var(--md-sys-color-on-surface-variant, #475569)',
              fontWeight: state.isCompressionCustom ? 600 : 500,
            }}
          >
            <span>{state.compressionLabel}</span>
            <Pencil size={10.5} />
          </span>
        );
        const progressTrack = (
          <div className="h-[5.5px] w-full overflow-hidden rounded-full" style={{ backgroundColor: trackBg }}>
            {ratio !== null && (
              <div
                className="h-full rounded-full transition-all duration-300 ease-out"
                style={getAllocationBarStyle(ratio, state.isCompressionCustom)}
              />
            )}
          </div>
        );

        if (hasConnectivitySlot) {
          return (
            <div
              className="mt-auto flex flex-col gap-2 border-t pt-3"
              style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)' }}
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <StudioTooltip text={s.modelsCompressionPolicyLabel} position="above">
                  <button
                    type="button"
                    onClick={state.onEditCompressionPolicy}
                    aria-label={`${s.modelsCompressionPolicyLabel}: ${state.compressionLabel}`}
                    className="group/policy flex min-w-0 cursor-pointer items-center gap-1.5 rounded-md transition-opacity active:scale-[0.98]"
                  >
                    {contextLabelNode}
                    {policyBadge}
                  </button>
                </StudioTooltip>
                {renderConnectivityControl()}
              </div>

              <StudioTooltip text={s.modelsCompressionPolicyLabel} position="above">
                <button
                  type="button"
                  onClick={state.onEditCompressionPolicy}
                  aria-label={`${s.modelsCompressionPolicyLabel}: ${state.compressionLabel}`}
                  className="flex w-full cursor-pointer items-center py-0.5 transition-opacity hover:opacity-90"
                >
                  {progressTrack}
                </button>
              </StudioTooltip>
            </div>
          );
        }

        return (
          <StudioTooltip text={s.modelsCompressionPolicyLabel} position="above">
            <button
              type="button"
              onClick={state.onEditCompressionPolicy}
              aria-label={`${s.modelsCompressionPolicyLabel}: ${state.compressionLabel}`}
              className="group/policy mt-auto flex w-full cursor-pointer flex-col gap-1.5 border-t pt-3 text-left transition-opacity focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--md-sys-color-primary)]"
              style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)' }}
            >
              <div className="flex w-full items-center justify-between gap-2">
                {contextLabelNode}
                {policyBadge}
              </div>
              {progressTrack}
            </button>
          </StudioTooltip>
        );
      })()}
    </div>
  );
};
