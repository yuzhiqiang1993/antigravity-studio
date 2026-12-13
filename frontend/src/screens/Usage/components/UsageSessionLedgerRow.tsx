import React from 'react';
import { ArrowUpRight, ChevronRight, Code2, Laptop, Monitor, Terminal } from 'lucide-react';
import type { UsageSessionBucket } from '../../../types/ipc';
import { readableModelName } from '../../../domain/model/modelDisplayName';
import { formatCount, formatTokens } from '../../../domain/usage/usageNumberFormatter';
import {
  formatCurrencyAmount,
  formatUsageTimestampBrief,
  hasVisibleCurrencyAmount,
  shortSessionIdLabel,
  usageEntityMetricValue,
  type UsageCurrency,
  type UsageModelSortKey,
} from '../../../domain/usage/usageWorkbench';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { StudioAnimatedCounter } from './StudioAnimatedCounter';
import { UsageTokenBreakdownStrip } from './UsageTokenBreakdownStrip';
import { WorkspacePathBar } from '../../../components/shared/WorkspacePathActions';
import { useTranslation } from '../../../i18n';

// 精确适配 1360×760 左栏内宽：排名 / 会话 / 占比 / 调用 / Token / 费用 / 缓存节省 / 打开
export const SESSION_LEDGER_GRID_COLS =
  'grid-cols-[36px_minmax(144px,1.9fr)_minmax(44px,0.58fr)_46px_80px_66px_66px_24px]';

function sessionSourceIcon(source: string) {
  switch (source) {
    case 'standalone': return <Monitor size={12} strokeWidth={1.9} />;
    case 'ide': return <Laptop size={12} strokeWidth={1.9} />;
    case 'cli': return <Terminal size={12} strokeWidth={1.9} />;
    case 'vscode': return <Code2 size={12} strokeWidth={1.9} />;
    default: return <Monitor size={12} strokeWidth={1.9} />;
  }
}

function sessionSourceLabel(source: string, s: ReturnType<typeof useTranslation>['s']): string {
  switch (source) {
    case 'standalone': return s.usageSourceApp;
    case 'ide': return s.usageSourceIde;
    case 'cli': return s.usageSourceCli;
    case 'vscode': return s.usageSourceVsCode;
    default: return source;
  }
}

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
    sessionSourceLabel(bucket.source, s),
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

export interface UsageSessionLedgerRowProps {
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

function SessionMetricCells({
  bucket,
  index,
  sharePct,
  currency,
  cnyRate,
  isEnglish,
  onNavigateToSession,
}: {
  bucket: UsageSessionBucket;
  index: number;
  sharePct: number;
  currency: UsageCurrency;
  cnyRate: number;
  isEnglish: boolean;
  onNavigateToSession?: (sessionId: string) => void;
}) {
  const { s } = useTranslation();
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
    </>
  );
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
        className={`group grid ${SESSION_LEDGER_GRID_COLS} items-center gap-2 px-3.5 py-2 text-xs transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_3.5%,transparent)] cursor-pointer outline-none focus-visible:ring-1 focus-visible:ring-[var(--md-sys-color-primary)]`}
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

        <div className="min-w-0">
          <div className="flex items-center gap-1.5 min-w-0">
            <span
              className="shrink-0 text-[var(--studio-text-muted)]"
              title={sessionSourceLabel(bucket.source, s)}
            >
              {sessionSourceIcon(bucket.source)}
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

        <SessionMetricCells
          bucket={bucket}
          index={index}
          sharePct={sharePct}
          currency={currency}
          cnyRate={cnyRate}
          isEnglish={isEnglish}
          onNavigateToSession={onNavigateToSession}
        />
      </div>

      <div
        className="grid transition-[grid-template-rows,opacity] duration-200 ease-out"
        style={{ gridTemplateRows: isExpanded ? '1fr' : '0fr', opacity: isExpanded ? 1 : 0 }}
      >
        <div className="overflow-hidden">
          {isExpanded && (
            <SessionExpandedDetail
              bucket={bucket}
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
