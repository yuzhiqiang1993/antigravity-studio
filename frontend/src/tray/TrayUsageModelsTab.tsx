import React from 'react';
import type { UsageStats } from '../types';
import type { UsageModelBucket } from '../mygo';
import { formatTokens } from '../utils/format';
import {
  formatCnyAmount,
  formatCount,
  formatUsdAmount,
} from '../screens/Usage/lib/usageNumberFormatter';
import type { usageTokenColors } from '../screens/Usage/lib/usageTokens';
import type { TrayCopy } from './trayTokens';

export interface TrayUsageModelsTabProps {
  copy: TrayCopy;
  stats: UsageStats | null;
  loading: boolean;
  isDark: boolean;
  isEn: boolean;
  bentoStyle: React.CSSProperties;
  cnyRate: number;
  modelBuckets: UsageModelBucket[];
  expandedModelId: string | null;
  onToggleExpandModel: (cardKey: string | null) => void;
  tokenColors: ReturnType<typeof usageTokenColors>;
}

export const TrayUsageModelsTab: React.FC<TrayUsageModelsTabProps> = ({
  copy,
  stats,
  loading,
  isDark,
  isEn,
  bentoStyle,
  cnyRate,
  modelBuckets,
  expandedModelId,
  onToggleExpandModel,
  tokenColors,
}) => {
  if (modelBuckets.length === 0) {
    return (
      <div
        className="flex-1 min-h-0 flex items-center justify-center text-center px-4 rounded-[13px]"
        style={bentoStyle}
      >
        <span className="text-[11.5px] text-[var(--studio-text-muted)] leading-relaxed">
          {loading && !stats
            ? copy.usage.loadingTrend
            : isEn
              ? 'No model usage in this period'
              : '当前时间段暂无模型使用记录'}
        </span>
      </div>
    );
  }

  return (
    <div className="flex-1 min-h-0 overflow-y-auto space-y-1.5 pr-0.5 select-text">
      {modelBuckets.map((b, idx) => {
        const cardKey = b.id || String(idx);
        const isExpanded = expandedModelId === cardKey;
        const inputTokens = (b.input ?? 0) + (b.cache_write ?? 0);
        const cacheReadTokens = b.cache_read ?? 0;
        const outputTokens = b.output ?? 0;
        const reasoningTokens = b.reasoning ?? 0;
        const unattributedTokens = b.unattributed ?? 0;
        const modelTokens = b.total_tokens ?? 0;
        const promptTotal = inputTokens + cacheReadTokens;
        const cachePct =
          promptTotal > 0 && cacheReadTokens > 0
            ? Math.round((cacheReadTokens / promptTotal) * 100)
            : null;

        const isUnpriced =
          b.pricing_status === 'unpriced' || (!b.pricing_matched && (b.cost_usd ?? 0) <= 0);
        const usdVal = b.cost_usd ?? 0;
        const cnyVal = usdVal * cnyRate;
        const costPrefix = b.cost_lower_bound ? '≥' : '';

        const dotColor = isUnpriced
          ? 'var(--studio-text-muted)'
          : idx === 0
            ? 'var(--studio-badge-success-dot, #065F46)'
            : 'var(--studio-badge-active-dot, var(--studio-text-accent))';

        const modelIdClean = (b.id || b.display_name || '--').replace(/^models\//i, '');

        return (
          <div
            key={cardKey}
            onClick={() => onToggleExpandModel(isExpanded ? null : cardKey)}
            className="rounded-[10px] px-2.5 py-1.5 transition-all cursor-pointer group"
            style={{
              background: isDark
                ? 'color-mix(in srgb, var(--md-sys-color-surface-container-highest) 55%, transparent)'
                : 'color-mix(in srgb, var(--md-sys-color-surface) 84%, transparent)',
              border: isExpanded
                ? '1px solid color-mix(in srgb, var(--md-sys-color-primary) 55%, transparent)'
                : '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 38%, transparent)',
            }}
          >
            {/* 第 1 行：状态圆点 + 模型标识 | 折算成本 + 美元副标 */}
            <div className="flex items-center justify-between gap-2 min-w-0">
              <div className="flex items-center gap-1.5 min-w-0">
                <span
                  className="w-1.5 h-1.5 rounded-full shrink-0"
                  style={{ backgroundColor: dotColor }}
                />
                <span
                  className="font-mono text-[12px] font-semibold text-[var(--studio-text-primary)] truncate"
                  title={b.display_name || b.id}
                >
                  {modelIdClean}
                </span>
              </div>

              <div className="flex items-center gap-1.5 shrink-0 font-mono text-[11px] tabular-nums">
                {isUnpriced ? (
                  <span className="text-[10.5px] font-sans text-[var(--studio-text-muted)]">
                    {isEn ? 'Unpriced' : '未定价'}
                  </span>
                ) : (
                  <>
                    <span className="font-semibold text-[var(--studio-text-primary)]">
                      {costPrefix}¥{formatCnyAmount(cnyVal)}
                    </span>
                    <span className="text-[10.5px] text-[var(--studio-text-muted)]">
                      ${formatUsdAmount(usdVal)}
                    </span>
                  </>
                )}
              </div>
            </div>

            {/* 第 2 行：排名胶囊 + 请求数胶囊 + 输入输出简述 | 总 Token + 缓存命中率 */}
            <div className="flex items-center justify-between gap-2 text-[11px] min-w-0 mt-0.5">
              <div className="flex items-center gap-1.5 min-w-0">
                <span
                  className="px-1.5 py-[0.5px] rounded text-[10px] font-mono font-medium shrink-0 whitespace-nowrap"
                  style={{
                    background:
                      'color-mix(in srgb, var(--md-sys-color-surface-variant) 70%, transparent)',
                    color: 'var(--studio-text-secondary)',
                  }}
                >
                  #{idx + 1}
                </span>

                <span
                  className="px-1.5 py-[0.5px] rounded text-[9.5px] font-semibold tabular-nums shrink-0 whitespace-nowrap"
                  style={{
                    background:
                      'color-mix(in srgb, var(--md-sys-color-primary) 13%, transparent)',
                    color: 'var(--studio-text-accent)',
                  }}
                >
                  {isEn
                    ? `${formatCount(b.calls ?? 0)} reqs`
                    : `${formatCount(b.calls ?? 0)} 次`}
                </span>

                <span className="text-[10.5px] text-[var(--studio-text-secondary)] truncate tabular-nums">
                  {isEn ? 'In' : '输入'} {formatTokens(inputTokens)} ·{' '}
                  {isEn ? 'Out' : '输出'} {formatTokens(outputTokens + reasoningTokens)}
                </span>
              </div>

              <div className="flex items-center gap-1 shrink-0 font-mono text-[10.5px] tabular-nums whitespace-nowrap">
                <span className="text-[var(--studio-text-secondary)] font-medium">
                  {formatTokens(modelTokens)}
                </span>
                {cachePct !== null && cachePct > 0 && (
                  <span
                    className="font-sans font-semibold"
                    style={{ color: 'var(--studio-text-success, #064E3B)' }}
                  >
                    · {copy.dispatch.cacheBadge(cachePct)}
                  </span>
                )}
              </div>
            </div>

            {/* 点击原地展开抽屉：展示四色切片进度条与四维完整明细 */}
            {isExpanded && (
              <div
                className="mt-1.5 pt-1.5 border-t space-y-1.5 text-[10.5px] leading-tight select-text"
                style={{
                  borderColor:
                    'color-mix(in srgb, var(--md-sys-color-outline-variant) 35%, transparent)',
                }}
              >
                {b.display_name && b.display_name !== modelIdClean && (
                  <div className="flex items-center justify-between text-[var(--studio-text-muted)]">
                    <span>{isEn ? 'Model Name' : '模型名称'}</span>
                    <span className="text-[var(--studio-text-secondary)] font-medium">
                      {b.display_name}
                    </span>
                  </div>
                )}

                {modelTokens > 0 && (
                  <div
                    className="flex w-full overflow-hidden rounded-full h-1.5"
                    style={{
                      background: isDark ? 'rgba(255,255,255,0.07)' : 'rgba(15,23,42,0.06)',
                    }}
                  >
                    {inputTokens > 0 && (
                      <div
                        style={{
                          width: `${(inputTokens / modelTokens) * 100}%`,
                          backgroundColor: tokenColors.input,
                        }}
                        className="h-full border-r border-[var(--md-sys-color-surface)] last:border-r-0"
                      />
                    )}
                    {cacheReadTokens > 0 && (
                      <div
                        style={{
                          width: `${(cacheReadTokens / modelTokens) * 100}%`,
                          backgroundColor: tokenColors.cacheRead,
                        }}
                        className="h-full border-r border-[var(--md-sys-color-surface)] last:border-r-0"
                      />
                    )}
                    {outputTokens > 0 && (
                      <div
                        style={{
                          width: `${(outputTokens / modelTokens) * 100}%`,
                          backgroundColor: tokenColors.output,
                        }}
                        className="h-full border-r border-[var(--md-sys-color-surface)] last:border-r-0"
                      />
                    )}
                    {reasoningTokens > 0 && (
                      <div
                        style={{
                          width: `${(reasoningTokens / modelTokens) * 100}%`,
                          backgroundColor: tokenColors.reasoning,
                        }}
                        className="h-full border-r border-[var(--md-sys-color-surface)] last:border-r-0"
                      />
                    )}
                    {unattributedTokens > 0 && (
                      <div
                        style={{
                          width: `${(unattributedTokens / modelTokens) * 100}%`,
                          backgroundColor: tokenColors.unattributed,
                        }}
                        className="h-full last:border-r-0"
                      />
                    )}
                  </div>
                )}

                <div className="flex items-center justify-between gap-1 text-[10px] tabular-nums">
                  <span className="inline-flex items-center gap-1 whitespace-nowrap">
                    <span
                      className="w-1.5 h-1.5 rounded-full shrink-0"
                      style={{ backgroundColor: tokenColors.input }}
                    />
                    <span className="text-[var(--studio-text-muted)]">
                      {isEn ? 'In' : '输入'}
                    </span>
                    <span className="font-mono font-semibold text-[var(--studio-text-secondary)]">
                      {formatTokens(inputTokens)}
                    </span>
                  </span>

                  <span className="inline-flex items-center gap-1 whitespace-nowrap">
                    <span
                      className="w-1.5 h-1.5 rounded-full shrink-0"
                      style={{ backgroundColor: tokenColors.cacheRead }}
                    />
                    <span className="text-[var(--studio-text-muted)]">
                      {isEn ? 'Hit' : '缓存'}
                    </span>
                    <span className="font-mono font-semibold text-[var(--studio-text-secondary)]">
                      {formatTokens(cacheReadTokens)}
                    </span>
                  </span>

                  <span className="inline-flex items-center gap-1 whitespace-nowrap">
                    <span
                      className="w-1.5 h-1.5 rounded-full shrink-0"
                      style={{ backgroundColor: tokenColors.output }}
                    />
                    <span className="text-[var(--studio-text-muted)]">
                      {isEn ? 'Out' : '输出'}
                    </span>
                    <span className="font-mono font-semibold text-[var(--studio-text-secondary)]">
                      {formatTokens(outputTokens)}
                    </span>
                  </span>

                  <span className="inline-flex items-center gap-1 whitespace-nowrap">
                    <span
                      className="w-1.5 h-1.5 rounded-full shrink-0"
                      style={{ backgroundColor: tokenColors.reasoning }}
                    />
                    <span className="text-[var(--studio-text-muted)]">
                      {isEn ? 'Think' : '思考'}
                    </span>
                    <span className="font-mono font-semibold text-[var(--studio-text-secondary)]">
                      {formatTokens(reasoningTokens)}
                    </span>
                  </span>
                </div>
              </div>
            )}
          </div>
        );
      })}
    </div>
  );
};
