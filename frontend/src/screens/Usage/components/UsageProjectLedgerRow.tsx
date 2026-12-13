import React, { useMemo } from 'react';
import { ArrowUpRight, ChevronRight, Folder, FolderOpen } from 'lucide-react';
import type { UsageProjectBucket, UsageSessionBucket } from '../../../types/ipc';
import { formatCount, formatTokens } from '../../../domain/usage/usageNumberFormatter';
import {
  formatCurrencyAmount,
  hasVisibleCurrencyAmount,
  shortSessionIdLabel,
  sortSessionBuckets,
  usageEntityMetricValue,
  type UsageCurrency,
  type UsageModelSortKey,
} from '../../../domain/usage/usageWorkbench';
import { StudioAnimatedCounter } from './StudioAnimatedCounter';
import { UsageTokenBreakdownStrip } from './UsageTokenBreakdownStrip';
import { WorkspacePathBar } from '../../../components/shared/WorkspacePathActions';
import { useTranslation } from '../../../i18n';

// 精确适配 1360×760 左栏内宽：排名 / 项目 / 占比 / 会话 / 调用 / Token / 费用 / 缓存节省
export const PROJECT_LEDGER_GRID_COLS =
  'grid-cols-[36px_minmax(124px,1.65fr)_minmax(44px,0.58fr)_38px_46px_80px_66px_66px]';

function ProjectExpandedDetail({
  bucket,
  projectSessions,
  sortBy,
  currency,
  cnyRate,
  isDark,
  isEnglish,
  onNavigateToSession,
}: {
  bucket: UsageProjectBucket;
  projectSessions: UsageSessionBucket[];
  sortBy: UsageModelSortKey;
  currency: UsageCurrency;
  cnyRate: number;
  isDark: boolean;
  isEnglish: boolean;
  onNavigateToSession?: (sessionId: string) => void;
}) {
  const { s } = useTranslation();
  const topSessions = useMemo(
    () => sortSessionBuckets(projectSessions, sortBy).slice(0, 4),
    [projectSessions, sortBy],
  );

  return (
    <div
      className="mx-3 mb-2.5 mt-0.5 rounded-xl border px-3.5 py-2.5 space-y-2"
      style={{
        backgroundColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container-low) 88%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 55%, var(--md-sys-color-surface-container-lowest))',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
      }}
    >
      <WorkspacePathBar
        workspacePath={bucket.workspace_path}
        fallbackText={s.usageWbProjectUnassignedHint}
      />

      <UsageTokenBreakdownStrip bucket={bucket} isDark={isDark} isEnglish={isEnglish} />

      {topSessions.length > 0 && (
        <div
          className="pt-2 border-t space-y-1"
          style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 45%, transparent)' }}
        >
          <div className="text-[11px] font-medium text-[var(--studio-text-muted)]">
            {s.usageWbProjectTopSessions}
          </div>
          {topSessions.map((sess) => {
            const title = sess.title || `${s.usageWbSessionUntitled} · ${shortSessionIdLabel(sess.id)}`;
            const costAmount = (sess.cost_usd ?? 0) * (currency === 'cny' ? cnyRate : 1);
            const showCost = sess.pricing_matched && costAmount > 0;
            const prefix = sess.cost_lower_bound ? '≈' : '';
            return (
              <div
                key={`${sess.source}:${sess.id}`}
                className="flex items-center justify-between gap-2 text-[11px] py-0.5"
              >
                <span className="truncate text-[var(--studio-text-primary)] min-w-0 flex-1" title={title}>
                  {title}
                </span>
                <span className="font-mono tabular-nums text-[var(--studio-text-muted)] shrink-0">
                  {formatTokens(sess.total_tokens ?? 0, isEnglish)}
                </span>
                <span className="font-mono font-semibold tabular-nums text-[var(--studio-text-primary)] shrink-0 min-w-[54px] text-right">
                  {showCost ? `${prefix}${formatCurrencyAmount(costAmount, currency)}` : '—'}
                </span>
                {onNavigateToSession && (
                  <button
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation();
                      onNavigateToSession(sess.id);
                    }}
                    title={s.usageWbSessionOpenAction}
                    className="p-0.5 rounded text-[var(--studio-text-muted)] hover:text-[var(--studio-text-accent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] transition-colors cursor-pointer shrink-0"
                  >
                    <ArrowUpRight size={12} />
                  </button>
                )}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}

export interface UsageProjectLedgerRowProps {
  bucket: UsageProjectBucket;
  projectSessions: UsageSessionBucket[];
  index: number;
  maxMetric: number;
  sortBy: UsageModelSortKey;
  currency: UsageCurrency;
  cnyRate: number;
  isDark: boolean;
  isEnglish: boolean;
  isExpanded: boolean;
  onToggleExpand: () => void;
  onNavigateToSession?: (sessionId: string) => void;
}

function ProjectMetricCells({
  bucket,
  index,
  sharePct,
  currency,
  cnyRate,
  isEnglish,
}: {
  bucket: UsageProjectBucket;
  index: number;
  sharePct: number;
  currency: UsageCurrency;
  cnyRate: number;
  isEnglish: boolean;
}) {
  const costAmount = Math.max(0, bucket.cost_usd ?? 0) * (currency === 'cny' ? cnyRate : 1);
  const savingsAmount = Math.max(0, bucket.savings_usd ?? 0) * (currency === 'cny' ? cnyRate : 1);
  const showSavings = bucket.pricing_matched && hasVisibleCurrencyAmount(savingsAmount, currency);
  const costPrefix = bucket.cost_lower_bound ? '≈' : '';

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

      <span className="text-right font-mono tabular-nums text-[var(--studio-text-secondary)]">
        <StudioAnimatedCounter value={bucket.session_count ?? 0} format={formatCount} />
      </span>

      <span className="text-right font-mono tabular-nums text-[var(--studio-text-secondary)]">
        <StudioAnimatedCounter value={bucket.calls ?? 0} format={formatCount} />
      </span>

      <span className="text-right font-mono tabular-nums text-[var(--studio-text-secondary)] whitespace-nowrap">
        <StudioAnimatedCounter value={bucket.total_tokens ?? 0} format={(v) => formatTokens(v, isEnglish)} />
      </span>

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

export const UsageProjectLedgerRow: React.FC<UsageProjectLedgerRowProps> = ({
  bucket,
  projectSessions,
  index,
  maxMetric,
  sortBy,
  currency,
  cnyRate,
  isDark,
  isEnglish,
  isExpanded,
  onToggleExpand,
  onNavigateToSession,
}) => {
  const { s } = useTranslation();
  const isUnassigned = !bucket.workspace_path;
  const displayName = bucket.name || s.usageWbProjectUnassigned;
  const metricVal = usageEntityMetricValue(bucket, sortBy);
  const sharePct = maxMetric > 0 && metricVal > 0 ? Math.max(8, Math.min(100, (metricVal / maxMetric) * 100)) : 0;

  return (
    <div
      className="transition-colors"
      style={{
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
        className={`group grid ${PROJECT_LEDGER_GRID_COLS} items-center gap-2 px-3.5 py-2.5 text-xs transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_3.5%,transparent)] cursor-pointer outline-none focus-visible:ring-1 focus-visible:ring-[var(--md-sys-color-primary)]`}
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

        <div className="min-w-0 flex items-center gap-1.5" title={bucket.workspace_path || displayName}>
          {isUnassigned ? (
            <Folder size={13} className="shrink-0 text-[var(--studio-text-muted)]" />
          ) : (
            <FolderOpen size={13} className="shrink-0 text-[var(--studio-text-accent)] opacity-85" />
          )}
          <span
            className={`truncate font-semibold transition-colors ${
              isUnassigned
                ? 'text-[var(--studio-text-secondary)]'
                : 'text-[var(--studio-text-primary)] group-hover:text-[var(--studio-text-accent)]'
            }`}
          >
            {displayName}
          </span>
        </div>

        <ProjectMetricCells
          bucket={bucket}
          index={index}
          sharePct={sharePct}
          currency={currency}
          cnyRate={cnyRate}
          isEnglish={isEnglish}
        />
      </div>

      <div
        className="grid transition-[grid-template-rows,opacity] duration-200 ease-out"
        style={{ gridTemplateRows: isExpanded ? '1fr' : '0fr', opacity: isExpanded ? 1 : 0 }}
      >
        <div className="overflow-hidden">
          {isExpanded && (
            <ProjectExpandedDetail
              bucket={bucket}
              projectSessions={projectSessions}
              sortBy={sortBy}
              currency={currency}
              cnyRate={cnyRate}
              isDark={isDark}
              isEnglish={isEnglish}
              onNavigateToSession={onNavigateToSession}
            />
          )}
        </div>
      </div>
    </div>
  );
};
