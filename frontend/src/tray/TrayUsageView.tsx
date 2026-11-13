import React, { useMemo, useState } from 'react';
import { BarChart3, Coins, TrendingUp } from 'lucide-react';
import type { UsageStats } from '../types';
import { formatTokens } from '../utils/format';
import {
  formatCount,
  formatPercent,
} from '../screens/Usage/lib/usageNumberFormatter';
import { usageTokenColors } from '../screens/Usage/lib/usageTokens';
import {
  formatCurrencyTwoDecimals,
  formatUsdSubtitle,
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

type TrayUsageStageTab = 'trend' | 'models';

const COMPACT_TIME_LABELS_ZH: Record<TrayTimeRange, string> = {
  today: '当天',
  '7d': '7天',
  '30d': '30天',
  all: '全部',
};

const COMPACT_TIME_LABELS_EN: Record<TrayTimeRange, string> = {
  today: '1D',
  '7d': '7D',
  '30d': '30D',
  all: 'All',
};

export const TrayUsageView: React.FC<TrayUsageViewProps> = ({
  copy,
  stats,
  loading,
  isDark,
  timeRange,
  onTimeRangeChange,
}) => {
  const [stageTab, setStageTab] = useState<TrayUsageStageTab>('trend');
  const [expandedModelId, setExpandedModelId] = useState<string | null>(null);

  const isEn = copy.isEn;
  const tokenColors = useMemo(() => usageTokenColors(isDark), [isDark]);

  const bentoStyle = useMemo(() => getTrayBentoCardStyle(isDark), [isDark]);

  const cnyRate = stats && stats.cny_rate > 0 ? stats.cny_rate : 7.25;
  const costUsd = stats?.estimated_cost_usd ?? 0;
  const costCny = costUsd * cnyRate;
  const cnyFormatted = formatCurrencyTwoDecimals(costCny);
  const usdFormatted = formatUsdSubtitle(costUsd);

  const totalCalls = stats?.total_calls ?? 0;
  const totalConversations = stats?.total_conversations ?? 0;
  const totalTokens = stats?.total_tokens ?? 0;
  const totalInput = (stats?.total_input ?? 0) + (stats?.total_cache_write ?? 0);
  const totalCacheRead = stats?.total_cache_read ?? 0;
  const totalOutput = stats?.total_output ?? 0;
  const totalReasoning = stats?.total_reasoning ?? 0;

  const cacheHitRatio = stats?.prompt_cache_hit_ratio ?? null;
  const cacheHitText =
    cacheHitRatio == null
      ? '—'
      : `${stats?.cache_hit_rate_incomplete ? '≈' : ''}${formatPercent(cacheHitRatio * 100)}%`;

  // 热门模型排行数据（过滤掉无消耗项）
  const modelBuckets = useMemo(
    () =>
      (stats?.model_buckets ?? []).filter(
        (b) => (b.total_tokens ?? 0) > 0 || (b.calls ?? 0) > 0
      ),
    [stats?.model_buckets]
  );

  const rangeLabel =
    copy.timeRanges.find((opt) => opt.value === timeRange)?.label ?? copy.timeRanges[1].label;

  return (
    <div className="px-3.5 flex-1 min-h-0 flex flex-col gap-2 pb-2">
      {/* 1. 用量总览微仪表（与「账号池调度」顶卡 1:1 像素级同构） */}
      <div
        className="rounded-[13px] px-3 py-2 shrink-0 space-y-1.5 transition-colors"
        style={bentoStyle}
      >
        {/* 第 1 行：标题 + 会话数 | 紧凑时间范围胶囊 */}
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-1.5 min-w-0">
            <Coins
              size={12.5}
              strokeWidth={2}
              style={{ color: 'var(--md-sys-color-primary)' }}
              className="shrink-0 opacity-85"
            />
            <span className="text-[12px] font-semibold text-[var(--studio-text-primary)] whitespace-nowrap">
              {isEn ? 'Usage Summary' : '用量总览'}
            </span>
            <span className="text-[11px] font-medium text-[var(--studio-text-muted)] tabular-nums whitespace-nowrap">
              · {isEn ? `${formatCount(totalConversations)} sess` : `${formatCount(totalConversations)} 个会话`}
            </span>
          </div>

          {/* 内联时间范围筛选微胶囊（对齐调度页微胶囊风格） */}
          <div
            className="inline-flex items-center gap-0.5 p-0.5 rounded-lg shrink-0"
            style={{
              background:
                'color-mix(in srgb, var(--md-sys-color-surface-container-highest) 55%, transparent)',
              border:
                '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)',
            }}
          >
            {(['today', '7d', '30d', 'all'] as TrayTimeRange[]).map((rng) => {
              const active = timeRange === rng;
              const label = isEn ? COMPACT_TIME_LABELS_EN[rng] : COMPACT_TIME_LABELS_ZH[rng];
              return (
                <button
                  key={rng}
                  type="button"
                  onClick={() => onTimeRangeChange(rng)}
                  className={`px-1.5 py-0.5 rounded-[5px] text-[10px] font-medium tabular-nums transition-colors cursor-pointer whitespace-nowrap ${
                    active
                      ? 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-accent)] font-semibold shadow-2xs'
                      : 'text-[var(--studio-text-muted)] hover:text-[var(--studio-text-secondary)]'
                  }`}
                >
                  {label}
                </button>
              );
            })}
          </div>
        </div>

        {/* 第 2、3 行：键值指标行（与调度页 Gemini / Claude 行 1:1 同构） */}
        <div className="space-y-1 pt-0.5">
          {/* 成本与请求行 */}
          <div className="flex items-center justify-between gap-2 min-w-0 text-[11px]">
            <span className="inline-flex items-center gap-1.5 shrink-0 font-medium text-[var(--studio-text-primary)] tabular-nums">
              <span
                className="w-1.5 h-1.5 rounded-full shrink-0"
                style={{ backgroundColor: 'var(--studio-brand-gemini, #4338CA)' }}
              />
              <span>{copy.usage.totalCost}</span>
              <span
                className="font-mono font-semibold"
                style={{
                  color:
                    costUsd > 0
                      ? 'var(--studio-text-accent)'
                      : 'var(--studio-text-primary)',
                }}
              >
                ¥{cnyFormatted}
              </span>
              <span className="font-mono text-[10.5px] font-normal text-[var(--studio-text-muted)]">
                (${usdFormatted})
              </span>
            </span>

            <div className="flex items-center gap-2.5 shrink-0 font-mono text-[10.5px] tabular-nums">
              <span className="inline-flex items-baseline gap-1 whitespace-nowrap">
                <span className="font-sans text-[var(--studio-text-muted)]">
                  {isEn ? 'Reqs' : '请求'}
                </span>
                <span className="font-semibold text-[var(--studio-text-primary)]">
                  {formatCount(totalCalls)}
                </span>
              </span>

              <span className="inline-flex items-baseline gap-1 whitespace-nowrap">
                <span className="font-sans text-[var(--studio-text-muted)]">
                  {isEn ? 'Cache' : '缓存'}
                </span>
                <span
                  className="font-semibold"
                  style={{ color: 'var(--md-sys-color-tertiary, #0D9488)' }}
                >
                  {cacheHitText}
                </span>
              </span>
            </div>
          </div>

          {/* Token 消耗与构成行 */}
          <div className="flex items-center justify-between gap-2 min-w-0 text-[11px] pt-0.5 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_30%,transparent)]">
            <span className="inline-flex items-center gap-1.5 shrink-0 font-medium text-[var(--studio-text-primary)]">
              <span
                className="w-1.5 h-1.5 rounded-full shrink-0"
                style={{ backgroundColor: 'var(--studio-brand-claude, #C2410C)' }}
              />
              <span>Tokens</span>
              <span className="font-mono font-semibold text-[var(--studio-text-primary)] tabular-nums">
                {formatTokens(totalTokens)}
              </span>
            </span>

            <div className="flex items-center gap-2.5 shrink-0 font-mono text-[10.5px] tabular-nums">
              <span className="inline-flex items-baseline gap-1 whitespace-nowrap">
                <span className="font-sans text-[var(--studio-text-muted)]">
                  {isEn ? 'In' : '输入'}
                </span>
                <span className="font-semibold text-[var(--studio-text-secondary)]">
                  {formatTokens(totalInput)}
                </span>
              </span>

              <span className="inline-flex items-baseline gap-1 whitespace-nowrap">
                <span className="font-sans text-[var(--studio-text-muted)]">
                  {isEn ? 'Hit' : '命中'}
                </span>
                <span className="font-semibold text-[var(--studio-text-secondary)]">
                  {formatTokens(totalCacheRead)}
                </span>
              </span>

              <span className="inline-flex items-baseline gap-1 whitespace-nowrap">
                <span className="font-sans text-[var(--studio-text-muted)]">
                  {isEn ? 'Out' : '输出'}
                </span>
                <span className="font-semibold text-[var(--studio-text-secondary)]">
                  {formatTokens(totalOutput + totalReasoning)}
                </span>
              </span>
            </div>
          </div>
        </div>
      </div>

      {/* 2. 主舞台工具栏（与「最近调度记录」工具栏 1:1 像素级同构） */}
      <div className="flex items-center justify-between gap-2 shrink-0 pt-0.5">
        <div className="flex items-center gap-1.5 min-w-0">
          {stageTab === 'models' ? (
            <BarChart3
              size={13}
              strokeWidth={2.1}
              style={{ color: 'var(--md-sys-color-primary)' }}
              className="shrink-0"
            />
          ) : (
            <TrendingUp
              size={13}
              strokeWidth={2.1}
              style={{ color: 'var(--md-sys-color-primary)' }}
              className="shrink-0"
            />
          )}
          <span className="text-[12px] font-semibold text-[var(--studio-text-primary)] whitespace-nowrap">
            {stageTab === 'models'
              ? isEn
                ? 'Top Models'
                : '热门模型排行'
              : copy.usage.trendTitle(rangeLabel)}
          </span>
        </div>

        {/* 视图切换胶囊（趋势 / 模型，与调度页 全部 / 异常 完全同款） */}
        <div
          className="inline-flex items-center gap-0.5 p-0.5 rounded-lg"
          style={{
            background:
              'color-mix(in srgb, var(--md-sys-color-surface-container-highest) 55%, transparent)',
            border:
              '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)',
          }}
        >
          <button
            type="button"
            onClick={() => setStageTab('trend')}
            className={`px-2 py-0.5 rounded-[6px] text-[10.5px] font-medium tabular-nums transition-colors cursor-pointer ${
              stageTab === 'trend'
                ? 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] font-semibold shadow-2xs'
                : 'text-[var(--studio-text-muted)] hover:text-[var(--studio-text-secondary)]'
            }`}
          >
            {isEn ? 'Trend' : '趋势'}
          </button>
          <button
            type="button"
            onClick={() => setStageTab('models')}
            className={`px-2 py-0.5 rounded-[6px] text-[10.5px] font-medium tabular-nums transition-colors cursor-pointer ${
              stageTab === 'models'
                ? 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] font-semibold shadow-2xs'
                : 'text-[var(--studio-text-muted)] hover:text-[var(--studio-text-secondary)]'
            }`}
          >
            {isEn ? `Models (${modelBuckets.length})` : `模型 (${modelBuckets.length})`}
          </button>
        </div>
      </div>

      {/* 3. 主舞台内容区：模型使用排行卡片流 或 面积趋势图 */}
      {stageTab === 'models' ? (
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
      ) : (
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
      )}
    </div>
  );
};
