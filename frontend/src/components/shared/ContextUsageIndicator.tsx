import React, { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Sparkles, X } from 'lucide-react';
import type { ContextBreakdown } from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { StudioTooltip } from '../ui/StudioTooltip';
import {
  contextUsageLevel,
  formatContextSummaryText,
  formatContextTokensUpper,
  resolveContextLimitMeta,
  resolveContextUsage,
  type ResolvedContextUsage,
} from '../../domain/model/contextBreakdown';
import type { ModelContextProfile } from '../../domain/model/contextWindow';

interface ContextUsageCardBodyProps {
  usage: ResolvedContextUsage;
  onClose?: () => void;
  embedded?: boolean;
}

/**
 * 上下文用量拆解卡片内容：
 * 聚焦用户直接关心的核心回答——「当前配额上限是多少、已用多少、还剩多少」，
 * 仅在物理模型硬件窗口大于当前压缩上限时保留对照参考，去除晦涩的检查点预备线噪音。
 */
export const ContextUsageCardBody: React.FC<ContextUsageCardBodyProps> = ({
  usage,
  onClose,
  embedded = false,
}) => {
  const { language, s, t } = useTranslation();
  const hasCategories = usage.categories.length > 0;
  const {
    hasLimit,
    usedStr,
    limitStr,
    remainingTokens,
    remainingStr,
    overStr,
    physicalStr,
    physicalRatioPct,
  } = formatContextSummaryText(usage, language);
  const totalPctStr = hasLimit ? usage.totalPct.toFixed(1) : '';
  const { kindBadge, kindTooltip, badgeVariant } = resolveContextLimitMeta(usage, limitStr, language);

  const level = contextUsageLevel(usage.totalPct);
  const remainingToneClass =
    remainingTokens < 0 || level === 'critical'
      ? 'text-[var(--studio-text-error)] font-semibold'
      : level === 'warning'
        ? 'text-[var(--studio-text-warning)] font-semibold'
        : 'text-[var(--studio-text-success)] font-medium';

  return (
    <div
      className={
        embedded
          ? 'w-full text-left select-none'
          : 'w-[336px] max-w-[calc(100vw-24px)] rounded-2xl bg-[var(--md-sys-color-surface-container-high)] border border-[var(--md-sys-color-outline-variant)] shadow-[0_16px_40px_-6px_rgba(0,0,0,0.14),0_4px_12px_-4px_rgba(0,0,0,0.06)] dark:shadow-[0_16px_40px_-6px_rgba(0,0,0,0.6)] p-4.5 text-left select-none'
      }
      onClick={(e) => e.stopPropagation()}
    >
      {/* 头部：标题 + 通俗口径来源标签 + 关闭按钮 */}
      <ContextCardHeading hasLimit={hasLimit} kindTooltip={kindTooltip} badgeVariant={badgeVariant} kindBadge={kindBadge} onClose={onClose} />

      {/* 主指标：占用百分比 + 已用 / 当前上限 */}
      <div className="mt-3 flex items-baseline gap-2 flex-wrap">
        {hasLimit ? (
          <>
            <span className="text-[28px] font-bold tracking-tight text-[var(--studio-text-primary)] leading-none font-mono tabular-nums">
              {totalPctStr}%
            </span>
            <span className="text-[12.5px] text-[var(--studio-text-secondary)] font-normal font-mono tabular-nums whitespace-nowrap">
              {t('modelsContextUsed', { used: usedStr, limit: limitStr })}
            </span>
          </>
        ) : (
          <>
            <span className="text-[28px] font-bold tracking-tight text-[var(--studio-text-primary)] leading-none font-mono tabular-nums">
              {usedStr}
            </span>
            <span className="text-[12px] text-[var(--studio-text-secondary)] font-normal">
              {s.modelsContextLimitUnknown}
            </span>
          </>
        )}
      </div>

      {/* 核心可用空间摘要行：还剩多少 + 底层物理窗口参照 */}
      {hasLimit && (
        <div className="mt-2 flex items-center justify-between gap-3 text-[11.5px] font-mono tabular-nums">
          <span className={`whitespace-nowrap ${remainingToneClass}`}>
            {remainingTokens >= 0
              ? t('modelsContextRemaining', { amount: remainingStr })
              : t('modelsContextOver', { amount: overStr })}
          </span>
          {physicalStr && (
            <span
              className="text-[var(--studio-text-muted)] whitespace-nowrap"
              title={t('modelsContextModelMaxHint', { limit: physicalStr, percent: physicalRatioPct ?? '' })}
            >
              {t('modelsContextModelMax', { limit: physicalStr })}
              {physicalRatioPct ? ` (${physicalRatioPct}%)` : ''}
            </span>
          )}
        </div>
      )}

      <ContextCategoryBreakdown hasCategories={hasCategories} usage={usage} hasLimit={hasLimit} />
    </div>
  );
};

interface ContextUsageIndicatorProps {
  contextTokens: number | null | undefined;
  contextLimit?: number | ModelContextProfile | null;
  breakdown?: ContextBreakdown | null;
  /** 尺寸：xs (14px 表格行内), sm (18px 紧凑卡片), md (22px 默认) */
  size?: 'xs' | 'sm' | 'md';
  /** 是否隐藏左侧圆环，仅保留右侧自定义进度条/文本等 children 内容 */
  hideRing?: boolean;
  /** 可选附带标签（如 "Ctx 169.4k"），点击整块区域皆可展开面板 */
  children?: React.ReactNode | ((usage: ResolvedContextUsage) => React.ReactNode);
  /** 悬停提示延迟（ms），默认 120；密集列表可适当调高防止扫读打断 */
  tooltipDelay?: number;
  className?: string;
}

/**
 * 环形上下文用量指示器（悬停显示用量/上限/剩余，点击弹出完整分类拆解面板）
 */
export const ContextUsageIndicator: React.FC<ContextUsageIndicatorProps> = ({
  contextTokens,
  contextLimit,
  breakdown,
  size = 'sm',
  hideRing = false,
  children,
  tooltipDelay = 120,
  className = '',
}) => {
  const { language } = useTranslation();
  const validTokens = contextTokens != null && contextTokens > 0 ? contextTokens : 0;

  const usage = useMemo(
    () => (validTokens > 0 ? resolveContextUsage(validTokens, contextLimit, breakdown) : null),
    [validTokens, contextLimit, breakdown],
  );

  const { open, setOpen, coords, triggerRef, popoverRef } = useContextPopover();

  if (!usage) return null;

  const { hasLimit, tooltipText } = formatContextSummaryText(usage, language);

  return (
    <>
      <StudioTooltip text={tooltipText} enabled={!open} position="above" delay={tooltipDelay}>
        <button
          ref={triggerRef}
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            setOpen((prev) => !prev);
          }}
          aria-expanded={open}
          aria-label={tooltipText}
          className={`inline-flex items-center gap-1 rounded-full transition-colors cursor-pointer focus:outline-none ${
            children
              ? 'px-1.5 py-0.5 hover:bg-[var(--md-sys-color-surface-variant)]/70'
              : 'p-1 hover:bg-[var(--md-sys-color-surface-variant)]/70'
          } ${open ? 'bg-[var(--md-sys-color-surface-variant)]' : ''} ${className}`}
        >
          {!hideRing && <ContextRing size={size} hasLimit={hasLimit} percent={usage.totalPct} />}
          {typeof children === 'function' ? children(usage) : children}
        </button>
      </StudioTooltip>

      {open &&
        typeof document !== 'undefined' &&
        createPortal(
          <div
            ref={popoverRef}
            style={{
              position: 'fixed',
              top: coords?.top ?? -9999,
              left: coords?.left ?? -9999,
              zIndex: 9999,
              visibility: coords ? 'visible' : 'hidden',
            }}
          >
            <ContextUsageCardBody usage={usage} onClose={() => setOpen(false)} />
          </div>,
          document.body,
        )}
    </>
  );
};

function ContextRing({ size, hasLimit, percent }: {
  size: ContextUsageIndicatorProps['size'];
  hasLimit: boolean;
  percent: number;
}) {
  const level = contextUsageLevel(percent);
  const ratio = hasLimit ? Math.min(1, Math.max(0, percent / 100)) : 0;
  const svgDim = size === 'xs' ? 14 : size === 'sm' ? 16 : 20;
  const strokeWidth = size === 'xs' ? 2.8 : 2.6;
  const radius = 9;
  const circumference = 2 * Math.PI * radius;
  const dashOffset = hasLimit ? circumference * (1 - ratio) : circumference;

  // 颜色依据水位渐进：常态跟随主题次要墨色、高水位克制深琥珀、极限危险深绛红
  const ringStroke = !hasLimit
    ? 'currentColor'
    : level === 'critical'
      ? 'var(--studio-status-error)'
      : level === 'warning'
        ? 'var(--studio-status-warning)'
        : 'var(--studio-text-tertiary)';

  return (
    <svg
      width={svgDim}
      height={svgDim}
      viewBox="0 0 24 24"
      className="shrink-0 overflow-visible"
      aria-hidden="true"
    >
      <circle
        cx="12"
        cy="12"
        r={radius}
        fill="none"
        stroke="currentColor"
        strokeWidth={strokeWidth}
        className="text-[var(--md-sys-color-outline-variant)]"
      />
      <circle
        cx="12"
        cy="12"
        r={radius}
        fill="none"
        stroke={ringStroke}
        strokeWidth={strokeWidth}
        strokeDasharray={circumference}
        strokeDashoffset={dashOffset}
        strokeLinecap="round"
        transform="rotate(-90 12 12)"
        className="transition-[stroke-dashoffset,stroke] duration-300"
      />
    </svg>
  );
}

function ContextCategoryBreakdown({ hasCategories, usage, hasLimit }: {
  hasCategories: boolean;
  usage: ResolvedContextUsage;
  hasLimit: boolean;
}) {
  const { s, t, language } = useTranslation();
  return (
    <>
      {/* 彩色比例进度条 */}
      <div className="mt-3">
        {hasCategories ? (
          <div className="h-2.5 w-full rounded-full bg-[var(--md-sys-color-surface-variant)] overflow-hidden flex items-stretch gap-[1.5px] p-[1px] border border-[var(--md-sys-color-outline-variant)]/70">
            {usage.categories.map((cat) => {
              const widthPct =
                hasLimit && usage.totalPct <= 100
                  ? cat.pct
                  : usage.totalTokens > 0
                    ? (cat.tokens / usage.totalTokens) * 100
                    : 0;
              if (widthPct <= 0) return null;
              const clampedPct = Math.min(100, Math.max(0.5, widthPct));
              return (
                <div
                  key={cat.key}
                  className="h-full shrink-0 transition-[width] duration-300 first:rounded-l-full"
                  style={{
                    width: `${clampedPct}%`,
                    backgroundColor: cat.color,
                  }}
                  title={t('modelsLabelValue', {
                    label: s[cat.labelKey],
                    value: `${hasLimit ? `${cat.pct.toFixed(1)}% · ` : ''}${formatContextTokensUpper(cat.tokens)}`,
                  })}
                />
              );
            })}
          </div>
        ) : hasLimit ? (
          <div className="h-2.5 w-full rounded-full bg-[var(--md-sys-color-surface-variant)] overflow-hidden flex items-stretch p-[1px] border border-[var(--md-sys-color-outline-variant)]/70">
            <div
              className="h-full bg-[var(--md-sys-color-primary)] rounded-full transition-[width] duration-300"
              style={{ width: `${Math.min(100, Math.max(1, usage.totalPct))}%` }}
            />
          </div>
        ) : null}
      </div>

      {/* 5 大核心分类明细：分类圆点 + 名称 + 真实 Tokens + 占比双列平铺 */}
      {hasCategories ? (
        <div className="mt-3.5 pt-3 border-t border-[var(--md-sys-color-outline-variant)]/60 flex flex-col gap-1.5">
          <div className="flex items-center justify-between text-[10.5px] font-medium text-[var(--studio-text-muted)] uppercase tracking-wider mb-0.5">
            <span>{s.modelsContextCategory}</span>
            <div className="flex items-center gap-3 font-mono">
              <span>{s.modelsTokenUnit}</span>
              <span className="w-11 text-right">{s.usageWbLedgerColShare}</span>
            </div>
          </div>
          {usage.categories.map((cat) => (
            <div
              key={cat.key}
              className="flex items-center justify-between gap-3 text-[12.5px] leading-snug px-1.5 py-1 -mx-1.5 rounded-lg hover:bg-[var(--md-sys-color-surface-variant)]/60 transition-colors group"
              title={t('modelsTokenCount', { tokens: cat.tokens.toLocaleString(language) })}
            >
              <div className="flex items-center gap-2.5 min-w-0">
                <span
                  className="w-2.5 h-2.5 rounded-full shrink-0 shadow-[0_0_0_1px_rgba(0,0,0,0.06)]"
                  style={{ backgroundColor: cat.color }}
                />
                <span className="text-[var(--studio-text-secondary)] truncate font-normal">
                  {s[cat.labelKey]}
                </span>
              </div>
              <div className="flex items-center gap-3 shrink-0 font-mono tabular-nums">
                <span className="text-[11.5px] text-[var(--studio-text-muted)] font-normal">
                  {formatContextTokensUpper(cat.tokens)}
                </span>
                <span className="text-[12.5px] text-[var(--studio-text-primary)] font-semibold w-11 text-right">
                  {hasLimit ? `${cat.pct.toFixed(1)}%` : '—'}
                </span>
              </div>
            </div>
          ))}
        </div>
      ) : (
        <div className="mt-3 text-[12px] text-[var(--studio-text-muted)] leading-relaxed">
          {s.modelsContextNoBreakdown}
        </div>
      )}
    </>
  );
}


function ContextCardHeading({ hasLimit, kindTooltip, badgeVariant, kindBadge, onClose }: {
  hasLimit: boolean;
  kindTooltip: string;
  badgeVariant: ReturnType<typeof resolveContextLimitMeta>['badgeVariant'];
  kindBadge: string;
  onClose?: () => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex items-center justify-between gap-2">
      <div className="flex items-center gap-2 min-w-0">
        <div className="flex items-center justify-center w-5 h-5 rounded-md bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)] shrink-0">
          <Sparkles className="w-3.5 h-3.5" />
        </div>
        <span className="text-[13px] font-semibold text-[var(--studio-text-primary)] truncate">
          {s.modelsContextUsage}
        </span>
        {hasLimit && (
          <span
            title={kindTooltip}
            className={`text-[10.5px] font-medium px-1.5 py-0.5 rounded-md whitespace-nowrap border ${
              badgeVariant === 'sky'
                ? 'studio-badge-info'
                : badgeVariant === 'indigo'
                  ? 'studio-badge-active'
                  : 'studio-badge-neutral'
            }`}
          >
            {kindBadge}
          </span>
        )}
      </div>
      {onClose && (
        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            onClose();
          }}
          aria-label={s.commonClose}
          className="p-1 -mr-1 rounded-md text-[var(--studio-icon-muted)] hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)] transition-colors cursor-pointer shrink-0"
        >
          <X className="w-3.5 h-3.5" strokeWidth={2} />
        </button>
      )}
    </div>
  );
}


function useContextPopover() {
  const [open, setOpen] = useState(false);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const popoverRef = useRef<HTMLDivElement>(null);
  const [coords, setCoords] = useState<{ top: number; left: number } | null>(null);
  const updatePopoverPosition = useCallback(() => {
    const trigger = triggerRef.current;
    const popover = popoverRef.current;
    if (!trigger) return;

    const rect = trigger.getBoundingClientRect();
    const popWidth = popover?.offsetWidth || 336;
    const popHeight = popover?.offsetHeight || 320;
    const margin = 10;

    // 优先展示在图标上方，上方空间不足时退到下方
    const canFitAbove = rect.top - popHeight - margin >= 8;
    let top = canFitAbove ? rect.top - popHeight - margin : rect.bottom + margin;
    top = Math.max(8, Math.min(window.innerHeight - popHeight - 8, top));

    let left = rect.left + rect.width / 2 - popWidth / 2;
    left = Math.max(10, Math.min(window.innerWidth - popWidth - 10, left));

    setCoords({ top, left });
  }, []);

  useLayoutEffect(() => {
    if (!open) {
      setCoords(null);
      return;
    }
    updatePopoverPosition();
  }, [open, updatePopoverPosition]);

  useEffect(() => {
    if (!open) return;

    const handlePointerDown = (e: MouseEvent) => {
      const target = e.target as Node;
      if (
        triggerRef.current?.contains(target) ||
        popoverRef.current?.contains(target)
      ) {
        return;
      }
      setOpen(false);
    };

    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setOpen(false);
      }
    };

    const handleScrollOrResize = () => {
      updatePopoverPosition();
    };

    document.addEventListener('mousedown', handlePointerDown);
    window.addEventListener('keydown', handleKeyDown);
    window.addEventListener('scroll', handleScrollOrResize, true);
    window.addEventListener('resize', handleScrollOrResize);
    return () => {
      document.removeEventListener('mousedown', handlePointerDown);
      window.removeEventListener('keydown', handleKeyDown);
      window.removeEventListener('scroll', handleScrollOrResize, true);
      window.removeEventListener('resize', handleScrollOrResize);
    };
  }, [open, updatePopoverPosition]);
  return { open, setOpen, coords, triggerRef, popoverRef };
}
