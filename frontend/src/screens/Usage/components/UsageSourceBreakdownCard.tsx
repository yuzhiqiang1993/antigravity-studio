import React, { useMemo } from 'react';
import { Code2, Laptop, Monitor, RotateCcw, Terminal } from 'lucide-react';
import type { UsageSourceBucket } from '../../../types/ipc';
import { DEFAULT_CNY_RATE, formatCount, formatTokens } from '../../../domain/usage/usageNumberFormatter';
import {
  formatCurrencyAmount,
  resolveSourceBreakdownRows,
  type ResolvedSourceRow,
  type UsageCurrency,
} from '../../../domain/usage/usageWorkbench';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { StudioAnimatedCounter } from './StudioAnimatedCounter';
import { useTranslation } from '../../../i18n';

interface UsageSourceBreakdownCardProps {
  buckets: UsageSourceBucket[];
  referenceBuckets: UsageSourceBucket[] | null;
  selectedSources: string[];
  currency: UsageCurrency;
  cnyRate?: number;
  pricingMatched: boolean;
  incomplete: boolean;
  isDark: boolean;
  onSelectSource: (sourceId: string) => void;
  onResetSources: () => void;
}

function sourceDisplayMeta(id: string, s: ReturnType<typeof useTranslation>['s']) {
  switch (id) {
    case 'standalone': return { label: s.usageSourceApp, icon: <Monitor size={13} strokeWidth={1.9} /> };
    case 'ide': return { label: s.usageSourceIde, icon: <Laptop size={13} strokeWidth={1.9} /> };
    case 'cli': return { label: s.usageSourceCli, icon: <Terminal size={13} strokeWidth={1.9} /> };
    case 'vscode': return { label: s.usageSourceVsCode, icon: <Code2 size={13} strokeWidth={1.9} /> };
    default: return { label: id, icon: <Monitor size={13} strokeWidth={1.9} /> };
  }
}

function SourceRowValueCell({
  row,
  currency,
  cnyRate,
  pricingMatched,
  incomplete,
  isEnglish,
}: {
  row: ResolvedSourceRow;
  currency: UsageCurrency;
  cnyRate: number;
  pricingMatched: boolean;
  incomplete: boolean;
  isEnglish: boolean;
}) {
  const showMoney = pricingMatched && row.costUsd > 0;
  const prefix = incomplete ? '≈' : '';
  const moneyAmount = currency === 'cny' ? row.costUsd * cnyRate : row.costUsd;
  return (
    <span
      className="text-right font-mono text-[11.5px] font-semibold tabular-nums whitespace-nowrap"
      style={{ color: row.dimmed ? 'var(--studio-text-muted)' : 'var(--studio-text-primary)' }}
    >
      {showMoney ? (
        <StudioAnimatedCounter
          key="money"
          value={moneyAmount}
          round={false}
          format={(v) => `${prefix}${formatCurrencyAmount(v, currency)}`}
        />
      ) : row.totalTokens > 0 ? (
        <StudioAnimatedCounter
          key="tokens"
          value={row.totalTokens}
          format={(v) => formatTokens(v, isEnglish)}
        />
      ) : (
        '—'
      )}
    </span>
  );
}

function SourceRowButton({
  row,
  currency,
  cnyRate,
  pricingMatched,
  incomplete,
  isEnglish,
  onSelectSource,
}: {
  row: ResolvedSourceRow;
  currency: UsageCurrency;
  cnyRate: number;
  pricingMatched: boolean;
  incomplete: boolean;
  isEnglish: boolean;
  onSelectSource: (sourceId: string) => void;
}) {
  const { s, t } = useTranslation();
  const meta = sourceDisplayMeta(row.id, s);
  const pct = row.shareRatio * 100;
  const barWidth = row.shareRatio > 0 ? Math.max(4, Math.min(100, pct)) : 0;

  const tooltip = `${meta.label} · ${formatTokens(row.totalTokens, isEnglish)} Tokens · ${t('usageWbCallsBrief', { count: formatCount(row.calls) })} · ${s.usageWbSourceClickToFilter}`;

  return (
    <StudioTooltip text={tooltip}>
      <button
        type="button"
        onClick={() => onSelectSource(row.id)}
        aria-pressed={row.selected}
        className="w-full grid grid-cols-[minmax(112px,1.25fr)_minmax(58px,1fr)_42px_66px] items-center gap-2 rounded-xl border px-2.5 py-1.5 text-left text-xs transition-all cursor-pointer active:scale-[0.99]"
        style={{
          backgroundColor: row.selected
            ? 'color-mix(in srgb, var(--md-sys-color-primary) 10%, transparent)'
            : 'transparent',
          borderColor: row.selected
            ? 'color-mix(in srgb, var(--md-sys-color-primary) 42%, transparent)'
            : 'transparent',
        }}
      >
        <span className="flex items-center gap-2 min-w-0">
          <span
            className="shrink-0"
            style={{
              color: row.selected
                ? 'var(--studio-text-accent)'
                : row.dimmed
                  ? 'var(--studio-text-muted)'
                  : 'var(--studio-text-secondary)',
            }}
          >
            {meta.icon}
          </span>
          <span
            className="truncate font-medium"
            style={{
              color: row.selected
                ? 'var(--studio-text-accent)'
                : row.dimmed
                  ? 'var(--studio-text-muted)'
                  : 'var(--studio-text-primary)',
            }}
          >
            {meta.label}
          </span>
        </span>

        <div
          className="h-2 w-full rounded-full overflow-hidden"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-on-surface) 7%, transparent)',
            opacity: row.dimmed ? 0.45 : 1,
          }}
        >
          {barWidth > 0 && (
            <div
              className="h-full rounded-full transition-[width] duration-300 ease-out"
              style={{
                width: `${barWidth}%`,
                backgroundColor: row.selected
                  ? 'var(--md-sys-color-primary)'
                  : 'color-mix(in srgb, var(--md-sys-color-primary) 72%, transparent)',
              }}
            />
          )}
        </div>

        <span
          className="text-right font-mono text-[11px] font-semibold tabular-nums"
          style={{ color: row.dimmed ? 'var(--studio-text-muted)' : 'var(--studio-text-secondary)' }}
        >
          <StudioAnimatedCounter value={pct} format={(v) => `${v}%`} />
        </span>

        <SourceRowValueCell
          row={row}
          currency={currency}
          cnyRate={cnyRate}
          pricingMatched={pricingMatched}
          incomplete={incomplete}
          isEnglish={isEnglish}
        />
      </button>
    </StudioTooltip>
  );
}

export const UsageSourceBreakdownCard: React.FC<UsageSourceBreakdownCardProps> = ({
  buckets,
  referenceBuckets,
  selectedSources,
  currency,
  cnyRate = DEFAULT_CNY_RATE,
  pricingMatched,
  incomplete,
  isDark,
  onSelectSource,
  onResetSources,
}) => {
  const { s, t, language } = useTranslation();
  const isEnglish = language === 'en-US';
  const isFiltered = selectedSources.some((id) => id && id !== 'all');

  const rows = useMemo(
    () =>
      resolveSourceBreakdownRows({
        liveBuckets: buckets,
        referenceBuckets,
        selectedSources,
        preferCost: pricingMatched,
      }),
    [buckets, referenceBuckets, selectedSources, pricingMatched],
  );
  const activeClientCount = rows.filter((r) => r.calls > 0 || r.totalTokens > 0).length;

  return (
    <div
      className="flex flex-col rounded-2xl border p-3.5 shadow-xs select-none"
      style={{
        background: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container) 86%, transparent)'
          : 'var(--md-sys-color-surface-container-lowest)',
        borderColor: 'var(--md-sys-color-outline-variant)',
      }}
    >
      <div className="flex items-center justify-between gap-2 mb-2">
        <h3 className="text-[14px] font-semibold text-[var(--studio-text-primary)] truncate">
          {s.usageWbSourceSectionTitle}
        </h3>
        {isFiltered ? (
          <button
            type="button"
            onClick={onResetSources}
            className="inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[11px] font-semibold text-[var(--studio-text-accent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,transparent)] transition-colors cursor-pointer"
          >
            <RotateCcw size={11} />
            <span>{s.usageWbSourceReset}</span>
          </button>
        ) : (
          <span className="text-[11px] font-mono text-[var(--studio-text-muted)]">
            {t('usageWbSourceCount', { count: activeClientCount })}
          </span>
        )}
      </div>

      {activeClientCount === 0 ? (
        <div className="py-6 text-center text-xs text-[var(--studio-text-muted)]">
          {s.usageWbSourceEmpty}
        </div>
      ) : (
        <div className="space-y-1.5">
          {rows.map((row) => (
            <SourceRowButton
              key={row.id}
              row={row}
              currency={currency}
              cnyRate={cnyRate}
              pricingMatched={pricingMatched}
              incomplete={incomplete}
              isEnglish={isEnglish}
              onSelectSource={onSelectSource}
            />
          ))}
        </div>
      )}
    </div>
  );
};
