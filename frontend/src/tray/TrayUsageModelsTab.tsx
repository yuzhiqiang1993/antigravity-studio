import React, { useMemo } from 'react';
import type { UsageStats } from '../types';
import type { UsageModelBucket } from '../mygo';
import {
  formatCnyAmount,
  formatCount,
  formatUsdAmount,
} from '../screens/Usage/lib/usageNumberFormatter';
import type { usageTokenColors } from '../screens/Usage/lib/usageTokens';
import {
  compactTokens,
  getTrayLedgerContainerStyle,
  type TrayCopy,
} from './trayTokens';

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

/**
 * 热门模型消耗账本列表（单一圆角容器 + divide-y 分割行 + 底部相对消耗占比微条）：
 * - 折叠态固定展示「#排名 · 模型名称 | 调用次数 · 总 Tokens | 折算成本」四列对齐与相对占比条；
 * - 点击任一行原地滑出带左侧 2px 主题色导轨的四维 Token 构成（输入/缓存/输出/思考）与美元成本票据。
 */
export const TrayUsageModelsTab: React.FC<TrayUsageModelsTabProps> = ({
  copy,
  stats,
  loading,
  isDark,
  isEn,
  cnyRate,
  modelBuckets,
  expandedModelId,
  onToggleExpandModel,
  tokenColors,
}) => {
  const ledgerStyle = useMemo(() => getTrayLedgerContainerStyle(isDark), [isDark]);

  const maxModelTokens = useMemo(() => {
    if (modelBuckets.length === 0) return 0;
    return Math.max(0, ...modelBuckets.map((b) => b.total_tokens ?? 0));
  }, [modelBuckets]);

  if (modelBuckets.length === 0) {
    return (
      <div
        className="flex-1 min-h-0 flex items-center justify-center text-center px-4 rounded-[12px]"
        style={ledgerStyle}
      >
        <span className="text-[11.5px] text-[var(--studio-text-secondary)] leading-relaxed">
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
    <div
      className="min-h-0 max-h-full rounded-[12px] overflow-hidden flex flex-col"
      style={ledgerStyle}
    >
      <div className="min-h-0 overflow-y-auto divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)] select-text">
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

          const sharePct =
            maxModelTokens > 0 && modelTokens > 0
              ? Math.min(100, Math.max(5, Math.round((modelTokens / maxModelTokens) * 100)))
              : 0;

          const modelIdClean = (b.id || b.display_name || '--').replace(/^models\//i, '');

          const rowBg = isExpanded
            ? isDark
              ? 'color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-primary) 7%, transparent)'
            : 'transparent';

          return (
            <div
              key={cardKey}
              onClick={() => onToggleExpandModel(isExpanded ? null : cardKey)}
              className="transition-colors cursor-pointer group hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_6%,transparent)]"
              style={{ background: rowBg }}
            >
              {/* 主行：#排名 + 完整模型名 | 总 Tokens (K/M/B) | 折算成本（调用次数下沉至点击展开详情，最大化模型名显示空间） */}
              <div className="px-3 pt-1.5 pb-1.5 flex flex-col gap-1">
                <div className="flex items-center gap-2 min-w-0">
                  <span
                    className="w-5 shrink-0 font-mono text-[11px] font-bold tabular-nums"
                    style={{
                      color:
                        idx === 0
                          ? 'var(--studio-text-accent)'
                          : 'var(--studio-text-secondary)',
                    }}
                  >
                    #{idx + 1}
                  </span>

                  <span
                    className="flex-1 min-w-0 font-mono text-[11.5px] font-semibold text-[var(--studio-text-primary)] truncate"
                    title={b.display_name || b.id}
                  >
                    {modelIdClean}
                  </span>

                  <span
                    title={
                      isEn
                        ? `${formatCount(b.calls ?? 0)} requests`
                        : `${formatCount(b.calls ?? 0)} 次调用`
                    }
                    className="shrink-0 font-mono text-[11px] text-[var(--studio-text-secondary)] tabular-nums whitespace-nowrap"
                  >
                    {compactTokens(modelTokens)}
                  </span>

                  <div className="w-[62px] shrink-0 font-mono text-[11.5px] tabular-nums text-right whitespace-nowrap">
                    {isUnpriced ? (
                      <span className="text-[11px] font-sans text-[var(--studio-text-secondary)]">
                        {isEn ? 'N/A' : '未定价'}
                      </span>
                    ) : (
                      <span className="font-semibold text-[var(--studio-text-primary)]">
                        {costPrefix}¥{formatCnyAmount(cnyVal)}
                      </span>
                    )}
                  </div>
                </div>

                {/* 相对消耗占比微条（2.5px） */}
                {sharePct > 0 && (
                  <div
                    className="ml-7 h-[2.5px] rounded-full overflow-hidden"
                    style={{
                      background: isDark ? 'rgba(255,255,255,0.07)' : 'rgba(15,23,42,0.06)',
                    }}
                  >
                    <div
                      className="h-full rounded-full transition-all"
                      style={{
                        width: `${sharePct}%`,
                        backgroundColor:
                          idx === 0
                            ? 'var(--md-sys-color-primary)'
                            : 'color-mix(in srgb, var(--md-sys-color-primary) 58%, transparent)',
                      }}
                    />
                  </div>
                )}
              </div>

              {/* 点击原地平滑展开：Grid 高度展开 + 左侧 2px 主题色导轨自上而下延伸 */}
              <div
                aria-hidden={!isExpanded}
                className={`grid transition-[grid-template-rows,opacity] duration-200 ease-out motion-reduce:transition-none ${
                  isExpanded ? 'grid-rows-[1fr] opacity-100' : 'grid-rows-[0fr] opacity-0 pointer-events-none'
                }`}
              >
                <div className={`overflow-hidden ${isExpanded ? 'visible' : 'invisible'}`}>
                  <div className="px-3 pb-2.5 pt-0.5 select-text">
                    <div className="relative pl-2.5 py-1 space-y-1.5 text-[11px] leading-snug">
                      <span
                        aria-hidden="true"
                        className={`pointer-events-none absolute left-0 top-0.5 bottom-0.5 w-[2px] rounded-full origin-top transition-transform duration-200 ease-out motion-reduce:transition-none ${
                          isExpanded ? 'scale-y-100' : 'scale-y-0'
                        }`}
                        style={{ backgroundColor: 'var(--md-sys-color-primary)' }}
                      />

                      <div className="flex items-center justify-between gap-2 text-[var(--studio-text-secondary)]">
                        <span className="truncate font-medium">
                          {isEn
                            ? `${formatCount(b.calls ?? 0)} reqs`
                            : `${formatCount(b.calls ?? 0)} 次调用`}
                          {b.display_name && b.display_name !== modelIdClean
                            ? ` · ${b.display_name}`
                            : ''}
                        </span>
                        <div className="flex items-center gap-2 shrink-0 font-mono tabular-nums">
                          {!isUnpriced && (
                            <span>${formatUsdAmount(usdVal)}</span>
                          )}
                          {cachePct !== null && cachePct > 0 && (
                            <span
                              className="font-sans font-semibold"
                              style={{ color: 'var(--studio-text-success, #064E3B)' }}
                            >
                              {copy.dispatch.cacheBadge(cachePct)}
                            </span>
                          )}
                        </div>
                      </div>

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
                              className="h-full min-w-[4px] border-r border-[var(--md-sys-color-surface)] last:border-r-0"
                            />
                          )}
                          {cacheReadTokens > 0 && (
                            <div
                              style={{
                                width: `${(cacheReadTokens / modelTokens) * 100}%`,
                                backgroundColor: tokenColors.cacheRead,
                              }}
                              className="h-full min-w-[4px] border-r border-[var(--md-sys-color-surface)] last:border-r-0"
                            />
                          )}
                          {outputTokens > 0 && (
                            <div
                              style={{
                                width: `${(outputTokens / modelTokens) * 100}%`,
                                backgroundColor: tokenColors.output,
                              }}
                              className="h-full min-w-[4px] border-r border-[var(--md-sys-color-surface)] last:border-r-0"
                            />
                          )}
                          {reasoningTokens > 0 && (
                            <div
                              style={{
                                width: `${(reasoningTokens / modelTokens) * 100}%`,
                                backgroundColor: tokenColors.reasoning,
                              }}
                              className="h-full min-w-[4px] border-r border-[var(--md-sys-color-surface)] last:border-r-0"
                            />
                          )}
                          {unattributedTokens > 0 && (
                            <div
                              style={{
                                width: `${(unattributedTokens / modelTokens) * 100}%`,
                                backgroundColor: tokenColors.unattributed,
                              }}
                              className="h-full min-w-[4px] last:border-r-0"
                            />
                          )}
                        </div>
                      )}

                      <div className="flex items-center justify-between gap-1 text-[11px] tabular-nums">
                        <span className="inline-flex items-center gap-1 whitespace-nowrap">
                          <span
                            className="w-1.5 h-1.5 rounded-full shrink-0"
                            style={{ backgroundColor: tokenColors.input }}
                          />
                          <span className="text-[var(--studio-text-secondary)]">
                            {isEn ? 'In' : '输入'}
                          </span>
                          <span className="font-mono font-semibold text-[var(--studio-text-primary)]">
                            {compactTokens(inputTokens)}
                          </span>
                        </span>

                        <span className="inline-flex items-center gap-1 whitespace-nowrap">
                          <span
                            className="w-1.5 h-1.5 rounded-full shrink-0"
                            style={{ backgroundColor: tokenColors.cacheRead }}
                          />
                          <span className="text-[var(--studio-text-secondary)]">
                            {isEn ? 'Hit' : '缓存'}
                          </span>
                          <span className="font-mono font-semibold text-[var(--studio-text-primary)]">
                            {compactTokens(cacheReadTokens)}
                          </span>
                        </span>

                        <span className="inline-flex items-center gap-1 whitespace-nowrap">
                          <span
                            className="w-1.5 h-1.5 rounded-full shrink-0"
                            style={{ backgroundColor: tokenColors.output }}
                          />
                          <span className="text-[var(--studio-text-secondary)]">
                            {isEn ? 'Out' : '输出'}
                          </span>
                          <span className="font-mono font-semibold text-[var(--studio-text-primary)]">
                            {compactTokens(outputTokens)}
                          </span>
                        </span>

                        <span className="inline-flex items-center gap-1 whitespace-nowrap">
                          <span
                            className="w-1.5 h-1.5 rounded-full shrink-0"
                            style={{ backgroundColor: tokenColors.reasoning }}
                          />
                          <span className="text-[var(--studio-text-secondary)]">
                            {isEn ? 'Think' : '思考'}
                          </span>
                          <span className="font-mono font-semibold text-[var(--studio-text-primary)]">
                            {compactTokens(reasoningTokens)}
                          </span>
                        </span>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
};
