import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { CalendarDays, Flame, RefreshCw } from 'lucide-react';
import type { DailyUsageBucket } from '../../../mygo';
import { useTranslation } from '../../../i18n';
import { CardPadding, TooltipTokens, TypographyTokens } from '../lib/usageTokens';
import { formatCount, formatTokens, formatUsdAmount } from '../lib/usageNumberFormatter';
import { buildHeatmapGrid, type HeatmapDayCell, type HeatmapLevel } from '../lib/heatmapGrid';
import { UsageHeatmapSkeleton } from './UsageDashboardSkeleton';

export interface UsageHeatmapCardProps {
  buckets: DailyUsageBucket[];
  isDark?: boolean;
  isLoading?: boolean;
  error?: string | null;
  isFiltered?: boolean;
  onRetry?: () => void;
  now?: Date;
}

const MONTH_ABBR_EN = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const WEEKDAY_COLUMN_WIDTH = 30;
const WEEKDAY_GAP = 8;
const VISIBLE_WEEKDAY_ROWS = new Set([0, 2, 4]); // 周一、周三、周五

interface HoveredCellState {
  day: HeatmapDayCell;
  anchorRect: {
    left: number;
    top: number;
    right: number;
    bottom: number;
    width: number;
    height: number;
  };
}

/**
 * 过去 52 周 GitHub 风格日历热力图卡片。
 *
 * - 53 列 × 7 行（周一~周日），左侧标注周一/三/五，顶部对齐月份缩写；
 * - Lv0~Lv4 五档语义渐变色，通过 CSS 变量跟随系统主题色与深浅色动态切换；
 * - 悬停格子弹出 Portal 悬浮明细（日期、Token、调用数、预估费用），自动避让视口边缘；
 * - 优雅支持加载骨架屏、空态及异常重试。
 */
export const UsageHeatmapCard: React.FC<UsageHeatmapCardProps> = ({
  buckets,
  isDark = false,
  isLoading = false,
  error = null,
  isFiltered = false,
  onRetry,
  now,
}) => {
  const { t, s, language } = useTranslation();
  const isEnglish = language === 'en-US';

  const gridWrapperRef = useRef<HTMLDivElement | null>(null);
  const [availableGridWidth, setAvailableGridWidth] = useState<number>(760);
  const [hovered, setHovered] = useState<HoveredCellState | null>(null);

  // 响应式感知可用宽度，确保 53 列在常规桌面窗口下平铺且保持正方形像素对齐
  useEffect(() => {
    const el = gridWrapperRef.current;
    if (!el) return;
    const updateWidth = () => {
      const next = el.clientWidth - WEEKDAY_COLUMN_WIDTH - WEEKDAY_GAP;
      if (next > 120) {
        setAvailableGridWidth((prev) => (Math.abs(prev - next) >= 1 ? next : prev));
      }
    };
    updateWidth();
    const ro = new ResizeObserver(updateWidth);
    ro.observe(el);
    return () => ro.disconnect();
  }, [isLoading, buckets.length]);

  const grid = useMemo(
    () => buildHeatmapGrid(buckets, now),
    [buckets, now],
  );

  const colCount = grid.columns.length;
  const cellGap = availableGridWidth >= 780 ? 4 : 3;
  const rawCellSize = Math.floor((availableGridWidth - cellGap * (colCount - 1)) / colCount);
  const cellSize = Math.max(9, Math.min(15, rawCellSize));
  const totalGridWidth = colCount * cellSize + (colCount - 1) * cellGap;

  const weekdayLabels = useMemo(() => {
    const raw = s.usageHeatmapWeekdaysShort || (isEnglish ? 'Mon,Tue,Wed,Thu,Fri,Sat,Sun' : '周一,周二,周三,周四,周五,周六,周日');
    const parts = raw.split(',').map((item) => item.trim());
    if (parts.length === 7) return parts;
    return isEnglish ? ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'] : ['周一', '周二', '周三', '周四', '周五', '周六', '周日'];
  }, [s.usageHeatmapWeekdaysShort, isEnglish]);

  const clearHover = useCallback(() => setHovered(null), []);

  // 滚动或窗口失焦时立即收起悬浮提示，防止残影悬空
  useEffect(() => {
    if (!hovered) return;
    window.addEventListener('scroll', clearHover, { capture: true, passive: true });
    window.addEventListener('blur', clearHover);
    return () => {
      window.removeEventListener('scroll', clearHover, { capture: true });
      window.removeEventListener('blur', clearHover);
    };
  }, [hovered, clearHover]);

  const handleCellEnter = useCallback((day: HeatmapDayCell, target: HTMLElement) => {
    const rect = target.getBoundingClientRect();
    setHovered({
      day,
      anchorRect: {
        left: rect.left,
        top: rect.top,
        right: rect.right,
        bottom: rect.bottom,
        width: rect.width,
        height: rect.height,
      },
    });
  }, []);

  // 5 档 CSS 变量映射，自动适配 MD3 四套主题（白曜/赤霞/绿岚/蓝海）及深浅模式
  const levelVarsStyle = useMemo(
    () =>
      ({
        '--heatmap-lv0': isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container-high, #1E293B) 72%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container-highest, #E2E8F0) 65%, transparent)',
        '--heatmap-lv1': isDark
          ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 30%, var(--md-sys-color-surface-container-low, #0D131F))'
          : 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 24%, var(--md-sys-color-surface, #FFFFFF))',
        '--heatmap-lv2': isDark
          ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 52%, var(--md-sys-color-surface-container-low, #0D131F))'
          : 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 48%, var(--md-sys-color-surface, #FFFFFF))',
        '--heatmap-lv3': isDark
          ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 76%, var(--md-sys-color-surface-container-low, #0D131F))'
          : 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 74%, var(--md-sys-color-surface, #FFFFFF))',
        '--heatmap-lv4': 'var(--md-sys-color-primary, #0284C7)',
      }) as React.CSSProperties,
    [isDark],
  );

  // 首刷且无任何缓存数据时展示骨架屏，避免布局跳动
  if (isLoading && buckets.length === 0) {
    return <UsageHeatmapSkeleton />;
  }

  const formatMonthLabel = (month: number) =>
    isEnglish ? (MONTH_ABBR_EN[month - 1] ?? String(month)) : `${month}月`;

  // Portal Tooltip 定位（视口边界自动避让与上下翻转）
  const tooltipCoords = hovered
    ? (() => {
        const tipW = 216;
        const tipH = hovered.day.totalTokens > 0 || hovered.day.callCount > 0 ? 106 : 62;
        const gap = 8;
        const edge = 10;
        const anchorCenterX = hovered.anchorRect.left + hovered.anchorRect.width / 2;
        const rawLeft = anchorCenterX - tipW / 2;
        const maxLeft = Math.max(edge, (typeof window !== 'undefined' ? window.innerWidth : 1200) - tipW - edge);
        const left = Math.max(edge, Math.min(rawLeft, maxLeft));
        const fitsAbove = hovered.anchorRect.top - tipH - gap >= edge;
        const rawTop = fitsAbove
          ? hovered.anchorRect.top - tipH - gap
          : hovered.anchorRect.bottom + gap;
        const maxTop = Math.max(edge, (typeof window !== 'undefined' ? window.innerHeight : 800) - tipH - edge);
        const top = Math.max(edge, Math.min(rawTop, maxTop));
        return { left, top, tipW, fitsAbove };
      })()
    : null;

  const lvBorder = (level: HeatmapLevel) =>
    level === 0
      ? isDark
        ? 'rgba(255, 255, 255, 0.05)'
        : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)'
      : isDark
      ? 'rgba(255, 255, 255, 0.08)'
      : 'rgba(15, 23, 42, 0.06)';

  return (
    <div
      className="w-full rounded-2xl border shadow-sm transition-all select-none"
      style={{
        ...levelVarsStyle,
        padding: CardPadding + 4,
        background: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container, #111827) 80%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface, #FFFFFF) 95%, transparent)',
        borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
        backdropFilter: 'blur(8px)',
      }}
    >
      {/* 1. 头部：标题 + 时间跨度 + 52 周汇总指标徽标 */}
      <div className="flex items-center justify-between gap-3 flex-wrap mb-3.5">
        <div className="flex items-center gap-2.5 min-w-0 flex-wrap">
          <div
            className="w-7 h-7 rounded-lg flex items-center justify-center shrink-0"
            style={{
              background: 'color-mix(in srgb, var(--md-sys-color-primary, #0284c7) 12%, transparent)',
            }}
          >
            <CalendarDays size={15} style={{ color: 'var(--md-sys-color-primary, #0284c7)' }} />
          </div>
          <h4
            style={{ fontSize: TypographyTokens.cardTitle }}
            className="font-semibold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]"
          >
            {s.usageHeatmapTitle}
          </h4>
          <span className="text-[11px] font-mono text-[var(--studio-text-muted,#5A6B80)]">
            {grid.startDate} ~ {grid.endDate}
          </span>
          {isFiltered && (
            <span
              className="px-2 py-0.5 rounded-full text-[10px] font-semibold"
              style={{
                background: 'color-mix(in srgb, var(--md-sys-color-primary, #0284c7) 12%, transparent)',
                color: 'var(--studio-text-accent, #0369A1)',
              }}
            >
              {s.usageHeatmapFilteredHint}
            </span>
          )}
        </div>

        {/* 右侧：活跃天数 / 最长连续 / 52 周累计 Token */}
        <div className="flex items-center gap-2 flex-wrap">
          {grid.activeDays > 0 && (
            <span className="px-2.5 py-0.5 rounded-full text-[11px] font-medium bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_70%,transparent)] text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]">
              {t('usageHeatmapActiveDays', { count: grid.activeDays })}
            </span>
          )}
          {grid.longestStreak > 1 && (
            <span className="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full text-[11px] font-medium bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_70%,transparent)] text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]">
              <Flame size={11} style={{ color: 'var(--md-sys-color-primary, #0284c7)' }} />
              <span>{t('usageHeatmapLongestStreak', { count: grid.longestStreak })}</span>
            </span>
          )}
          <span
            className="text-xs font-semibold font-mono"
            style={{ color: 'var(--studio-text-accent, #075985)' }}
          >
            {t('usageTokensCount', { tokens: formatTokens(grid.totalTokens, isEnglish) })}
          </span>
        </div>
      </div>

      {/* 2. 异常兜底提示（无可用缓存数据时显示重试） */}
      {error !== null && buckets.length === 0 ? (
        <div className="flex items-center justify-between gap-3 rounded-xl border border-[var(--md-sys-color-error)]/30 bg-[var(--md-sys-color-error-container)]/40 px-4 py-4 text-xs text-[var(--md-sys-color-on-error-container)]">
          <div className="min-w-0">
            <div className="font-semibold">{s.usageHeatmapLoadFailed}</div>
            {error && <div className="mt-0.5 opacity-80 truncate">{error}</div>}
          </div>
          {onRetry && (
            <button
              type="button"
              onClick={onRetry}
              className="inline-flex items-center gap-1.5 shrink-0 px-3 py-1.5 rounded-lg border border-current/25 font-semibold hover:opacity-85 transition-opacity cursor-pointer"
            >
              <RefreshCw size={12} />
              <span>{s.commonRetry || '重试'}</span>
            </button>
          )}
        </div>
      ) : (
        /* 3. 热力图矩阵主体（支持窄屏水平滑动） */
        <div ref={gridWrapperRef} className="w-full overflow-x-auto pb-1">
          <div
            className="inline-block"
            style={{ minWidth: WEEKDAY_COLUMN_WIDTH + WEEKDAY_GAP + totalGridWidth }}
          >
            {/* 顶部月份缩写行 */}
            <div
              className="relative h-[18px] mb-1"
              style={{ marginLeft: WEEKDAY_COLUMN_WIDTH + WEEKDAY_GAP, width: totalGridWidth }}
            >
              {grid.monthLabels.map((label) => (
                <span
                  key={`${label.year}-${label.month}-${label.colIndex}`}
                  className="absolute top-0 text-[10.5px] font-medium leading-none whitespace-nowrap text-[var(--studio-text-muted,#5A6B80)]"
                  style={{ left: label.colIndex * (cellSize + cellGap) }}
                >
                  {formatMonthLabel(label.month)}
                </span>
              ))}
            </div>

            {/* 左侧星期标注 + 53×7 日历网格 */}
            <div className="flex items-start" style={{ gap: WEEKDAY_GAP }}>
              {/* 左侧星期栏（仅展示周一 / 周三 / 周五，保持 GitHub 呼吸感） */}
              <div
                className="flex flex-col shrink-0"
                style={{ width: WEEKDAY_COLUMN_WIDTH, gap: cellGap }}
              >
                {weekdayLabels.map((label, rowIdx) => (
                  <div
                    key={rowIdx}
                    className="flex items-center justify-end pr-0.5 text-[10px] leading-none text-[var(--studio-text-muted,#5A6B80)]"
                    style={{ height: cellSize }}
                  >
                    {VISIBLE_WEEKDAY_ROWS.has(rowIdx) ? label : null}
                  </div>
                ))}
              </div>

              {/* 日历格子矩阵（按列自上而下流式排布） */}
              <div
                role="grid"
                aria-label={s.usageHeatmapTitle}
                onPointerLeave={clearHover}
                style={{
                  display: 'grid',
                  gridTemplateColumns: `repeat(${colCount}, ${cellSize}px)`,
                  gridTemplateRows: `repeat(7, ${cellSize}px)`,
                  gridAutoFlow: 'column',
                  gap: cellGap,
                  width: totalGridWidth,
                }}
              >
                {grid.columns.map((col) =>
                  col.days.map((day) => {
                    if (day.isFuture) {
                      return (
                        <div
                          key={day.date}
                          aria-hidden="true"
                          style={{ width: cellSize, height: cellSize }}
                        />
                      );
                    }
                    const isSelected = hovered?.day.date === day.date;
                    const labelText = `${day.date} · ${formatTokens(day.totalTokens, isEnglish)} Tokens`;
                    return (
                      <button
                        key={day.date}
                        type="button"
                        aria-label={labelText}
                        onPointerEnter={(e) => handleCellEnter(day, e.currentTarget)}
                        onFocus={(e) => handleCellEnter(day, e.currentTarget)}
                        onBlur={clearHover}
                        className="rounded-[3px] transition-transform duration-100 focus:outline-none cursor-default"
                        style={{
                          width: cellSize,
                          height: cellSize,
                          backgroundColor: `var(--heatmap-lv${day.level})`,
                          border: `1px solid ${lvBorder(day.level)}`,
                          boxShadow: isSelected
                            ? '0 0 0 1.5px var(--md-sys-color-primary, #0284C7)'
                            : undefined,
                          transform: isSelected ? 'scale(1.16)' : undefined,
                        }}
                      />
                    );
                  }),
                )}
              </div>
            </div>
          </div>
        </div>
      )}

      {/* 4. 底部：峰值日/空态说明 + 五档图例 */}
      <div className="mt-3 pt-2.5 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] flex items-center justify-between gap-3 flex-wrap text-[11px] text-[var(--studio-text-muted,#5A6B80)]">
        <div>
          {grid.totalTokens > 0 && grid.maxDailyDate ? (
            <span>
              {t('usageHeatmapPeakDay', {
                date: grid.maxDailyDate,
                tokens: formatTokens(grid.maxDailyTokens, isEnglish),
              })}
            </span>
          ) : (
            <span>{s.usageHeatmapEmpty}</span>
          )}
        </div>

        {/* 右下角：少 [Lv0..Lv4] 多 图例 */}
        <div
          className="flex items-center gap-1.5"
          title={
            grid.scaleReferenceTokens > 0 && grid.scaleReferenceTokens < grid.maxDailyTokens
              ? isEnglish
                ? `Using P95 (${formatTokens(grid.scaleReferenceTokens, true)}) color scale to avoid outlier skew`
                : `已按 P95 (${formatTokens(grid.scaleReferenceTokens, false)}) 基准分色，避免单日极端峰值压平常规梯度`
              : undefined
          }
        >
          <span>{s.usageHeatmapLess}</span>
          <div className="flex items-center gap-1">
            {([0, 1, 2, 3, 4] as HeatmapLevel[]).map((lv) => (
              <span
                key={lv}
                className="inline-block w-[11px] h-[11px] rounded-[2.5px]"
                style={{
                  backgroundColor: `var(--heatmap-lv${lv})`,
                  border: `1px solid ${lvBorder(lv)}`,
                }}
              />
            ))}
          </div>
          <span>{s.usageHeatmapMore}</span>
        </div>
      </div>

      {/* 5. 格子悬浮详情 Tooltip（Portal 渲染至顶层，彻底防止边缘裁剪） */}
      {hovered &&
        tooltipCoords &&
        typeof document !== 'undefined' &&
        createPortal(
          <div
            role="tooltip"
            className="pointer-events-none fixed z-[9998] rounded-lg border px-3 py-2 shadow-2xl backdrop-blur-md select-none"
            style={{
              left: tooltipCoords.left,
              top: tooltipCoords.top,
              width: tooltipCoords.tipW,
              backgroundColor: TooltipTokens.backgroundColor,
              borderColor: TooltipTokens.borderColor,
            }}
          >
            <div className="flex items-center justify-between border-b border-white/10 pb-1 mb-1.5 text-[11.5px] font-bold text-white">
              <span className="font-mono">{hovered.day.date}</span>
              <span className="text-[10.5px] font-medium text-slate-300">
                {weekdayLabels[hovered.day.weekdayIndex] ?? ''}
              </span>
            </div>

            {hovered.day.totalTokens > 0 || hovered.day.callCount > 0 ? (
              <div className="space-y-1 text-[11px]">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-slate-300">{s.usageKpiTotalTokensTitle}:</span>
                  <span className="font-mono font-bold" style={{ color: TooltipTokens.tokenHighlightColor }}>
                    {formatTokens(hovered.day.totalTokens, isEnglish)}
                  </span>
                </div>
                <div className="flex items-center justify-between gap-2">
                  <span className="text-slate-300">{s.usageHeatmapCalls}:</span>
                  <span className="font-mono text-white">
                    {formatCount(hovered.day.callCount)}
                  </span>
                </div>
                {hovered.day.costUsd > 0 && (
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-slate-300">{s.usageHeatmapCost}:</span>
                    <span className="font-mono font-semibold" style={{ color: TooltipTokens.costHighlightColor }}>
                      ${formatUsdAmount(hovered.day.costUsd)}
                    </span>
                  </div>
                )}
              </div>
            ) : (
              <div className="text-[11px] text-slate-300">{s.usageHeatmapNoActivity}</div>
            )}
          </div>,
          document.getElementById('studio-dialog-root') || document.body,
        )}
    </div>
  );
};
