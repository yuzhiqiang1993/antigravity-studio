import React, { useEffect, useMemo, useState } from 'react';
import { RotateCcw } from 'lucide-react';
import type {
  ModelPricingOverride,
  UsageModelBucket,
  UsageProjectBucket,
  UsageSessionBucket,
} from '../../../types/ipc';
import { DEFAULT_CNY_RATE, modelCostCoverage } from '../../../domain/usage/usageNumberFormatter';
import {
  sortModelBuckets,
  sortProjectBuckets,
  sortSessionBuckets,
  usageEntityMetricValue,
  type UsageCurrency,
  type UsageLedgerDimension,
  type UsageModelSortKey,
} from '../../../domain/usage/usageWorkbench';
import { useTranslation } from '../../../i18n';
import { MODEL_LEDGER_GRID_COLS, UsageModelLedgerRow } from './UsageModelLedgerRow';
import { PROJECT_LEDGER_GRID_COLS, UsageProjectLedgerRow } from './UsageProjectLedgerRow';
import { SESSION_LEDGER_GRID_COLS, UsageSessionLedgerRow } from './UsageSessionLedgerRow';

interface UsageModelLedgerCardProps {
  buckets: UsageModelBucket[];
  referenceBuckets: UsageModelBucket[] | null;
  projectBuckets: UsageProjectBucket[];
  sessionBuckets: UsageSessionBucket[];
  totalConversations: number;
  dimension: UsageLedgerDimension;
  onDimensionChange: (next: UsageLedgerDimension) => void;
  selectedModels: string[];
  currency: UsageCurrency;
  cnyRate?: number;
  isDark: boolean;
  sortBy: UsageModelSortKey;
  onSortChange: (next: UsageModelSortKey) => void;
  pricingOverrides?: Record<string, ModelPricingOverride>;
  onConfigurePricing: (bucket: UsageModelBucket) => void;
  onFilterSingleModel: (modelId: string) => void;
  onResetModelFilter: () => void;
  onNavigateToSession?: (sessionId: string) => void;
}

function LedgerHeader({
  dimension,
  onDimensionChange,
  counts,
  unpricedCount,
  sortBy,
  onSortChange,
}: {
  dimension: UsageLedgerDimension;
  onDimensionChange: (next: UsageLedgerDimension) => void;
  counts: { model: number; project: number; session: number };
  unpricedCount: number;
  sortBy: UsageModelSortKey;
  onSortChange: (next: UsageModelSortKey) => void;
}) {
  const { s, t } = useTranslation();
  const dimTabs: { key: UsageLedgerDimension; label: string; count: number }[] = [
    { key: 'model', label: s.usageWbLedgerTabModel, count: counts.model },
    { key: 'project', label: s.usageWbLedgerTabProject, count: counts.project },
    { key: 'session', label: s.usageWbLedgerTabSession, count: counts.session },
  ];
  return (
    <div
      className="flex items-center justify-between gap-2 px-3.5 py-2.5 border-b shrink-0 flex-wrap"
      style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)' }}
    >
      <div className="flex items-center gap-2 min-w-0 flex-wrap">
        <div
          className="inline-flex items-center rounded-xl p-0.5 border"
          role="tablist"
          style={{
            backgroundColor: 'var(--md-sys-color-surface-variant)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
          }}
        >
          {dimTabs.map((tab) => {
            const active = dimension === tab.key;
            return (
              <button
                key={tab.key}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => onDimensionChange(tab.key)}
                className="inline-flex items-center gap-1 rounded-lg px-2.5 py-1 text-[12px] font-semibold transition-all cursor-pointer"
                style={
                  active
                    ? {
                        backgroundColor: 'var(--md-sys-color-surface-container-lowest)',
                        color: 'var(--studio-text-primary)',
                        boxShadow: '0 1px 2px rgba(15, 23, 42, 0.08)',
                      }
                    : { color: 'var(--studio-text-secondary)' }
                }
              >
                <span>{tab.label}</span>
                <span
                  className="text-[11px] font-mono tabular-nums"
                  style={{ color: active ? 'var(--studio-text-accent)' : 'var(--studio-text-muted)' }}
                >
                  {tab.count}
                </span>
              </button>
            );
          })}
        </div>

        {dimension === 'model' && unpricedCount > 0 && (
          <span className="rounded-full px-2 py-0.5 text-[11px] font-semibold studio-badge-warning border">
            {t('usageWbUnpricedCountBadge', { count: unpricedCount })}
          </span>
        )}
      </div>

      <LedgerSort sortBy={sortBy} onSortChange={onSortChange} />
    </div>
  );
}

function LedgerSort({ sortBy, onSortChange }: Pick<UsageModelLedgerCardProps, 'sortBy' | 'onSortChange'>) {
  const { s } = useTranslation();
  const sortOptions: { key: UsageModelSortKey; label: string }[] = [
    { key: 'cost', label: s.usageWbSortCost },
    { key: 'tokens', label: s.usageWbSortTokens },
    { key: 'calls', label: s.usageWbSortCalls },
  ];

  return (
    <div
      className="inline-flex items-center rounded-lg p-0.5 border"
      style={{
        backgroundColor: 'var(--md-sys-color-surface-variant)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
      }}
    >
      {sortOptions.map((opt) => {
        const active = sortBy === opt.key;
        return (
          <button
            key={opt.key}
            type="button"
            onClick={() => onSortChange(opt.key)}
            className="rounded-md px-2.5 py-1 text-[11px] font-semibold transition-all cursor-pointer"
            style={
              active
                ? {
                    backgroundColor: 'var(--md-sys-color-surface-container-lowest)',
                    color: 'var(--studio-text-accent)',
                    boxShadow: '0 1px 2px rgba(15, 23, 42, 0.08)',
                  }
                : { color: 'var(--studio-text-secondary)' }
            }
          >
            {opt.label}
          </button>
        );
      })}
    </div>
  );
}

function LedgerTableHead({ dimension, isDark }: { dimension: UsageLedgerDimension; isDark: boolean }) {
  const { s } = useTranslation();
  const colsClass =
    dimension === 'project'
      ? PROJECT_LEDGER_GRID_COLS
      : dimension === 'session'
        ? SESSION_LEDGER_GRID_COLS
        : MODEL_LEDGER_GRID_COLS;
  const primaryColLabel =
    dimension === 'project'
      ? s.usageWbLedgerColProject
      : dimension === 'session'
        ? s.usageWbLedgerColSession
        : s.usageWbLedgerColModel;

  return (
    <div
      className={`grid ${colsClass} items-center gap-2 px-3.5 py-2 text-[11px] font-medium text-[var(--studio-text-muted)] border-b shrink-0`}
      style={{
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 45%, transparent)',
        backgroundColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container-low) 65%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container-low) 85%, transparent)',
      }}
    >
      <span className="whitespace-nowrap">{s.usageWbLedgerColRank}</span>
      <span>{primaryColLabel}</span>
      <span>{s.usageWbLedgerColShare}</span>
      {dimension === 'project' && <span className="text-right whitespace-nowrap">{s.usageWbLedgerColSessions}</span>}
      <span className="text-right">{s.usageWbLedgerColCalls}</span>
      <span className="text-right">{s.usageWbLedgerColTokens}</span>
      <span className="text-right">{s.usageWbLedgerColCost}</span>
      <span className="text-right">{s.usageWbLedgerColSavings}</span>
      {dimension !== 'project' && <span />}
    </div>
  );
}

function ModelFilterBanner({ count, onReset }: { count: number; onReset: () => void }) {
  const { s, t } = useTranslation();
  return (
    <div
      className="flex items-center justify-between gap-2 px-4 py-1.5 text-[11px] border-b shrink-0"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 7%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 45%, transparent)',
      }}
    >
      <span className="font-medium text-[var(--studio-text-accent)]">
        {t('usageWbModelFilteredBanner', { count })}
      </span>
      <button
        type="button"
        onClick={onReset}
        className="inline-flex items-center gap-1 font-semibold text-[var(--studio-text-accent)] hover:underline cursor-pointer"
      >
        <RotateCcw size={11} />
        <span>{s.usageWbModelResetFilter}</span>
      </button>
    </div>
  );
}

function mergeLedgerRows(
  buckets: UsageModelBucket[],
  referenceBuckets: UsageModelBucket[] | null,
  isModelFiltered: boolean,
  sortBy: UsageModelSortKey,
) {
  const liveSorted = sortModelBuckets(buckets, sortBy);
  if (!isModelFiltered || !referenceBuckets || referenceBuckets.length === 0) return liveSorted;
  const liveMap = new Map<string, UsageModelBucket>();
  for (const bucket of liveSorted) liveMap.set(bucket.id, bucket);
  const combined = referenceBuckets.map((ref) => liveMap.get(ref.id) ?? ref);
  const included = new Set(combined.map((item) => item.id));
  for (const live of liveSorted) {
    if (included.has(live.id)) continue;
    included.add(live.id);
    combined.push(live);
  }
  return sortModelBuckets(combined, sortBy);
}

// 后端下发的会话明细单页收敛上限，仅在命中截断上限时才展示「前 N / 总数」提示。
const MAX_RETURNED_SESSION_ROWS = 150;

function LedgerFooterBar({
  dimension,
  shownSessions,
  totalConversations,
}: {
  dimension: UsageLedgerDimension;
  shownSessions: number;
  totalConversations: number;
}) {
  const { s, t } = useTranslation();
  const hint =
    dimension === 'project'
      ? s.usageWbProjectFooterHint
      : dimension === 'session'
        ? s.usageWbSessionFooterHint
        : s.usageWbLedgerFooterHint;
  const showTruncated =
    dimension === 'session' &&
    shownSessions >= MAX_RETURNED_SESSION_ROWS &&
    totalConversations > shownSessions;

  return (
    <div
      className="flex items-center justify-between gap-2 px-4 py-2 text-[11px] text-[var(--studio-text-muted)] border-t shrink-0"
      style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 40%, transparent)' }}
    >
      <span className="truncate">{hint}</span>
      {showTruncated && (
        <span className="font-mono tabular-nums shrink-0">
          {t('usageWbSessionTruncatedHint', { shown: shownSessions, total: totalConversations })}
        </span>
      )}
    </div>
  );
}

interface LedgerRowsBodyProps {
  dimension: UsageLedgerDimension;
  modelRows: UsageModelBucket[];
  projectRows: UsageProjectBucket[];
  sessionRows: UsageSessionBucket[];
  sessionsByProject: Map<string, UsageSessionBucket[]>;
  maxMetric: number;
  effectiveSort: UsageModelSortKey;
  currency: UsageCurrency;
  cnyRate: number;
  isDark: boolean;
  isEnglish: boolean;
  expandedId: string | null;
  onToggleExpand: (key: string) => void;
  isModelFiltered: boolean;
  filterSet: Set<string>;
  activeFilterIds: string[];
  pricingOverrides?: Record<string, ModelPricingOverride>;
  onConfigurePricing: (bucket: UsageModelBucket) => void;
  onFilterSingleModel: (modelId: string) => void;
  onResetModelFilter: () => void;
  onNavigateToSession?: (sessionId: string) => void;
}

function LedgerRowsBody(props: LedgerRowsBodyProps) {
  const {
    dimension, modelRows, projectRows, sessionRows, sessionsByProject,
    maxMetric, effectiveSort, currency, cnyRate, isDark, isEnglish,
    expandedId, onToggleExpand, isModelFiltered, filterSet, activeFilterIds,
    pricingOverrides, onConfigurePricing, onFilterSingleModel,
    onResetModelFilter, onNavigateToSession,
  } = props;
  return (
    <div className="flex-1 min-h-0 overflow-y-auto divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)]">
      {dimension === 'model' &&
        modelRows.map((bucket, index) => {
          const key = bucket.id || String(index);
          return (
            <UsageModelLedgerRow
              key={key} bucket={bucket} index={index} maxMetric={maxMetric} sortBy={effectiveSort}
              currency={currency} cnyRate={cnyRate} isDark={isDark} isEnglish={isEnglish}
              isExpanded={expandedId === key} isFilteredOut={isModelFiltered && !filterSet.has(bucket.id)}
              isOnlySelected={activeFilterIds.length === 1 && activeFilterIds[0] === bucket.id}
              pricingOverrides={pricingOverrides} onToggleExpand={() => onToggleExpand(key)}
              onConfigurePricing={onConfigurePricing} onFilterSingleModel={onFilterSingleModel}
              onResetModelFilter={onResetModelFilter}
            />
          );
        })}
      {dimension === 'project' &&
        projectRows.map((bucket, index) => {
          const key = bucket.workspace_path || '__unassigned__';
          const projSessions = sessionsByProject.get((bucket.workspace_path || '').toLowerCase()) ?? [];
          return (
            <UsageProjectLedgerRow
              key={key} bucket={bucket} projectSessions={projSessions} index={index}
              maxMetric={maxMetric} sortBy={effectiveSort} currency={currency} cnyRate={cnyRate}
              isDark={isDark} isEnglish={isEnglish} isExpanded={expandedId === key}
              onToggleExpand={() => onToggleExpand(key)} onNavigateToSession={onNavigateToSession}
            />
          );
        })}
      {dimension === 'session' &&
        sessionRows.map((bucket, index) => {
          const key = `${bucket.source}:${bucket.id}`;
          return (
            <UsageSessionLedgerRow
              key={key} bucket={bucket} index={index} maxMetric={maxMetric} sortBy={effectiveSort}
              currency={currency} cnyRate={cnyRate} isDark={isDark} isEnglish={isEnglish}
              isExpanded={expandedId === key} onToggleExpand={() => onToggleExpand(key)}
              onNavigateToSession={onNavigateToSession}
            />
          );
        })}
    </div>
  );
}

function useLedgerComputedData(
  buckets: UsageModelBucket[],
  referenceBuckets: UsageModelBucket[] | null,
  projectBuckets: UsageProjectBucket[],
  sessionBuckets: UsageSessionBucket[],
  selectedModels: string[],
  dimension: UsageLedgerDimension,
  sortBy: UsageModelSortKey,
) {
  const activeFilterIds = useMemo(() => selectedModels.filter((id) => id && id !== 'all'), [selectedModels]);
  const isModelFiltered = activeFilterIds.length > 0;
  const filterSet = useMemo(() => new Set(activeFilterIds), [activeFilterIds]);

  const mergedModels = useMemo(
    () => mergeLedgerRows(buckets, referenceBuckets, isModelFiltered, sortBy),
    [buckets, referenceBuckets, isModelFiltered, sortBy],
  );
  const unpricedCount = useMemo(
    () => mergedModels.filter((b) => !modelCostCoverage(b).pricingMatched).length,
    [mergedModels],
  );
  const hasAnyPriced =
    unpricedCount < mergedModels.length ||
    projectBuckets.some((p) => p.pricing_matched) ||
    sessionBuckets.some((sb) => sb.pricing_matched);
  const effectiveSort: UsageModelSortKey = sortBy === 'cost' && !hasAnyPriced ? 'tokens' : sortBy;

  const modelRows = useMemo(
    () => (effectiveSort === sortBy ? mergedModels : sortModelBuckets(mergedModels, effectiveSort)),
    [mergedModels, effectiveSort, sortBy],
  );
  const projectRows = useMemo(() => sortProjectBuckets(projectBuckets, effectiveSort), [projectBuckets, effectiveSort]);
  const sessionRows = useMemo(() => sortSessionBuckets(sessionBuckets, effectiveSort), [sessionBuckets, effectiveSort]);
  const sessionsByProject = useMemo(() => {
    const map = new Map<string, UsageSessionBucket[]>();
    for (const sb of sessionRows) {
      const key = (sb.workspace_path || '').toLowerCase();
      const list = map.get(key);
      if (list) list.push(sb);
      else map.set(key, [sb]);
    }
    return map;
  }, [sessionRows]);

  const activeCount =
    dimension === 'project' ? projectRows.length : dimension === 'session' ? sessionRows.length : modelRows.length;
  const maxMetric = useMemo(() => {
    const rows = dimension === 'project' ? projectRows : dimension === 'session' ? sessionRows : modelRows;
    let max = 0;
    for (const row of rows) max = Math.max(max, usageEntityMetricValue(row, effectiveSort));
    return max;
  }, [dimension, projectRows, sessionRows, modelRows, effectiveSort]);

  return {
    activeFilterIds, isModelFiltered, filterSet, unpricedCount, effectiveSort,
    modelRows, projectRows, sessionRows, sessionsByProject, activeCount, maxMetric,
  };
}

export const UsageModelLedgerCard = React.memo<UsageModelLedgerCardProps>((props) => {
  const {
    buckets, referenceBuckets, projectBuckets, sessionBuckets, totalConversations,
    dimension, onDimensionChange, selectedModels, currency, cnyRate = DEFAULT_CNY_RATE,
    isDark, sortBy, onSortChange, pricingOverrides, onConfigurePricing,
    onFilterSingleModel, onResetModelFilter, onNavigateToSession,
  } = props;
  const { s, language } = useTranslation();
  const isEnglish = language === 'en-US';
  const [expandedId, setExpandedId] = useState<string | null>(null);

  useEffect(() => {
    setExpandedId(null);
  }, [dimension]);

  const data = useLedgerComputedData(
    buckets, referenceBuckets, projectBuckets, sessionBuckets, selectedModels, dimension, sortBy,
  );
  const emptyMessage =
    dimension === 'project'
      ? s.usageWbProjectEmpty
      : dimension === 'session'
        ? s.usageWbSessionEmpty
        : s.usageTopModelsEmpty;

  return (
    <div
      className="flex flex-col h-full rounded-2xl border shadow-xs select-none overflow-hidden min-h-0"
      style={{
        background: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container) 86%, transparent)'
          : 'var(--md-sys-color-surface-container-lowest)',
        borderColor: 'var(--md-sys-color-outline-variant)',
      }}
    >
      <LedgerHeader
        dimension={dimension}
        onDimensionChange={onDimensionChange}
        counts={{
          model: data.modelRows.length,
          project: data.projectRows.length,
          session:
            data.sessionRows.length >= MAX_RETURNED_SESSION_ROWS
              ? Math.max(data.sessionRows.length, totalConversations)
              : data.sessionRows.length,
        }}
        unpricedCount={data.unpricedCount}
        sortBy={data.effectiveSort}
        onSortChange={onSortChange}
      />
      {dimension === 'model' && data.isModelFiltered && (
        <ModelFilterBanner count={data.activeFilterIds.length} onReset={onResetModelFilter} />
      )}
      {data.activeCount > 0 && <LedgerTableHead dimension={dimension} isDark={isDark} />}

      {data.activeCount === 0 ? (
        <div className="flex-1 flex items-center justify-center py-12 text-xs text-[var(--studio-text-muted)]">
          {emptyMessage}
        </div>
      ) : (
        <LedgerRowsBody
          dimension={dimension}
          modelRows={data.modelRows}
          projectRows={data.projectRows}
          sessionRows={data.sessionRows}
          sessionsByProject={data.sessionsByProject}
          maxMetric={data.maxMetric}
          effectiveSort={data.effectiveSort}
          currency={currency}
          cnyRate={cnyRate}
          isDark={isDark}
          isEnglish={isEnglish}
          expandedId={expandedId}
          onToggleExpand={(key) => setExpandedId(expandedId === key ? null : key)}
          isModelFiltered={data.isModelFiltered}
          filterSet={data.filterSet}
          activeFilterIds={data.activeFilterIds}
          pricingOverrides={pricingOverrides}
          onConfigurePricing={onConfigurePricing}
          onFilterSingleModel={onFilterSingleModel}
          onResetModelFilter={onResetModelFilter}
          onNavigateToSession={onNavigateToSession}
        />
      )}
      {data.activeCount > 0 && (
        <LedgerFooterBar
          dimension={dimension}
          shownSessions={data.sessionRows.length}
          totalConversations={totalConversations}
        />
      )}
    </div>
  );
});
