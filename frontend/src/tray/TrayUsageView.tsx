import React, { useMemo, useState } from 'react';
import { BarChart3, Coins } from 'lucide-react';
import type { UsageStats } from '../types';
import {
  compactTokens,
  formatCount,
  formatCurrencyTwoDecimals,
  formatPercent,
  formatUsdSubtitle,
} from '../domain/usage/usageNumberFormatter';
import { usageTokenColors } from '../domain/usage/usageTokens';
import {
  getTrayBentoCardStyle,
  type TrayCopy,
  type TrayTimeRange,
} from './trayTokens';
import { TrayUsageModelsTab } from './TrayUsageModelsTab';
import { TrayUsageTrendTab } from './TrayUsageTrendTab';

interface TrayUsageViewProps {
  copy: TrayCopy;
  stats: UsageStats | null;
  loading: boolean;
  isDark: boolean;
  timeRange: TrayTimeRange;
  onTimeRangeChange: (next: TrayTimeRange) => void;
}

const COMPACT_TIME_LABELS_ZH: Record<TrayTimeRange, string> = {
  today: '当天',
  '7d': '7天',
  '30d': '30天',
};

const COMPACT_TIME_LABELS_EN: Record<TrayTimeRange, string> = {
  today: '1D',
  '7d': '7D',
  '30d': '30D',
};

function UsageRangeHeader({ isEn, timeRange, onTimeRangeChange, totalConversations }: {
  isEn: boolean;
  timeRange: TrayTimeRange;
  onTimeRangeChange: TrayUsageViewProps['onTimeRangeChange'];
  totalConversations: number;
}) {
  return (
    <div className="flex items-center justify-between gap-2">
      <div className="flex items-center gap-1.5 min-w-0">
        <Coins
          size={12.5}
          strokeWidth={2}
          style={{ color: 'var(--studio-text-accent)' }}
          className="shrink-0"
        />
        <span className="text-[12px] font-semibold text-[var(--studio-text-primary)] whitespace-nowrap">
          {isEn ? 'Usage Summary' : '用量总览'}
        </span>
        <span className="text-[11px] font-medium text-[var(--studio-text-secondary)] tabular-nums whitespace-nowrap">
          · {isEn ? `${formatCount(totalConversations)} sess` : `${formatCount(totalConversations)} 个会话`}
        </span>
      </div>

      <div
        className="inline-flex items-center gap-0.5 p-0.5 rounded-lg shrink-0"
        style={{
          background:
            'color-mix(in srgb, var(--md-sys-color-surface-container-highest) 55%, transparent)',
          border:
            '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)',
        }}
      >
        {(['today', '7d', '30d'] as TrayTimeRange[]).map((rng) => {
          const active = timeRange === rng;
          const label = isEn ? COMPACT_TIME_LABELS_EN[rng] : COMPACT_TIME_LABELS_ZH[rng];
          return (
            <button
              key={rng}
              type="button"
              onClick={() => onTimeRangeChange(rng)}
              className={`px-1.5 py-0.5 rounded-[5px] text-[11px] font-medium tabular-nums transition-colors cursor-pointer whitespace-nowrap ${
                active
                  ? 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-accent)] font-semibold shadow-2xs'
                  : 'text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)]'
              }`}
            >
              {label}
            </button>
          );
        })}
      </div>
    </div>
  );
}

function UsageBilling({ stats, cnyRate, isEn }: {
  stats: UsageStats | null; cnyRate: number; isEn: boolean;
}) {
  const costUsd = stats?.estimated_cost_usd ?? 0;
  const costCny = costUsd * cnyRate;
  const cnyFormatted = formatCurrencyTwoDecimals(costCny);
  const usdFormatted =
    costCny >= 1000 && costUsd >= 100
      ? formatCount(Math.round(costUsd))
      : formatUsdSubtitle(costUsd);

  const totalCalls = stats?.total_calls ?? 0;
  const callsFormatted =
    totalCalls >= 10_000 ? compactTokens(totalCalls) : formatCount(totalCalls);
  const cacheHitRatio = stats?.prompt_cache_hit_ratio ?? null;
  const cacheHitText =
    cacheHitRatio == null
      ? '—'
      : `${stats?.cache_hit_rate_incomplete ? '≈' : ''}${formatPercent(cacheHitRatio * 100)}%`;
  return (
    <div className="flex items-baseline justify-between gap-2 min-w-0 pt-0.5">
      <div className="flex items-baseline gap-1.5 min-w-0 shrink-0 tabular-nums">
        <span
          className="font-mono text-[16px] font-bold tracking-tight leading-none"
          style={{
            color:
              costUsd > 0
                ? 'var(--studio-text-accent)'
                : 'var(--studio-text-primary)',
          }}
        >
          ¥{cnyFormatted}
        </span>
        <span className="font-mono text-[11px] font-normal text-[var(--studio-text-secondary)]">
          (${usdFormatted})
        </span>
      </div>

      <div
        title={`${isEn ? 'Requests' : '总请求'}: ${formatCount(totalCalls)}`}
        className="flex items-center gap-2 shrink-0 font-mono text-[11px] tabular-nums"
      >
        <span className="inline-flex items-baseline gap-1 whitespace-nowrap">
          <span className="font-sans text-[var(--studio-text-secondary)]">
            {isEn ? 'Reqs' : '请求'}
          </span>
          <span className="font-semibold text-[var(--studio-text-primary)]">
            {callsFormatted}
          </span>
        </span>

        <span className="inline-flex items-baseline gap-1 whitespace-nowrap">
          <span className="font-sans text-[var(--studio-text-secondary)]">
            {isEn ? 'Cache' : '缓存'}
          </span>
          <span
            className="font-semibold"
            style={{ color: 'var(--studio-text-success, #064E3B)' }}
          >
            {cacheHitText}
          </span>
        </span>
      </div>
    </div>
  );
}

function UsageTokenSummary({ stats, isDark, isEn, tokenColors }: {
  stats: UsageStats | null; isDark: boolean; isEn: boolean; tokenColors: ReturnType<typeof usageTokenColors>;
}) {
  const totalTokens = stats?.total_tokens ?? 0;
  const totalInput = (stats?.total_input ?? 0) + (stats?.total_cache_write ?? 0);
  const totalCacheRead = stats?.total_cache_read ?? 0;
  const totalOutput = stats?.total_output ?? 0;
  const totalReasoning = stats?.total_reasoning ?? 0;
  const totalOutCombined = totalOutput + totalReasoning;
  return (
    <div className="space-y-1 pt-0.5 min-w-0 overflow-hidden">
      <div
        className="flex w-full overflow-hidden rounded-full h-1.5"
        style={{
          background: isDark ? 'rgba(255,255,255,0.08)' : 'rgba(15,23,42,0.07)',
        }}
      >
        {totalTokens > 0 && (
          <>
            {totalInput > 0 && (
              <div
                style={{
                  width: `${(totalInput / totalTokens) * 100}%`,
                  backgroundColor: tokenColors.input,
                }}
                className="h-full min-w-[4px] transition-all duration-300 border-r border-[var(--md-sys-color-surface)] last:border-r-0"
              />
            )}
            {totalCacheRead > 0 && (
              <div
                style={{
                  width: `${(totalCacheRead / totalTokens) * 100}%`,
                  backgroundColor: tokenColors.cacheRead,
                }}
                className="h-full min-w-[4px] transition-all duration-300 border-r border-[var(--md-sys-color-surface)] last:border-r-0"
              />
            )}
            {totalOutCombined > 0 && (
              <div
                style={{
                  width: `${(totalOutCombined / totalTokens) * 100}%`,
                  backgroundColor: tokenColors.output,
                }}
                className="h-full min-w-[4px] transition-all duration-300 last:border-r-0"
              />
            )}
          </>
        )}
      </div>

      <div className="flex items-center justify-between gap-1.5 min-w-0 text-[11px] tabular-nums">
        <span className="inline-flex items-baseline gap-1 shrink-0">
          <span className="text-[var(--studio-text-secondary)]">Tokens</span>
          <span className="font-mono font-bold text-[var(--studio-text-primary)]">
            {compactTokens(totalTokens)}
          </span>
        </span>

        <div className="flex items-center justify-end gap-2 min-w-0 font-mono text-[11px] tabular-nums overflow-hidden">
          <span className="inline-flex items-center gap-1 whitespace-nowrap">
            <span
              className="w-1.5 h-1.5 rounded-full shrink-0"
              style={{ backgroundColor: tokenColors.input }}
            />
            <span className="font-sans text-[var(--studio-text-secondary)]">
              {isEn ? 'In' : '输入'}
            </span>
            <span className="font-semibold text-[var(--studio-text-primary)]">
              {compactTokens(totalInput)}
            </span>
          </span>

          <span className="inline-flex items-center gap-1 whitespace-nowrap">
            <span
              className="w-1.5 h-1.5 rounded-full shrink-0"
              style={{ backgroundColor: tokenColors.cacheRead }}
            />
            <span className="font-sans text-[var(--studio-text-secondary)]">
              {isEn ? 'Hit' : '命中'}
            </span>
            <span className="font-semibold text-[var(--studio-text-primary)]">
              {compactTokens(totalCacheRead)}
            </span>
          </span>

          <span className="inline-flex items-center gap-1 whitespace-nowrap">
            <span
              className="w-1.5 h-1.5 rounded-full shrink-0"
              style={{ backgroundColor: tokenColors.output }}
            />
            <span className="font-sans text-[var(--studio-text-secondary)]">
              {isEn ? 'Out' : '输出'}
            </span>
            <span className="font-semibold text-[var(--studio-text-primary)]">
              {compactTokens(totalOutCombined)}
            </span>
          </span>
        </div>
      </div>
    </div>
  );
}

/**
 * 用量视图（上图看趋势 + 下表看模型，同屏一镜到底）：
 * 1. 顶部账单主看板：以 16.5px 大字号突出总成本，配三色分段 Token 构成比例条；
 * 2. 中部交互式悬停示波趋势卡：鼠标划过柱体在图头原位回显时段明细，去除重复的分时段小卡片流；
 * 3. 下部常驻热门模型消耗账本：去除二级 Tab 嵌套，直接展示模型消耗排行与点击四维下钻。
 */
export const TrayUsageView: React.FC<TrayUsageViewProps> = ({
  copy,
  stats,
  loading,
  isDark,
  timeRange,
  onTimeRangeChange,
}) => {
  const [expandedModelId, setExpandedModelId] = useState<string | null>(null);

  const isEn = copy.isEn;
  const tokenColors = useMemo(() => usageTokenColors(isDark), [isDark]);
  const bentoStyle = useMemo(() => getTrayBentoCardStyle(isDark), [isDark]);

  const cnyRate = stats && stats.cny_rate > 0 ? stats.cny_rate : 7.25;
  const totalConversations = stats?.total_conversations ?? 0;

  // 热门模型排行数据（过滤掉无消耗项）
  const modelBuckets = useMemo(
    () =>
      (stats?.model_buckets ?? []).filter(
        (b) => (b.total_tokens ?? 0) > 0 || (b.calls ?? 0) > 0
      ),
    [stats?.model_buckets]
  );

  return (
    <div className="px-3.5 flex-1 min-h-0 flex flex-col gap-2 pb-2">
      {/* 1. 顶部账单总览主看板 */}
      <div
        className="rounded-[12px] px-3 py-2 shrink-0 space-y-1.5 transition-colors"
        style={bentoStyle}
      >
        {/* 第 1 行：标题 + 会话数 | 紧凑时间范围胶囊 */}
        <UsageRangeHeader {...{ isEn, timeRange, onTimeRangeChange, totalConversations }} />

        {/* 第 2 行：视觉主角大字总成本 | 请求次数 & 缓存命中率 */}
        <UsageBilling {...{ stats, cnyRate, isEn }} />

        {/* 第 3 行：三色 Token 构成比例尺 + 构成明细读数（使用 compactTokens 自动进位 K/M/B，严防长数字越界） */}
        <UsageTokenSummary {...{ stats, isDark, isEn, tokenColors }} />
      </div>

      {/* 2. 中部交互式悬停示波趋势卡 */}
      <TrayUsageTrendTab
        copy={copy}
        stats={stats}
        loading={loading}
        isDark={isDark}
        isEn={isEn}
        bentoStyle={bentoStyle}
        cnyRate={cnyRate}
        timeRange={timeRange}
        tokenColors={tokenColors}
      />

      {/* 3. 下部常驻热门模型消耗栏头 + 单一账本列表 */}
      <div className="flex items-center justify-between gap-2 shrink-0 pt-0.5">
        <div className="flex items-center gap-1.5 min-w-0">
          <BarChart3
            size={13}
            strokeWidth={2.1}
            style={{ color: 'var(--studio-text-accent)' }}
            className="shrink-0"
          />
          <span className="text-[12px] font-semibold text-[var(--studio-text-primary)] whitespace-nowrap">
            {isEn ? 'Top Models' : '热门模型消耗'}
          </span>
        </div>

        <span className="text-[11px] font-medium text-[var(--studio-text-secondary)] tabular-nums whitespace-nowrap">
          {isEn ? `${modelBuckets.length} models` : `${modelBuckets.length} 个模型`}
        </span>
      </div>

      <TrayUsageModelsTab
        copy={copy}
        stats={stats}
        loading={loading}
        isDark={isDark}
        isEn={isEn}
        bentoStyle={bentoStyle}
        cnyRate={cnyRate}
        modelBuckets={modelBuckets}
        expandedModelId={expandedModelId}
        onToggleExpandModel={setExpandedModelId}
        tokenColors={tokenColors}
      />
    </div>
  );
};
