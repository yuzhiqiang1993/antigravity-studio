import React, { useMemo } from 'react';
import type {
  QuotaCommunityWindowEstimate,
  QuotaTierValueEstimate,
  QuotaValueCommunityMeta,
} from '../../../types/ipc';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import { StudioTierBadge } from '../../../components/ui/StudioTierBadge';
import { StudioAnimatedCounter } from './StudioAnimatedCounter';
import { useTranslation } from '../../../i18n';
import { formatTokens } from '../../../domain/usage/usageNumberFormatter';
import { formatCurrencyAmount, type UsageCurrency } from '../../../domain/usage/usageWorkbench';
import {
  computeCommunityRulerLayout,
  computeWeeklyToFiveHourRatio,
  isCommunityWindowReady,
  shouldShowCommunityThresholdProgress,
  tierKeyToBadgeMeta,
  type CommunityRulerLayout,
  type QuotaValueTierKey,
  type QuotaValueWindowKey,
} from '../../../domain/usage/quotaValueLogic';
import { QuotaValueRulerTrack, resolveRulerPalette } from './QuotaValueRulerTrack';

interface QuotaValueCommunityBenchmarksProps {
  tiers: readonly QuotaTierValueEstimate[];
  selectedTierKey: QuotaValueTierKey;
  onSelectTier: (tier: QuotaValueTierKey) => void;
  windowKey: QuotaValueWindowKey;
  onWindowKeyChange: (win: QuotaValueWindowKey) => void;
  communityMeta: QuotaValueCommunityMeta;
  currency: UsageCurrency;
  cnyRate: number;
  isDark: boolean;
  isEnglish: boolean;
}

const GRID_COLS_CLASS =
  'grid grid-cols-[106px_minmax(220px,1fr)_118px_126px_62px] gap-x-4 items-center';

function RulerEmptyNote({ text }: { text: string }) {
  return (
    <div className="flex w-full items-center gap-3 text-xs text-[var(--studio-text-muted)]">
      <span className="shrink-0">{text}</span>
      <span
        aria-hidden="true"
        className="h-px flex-1 border-t border-dashed"
        style={{
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 80%, transparent)',
        }}
      />
    </div>
  );
}

function BenchmarkMetricColumns({
  layout,
  community,
  weeklyFallbackReady,
  weeklyFallbackP50,
  contributorCount,
  currency,
  cnyRate,
  isEnglish,
}: {
  layout: CommunityRulerLayout | null;
  community?: QuotaCommunityWindowEstimate;
  weeklyFallbackReady: boolean;
  weeklyFallbackP50: number;
  contributorCount: number;
  currency: UsageCurrency;
  cnyRate: number;
  isEnglish: boolean;
}) {
  const { s, t } = useTranslation();
  const rate = currency === 'cny' ? cnyRate : 1;

  return (
    <>
      <div className="flex flex-col items-end gap-0.5 text-right">
        {layout && community ? (
          <>
            <div className="whitespace-nowrap font-mono text-[15px] font-semibold leading-tight tabular-nums text-[var(--studio-text-primary)]">
              ≈{' '}
              <StudioAnimatedCounter
                value={layout.midUsd * rate}
                round={false}
                bare
                format={(v) => formatCurrencyAmount(v, currency)}
              />
            </div>
            {(community.total_tokens_p50 ?? 0) > 0 && (
              <div className="whitespace-nowrap font-mono text-xs leading-tight tabular-nums text-[var(--studio-text-muted)]">
                <StudioAnimatedCounter
                  value={Math.round(community.total_tokens_p50 ?? 0)}
                  bare
                  format={(v) => `${formatTokens(v, isEnglish)} tok`}
                />
              </div>
            )}
          </>
        ) : weeklyFallbackReady ? (
          <>
            <div className="whitespace-nowrap font-mono text-[13.5px] font-medium leading-tight tabular-nums text-[var(--studio-text-secondary)]">
              <StudioAnimatedCounter
                value={weeklyFallbackP50 * rate}
                round={false}
                bare
                format={(v) => formatCurrencyAmount(v, currency)}
              />
            </div>
            <div className="whitespace-nowrap text-[11.5px] leading-tight text-[var(--studio-text-muted)]">
              {s.quotaValueWeeklyRefMedian}
            </div>
          </>
        ) : (
          <span className="font-mono text-sm tabular-nums text-[var(--studio-text-muted)]">—</span>
        )}
      </div>

      <div className="whitespace-nowrap text-right font-mono text-[12.5px] tabular-nums">
        {layout && !layout.isSinglePoint ? (
          <span className="text-[var(--studio-text-secondary)]">
            <StudioAnimatedCounter
              value={layout.minUsd * rate}
              round={false}
              bare
              format={(v) => formatCurrencyAmount(v, currency)}
            />
            {' – '}
            <StudioAnimatedCounter
              value={layout.maxUsd * rate}
              round={false}
              bare
              format={(v) => formatCurrencyAmount(v, currency)}
            />
          </span>
        ) : (
          <span className="text-[var(--studio-text-muted)]">—</span>
        )}
      </div>

      <div className="whitespace-nowrap text-right font-mono text-[12.5px] tabular-nums text-[var(--studio-text-muted)]">
        {contributorCount > 0 ? (
          <StudioAnimatedCounter
            value={contributorCount}
            bare
            format={(v) => t('quotaValueCommunityUsers', { count: v })}
          />
        ) : '—'}
      </div>
    </>
  );
}

function resolveRowEmptyNote(
  unsupportedFiveHour: boolean,
  community: QuotaCommunityWindowEstimate | undefined,
  minContributors: number,
  s: ReturnType<typeof useTranslation>['s'],
  t: ReturnType<typeof useTranslation>['t'],
): string {
  if (unsupportedFiveHour) return s.quotaValueWeeklyOnlyDesc;
  if (shouldShowCommunityThresholdProgress(community?.contributor_count, minContributors)) {
    return t('quotaValueCommunityCollecting', {
      current: community?.contributor_count ?? 0,
      min: Math.max(1, minContributors || 1),
    });
  }
  return s.quotaValueCommunityNoData;
}

function BenchmarkTierCell({
  tierKey,
  isDark,
  isFocusedOwned,
  accent,
}: {
  tierKey: QuotaValueTierKey;
  isDark: boolean;
  isFocusedOwned: boolean;
  accent: string;
}) {
  const { s } = useTranslation();
  const badge = useMemo(() => tierKeyToBadgeMeta(tierKey, isDark), [tierKey, isDark]);

  return (
    <div className="flex flex-col items-start gap-1">
      <StudioTierBadge tier={badge.tier} label={s[badge.labelKey]} style={badge.style} size="md" />
      {isFocusedOwned && (
        <span
          className="pl-0.5 text-[11.5px] font-medium leading-none"
          style={{ color: accent }}
        >
          {s.quotaValueCurrentTierTag}
        </span>
      )}
    </div>
  );
}

interface BenchmarkTierRowProps {
  tier: QuotaTierValueEstimate;
  isLast: boolean;
  selectedTierKey: QuotaValueTierKey;
  onSelectTier: (tier: QuotaValueTierKey) => void;
  windowKey: QuotaValueWindowKey;
  communityMeta: QuotaValueCommunityMeta;
  currency: UsageCurrency;
  cnyRate: number;
  isDark: boolean;
  isEnglish: boolean;
  surfaceBg: string;
  rowDividerColor: string;
}

function handleOwnedRowKeyDown(
  event: React.KeyboardEvent<HTMLDivElement>,
  tierKey: QuotaValueTierKey,
  onSelectTier: (tier: QuotaValueTierKey) => void,
) {
  if (event.key === 'Enter' || event.key === ' ') {
    event.preventDefault();
    onSelectTier(tierKey);
  }
}

function resolveCommunityWeeklyRatio(
  tier: QuotaTierValueEstimate,
  windowKey: QuotaValueWindowKey,
): string | null {
  if (
    windowKey !== 'weekly' ||
    !isCommunityWindowReady(tier.five_hour.community) ||
    !isCommunityWindowReady(tier.weekly.community)
  ) {
    return null;
  }
  return (
    computeWeeklyToFiveHourRatio({
      fiveHourSupported: tier.five_hour_supported,
      fiveHourCostUsd: tier.five_hour.community?.cost_usd_p50,
      weeklyCostUsd: tier.weekly.community?.cost_usd_p50,
      fiveHourTokens: tier.five_hour.community?.total_tokens_p50,
      weeklyTokens: tier.weekly.community?.total_tokens_p50,
    })?.costRatioLabel ?? null
  );
}

function BenchmarkTierRow(props: BenchmarkTierRowProps) {
  const {
    tier, isLast, selectedTierKey, onSelectTier, windowKey, communityMeta,
    currency, cnyRate, isDark, isEnglish, surfaceBg, rowDividerColor,
  } = props;
  const { s, t } = useTranslation();
  const tierKey = tier.tier_key as QuotaValueTierKey;
  const palette = resolveRulerPalette(tierKey, isDark);
  const isOwned = tier.account_count > 0;
  const isFocusedOwned = isOwned && tierKey === selectedTierKey;
  const unsupportedFiveHour = windowKey === 'five_hour' && !tier.five_hour_supported;
  const dual = windowKey === 'five_hour' ? tier.five_hour : tier.weekly;
  const community = dual.community;
  const ready = !unsupportedFiveHour && isCommunityWindowReady(community) && community != null;

  const layout = useMemo(
    () =>
      ready
        ? computeCommunityRulerLayout({
            tierKey, windowKey, community, local: dual.local, currency, cnyRate,
          })
        : null,
    [ready, tierKey, windowKey, community, dual.local, currency, cnyRate],
  );
  const weeklyRatioLabel = useMemo(
    () => resolveCommunityWeeklyRatio(tier, windowKey),
    [tier, windowKey],
  );

  const weeklyFallbackReady = unsupportedFiveHour && isCommunityWindowReady(tier.weekly.community);
  const contributorCount = unsupportedFiveHour
    ? (tier.weekly.community?.contributor_count ?? 0)
    : (community?.contributor_count ?? 0);
  const emptyNote = resolveRowEmptyNote(
    unsupportedFiveHour, community, communityMeta.min_contributors, s, t,
  );

  return (
    <div
      data-tier-row={tier.tier_key}
      data-current-tier={isFocusedOwned ? 'true' : undefined}
      role={isOwned ? 'button' : undefined}
      tabIndex={isOwned ? 0 : undefined}
      onClick={isOwned ? () => onSelectTier(tierKey) : undefined}
      onKeyDown={isOwned ? (e) => handleOwnedRowKeyDown(e, tierKey, onSelectTier) : undefined}
      className={`relative ${GRID_COLS_CLASS} min-h-[62px] px-3 py-1 transition-colors duration-150 ${
        isFocusedOwned ? 'rounded-lg' : ''
      } ${
        isOwned && !isFocusedOwned
          ? 'cursor-pointer rounded-lg hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_3%,transparent)]'
          : ''
      }`}
      style={{
        backgroundColor: isFocusedOwned
          ? `color-mix(in srgb, ${palette.accent} ${isDark ? 12 : 6}%, transparent)`
          : undefined,
        borderBottom: !isLast && !isFocusedOwned ? `1px solid ${rowDividerColor}` : undefined,
      }}
    >
      {isFocusedOwned && (
        <span
          aria-hidden="true"
          className="pointer-events-none absolute bottom-2 left-0 top-2 w-[3px] rounded-full"
          style={{ backgroundColor: palette.accent }}
        />
      )}

      <BenchmarkTierCell
        tierKey={tierKey} isDark={isDark} isFocusedOwned={isFocusedOwned} accent={palette.accent}
      />

      <div className="flex min-h-[56px] items-center">
        {layout && community ? (
          <QuotaValueRulerTrack
            tierKey={tierKey} layout={layout} community={community}
            weeklyRatioLabel={weeklyRatioLabel}
            currency={currency} cnyRate={cnyRate} isDark={isDark} surfaceBg={surfaceBg}
          />
        ) : (
          <RulerEmptyNote text={emptyNote} />
        )}
      </div>

      <BenchmarkMetricColumns
        layout={layout} community={community} weeklyFallbackReady={weeklyFallbackReady}
        weeklyFallbackP50={tier.weekly.community?.cost_usd_p50 ?? 0}
        contributorCount={contributorCount} currency={currency} cnyRate={cnyRate} isEnglish={isEnglish}
      />
    </div>
  );
}

function BenchmarksHeader({
  windowKey,
  onWindowKeyChange,
  hasAnyCommunityData,
  emptyNote,
  isDark,
}: {
  windowKey: QuotaValueWindowKey;
  onWindowKeyChange: (win: QuotaValueWindowKey) => void;
  hasAnyCommunityData: boolean;
  emptyNote: string;
  isDark: boolean;
}) {
  const { s } = useTranslation();

  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div className="flex flex-wrap items-baseline gap-x-2.5 gap-y-0.5 min-w-0">
        <h2 className="text-[15px] font-semibold tracking-tight text-[var(--studio-text-primary)]">
          {s.quotaValueCommunityTitle}
        </h2>
        {!hasAnyCommunityData && (
          <span
            data-community-empty-state="true"
            className="text-xs text-[var(--studio-text-muted)]"
          >
            {emptyNote}
          </span>
        )}
      </div>

      {hasAnyCommunityData && (
        <div className="flex flex-wrap items-center gap-4">
          <div
            aria-hidden="true"
            className="hidden sm:inline-flex items-center gap-3.5 text-xs text-[var(--studio-text-muted)]"
          >
            <span className="inline-flex items-center gap-1.5">
              <span
                className="inline-block h-2 w-2 rotate-45 rounded-[1.5px]"
                style={{
                  backgroundColor: isDark
                    ? 'var(--studio-text-accent)'
                    : 'var(--md-sys-color-primary)',
                }}
              />
              <span>{s.quotaValueLegendMine}</span>
            </span>
            <span className="inline-flex items-center gap-1.5">
              <span
                className="inline-block h-2 w-2 rounded-full"
                style={{ backgroundColor: 'var(--studio-tier-pro-accent)' }}
              />
              <span>{s.quotaValueLegendMedian}</span>
            </span>
          </div>

          <StudioSegmented<QuotaValueWindowKey>
            size="sm"
            value={windowKey}
            onChange={onWindowKeyChange}
            options={[
              { value: 'five_hour', label: s.quotaValueWindowFiveHourTab },
              { value: 'weekly', label: s.quotaValueWindowWeeklyTab },
            ]}
          />
        </div>
      )}
    </div>
  );
}

export const QuotaValueCommunityBenchmarks: React.FC<QuotaValueCommunityBenchmarksProps> = ({
  tiers, selectedTierKey, onSelectTier, windowKey, onWindowKeyChange,
  communityMeta, currency, cnyRate, isDark, isEnglish,
}) => {
  const { s } = useTranslation();
  const surfaceBg = isDark
    ? 'var(--md-sys-color-surface-container)'
    : 'var(--md-sys-color-surface-container-lowest)';
  const rowDividerColor = 'color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)';
  const hasAnyCommunityData = useMemo(
    () =>
      tiers.some((tier) => {
        const dual = windowKey === 'five_hour' ? tier.five_hour : tier.weekly;
        return (
          isCommunityWindowReady(dual.community) ||
          (dual.community?.contributor_count ?? 0) > 0 ||
          (windowKey === 'five_hour' && !tier.five_hour_supported && isCommunityWindowReady(tier.weekly.community))
        );
      }),
    [tiers, windowKey],
  );
  const offline = !communityMeta.available || communityMeta.offline_fallback;
  const emptyNote = offline ? s.quotaValueCommunityOfflineDesc : s.quotaValueCommunityNoData;

  return (
    <section
      aria-label={s.quotaValueCommunityTitle}
      className={`flex flex-col rounded-2xl border p-4 shadow-xs ${hasAnyCommunityData ? 'flex-1' : ''}`}
      style={{
        backgroundColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container) 86%, transparent)'
          : 'var(--md-sys-color-surface-container-lowest)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
      }}
    >
      <BenchmarksHeader
        windowKey={windowKey} onWindowKeyChange={onWindowKeyChange}
        hasAnyCommunityData={hasAnyCommunityData} emptyNote={emptyNote} isDark={isDark}
      />

      {hasAnyCommunityData && (
        <div className="mt-3 overflow-x-auto">
          <div className="min-w-[660px]">
            <div
              aria-hidden="true"
              className={`${GRID_COLS_CLASS} border-b px-3 pb-2 text-xs font-medium text-[var(--studio-text-muted)]`}
              style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)' }}
            >
              <div>{s.quotaValueColTier}</div>
              <div>{s.quotaValueColRuler}</div>
              <div className="text-right">{s.quotaValueColMedian}</div>
              <div className="text-right">{s.quotaValueColMinMax}</div>
              <div className="text-right">{s.quotaValueColUsers}</div>
            </div>
            <div className="flex flex-col">
              {tiers.map((tier, idx) => (
                <BenchmarkTierRow
                  key={tier.tier_key} tier={tier} isLast={idx === tiers.length - 1}
                  selectedTierKey={selectedTierKey} onSelectTier={onSelectTier} windowKey={windowKey}
                  communityMeta={communityMeta} currency={currency} cnyRate={cnyRate}
                  isDark={isDark} isEnglish={isEnglish} surfaceBg={surfaceBg} rowDividerColor={rowDividerColor}
                />
              ))}
            </div>
          </div>
        </div>
      )}
    </section>
  );
};
