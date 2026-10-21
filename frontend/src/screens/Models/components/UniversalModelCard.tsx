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

/** 推理档位标记（1:1 对齐 CMP `reasoningVariants` 绿色圆点列表）。 */
const ReasoningVariantChip: React.FC<{ label: string }> = ({ label }) => (
  <span
    className="inline-flex items-center gap-1.5 rounded-md border px-2 py-0.5 text-[11px] font-semibold"
    style={{
      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 50%, transparent)',
      borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
      color: 'var(--studio-text-primary, #0F172A)',
    }}
  >
    <span
      className="h-1.5 w-1.5 shrink-0 rounded-full"
      style={{ backgroundColor: 'var(--studio-status-success, #047857)' }}
    />
    {label}
  </span>
);

/**
 * 通用模型卡片（1:1 对齐 CMP `UniversalModelCard.kt`）。
 *
 * 结构：品牌胶囊 + 标题/副标题 + 右侧动作栏（测速 / 显隐 / 更多菜单）
 * → 能力胶囊行（多模态 / 工具调用 / 思考推理 / 上下文规格）
 * → 推理档位标记 → 分隔线 → 压缩策略入口。
 */
export const UniversalModelCard: React.FC<UniversalModelCardProps> = ({ state, testStatus, className }) => {
  const { s } = useTranslation();
  const [menuOpen, setMenuOpen] = useState(false);
  const [isHovered, setIsHovered] = useState(false);

  const effectiveTestStatus = testStatus ?? state.testStatus ?? null;
  const isTesting = effectiveTestStatus?.status === 'PENDING';
  const brand = MODEL_BRANDS[state.brand] ?? MODEL_BRANDS.CUSTOM;
  const hasMoreActions = Boolean(state.onOpenInfoDetail || state.onEdit || state.onDelete);

  const testMeta = (() => {
    switch (effectiveTestStatus?.status) {
      case 'SUCCESS': {
        const latency = `${effectiveTestStatus.latencyMs ?? 0}ms`;
        return {
          icon: <CheckCircle2 size={16} />,
          color: 'var(--studio-status-success, #047857)',
          tooltip: fillTemplate(s.modelsTestSuccess, { latency }),
        };
      }
      case 'PENDING':
        return {
          icon: <RefreshCw size={16} />,
          color: 'var(--studio-status-warning, #92400E)',
          tooltip: s.modelsTesting,
        };
      case 'ERROR':
        return {
          icon: <AlertCircle size={16} />,
          color: 'var(--md-sys-color-error, #B91C1C)',
          tooltip: effectiveTestStatus.error ?? s.modelsTestFailed,
        };
      default:
        return {
          icon: <Gauge size={16} />,
          color: 'var(--md-sys-color-primary, #0284C7)',
          tooltip: s.modelsTestConnection,
        };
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
      className={`relative flex w-full flex-col gap-3.5 rounded-2xl border px-[18px] py-4 transition-all duration-200 ${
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
            <div className="flex min-w-0 items-center gap-1.5">
              <span className="truncate text-[16px] font-semibold leading-tight">{state.title}</span>
              {!state.isEnabled && (
                <span
                  className="shrink-0 rounded px-1.5 py-px text-[10px]"
                  style={{
                    backgroundColor:
                      'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 80%, transparent)',
                    color: 'var(--studio-text-tertiary, #475569)',
                  }}
                >
                  {s.modelsDisabledDesc}
                </span>
              )}
            </div>
            <span
              className="truncate font-mono text-[11px] leading-snug"
              style={{ color: 'var(--studio-text-tertiary, #475569)' }}
            >
              {state.subtitle ?? brand.brandName}
            </span>
          </div>
        </div>

        <div className="flex shrink-0 items-center gap-1.5">
          {state.onTest && (
            <ActionSquareIcon
              icon={testMeta.icon}
              contentDescription={testMeta.tooltip}
              tint={testMeta.color}
              containerColor={`color-mix(in srgb, ${testMeta.color} 8%, transparent)`}
              borderColor={`color-mix(in srgb, ${testMeta.color} 28%, transparent)`}
              iconClassName={isTesting ? 'animate-spin' : undefined}
              onClick={isTesting ? null : state.onTest}
            />
          )}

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

              {menuOpen && (
                <>
                  <div className="fixed inset-0 z-[70]" onClick={() => setMenuOpen(false)} />
                  <div
                    className="absolute right-0 top-[calc(100%+6px)] z-[80] min-w-[176px] overflow-hidden rounded-lg border py-1 shadow-lg"
                    style={{
                      backgroundColor: 'var(--md-sys-color-surface-container-high, #FFFFFF)',
                      borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
                    }}
                  >
                    {state.onOpenInfoDetail && (
                      <button
                        type="button"
                        onClick={() => {
                          setMenuOpen(false);
                          state.onOpenInfoDetail!();
                        }}
                        className="flex w-full cursor-pointer items-center gap-2 px-3 py-1.5 text-left text-xs transition-colors hover:bg-black/5 dark:hover:bg-white/10"
                      >
                        <Info size={14} style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }} />
                        <span>{s.modelsSpecsDesc}</span>
                      </button>
                    )}
                    {state.onEdit && (
                      <button
                        type="button"
                        onClick={() => {
                          setMenuOpen(false);
                          state.onEdit!();
                        }}
                        className="flex w-full cursor-pointer items-center gap-2 px-3 py-1.5 text-left text-xs transition-colors hover:bg-black/5 dark:hover:bg-white/10"
                      >
                        <Pencil size={14} style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }} />
                        <span>{s.modelsEditModel}</span>
                      </button>
                    )}
                    {state.onDelete && (
                      <>
                        <div
                          className="my-1 h-px"
                          style={{ backgroundColor: 'var(--md-sys-color-outline-variant, #CBD5E1)' }}
                        />
                        <button
                          type="button"
                          onClick={() => {
                            setMenuOpen(false);
                            state.onDelete!();
                          }}
                          className="flex w-full cursor-pointer items-center gap-2 px-3 py-1.5 text-left text-xs transition-colors hover:bg-black/5 dark:hover:bg-white/10"
                          style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}
                        >
                          <Trash2 size={14} />
                          <span>{s.modelsDeleteModel}</span>
                        </button>
                      </>
                    )}
                  </div>
                </>
              )}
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
        {(state.supportsReasoning || state.reasoningVariants.length > 0) && (
          <CapabilityPill
            icon={<Brain size={14} />}
            label={s.modelsReasoningLevelLabel}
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

      {/* 3. 推理档位标记 */}
      {state.reasoningVariants.length > 0 && (
        <div className="flex flex-wrap items-center gap-2">
          <span
            className="text-[12px] font-medium"
            style={{
              color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 80%, transparent)',
            }}
          >
            {s.modelsReasoningLevelLabel}
          </span>
          <div className="flex flex-wrap items-center gap-1.5">
            {state.reasoningVariants.map((variant) => (
              <ReasoningVariantChip key={variant} label={variant} />
            ))}
          </div>
        </div>
      )}

      <div
        className="h-px w-full"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
        }}
      />

      {/* 4. Footer：压缩策略入口 */}
      <div className="flex items-center justify-between gap-3">
        <span
          className="text-[12px] font-medium"
          style={{
            color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 85%, transparent)',
          }}
        >
          {s.modelsCompressionPolicyLabel}
        </span>

        <StudioTooltip text={s.modelsEditPolicy} position="above">
          <button
            type="button"
            onClick={state.onEditCompressionPolicy}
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
