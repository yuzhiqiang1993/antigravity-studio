import type { ReactNode } from 'react';
import { ChevronRight } from 'lucide-react';
import type { UsageModelBucket, UsageProjectBucket, UsageSessionBucket } from '../../../types/ipc';
import { formatCount, formatTokens } from '../../../domain/usage/usageNumberFormatter';
import {
  formatCurrencyAmount,
  hasVisibleCurrencyAmount,
  usageEntityMetricValue,
  type UsageCurrency,
  type UsageModelSortKey,
} from '../../../domain/usage/usageWorkbench';
import { StudioAnimatedCounter } from './StudioAnimatedCounter';

export function LedgerRow({ index, gridCols, isExpanded, onToggleExpand, isDark, opacity, compact, children, details }: {
  index: number;
  gridCols: string;
  isExpanded: boolean;
  onToggleExpand: () => void;
  isDark: boolean;
  opacity?: number;
  compact?: boolean;
  children: ReactNode;
  details: ReactNode;
}) {
  return (
    <div
      className="transition-colors"
      style={{
        opacity,
        backgroundColor: isExpanded
          ? isDark
            ? 'color-mix(in srgb, var(--md-sys-color-primary) 9%, transparent)'
            : 'color-mix(in srgb, var(--md-sys-color-primary) 4.5%, transparent)'
          : 'transparent',
      }}
    >
      <div
        role="button"
        tabIndex={0}
        aria-expanded={isExpanded}
        onClick={onToggleExpand}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            onToggleExpand();
          }
        }}
        className={`group grid ${gridCols} items-center gap-2 px-3.5 ${compact ? 'py-2' : 'py-2.5'} text-xs transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_3.5%,transparent)] cursor-pointer outline-none focus-visible:ring-1 focus-visible:ring-[var(--md-sys-color-primary)]`}
      >
        <span className="inline-flex items-center gap-0.5 font-mono text-[11px] font-bold tabular-nums">
          <ChevronRight
            size={12}
            className="shrink-0 text-[var(--studio-text-muted)] transition-transform duration-200 group-hover:text-[var(--studio-text-accent)]"
            style={{ transform: isExpanded ? 'rotate(90deg)' : 'rotate(0deg)' }}
          />
          <span style={{ color: index < 3 ? 'var(--studio-text-accent)' : 'var(--studio-text-muted)' }}>
            {index + 1}
          </span>
        </span>
        {children}
      </div>

      <div
        className="grid transition-[grid-template-rows,opacity] duration-200 ease-out"
        style={{ gridTemplateRows: isExpanded ? '1fr' : '0fr', opacity: isExpanded ? 1 : 0 }}
      >
        <div className="overflow-hidden">{isExpanded && details}</div>
      </div>
    </div>
  );
}

export function LedgerActivity({ bucket, index, maxMetric, sortBy, language, sessions }: {
  bucket: UsageModelBucket | UsageProjectBucket | UsageSessionBucket;
  index: number;
  maxMetric: number;
  sortBy: UsageModelSortKey;
  language: string;
  sessions?: number;
}) {
  const metricVal = usageEntityMetricValue(bucket, sortBy);
  const sharePct = maxMetric > 0 && metricVal > 0 ? Math.max(8, Math.min(100, (metricVal / maxMetric) * 100)) : 0;
  return (
    <>
      <div
        className="h-2 w-full rounded-full overflow-hidden"
        style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-on-surface) 7%, transparent)' }}
      >
        {sharePct > 0 && (
          <div
            className="h-full rounded-full transition-[width] duration-300 ease-out"
            style={{
              width: `${sharePct}%`,
              minWidth: 6,
              backgroundColor:
                index === 0
                  ? 'var(--md-sys-color-primary)'
                  : 'color-mix(in srgb, var(--md-sys-color-primary) 62%, transparent)',
            }}
          />
        )}
      </div>
      {sessions !== undefined && (
        <span className="text-right font-mono tabular-nums text-[var(--studio-text-secondary)]">
          <StudioAnimatedCounter value={sessions} format={(v) => formatCount(v, language)} />
        </span>
      )}
      <span className="text-right font-mono tabular-nums text-[var(--studio-text-secondary)]">
        <StudioAnimatedCounter value={bucket.calls ?? 0} format={(v) => formatCount(v, language)} />
      </span>

      <span className="text-right font-mono tabular-nums text-[var(--studio-text-secondary)] whitespace-nowrap">
        <StudioAnimatedCounter value={bucket.total_tokens ?? 0} format={(v) => formatTokens(v, language)} />
      </span>
    </>
  );
}

// 模型行还需处理本地覆盖和缺价提示，项目与会话直接使用后端的计价状态。
export function LedgerAmounts({ bucket, currency, cnyRate }: {
  bucket: UsageProjectBucket | UsageSessionBucket;
  currency: UsageCurrency;
  cnyRate: number;
}) {
  const costAmount = Math.max(0, bucket.cost_usd ?? 0) * (currency === 'cny' ? cnyRate : 1);
  const savingsAmount = Math.max(0, bucket.savings_usd ?? 0) * (currency === 'cny' ? cnyRate : 1);
  const showSavings = bucket.pricing_matched && hasVisibleCurrencyAmount(savingsAmount, currency);
  const costPrefix = bucket.cost_lower_bound ? '≈' : '';

  return (
    <>
      <span
        className="text-right font-mono font-semibold tabular-nums whitespace-nowrap"
        style={{
          color:
            bucket.pricing_matched && costAmount > 0
              ? 'var(--studio-text-primary)'
              : 'var(--studio-text-muted)',
        }}
      >
        {bucket.pricing_matched ? (
          <StudioAnimatedCounter
            value={costAmount}
            round={false}
            format={(v) => `${costPrefix}${formatCurrencyAmount(v, currency)}`}
          />
        ) : (
          '—'
        )}
      </span>

      <span
        className="text-right font-mono tabular-nums whitespace-nowrap"
        style={{
          color: showSavings ? 'var(--studio-text-success)' : 'var(--studio-text-muted)',
          fontWeight: showSavings ? 600 : 400,
        }}
      >
        {showSavings ? (
          <StudioAnimatedCounter
            value={savingsAmount}
            round={false}
            format={(v) => `-${formatCurrencyAmount(v, currency)}`}
          />
        ) : (
          '—'
        )}
      </span>
    </>
  );
}
