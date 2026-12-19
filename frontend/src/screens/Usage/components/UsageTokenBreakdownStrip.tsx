import React, { useMemo } from 'react';
import { formatTokens } from '../../../domain/usage/usageNumberFormatter';
import {
  extractBucketDimensions,
  formatSharePercent,
  type TokenBreakdownLike,
} from '../../../domain/usage/usageWorkbench';
import { dimensionLabel, usageSpectrumColors } from '../../../domain/usage/usageTokens';
import { StudioAnimatedCounter } from './StudioAnimatedCounter';
import { useTranslation } from '../../../i18n';

interface UsageTokenBreakdownStripProps {
  bucket: TokenBreakdownLike;
  isDark: boolean;
  isEnglish: boolean;
}

/**
 * 复用型 Token 构成光谱条 + 非零维度图例（用于模型、项目、会话展开抽屉）。
 */
export const UsageTokenBreakdownStrip: React.FC<UsageTokenBreakdownStripProps> = ({
  bucket,
  isDark,
  isEnglish,
}) => {
  const { s } = useTranslation();
  const colors = useMemo(() => usageSpectrumColors(isDark), [isDark]);
  const dims = useMemo(() => extractBucketDimensions(bucket).filter((d) => d.tokens > 0), [bucket]);

  if (dims.length === 0) return null;

  return (
    <>
      <div
        className="h-2 w-full rounded-full overflow-hidden flex gap-0.5"
        style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-on-surface) 7%, transparent)' }}
      >
        {dims.map((d) => (
          <div
            key={d.key}
            className="h-full min-w-[4px] first:rounded-l-full last:rounded-r-full transition-[width] duration-300 ease-out"
            style={{ width: `${d.ratio * 100}%`, backgroundColor: colors[d.key] }}
            title={`${dimensionLabel(d.key, s)}: ${formatTokens(d.tokens, isEnglish)} (${formatSharePercent(d.ratio, d.tokens)})`}
          />
        ))}
      </div>

      <div className="flex items-center flex-wrap gap-x-4 gap-y-1 text-[11px]">
        {dims.map((d) => (
          <span key={d.key} className="inline-flex items-center gap-1.5">
            <span className="w-2 h-2 rounded-full shrink-0" style={{ backgroundColor: colors[d.key] }} />
            <span className="text-[var(--studio-text-secondary)]">{dimensionLabel(d.key, s)}</span>
            <StudioAnimatedCounter
              value={d.tokens}
              className="font-mono font-semibold tabular-nums text-[var(--studio-text-primary)]"
              format={(v) => formatTokens(v, isEnglish)}
            />
            <StudioAnimatedCounter
              value={d.ratio}
              round={false}
              className="font-mono tabular-nums text-[var(--studio-text-muted)]"
              format={(v) => formatSharePercent(v, v > 0 ? 1 : 0)}
            />
          </span>
        ))}
      </div>
    </>
  );
};
