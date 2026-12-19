import { LedgerRow, LedgerActivity, LedgerAmounts } from './UsageLedgerCells';
import React, { useMemo } from 'react';
import { ArrowUpRight, Folder, FolderOpen } from 'lucide-react';
import type { UsageProjectBucket, UsageSessionBucket } from '../../../types/ipc';
import { formatTokens } from '../../../domain/usage/usageNumberFormatter';
import {
  formatCurrencyAmount,
  shortSessionIdLabel,
  sortSessionBuckets,
  type UsageCurrency,
  type UsageModelSortKey,
} from '../../../domain/usage/usageWorkbench';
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

interface UsageProjectLedgerRowProps {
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

  return (
    <LedgerRow
      gridCols={PROJECT_LEDGER_GRID_COLS}
      index={index}
      isDark={isDark}
      isExpanded={isExpanded}
      onToggleExpand={onToggleExpand}
      details={isExpanded && (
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
    >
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
      <LedgerActivity
        bucket={bucket}
        index={index}
        maxMetric={maxMetric}
        sortBy={sortBy}
        isEnglish={isEnglish}
        sessions={bucket.session_count ?? 0}
      />
      <LedgerAmounts bucket={bucket} currency={currency} cnyRate={cnyRate} />
    </LedgerRow>
  );
};
