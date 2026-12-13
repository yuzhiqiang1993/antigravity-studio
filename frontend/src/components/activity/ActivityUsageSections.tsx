import React from 'react';
import type { I18nDictionary } from '../../i18n';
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
  s: I18nDictionary;
}> = ({ log, tokenMetrics, s }) => {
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
    <SectionCard title={s.activityDetailTokenSection}>
      <div className="grid grid-cols-3 gap-2">
        {displayContextTokens != null && (
          <MetricTile
            label={s.activityDetailContextTokens}
            value={
              contextUsagePercent != null && modelContextWindow != null && modelContextWindow > 0
                ? `${formatTokens(displayContextTokens)} (${contextUsagePercent.toFixed(1)}% / ${formatCompactTokens(modelContextWindow)})`
                : formatTokens(displayContextTokens)
            }
            emphasis
          />
        )}
        <MetricTile label={s.activityDetailPromptTokens} value={formatTokens(log.input_tokens)} />
        <MetricTile
          label={s.activityDetailCompletionTokens}
          value={formatTokens(log.output_tokens)}
        />
        <MetricTile
          label={s.activityDetailTotalTokens}
          value={formatTokens(displayTotalTokens)}
          emphasis={displayContextTokens == null}
        />
      </div>
      {resolvedContextUsage && (
        <div className="mt-2 pt-3 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)]">
          <ContextUsageCardBody usage={resolvedContextUsage} embedded />
          {!!resolvedContextUsage.compressionThreshold && (
            <DetailRow
              name={s.policyCheckpoint}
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
            label={s.activityDetailReasoningTokens}
            value={formatTokens(log.reasoning_tokens)}
          />
          <MetricTile
            label={s.activityDetailCacheReadTokens}
            value={log.cache_read_tokens == null && !log.is_official_passthrough
              ? s.activityCacheUnreported
              : formatTokens(log.cache_read_tokens)}
          />
          {log.cache_write_tokens != null && (
            <MetricTile label={s.activityCacheWriteLabel} value={formatTokens(log.cache_write_tokens)} />
          )}
          {log.unattributed_tokens != null && (
            <MetricTile
              label={s.activityDetailUnattributedTokens}
              value={formatTokens(log.unattributed_tokens)}
            />
          )}
          {cacheHitRate != null && (
            <MetricTile
              label={s.activityDetailCacheHitRate}
              value={`${cacheHitRate.toFixed(1)}%`}
              tone="var(--studio-text-accent)"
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
  s: I18nDictionary;
}> = ({ tokenMetrics, s }) => {
  const { cost, savingsUsd, cacheHitRate } = tokenMetrics;
  if (!cost) return null;

  return (
    <SectionCard title={s.activityCostLabel}>
      <div className="grid grid-cols-3 gap-2">
        <MetricTile
          label={s.activityCostLabel}
          value={cost.label}
          tone="var(--studio-text-warning)"
        />
        {savingsUsd != null && savingsUsd > 0 && (
          <MetricTile
            label={s.activityDetailSavings}
            value={savingsUsd < 0.001 ? '<$0.001' : `≈$${savingsUsd.toFixed(3)}`}
            tone="var(--studio-text-success)"
          />
        )}
        {cacheHitRate != null && (
          <MetricTile
            label={s.activityDetailCacheHitRate}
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
