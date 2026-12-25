import { useEffect, useMemo, useState } from 'react';
import { ChevronRight, Eye, EyeOff } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { useTranslation, type TranslationContext } from '../../../i18n';
import { usePrivacyStore } from '../../../stores/usePrivacyStore';
import type { QuotaWindowSampleEvidence } from '../../../types/ipc';
import { formatTokens, formatUsdSubtitle } from '../../../domain/usage/usageNumberFormatter';
import type { UsageCurrency } from '../../../domain/usage/usageWorkbench';
import { formatQuotaValueMoney, type QuotaValueWindowKey } from '../../../domain/usage/quotaValueLogic';
import {
  buildSampleDisplayRows,
  formatSamplePercent,
  summarizeWindowSamples,
  type QuotaSampleDisplayRow,
  type WindowSampleSummary,
} from '../../../domain/usage/quotaValueSamples';
import { SampleRowModelTags } from './QuotaValueModelPills';

interface SampleContext {
  windowKey: QuotaValueWindowKey;
  contextLabel: string;
  samples?: readonly QuotaWindowSampleEvidence[] | null;
  currency: UsageCurrency;
  cnyRate: number;
  isDark: boolean;
  isEnglish: boolean;
}

function summaryLine(summary: WindowSampleSummary, props: SampleContext, { s, t }: TranslationContext) {
  const { uniqueAccountCount: count, sampleCount, minConsumed, maxConsumed, consumedPercents } = summary;
  const parts = [count === 1 ? s.quotaValueSamplesAccountCountOne : t('quotaValueSamplesAccountCount', { count })];
  if (sampleCount === 1) {
    parts.push(t('quotaValueSamplesSummaryUsedSingle', { pct: formatSamplePercent(minConsumed) }));
  } else {
    const percentages = sampleCount <= 3 ? consumedPercents : [...new Set([minConsumed, maxConsumed])];
    const list = percentages.map((pct) => `${formatSamplePercent(pct)}%`).join(sampleCount <= 3 ? ' / ' : '–');
    parts.push(t('quotaValueSamplesSummaryUsedMulti', { list }));
    if (sampleCount > 3) parts.push(t('quotaValueSamplesSummarySampleCount', { count: sampleCount }));
  }
  const value = summary.totalObservedCostUsd > 0
    ? `${summary.costLowerBound ? '≥' : '≈'} ${formatQuotaValueMoney(summary.totalObservedCostUsd, props.currency, props.cnyRate)}`
    : `${formatTokens(summary.totalObservedTokens, props.isEnglish)} tok`;
  parts.push(t('quotaValueSamplesSummaryObserved', { value }));
  return parts.join(' · ');
}

export function QuotaValueSampleSummaryStrip(props: SampleContext) {
  const i18n = useTranslation();
  const { s } = i18n;
  const [open, setOpen] = useState(false);
  const summary = useMemo(() => summarizeWindowSamples(props.samples), [props.samples]);
  if (!summary) return null;
  const title = props.windowKey === 'five_hour' ? s.quotaValueSamplesTitleFiveHour : s.quotaValueSamplesTitleWeekly;
  const text = summaryLine(summary, props, i18n);
  return (
    <>
      <button
        type="button"
        data-sample-summary-window={props.windowKey}
        aria-haspopup="dialog"
        aria-label={`${title} · ${text}`}
        onClick={() => setOpen(true)}
        className="group flex min-h-8 w-full cursor-pointer items-center justify-between gap-3 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] pt-2.5 text-left text-xs text-[var(--studio-text-muted)] transition-colors duration-150 hover:text-[var(--studio-text-primary)] focus-visible:outline-2 focus-visible:outline-[var(--md-sys-color-primary)]"
      >
        <span className="min-w-0 truncate tabular-nums" title={text}>{text}</span>
        <span className="inline-flex shrink-0 items-center gap-0.5 text-xs font-medium text-[var(--studio-text-accent)] transition-transform duration-150 ease-[cubic-bezier(0.22,1,0.36,1)] group-hover:translate-x-0.5">
          {s.quotaValueSamplesToggleOpen}<ChevronRight size={14} aria-hidden="true" />
        </span>
      </button>
      {open && (
        <QuotaValueSampleDialog
          {...props}
          title={title}
          summary={summary}
          onDismiss={() => setOpen(false)}
        />
      )}
    </>
  );
}

function SampleAmount({ amount, tokens, lowerBound, prominent, currency, cnyRate, isEnglish }: {
  amount: number;
  tokens: number;
  lowerBound: boolean;
  prominent?: boolean;
} & Pick<SampleContext, 'currency' | 'cnyRate' | 'isEnglish'>) {
  const value = currency === 'cny' ? amount * cnyRate : amount;
  return (
    <td className="align-top whitespace-nowrap py-4 pl-4 text-right font-mono tabular-nums">
      <div
        className={
          prominent
            ? 'text-[15px] font-bold leading-snug tracking-tight text-[var(--studio-text-primary)]'
            : 'text-[13px] font-medium leading-snug text-[var(--studio-text-secondary)]'
        }
      >
        {lowerBound && (
          <span className="mr-0.5 font-normal text-[var(--studio-text-warning)]">≥</span>
        )}
        {currency === 'cny' ? '¥' : '$'}{formatUsdSubtitle(value)}
      </div>
      <div className="mt-1 text-xs leading-tight text-[var(--studio-text-muted)]">
        {formatTokens(Math.round(tokens), isEnglish)} tok
      </div>
    </td>
  );
}

function SampleRow({ row, showEmail, isDark, ...money }: {
  row: QuotaSampleDisplayRow;
  showEmail: boolean;
} & Pick<SampleContext, 'currency' | 'cnyRate' | 'isDark' | 'isEnglish'>) {
  const { s, t } = useTranslation();
  const email = row.isRemovedAccount ? s.quotaValueSamplesRemovedAccount : showEmail ? row.rawEmail : row.maskedEmail;
  const metaLine = [row.shortDate, t('usageFilterCallCount', { count: row.requestCount })].filter(Boolean).join(' · ');
  return (
    <tr
      data-sample-row="true"
      className="border-b border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] text-[var(--studio-text-secondary)] transition-colors duration-150 last:border-b-0 hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_2.5%,transparent)]"
    >
      <th scope="row" className="align-top py-4 pr-4 text-left font-normal">
        <div
          className="truncate text-[13px] font-medium text-[var(--studio-text-primary)]"
          title={showEmail ? email : undefined}
        >
          {email}
        </div>
        {metaLine && (
          <div className="mt-1.5 text-xs tabular-nums text-[var(--studio-text-muted)]">
            {metaLine}
          </div>
        )}
      </th>
      <td className="align-top py-4 pr-4">
        {row.models.length ? <SampleRowModelTags models={row.models} isDark={isDark} /> : '—'}
      </td>
      <td className="align-top py-4 pl-5 pr-2 text-right font-mono tabular-nums">
        <span className="text-[13px] font-semibold leading-snug text-[var(--studio-text-primary)]">
          {row.consumedPercentText}%
        </span>
        <div
          aria-hidden="true"
          className="ml-auto mt-2 h-2 w-full max-w-[92px] overflow-hidden rounded-full"
          style={{
            backgroundColor: isDark
              ? 'color-mix(in srgb, var(--md-sys-color-on-surface) 12%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-on-surface) 8%, transparent)',
          }}
        >
          <div
            className="h-full rounded-full"
            style={{ width: `${row.consumedPercent}%`, backgroundColor: 'var(--md-sys-color-primary)' }}
          />
        </div>
      </td>
      <SampleAmount {...money} amount={row.observedCostUsd} tokens={row.observedTokens} lowerBound={row.costLowerBound} />
      <SampleAmount {...money} amount={row.projectedFullCostUsd} tokens={row.projectedFullTokens} lowerBound={row.costLowerBound} prominent />
    </tr>
  );
}

export function QuotaValueSampleDialog({
  title, contextLabel, summary, samples, onDismiss, isDark, isEnglish, currency, cnyRate,
}: SampleContext & { title: string; summary: WindowSampleSummary; onDismiss: () => void }) {
  const { s, t } = useTranslation();
  const locked = usePrivacyStore((st) => st.isPrivacyMode);
  const [revealed, setRevealed] = useState(false);
  const showEmail = !locked && revealed;
  useEffect(() => { if (locked) setRevealed(false); }, [locked]);
  const rows = useMemo(() => buildSampleDisplayRows(samples), [samples]);
  const { sampleCount: count, uniqueAccountCount: accounts } = summary;
  const meta = count === 1 ? s.quotaValueSamplesMetaOneSample
    : accounts === 1 ? t('quotaValueSamplesMetaOneAccount', { samples: count })
    : t('quotaValueSamplesMeta', { samples: count, accounts });
  return (
    <StudioDialogScaffold
      title={`${contextLabel} · ${title}`}
      subtitle={meta}
      maxWidth={960}
      maxHeight="86vh"
      onDismiss={onDismiss}
      contentClassName="min-h-0 overflow-x-auto pb-5"
      headerAccessory={
        <StudioTooltip text={locked ? s.quotaValueSamplesPrivacyLockedTooltip : ''} position="below">
          <button
            type="button" disabled={locked} aria-pressed={showEmail} data-sample-email-toggle="true"
            onClick={() => { if (!locked) setRevealed(!showEmail); }}
            className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg px-2.5 text-[13px] font-medium text-[var(--studio-text-secondary)] transition-colors duration-150 hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_6%,transparent)] hover:text-[var(--studio-text-primary)] disabled:cursor-not-allowed disabled:opacity-55"
          >
            {showEmail ? <EyeOff size={15} /> : <Eye size={15} />}
            {showEmail ? s.quotaValueSamplesHideEmail : s.quotaValueSamplesShowEmail}
          </button>
        </StudioTooltip>
      }
      actions={
        summary.costLowerBound ? (
          <p className="text-xs text-[var(--studio-text-muted)]">{s.quotaValueSamplesLowerBound}</p>
        ) : undefined
      }
      actionsClassName="justify-start border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] pt-3 pb-4"
    >
      <table aria-label={title} className="w-full min-w-[780px] table-fixed border-collapse text-[13px]">
        <thead className="sticky top-0 z-10 bg-[var(--md-sys-color-surface-container-high)] text-left text-xs text-[var(--studio-text-muted)]">
          <tr className="border-b border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_70%,transparent)] [&>th]:pb-2.5 [&>th]:font-medium">
            <th scope="col" className="w-[29%] pr-4">{s.quotaValueSamplesAccount}</th>
            <th scope="col" className="w-[28%] pr-4">{s.quotaValueSamplesModels}</th>
            <th scope="col" className="w-[13%] pl-5 pr-2 text-right">{s.quotaValueSamplesRatio}</th>
            <th scope="col" className="w-[15%] pl-4 text-right">{s.quotaValueSamplesObserved}</th>
            <th scope="col" className="w-[15%] pl-4 text-right">{s.quotaValueSamplesProjected}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <SampleRow key={row.key} row={row} showEmail={showEmail} isDark={isDark} isEnglish={isEnglish} currency={currency} cnyRate={cnyRate} />
          ))}
        </tbody>
      </table>
    </StudioDialogScaffold>
  );
}
