import { LedgerRow, LedgerActivity, LedgerAmounts } from './UsageLedgerCells';
import React from 'react';
import { ArrowUpRight } from 'lucide-react';
import { usageSourceLabel, UsageSourceIcon } from './usageSources';
import type { UsageSessionBucket } from '../../../types/ipc';
import { readableModelName } from '../../../domain/model/modelDisplayName';
import {
  formatUsageTimestampBrief,
  shortSessionIdLabel,
  type UsageCurrency,
  type UsageModelSortKey,
} from '../../../domain/usage/usageWorkbench';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { UsageTokenBreakdownStrip } from './UsageTokenBreakdownStrip';
import { WorkspacePathBar } from '../../../components/shared/WorkspacePathActions';
import { useTranslation } from '../../../i18n';

// 精确适配 1360×760 左栏内宽：排名 / 会话 / 占比 / 调用 / Token / 费用 / 缓存节省 / 打开
export const SESSION_LEDGER_GRID_COLS =
  'grid-cols-[36px_minmax(144px,1.9fr)_minmax(44px,0.58fr)_46px_80px_66px_66px_24px]';

function SessionExpandedDetail({
  bucket,
  isDark,
  isEnglish,
  onNavigateToSession,
}: {
  bucket: UsageSessionBucket;
  isDark: boolean;
  isEnglish: boolean;
  onNavigateToSession?: (sessionId: string) => void;
}) {
  const { s, t } = useTranslation();
  const fullTitle = bucket.title || s.usageWbSessionUntitled;
  const primaryModel = bucket.primary_model_id
    ? readableModelName(bucket.primary_model_id, bucket.primary_model_name ?? '', null)
    : '';
  const timeText = formatUsageTimestampBrief(bucket.last_active_ms, isEnglish);
  const metaParts = [
    usageSourceLabel(bucket.source, s),
    primaryModel,
    bucket.model_count > 1 ? t('usageWbSessionModelCount', { count: bucket.model_count }) : '',
    timeText,
  ].filter(Boolean);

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
      <div className="flex items-start justify-between gap-3 flex-wrap">
        <div className="min-w-0 flex-1 space-y-0.5">
          <div className="text-xs font-semibold text-[var(--studio-text-primary)] break-words leading-snug">
            {fullTitle}
          </div>
          <div className="text-[11px] text-[var(--studio-text-secondary)] flex items-center flex-wrap gap-x-1.5 gap-y-0.5">
            <span>{metaParts.join(' · ')}</span>
            <span className="font-mono text-[var(--studio-text-muted)]">({shortSessionIdLabel(bucket.id)})</span>
          </div>
          {bucket.workspace_path && (
            <WorkspacePathBar workspacePath={bucket.workspace_path} />
          )}
        </div>

        {onNavigateToSession && (
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              onNavigateToSession(bucket.id);
            }}
            className="inline-flex items-center gap-1 rounded-lg border px-2.5 py-1 text-[11px] font-semibold transition-all active:scale-[0.97] cursor-pointer shrink-0"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 10%, transparent)',
              borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 32%, transparent)',
              color: 'var(--studio-text-accent)',
            }}
          >
            <span>{s.usageWbSessionOpenAction}</span>
            <ArrowUpRight size={11} />
          </button>
        )}
      </div>

      <UsageTokenBreakdownStrip bucket={bucket} isDark={isDark} isEnglish={isEnglish} />
    </div>
  );
}

interface UsageSessionLedgerRowProps {
  bucket: UsageSessionBucket;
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

export const UsageSessionLedgerRow: React.FC<UsageSessionLedgerRowProps> = ({
  bucket,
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
  const title = bucket.title || `${s.usageWbSessionUntitled} · ${shortSessionIdLabel(bucket.id)}`;
  const primaryModel = bucket.primary_model_id
    ? readableModelName(bucket.primary_model_id, bucket.primary_model_name ?? '', null)
    : '';
  const timeText = formatUsageTimestampBrief(bucket.last_active_ms, isEnglish);
  const subtitle = [bucket.workspace_name || s.usageWbProjectUnassigned, primaryModel, timeText]
    .filter(Boolean)
    .join(' · ');

  return (
    <LedgerRow
      gridCols={SESSION_LEDGER_GRID_COLS}
      index={index}
      isDark={isDark}
      isExpanded={isExpanded}
      onToggleExpand={onToggleExpand}
      compact
      details={isExpanded && (
        <SessionExpandedDetail
          bucket={bucket}
          isDark={isDark}
          isEnglish={isEnglish}
          onNavigateToSession={onNavigateToSession}
        />
      )}
    >
      <div className="min-w-0">
        <div className="flex items-center gap-1.5 min-w-0">
          <span
            className="shrink-0 text-[var(--studio-text-muted)]"
            title={usageSourceLabel(bucket.source, s)}
          >
            <UsageSourceIcon source={bucket.source} size={12} />
          </span>
          <span
            className="truncate font-semibold text-[var(--studio-text-primary)] group-hover:text-[var(--studio-text-accent)] transition-colors"
            title={title}
          >
            {title}
          </span>
        </div>
        {subtitle && (
          <div className="mt-0.5 text-[11px] text-[var(--studio-text-muted)] truncate pl-[18px]">
            {subtitle}
          </div>
        )}
      </div>
      <LedgerActivity
        bucket={bucket}
        index={index}
        maxMetric={maxMetric}
        sortBy={sortBy}
        isEnglish={isEnglish}
      />
      <LedgerAmounts bucket={bucket} currency={currency} cnyRate={cnyRate} />
      <div className="flex justify-end">
        {onNavigateToSession && (
          <StudioTooltip text={s.usageWbSessionOpenAction}>
            <button
              type="button"
              aria-label={s.usageWbSessionOpenAction}
              onClick={(e) => {
                e.stopPropagation();
                onNavigateToSession(bucket.id);
              }}
              className="p-1 rounded-md text-[var(--studio-text-muted)] opacity-60 group-hover:opacity-100 focus-visible:opacity-100 hover:text-[var(--studio-text-accent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] transition-all cursor-pointer"
            >
              <ArrowUpRight size={12} />
            </button>
          </StudioTooltip>
        )}
      </div>
    </LedgerRow>
  );
};
