import React from 'react';
import type { I18nDictionary } from '../../../i18n';
import type { DailyUsageBucket } from '../../../types/ipc';
import { formatCount, formatUsdAmount } from '../../../domain/usage/usageNumberFormatter';
import { TooltipTokens } from '../../../domain/usage/usageTokens';

export interface UsageTrendTooltipProps {
  bucket: DailyUsageBucket;
  left: number;
  arrowOffset: number;
  s: I18nDictionary;
}

export const UsageTrendTooltip: React.FC<UsageTrendTooltipProps> = ({
  bucket,
  left,
  arrowOffset,
  s,
}) => (
  <div
    className="pointer-events-none absolute z-50 flex flex-col transition-all duration-75 select-none"
    style={{
      left: `${left}px`,
      top: 8,
      width: TooltipTokens.width,
    }}
  >
    <div
      className="rounded-lg border px-3 py-2 shadow-2xl backdrop-blur-md"
      style={{
        backgroundColor: TooltipTokens.backgroundColor,
        borderColor: TooltipTokens.borderColor,
      }}
    >
      <div className="text-[12px] font-bold text-white border-b border-white/10 pb-1 mb-1.5 flex items-center justify-between">
        <span>{bucket.date}</span>
      </div>

      <div className="space-y-1 text-[11px]">
        {bucket.cost_usd != null && bucket.cost_usd > 0 && (
          <div className="flex items-center justify-between gap-2">
            <span className="text-slate-300">{s.usageKnownCostTitle}:</span>
            <span className="font-mono font-semibold" style={{ color: TooltipTokens.costHighlightColor }}>
              ${formatUsdAmount(bucket.cost_usd)}
            </span>
          </div>
        )}
        <div className="flex items-center justify-between">
          <span className="text-slate-300">{s.usageKpiTotalTokensTitle}:</span>
          <span className="font-mono font-bold" style={{ color: TooltipTokens.tokenHighlightColor }}>
            {formatCount(bucket.total_tokens ?? 0)}
          </span>
        </div>

        <div className="flex items-center justify-between">
          <span className="text-slate-300">{s.usageKpiCallsTitle}:</span>
          <span className="font-mono text-white">
            {formatCount(bucket.call_count)}
          </span>
        </div>

        {(bucket.total_tokens ?? 0) > 0 && (
          <div className="pt-1 mt-1 border-t border-white/10 space-y-0.5 text-[11px]">
            <div className="flex items-center justify-between">
              <span className="text-slate-300">{s.usageUncachedInputLabel}:</span>
              <span className="font-mono text-white/95">
                {formatCount(bucket.input_tokens ?? 0)}
              </span>
            </div>

            {(bucket.cache_write_tokens ?? 0) > 0 && (
              <div className="flex items-center justify-between">
                <span className="text-slate-300">{s.usageTokenCacheWrite}:</span>
                <span className="font-mono text-white/95">{formatCount(bucket.cache_write_tokens)}</span>
              </div>
            )}
            <div className="flex items-center justify-between">
              <span className="text-slate-300">{s.usageTokenCacheRead}:</span>
              <span className="font-mono text-white/95">
                {formatCount(bucket.cache_tokens ?? 0)}
              </span>
            </div>

            <div className="flex items-center justify-between">
              <span className="text-slate-300">{s.usageTokenModelOutput}:</span>
              <span className="font-mono text-white/95">
                {formatCount(bucket.output_tokens ?? 0)}
              </span>
            </div>

            {(bucket.reasoning_tokens ?? 0) > 0 && (
              <div className="flex items-center justify-between">
                <span className="text-slate-300">{s.usageTokenThinking}:</span>
                <span className="font-mono text-white/95">
                  {formatCount(bucket.reasoning_tokens ?? 0)}
                </span>
              </div>
            )}
            {(bucket.unattributed_tokens ?? 0) > 0 && (
              <div className="flex items-center justify-between">
                <span className="text-slate-300">{s.usageTokenUnattributed}:</span>
                <span className="font-mono text-white/95">{formatCount(bucket.unattributed_tokens)}</span>
              </div>
            )}
          </div>
        )}
      </div>
    </div>

    <svg
      width={TooltipTokens.arrowWidth}
      height={TooltipTokens.arrowHeight}
      style={{ marginLeft: `${arrowOffset}px`, marginTop: -1 }}
      className="shrink-0"
    >
      <polygon
        points={`0,0 ${TooltipTokens.arrowWidth},0 ${TooltipTokens.arrowWidth / 2},${TooltipTokens.arrowHeight}`}
        fill={TooltipTokens.backgroundColor}
      />
    </svg>
  </div>
);
