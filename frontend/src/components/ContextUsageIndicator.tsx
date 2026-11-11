import React, { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { X } from 'lucide-react';
import type { ContextBreakdown } from '../mygo';
import { useTranslation } from '../i18n';
import { StudioTooltip } from './StudioTooltip';
import {
  formatContextTokensUpper,
  resolveContextUsage,
  type ResolvedContextUsage,
} from '../utils/contextBreakdown';
import type { ModelContextProfile } from '../utils/modelContextWindow';

function formatContextMetaSummary(usage: ResolvedContextUsage, en: boolean): string | null {
  if (!(usage.contextLimit > 0)) return null;
  const parts: string[] = [];
  if (usage.limitKind === 'custom_compression') {
    parts.push(en ? 'Custom limit' : '自定义压缩上限');
  } else if (usage.limitKind === 'official_compression') {
    parts.push(en ? 'Checkpointer limit' : '检查点工作上限');
  }
  if (usage.compressionThreshold && usage.compressionThreshold > 0) {
    const tStr = formatContextTokensUpper(usage.compressionThreshold);
    parts.push(en ? `Trigger ${tStr}` : `压缩预备线 ${tStr}`);
  }
  if (usage.physicalLimit && usage.physicalLimit > 0 && usage.physicalLimit !== usage.contextLimit) {
    const pStr = formatContextTokensUpper(usage.physicalLimit);
    parts.push(en ? `Physical ${pStr}` : `物理窗口 ${pStr}`);
  }
  return parts.length > 0 ? parts.join(' · ') : null;
}

export interface ContextUsageCardBodyProps {
  usage: ResolvedContextUsage;
  onClose?: () => void;
  embedded?: boolean;
}

/**
 * 上下文用量拆解卡片内容（对齐 Antigravity 官方上下文用量面板：百分比、总比例、分段彩条与 5 大分类明细）
 */
export const ContextUsageCardBody: React.FC<ContextUsageCardBodyProps> = ({
  usage,
  onClose,
  embedded = false,
}) => {
  const { language } = useTranslation();
  const en = language === 'en-US';
  const hasLimit = usage.contextLimit > 0;
  const hasCategories = usage.categories.length > 0;
  const usedStr = formatContextTokensUpper(usage.totalTokens);
  const limitStr = hasLimit ? formatContextTokensUpper(usage.contextLimit) : '';
  const totalPctStr = hasLimit ? usage.totalPct.toFixed(1) : '';
  const metaSummary = formatContextMetaSummary(usage, en);

  return (
    <div
      className={
        embedded
          ? 'w-full'
          : 'w-[288px] rounded-2xl bg-white dark:bg-neutral-900 border border-neutral-200/90 dark:border-neutral-700/80 shadow-[0_14px_38px_-6px_rgba(0,0,0,0.16),0_4px_12px_-4px_rgba(0,0,0,0.08)] dark:shadow-[0_14px_38px_-6px_rgba(0,0,0,0.55)] p-4.5 text-left select-none'
      }
      onClick={(e) => e.stopPropagation()}
    >
      {/* 标题栏 */}
      <div className="flex items-center justify-between gap-2">
        <span className="text-[13px] font-medium text-neutral-700 dark:text-neutral-200">
          {en ? 'Context Usage' : '上下文用量'}
        </span>
        {onClose && (
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              onClose();
            }}
            aria-label={en ? 'Close' : '关闭'}
            className="p-1 -mr-1 rounded-md text-neutral-400 hover:text-neutral-700 hover:bg-neutral-100 dark:hover:text-neutral-200 dark:hover:bg-neutral-800 transition-colors cursor-pointer"
          >
            <X className="w-3.5 h-3.5" strokeWidth={2} />
          </button>
        )}
      </div>

      {/* 主百分比与 Token 总数 */}
      <div className="mt-2.5 flex items-baseline gap-2 flex-wrap">
        {hasLimit ? (
          <>
            <span className="text-[26px] font-bold tracking-tight text-neutral-900 dark:text-neutral-100 leading-none font-mono tabular-nums">
              {totalPctStr}%
            </span>
            <span className="text-[12px] text-neutral-500 dark:text-neutral-400 font-normal font-mono tabular-nums">
              {en ? `used ${usedStr}/ ${limitStr}` : `已使用 ${usedStr}/ ${limitStr}`}
            </span>
          </>
        ) : (
          <>
            <span className="text-[26px] font-bold tracking-tight text-neutral-900 dark:text-neutral-100 leading-none font-mono tabular-nums">
              {usedStr}
            </span>
            <span className="text-[12px] text-neutral-500 dark:text-neutral-400 font-normal">
              {en ? 'tokens used (limit unconfigured)' : '已用（窗口上限未配置）'}
            </span>
          </>
        )}
      </div>

      {metaSummary && (
        <div className="mt-1.5 text-[11px] leading-snug text-neutral-500 dark:text-neutral-400 font-mono tabular-nums">
          {metaSummary}
        </div>
      )}

      {/* 彩色比例进度条 */}
      {hasCategories ? (
        <div className="mt-3 h-2 w-full rounded-full bg-neutral-200/75 dark:bg-neutral-800 overflow-hidden flex items-stretch gap-[1.5px]">
          {usage.categories.map((cat) => {
            const widthPct =
              hasLimit && usage.totalPct <= 100
                ? cat.pct
                : usage.totalTokens > 0
                  ? (cat.tokens / usage.totalTokens) * 100
                  : 0;
            if (widthPct <= 0) return null;
            const clampedPct = Math.min(100, Math.max(0.4, widthPct));
            return (
              <div
                key={cat.key}
                className="h-full shrink-0 transition-[width] duration-300 first:rounded-l-full"
                style={{
                  width: `${clampedPct}%`,
                  backgroundColor: cat.color,
                }}
                title={`${en ? cat.labelEn : cat.labelZh}: ${hasLimit ? `${cat.pct.toFixed(1)}% · ` : ''}${formatContextTokensUpper(cat.tokens)}`}
              />
            );
          })}
        </div>
      ) : hasLimit ? (
        <div className="mt-3 h-2 w-full rounded-full bg-neutral-200/75 dark:bg-neutral-800 overflow-hidden flex items-stretch">
          <div
            className="h-full bg-slate-400 dark:bg-slate-500 rounded-full transition-[width] duration-300"
            style={{ width: `${Math.min(100, Math.max(1, usage.totalPct))}%` }}
          />
        </div>
      ) : null}

      {/* 分类明细列表 */}
      {hasCategories ? (
        <div className="mt-4 flex flex-col gap-2.5">
          {usage.categories.map((cat) => (
            <div
              key={cat.key}
              className="flex items-center justify-between gap-3 text-[12.5px] leading-snug group"
              title={`${formatContextTokensUpper(cat.tokens)} tokens`}
            >
              <div className="flex items-center gap-2.5 min-w-0">
                <span
                  className="w-2.5 h-2.5 rounded-full shrink-0 shadow-[0_0_0_1px_rgba(0,0,0,0.04)]"
                  style={{ backgroundColor: cat.color }}
                />
                <span className="text-neutral-700 dark:text-neutral-200 truncate">
                  {en ? cat.labelEn : cat.labelZh}
                </span>
              </div>
              <div className="flex items-center gap-1.5 shrink-0 font-mono tabular-nums">
                <span className="text-[11px] text-neutral-400 dark:text-neutral-500 opacity-0 group-hover:opacity-100 transition-opacity">
                  {formatContextTokensUpper(cat.tokens)}
                </span>
                <span className="text-neutral-500 dark:text-neutral-400 font-medium">
                  {hasLimit ? `${cat.pct.toFixed(1)}%` : formatContextTokensUpper(cat.tokens)}
                </span>
              </div>
            </div>
          ))}
        </div>
      ) : (
        <div className="mt-3.5 text-[12px] text-neutral-400 dark:text-neutral-500 leading-relaxed">
          {en
            ? 'Detailed category breakdown unavailable (no request body weights captured).'
            : '当前记录未采集到请求体结构权重，暂无五大分类拆解。'}
        </div>
      )}
    </div>
  );
};

export interface ContextUsageIndicatorProps {
  contextTokens: number | null | undefined;
  contextLimit?: number | ModelContextProfile | null;
  breakdown?: ContextBreakdown | null;
  /** 尺寸：xs (14px 表格行内), sm (18px 紧凑卡片), md (22px 默认) */
  size?: 'xs' | 'sm' | 'md';
  /** 可选附带标签（如 "Ctx 169.4k"），点击整块区域皆可展开面板 */
  children?: React.ReactNode;
  className?: string;
}

/**
 * 环形上下文用量指示器（悬停显示简洁配额浮标，点击弹出完整分类拆解面板）
 */
export const ContextUsageIndicator: React.FC<ContextUsageIndicatorProps> = ({
  contextTokens,
  contextLimit,
  breakdown,
  size = 'sm',
  children,
  className = '',
}) => {
  const { language } = useTranslation();
  const en = language === 'en-US';
  const [open, setOpen] = useState(false);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const popoverRef = useRef<HTMLDivElement>(null);
  const [coords, setCoords] = useState<{ top: number; left: number } | null>(null);

  const validTokens = contextTokens != null && contextTokens > 0 ? contextTokens : 0;

  const usage = useMemo(
    () => (validTokens > 0 ? resolveContextUsage(validTokens, contextLimit, breakdown) : null),
    [validTokens, contextLimit, breakdown],
  );

  const updatePopoverPosition = useCallback(() => {
    const trigger = triggerRef.current;
    const popover = popoverRef.current;
    if (!trigger) return;

    const rect = trigger.getBoundingClientRect();
    const popWidth = popover?.offsetWidth || 288;
    const popHeight = popover?.offsetHeight || 276;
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

  if (!usage) return null;

  const hasLimit = usage.contextLimit > 0;
  const usedStr = formatContextTokensUpper(usage.totalTokens);
  const limitStr = hasLimit ? formatContextTokensUpper(usage.contextLimit) : '';
  const extraParts: string[] = [];
  if (usage.compressionThreshold && usage.compressionThreshold > 0) {
    const tStr = formatContextTokensUpper(usage.compressionThreshold);
    extraParts.push(en ? `Trigger ${tStr}` : `预备线 ${tStr}`);
  }
  if (usage.physicalLimit && usage.physicalLimit > 0 && usage.physicalLimit !== usage.contextLimit) {
    const pStr = formatContextTokensUpper(usage.physicalLimit);
    extraParts.push(en ? `Physical ${pStr}` : `物理 ${pStr}`);
  }
  const extraSuffix = extraParts.length > 0 ? ` · ${extraParts.join(' · ')}` : '';
  const tooltipText = hasLimit
    ? en
      ? `${usage.totalPct.toFixed(1)}% · ${usedStr} / ${limitStr} Context used${extraSuffix}`
      : `${usage.totalPct.toFixed(1)}% · ${usedStr} / ${limitStr} 上下文已使用${extraSuffix}`
    : en
      ? `${usedStr} · Context used (limit unknown)`
      : `${usedStr} · 上下文已使用（上限未知）`;

  const ratio = hasLimit ? Math.min(1, Math.max(0, usage.totalPct / 100)) : 0;
  const svgDim = size === 'xs' ? 14 : size === 'sm' ? 16 : 20;
  const strokeWidth = size === 'xs' ? 2.8 : 2.6;
  const radius = 9;
  const circumference = 2 * Math.PI * radius;
  const dashOffset = hasLimit ? circumference * (1 - ratio) : circumference;

  // 颜色依据水位渐进：常态柔和蓝灰（对齐截图）、高水位琥珀橙、极限危险红
  const ringStroke = !hasLimit
    ? 'currentColor'
    : usage.totalPct >= 90
      ? '#EF4444'
      : usage.totalPct >= 75
        ? '#F59E0B'
        : '#8B9BB4';

  return (
    <>
      <StudioTooltip text={tooltipText} enabled={!open} position="above" delay={120}>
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
              ? 'px-1.5 py-0.5 hover:bg-neutral-100/90 dark:hover:bg-neutral-800/80'
              : 'p-1 hover:bg-neutral-100 dark:hover:bg-neutral-800/80'
          } ${open ? 'bg-neutral-100 dark:bg-neutral-800/90' : ''} ${className}`}
        >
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
              className="text-neutral-200 dark:text-neutral-700"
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
          {children}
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
