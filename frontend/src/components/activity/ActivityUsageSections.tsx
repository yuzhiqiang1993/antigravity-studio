import React from 'react';
import type { ActivityLog } from '../../types';
import { formatCompactTokens } from '../../domain/model/contextWindow';
import { ContextUsageCardBody } from '../shared/ContextUsageIndicator';
import { TEXT_TERTIARY, formatTokens } from '../../domain/activity/activityDetailHelpers';
import { SectionCard, MetricTile, DetailRow } from './ActivityDetailPrimitives';
import { type resolveActivityTokenMetrics } from '../../domain/activity/activityDetailHelpers';

/** 4. Token 消耗明细板块 */
export const ActivityTokenSection: React.FC<{
  log: ActivityLog;
  tokenMetrics: ReturnType<typeof resolveActivityTokenMetrics>;
  label: (key: string, fallback: string) => string;
}> = ({ log, tokenMetrics, label }) => {
  const {
    displayTotalTokens,
    displayContextTokens,
    resolvedContextUsage,
    modelContextWindow,
    contextUsagePercent,
    hasTokenInfo,
    cacheHitRate,
  } = tokenMetrics;

  if (!hasTokenInfo) return null;

  return (
    <SectionCard title={label('activityDetailTokenSection', 'Token 消耗明细')}>
      <div className="grid grid-cols-3 gap-2">
        {displayContextTokens != null && (
          <MetricTile
            label={label('activityDetailContextTokens', '上下文 (Ctx)')}
            value={
              contextUsagePercent != null && modelContextWindow != null && modelContextWindow > 0
                ? `${formatTokens(displayContextTokens)} (${contextUsagePercent.toFixed(1)}% / ${formatCompactTokens(modelContextWindow)})`
                : formatTokens(displayContextTokens)
            }
            emphasis
          />
        )}
        <MetricTile label={label('activityDetailPromptTokens', '输入 (Prompt)')} value={formatTokens(log.input_tokens)} />
        <MetricTile
          label={label('activityDetailCompletionTokens', '输出 (Completion)')}
          value={formatTokens(log.output_tokens)}
        />
        <MetricTile
          label={label('activityDetailTotalTokens', '总计 (Total)')}
          value={formatTokens(displayTotalTokens)}
          emphasis={displayContextTokens == null}
        />
      </div>
      {resolvedContextUsage && (
        <div className="mt-2 pt-3 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)]">
          <ContextUsageCardBody usage={resolvedContextUsage} embedded />
          {!!resolvedContextUsage.compressionThreshold && (
            <DetailRow
              name={label('policyCheckpoint', '压缩预备线')}
              value={formatTokens(resolvedContextUsage.compressionThreshold)}
            />
          )}
        </div>
      )}
      {(log.reasoning_tokens != null ||
        log.cache_read_tokens != null ||
        log.cache_write_tokens != null ||
        log.unattributed_tokens != null ||
        cacheHitRate != null) && (
        <div className="grid grid-cols-3 gap-2">
          <MetricTile
            label={label('activityDetailReasoningTokens', '推理 (Thinking)')}
            value={formatTokens(log.reasoning_tokens)}
          />
          <MetricTile
            label={label('activityDetailCacheReadTokens', '缓存读取 (Read)')}
            value={log.cache_read_tokens == null && !log.is_official_passthrough
              ? label('activityCacheUnreported', '上游未回报')
              : formatTokens(log.cache_read_tokens)}
          />
          {log.cache_write_tokens != null && (
            <MetricTile label={label('activityCacheWriteLabel', '缓存写入')} value={formatTokens(log.cache_write_tokens)} />
          )}
          {log.unattributed_tokens != null && (
            <MetricTile
              label={label('activityDetailUnattributedTokens', '未归因')}
              value={formatTokens(log.unattributed_tokens)}
            />
          )}
          {cacheHitRate != null && (
            <MetricTile
              label={label('activityDetailCacheHitRate', '缓存命中率')}
              value={`${cacheHitRate.toFixed(1)}%`}
              tone="var(--studio-text-accent, #075985)"
            />
          )}
        </div>
      )}
    </SectionCard>
  );
};

/** 5. 估算费用板块 */
export const ActivityCostSection: React.FC<{
  tokenMetrics: ReturnType<typeof resolveActivityTokenMetrics>;
  label: (key: string, fallback: string) => string;
}> = ({ tokenMetrics, label }) => {
  const { cost, savingsUsd, cacheHitRate } = tokenMetrics;
  if (!cost) return null;

  return (
    <SectionCard title={label('activityCostLabel', '估算费用')}>
      <div className="grid grid-cols-3 gap-2">
        <MetricTile
          label={label('activityCostLabel', '估算费用')}
          value={cost.label}
          tone="var(--studio-text-warning, #78350F)"
        />
        {savingsUsd != null && savingsUsd > 0 && (
          <MetricTile
            label={label('activityDetailSavings', '缓存节省')}
            value={savingsUsd < 0.001 ? '<$0.001' : `≈$${savingsUsd.toFixed(3)}`}
            tone="var(--studio-text-success, #064E3B)"
          />
        )}
        {cacheHitRate != null && (
          <MetricTile
            label={label('activityDetailCacheHitRate', '缓存命中率')}
            value={`${cacheHitRate.toFixed(1)}%`}
          />
        )}
      </div>
      <p className="text-[10px] leading-relaxed" style={{ color: TEXT_TERTIARY }}>
        {cost.tooltip}
      </p>
    </SectionCard>
  );
};
