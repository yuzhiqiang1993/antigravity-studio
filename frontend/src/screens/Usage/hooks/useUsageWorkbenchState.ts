import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { allUsageValues } from '../../../domain/usage/usageStatsController';
import { readableModelName } from '../../../domain/model/modelDisplayName';
import { modelCostCoverage, usageCostCoverage } from '../../../domain/usage/usageNumberFormatter';
import {
  resolveDisplayCurrency,
  type UsageTokenDimension,
} from '../../../domain/usage/usageWorkbench';
import type { ModelPricingTarget } from '../../../domain/usage/pricingOverrideUtils';
import type { UsageModelBucket, UsageSourceBucket } from '../../../types';
import { useUsageStore } from '../../../stores/useUsageStore';
import { useTranslation } from '../../../i18n';
import type { useUsageQuery } from './useUsageQuery';

interface SnapshotCache<T> {
  key: string;
  items: T[];
}

function useReferenceSnapshots(query: ReturnType<typeof useUsageQuery>) {
  const { customRange, timeRange, selectedModels, selectedSources, stats } = query;
  const modelRef = useRef<SnapshotCache<UsageModelBucket> | null>(null);
  const sourceRef = useRef<SnapshotCache<UsageSourceBucket> | null>(null);

  const customKey = customRange
    ? `${customRange.start_date}|${customRange.end_date}|${customRange.start_time}|${customRange.end_time}|${customRange.follow_now}`
    : '';
  const modelKey = useMemo(
    () => `${timeRange}::${customKey}::${[...selectedSources].sort().join(',')}`,
    [timeRange, customKey, selectedSources],
  );
  const sourceKey = useMemo(
    () => `${timeRange}::${customKey}::${[...selectedModels].sort().join(',')}`,
    [timeRange, customKey, selectedModels],
  );

  const modelsAll = allUsageValues(selectedModels);
  const sourcesAll = allUsageValues(selectedSources);

  if (stats && modelsAll) {
    modelRef.current = { key: modelKey, items: stats.model_buckets ?? [] };
  } else if (modelRef.current && modelRef.current.key !== modelKey) {
    modelRef.current = null;
  }

  if (stats && sourcesAll) {
    sourceRef.current = { key: sourceKey, items: stats.source_buckets ?? [] };
  } else if (sourceRef.current && sourceRef.current.key !== sourceKey) {
    sourceRef.current = null;
  }

  const clear = useCallback(() => {
    modelRef.current = null;
    sourceRef.current = null;
  }, []);

  return {
    customKey,
    clearReferenceSnapshots: clear,
    referenceModels: modelRef.current?.key === modelKey ? modelRef.current.items : null,
    referenceSources: sourceRef.current?.key === sourceKey ? sourceRef.current.items : null,
  };
}

function useUsagePricing(
  stats: ReturnType<typeof useUsageQuery>['stats'],
  setPricingTarget: (target: ModelPricingTarget) => void,
) {
  const handleOpenPricingModal = useCallback((bucket: UsageModelBucket) => {
    setPricingTarget({
      title: readableModelName(bucket.id, bucket.display_name, null) || '—',
      modelId: bucket.id,
      targetKey: bucket.pricing_target_key || bucket.id,
      responseKey: bucket.pricing_response_key || undefined,
      matchedKey: bucket.pricing_matched_key || undefined,
      overrideKey: bucket.pricing_override_key || undefined,
    });
  }, [setPricingTarget]);

  const firstUnpricedBucket = useMemo(
    () =>
      (stats?.model_buckets ?? []).find(
        (b) => (b.total_tokens ?? 0) > 0 && !modelCostCoverage(b).pricingMatched,
      ) ?? null,
    [stats],
  );

  const handleQuickConfigureUnpriced = useMemo(
    () => firstUnpricedBucket ? () => handleOpenPricingModal(firstUnpricedBucket) : undefined,
    [firstUnpricedBucket, handleOpenPricingModal],
  );
  return { handleOpenPricingModal, handleQuickConfigureUnpriced };
}

export function useUsageWorkbenchState(query: ReturnType<typeof useUsageQuery>) {
  const { language } = useTranslation();
  const isEnglish = language === 'en-US';
  const { timeRange, selectedSources, stats } = query;

  const setTimeRange = useUsageStore((st) => st.setTimeRange);
  const setCustomRange = useUsageStore((st) => st.setCustomRange);
  const setSelectedModels = useUsageStore((st) => st.setSelectedModels);
  const setSelectedSources = useUsageStore((st) => st.setSelectedSources);
  const displayCurrencyPref = useUsageStore((st) => st.displayCurrency);
  const setDisplayCurrency = useUsageStore((st) => st.setDisplayCurrency);
  const trendMetric = useUsageStore((st) => st.trendMetric);
  const setTrendMetric = useUsageStore((st) => st.setTrendMetric);
  const modelSortBy = useUsageStore((st) => st.modelSortBy);
  const setModelSortBy = useUsageStore((st) => st.setModelSortBy);
  const ledgerDimension = useUsageStore((st) => st.ledgerDimension);
  const setLedgerDimension = useUsageStore((st) => st.setLedgerDimension);
  const collapseIdleGaps = useUsageStore((st) => st.collapseIdleGaps);
  const setCollapseIdleGaps = useUsageStore((st) => st.setCollapseIdleGaps);

  const [showDatePicker, setShowDatePicker] = useState(false);
  const [pricingTarget, setPricingTarget] = useState<ModelPricingTarget | null>(null);
  const [focusedDimension, setFocusedDimension] = useState<UsageTokenDimension | null>(null);

  const snapshots = useReferenceSnapshots(query);
  const currency = resolveDisplayCurrency(displayCurrencyPref, isEnglish);

  useEffect(() => {
    setCollapseIdleGaps(true);
    setFocusedDimension(null);
  }, [timeRange, snapshots.customKey, setCollapseIdleGaps]);

  useEffect(() => {
    if (!stats || !focusedDimension) return;
    if (focusedDimension === 'cacheWrite' && (stats.total_cache_write ?? 0) <= 0) {
      setFocusedDimension(null);
    } else if (focusedDimension === 'unattributed' && (stats.total_unattributed ?? 0) <= 0) {
      setFocusedDimension(null);
    }
  }, [stats, focusedDimension]);

  const pricing = useUsagePricing(stats, setPricingTarget);
  const handleSelectSource = useCallback(
    (sourceId: string) => {
      const active = selectedSources.filter((id) => id && id !== 'all');
      setSelectedSources(active.length === 1 && active[0] === sourceId ? ['all'] : [sourceId]);
    },
    [selectedSources, setSelectedSources],
  );

  const costCoverage = useMemo(
    () => (stats ? usageCostCoverage(stats) : { pricingMatched: false, incomplete: false }),
    [stats],
  );

  return {
    currency,
    setDisplayCurrency,
    trendMetric,
    setTrendMetric,
    modelSortBy,
    setModelSortBy,
    ledgerDimension,
    setLedgerDimension,
    collapseIdleGaps,
    setCollapseIdleGaps,
    setTimeRange,
    setCustomRange,
    onFilterSingleModel: useCallback((id: string) => setSelectedModels([id]), [setSelectedModels]),
    onResetModelFilter: useCallback(() => setSelectedModels(['all']), [setSelectedModels]),
    onResetSources: useCallback(() => setSelectedSources(['all']), [setSelectedSources]),
    onClearFocusedDimension: useCallback(() => setFocusedDimension(null), []),
    showDatePicker,
    setShowDatePicker,
    pricingTarget,
    setPricingTarget,
    focusedDimension,
    handleToggleDimension: useCallback(
      (dim: UsageTokenDimension) => setFocusedDimension((prev) => (prev === dim ? null : dim)),
      [],
    ),
    ...pricing,
    handleSelectSource,
    costCoverage,
    ...snapshots,
  };
}
