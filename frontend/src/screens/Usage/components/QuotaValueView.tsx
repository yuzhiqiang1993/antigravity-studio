import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { RefreshCw } from 'lucide-react';
import { useUsageStore } from '../../../stores/useUsageStore';
import { useTranslation } from '../../../i18n';
import { resolveDisplayCurrency } from '../../../domain/usage/usageWorkbench';
import {
  listOwnedTiers,
  normalizeTierList,
  pickDefaultQuotaTier,
  resolveReportCnyRate,
  type QuotaValueFamilyKey,
  type QuotaValueTierKey,
} from '../../../domain/usage/quotaValueLogic';
import { QuotaValueToolbar } from './QuotaValueToolbar';
import { QuotaValueLocalHero } from './QuotaValueLocalHero';
import { QuotaValueCommunityBenchmarks } from './QuotaValueCommunityBenchmarks';
import { QuotaValueFooter } from './QuotaValueFooter';

interface QuotaValueViewProps {
  isDark: boolean;
  onOpenDataSettings?: () => void;
}

function QuotaValueSkeleton() {
  return (
    <div className="flex flex-col gap-3.5 animate-pulse">
      <div
        className="h-[228px] rounded-2xl border"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 32%, transparent)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 45%, transparent)',
        }}
      />
      <div
        className="h-[312px] rounded-2xl border"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 28%, transparent)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 45%, transparent)',
        }}
      />
    </div>
  );
}

function QuotaValueErrorCard({
  error,
  onRetry,
}: {
  error: string;
  onRetry: () => void;
}) {
  const { s } = useTranslation();

  return (
    <div
      role="alert"
      className="flex flex-col items-center justify-center gap-3 rounded-2xl border py-12 px-6 text-center"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-error-container) 35%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-error) 40%, transparent)',
      }}
    >
      <p className="text-sm font-semibold text-[var(--studio-text-primary)]">
        {s.quotaValueLoadFailed}
      </p>
      <p className="max-w-md text-xs text-[var(--studio-text-secondary)]">{error}</p>
      <button
        type="button"
        onClick={onRetry}
        className="inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-semibold cursor-pointer transition-colors duration-150 hover:brightness-95"
        style={{
          backgroundColor: 'var(--md-sys-color-surface)',
          borderColor: 'var(--md-sys-color-outline-variant)',
          color: 'var(--studio-text-primary)',
        }}
      >
        <RefreshCw size={12} />
        <span>{s.quotaValueRetryBtn}</span>
      </button>
    </div>
  );
}

function useQuotaTierSelection(
  family: QuotaValueFamilyKey,
  defaultTier: QuotaValueTierKey,
  hasReport: boolean,
  focusTier: QuotaValueTierKey | null,
  setFocusTier: (tier: QuotaValueTierKey | null) => void,
) {
  const [selectedTierKey, setSelectedTierKey] = useState<QuotaValueTierKey>(
    () => focusTier ?? defaultTier,
  );
  const hasExplicitSelectionRef = useRef(Boolean(focusTier));
  const prevFamilyRef = useRef(family);

  useEffect(() => {
    if (!focusTier) return;
    hasExplicitSelectionRef.current = true;
    prevFamilyRef.current = family;
    setSelectedTierKey(focusTier);
    setFocusTier(null);
  }, [focusTier, family, setFocusTier]);

  useEffect(() => {
    if (prevFamilyRef.current !== family) {
      prevFamilyRef.current = family;
      if (!focusTier) {
        hasExplicitSelectionRef.current = false;
        setSelectedTierKey(defaultTier);
      }
      return;
    }
    if (!hasExplicitSelectionRef.current && hasReport) {
      setSelectedTierKey(defaultTier);
    }
  }, [family, defaultTier, hasReport, focusTier]);

  const handleSelectTier = useCallback((tier: QuotaValueTierKey) => {
    hasExplicitSelectionRef.current = true;
    setSelectedTierKey(tier);
  }, []);

  return { selectedTierKey, handleSelectTier };
}

export function useQuotaValueModel() {
  const { language } = useTranslation();
  const isEnglish = language === 'en-US';
  const report = useUsageStore((st) => st.quotaValueReport);
  const isLoading = useUsageStore((st) => st.quotaValueLoading);
  const loadError = useUsageStore((st) => st.quotaValueError);
  const family = useUsageStore((st) => st.quotaValueFamily);
  const windowKey = useUsageStore((st) => st.quotaValueWindow);
  const focusTier = useUsageStore((st) => st.quotaValueFocusTier);
  const displayCurrencyPref = useUsageStore((st) => st.displayCurrency);
  const setFamily = useUsageStore((st) => st.setQuotaValueFamily);
  const setWindowKey = useUsageStore((st) => st.setQuotaValueWindow);
  const setFocusTier = useUsageStore((st) => st.setQuotaValueFocusTier);
  const setDisplayCurrency = useUsageStore((st) => st.setDisplayCurrency);
  const loadEstimates = useUsageStore((st) => st.loadQuotaValueEstimates);

  useEffect(() => {
    void loadEstimates(false);
  }, [loadEstimates]);

  const familyReport = useMemo(
    () => (report?.families ?? []).find((f) => f.family === family),
    [report, family],
  );
  const tiers = useMemo(() => normalizeTierList(familyReport), [familyReport]);
  const ownedTiers = useMemo(() => listOwnedTiers(tiers), [tiers]);
  const defaultTier = useMemo(() => pickDefaultQuotaTier(familyReport), [familyReport]);
  const { selectedTierKey, handleSelectTier } = useQuotaTierSelection(
    family,
    defaultTier,
    Boolean(report),
    focusTier,
    setFocusTier,
  );
  const selectedTier = useMemo(
    () => tiers.find((item) => item.tier_key === selectedTierKey) ?? ownedTiers[0] ?? tiers[1] ?? tiers[0],
    [tiers, ownedTiers, selectedTierKey],
  );

  const handleRefresh = useCallback(() => {
    void loadEstimates(true);
  }, [loadEstimates]);
  const handleSoftReload = useCallback(async () => {
    await loadEstimates(false);
  }, [loadEstimates]);

  return {
    isEnglish,
    report,
    isLoading,
    loadError,
    family,
    windowKey,
    currency: resolveDisplayCurrency(displayCurrencyPref, isEnglish),
    cnyRate: resolveReportCnyRate(report),
    tiers,
    ownedTiers,
    selectedTier,
    selectedTierKey: (selectedTier?.tier_key as QuotaValueTierKey) ?? selectedTierKey,
    setSelectedTierKey: handleSelectTier,
    setFamily,
    setWindowKey,
    setDisplayCurrency,
    handleRefresh,
    handleSoftReload,
  };
}

export function QuotaValueView({
  isDark,
  onOpenDataSettings,
}: QuotaValueViewProps) {
  const vm = useQuotaValueModel();
  const scrollContainerRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    scrollContainerRef.current?.scrollTo({ top: 0 });
  }, [vm.family]);

  return (
    <div className="flex flex-col flex-1 min-h-0 overflow-hidden">
      <div className="shrink-0 px-6 pb-1.5 z-20">
        <QuotaValueToolbar
          family={vm.family}
          onFamilyChange={vm.setFamily}
          ownedTiers={vm.ownedTiers}
          selectedTierKey={vm.selectedTierKey}
          onSelectTier={vm.setSelectedTierKey}
          isDark={isDark}
          isLoading={vm.isLoading}
          onRefresh={vm.handleRefresh}
        />
      </div>

      <div
        ref={scrollContainerRef}
        className="flex-1 overflow-y-auto px-6 pb-4 pt-1 min-h-0"
        aria-busy={vm.isLoading}
      >
        {vm.isLoading && !vm.report ? (
          <QuotaValueSkeleton />
        ) : !vm.report && vm.loadError ? (
          <QuotaValueErrorCard error={vm.loadError} onRetry={vm.handleRefresh} />
        ) : vm.report && vm.selectedTier ? (
          <div className="flex min-h-full flex-col gap-3">
            <QuotaValueLocalHero
              family={vm.family}
              tier={vm.selectedTier}
              hasOwnedAccounts={vm.ownedTiers.length > 0}
              currency={vm.currency}
              onCurrencyChange={vm.setDisplayCurrency}
              cnyRate={vm.cnyRate}
              isDark={isDark}
              isEnglish={vm.isEnglish}
            />

            <QuotaValueCommunityBenchmarks
              tiers={vm.tiers}
              selectedTierKey={vm.selectedTierKey}
              onSelectTier={vm.setSelectedTierKey}
              windowKey={vm.windowKey}
              onWindowKeyChange={vm.setWindowKey}
              communityMeta={vm.report.community_meta}
              currency={vm.currency}
              cnyRate={vm.cnyRate}
              isDark={isDark}
              isEnglish={vm.isEnglish}
            />

            <QuotaValueFooter
              communityMeta={vm.report.community_meta}
              onShareToggled={vm.handleSoftReload}
              onOpenDataSettings={onOpenDataSettings}
            />
          </div>
        ) : null}
      </div>
    </div>
  );
}
