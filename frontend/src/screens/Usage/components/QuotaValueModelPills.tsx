import React from 'react';
import type { QuotaValueModelShare } from '../../../types/ipc';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { useTranslation } from '../../../i18n';
import { formatTokens } from '../../../domain/usage/usageNumberFormatter';
import type { UsageCurrency } from '../../../domain/usage/usageWorkbench';
import { formatQuotaValueMoney } from '../../../domain/usage/quotaValueLogic';

const MAX_INLINE_MODEL_PILLS = 3;

export function formatReasoningLevelLabel(
  level: string | null | undefined,
  s: ReturnType<typeof useTranslation>['s'],
): string {
  const norm = String(level ?? '')
    .trim()
    .toLowerCase()
    .replace(/-/g, '_');
  switch (norm) {
    case 'x_high':
    case 'xhigh':
      return s.quotaValueReasoningXHigh;
    case 'max':
      return s.quotaValueReasoningMax;
    case 'high':
      return s.quotaValueReasoningHigh;
    case 'medium':
    case 'med':
      return s.quotaValueReasoningMedium;
    case 'low':
    case 'minimal':
      return s.quotaValueReasoningLow;
    case 'adaptive':
      return s.quotaValueReasoningAdaptive;
    case 'thinking':
      return s.quotaValueReasoningThinking;
    case 'off':
    case 'none':
      return s.quotaValueReasoningOff;
    default:
      return '';
  }
}

function reasoningToneColor(level: string | null | undefined, isDark: boolean): string {
  const norm = String(level ?? '')
    .trim()
    .toLowerCase()
    .replace(/-/g, '_');
  if (norm === 'x_high' || norm === 'xhigh' || norm === 'max') {
    return isDark ? '#C4B5FD' : '#5B21B6';
  }
  if (norm === 'high') return 'var(--studio-text-accent)';
  if (norm === 'medium' || norm === 'med') return isDark ? '#5EEAD4' : '#0F766E';
  return 'var(--studio-text-secondary)';
}

function formatSharePercent(share: number): string {
  if (!Number.isFinite(share) || share <= 0) return '0%';
  if (share < 0.01) return '<1%';
  return `${Math.min(100, Math.round(share * 100))}%`;
}

function formatModelTooltipLines(
  models: readonly QuotaValueModelShare[],
  currency: UsageCurrency,
  cnyRate: number,
  { s, language }: ReturnType<typeof useTranslation>,
): string {
  return models
    .map((item) => {
      const name = (item.display_name || item.model_id || '').trim() || '—';
      const level = formatReasoningLevelLabel(item.reasoning_level, s);
      const label = level ? `${name} · ${level}` : name;
      const parts = [label, formatSharePercent(item.share_ratio)];
      if (item.estimated_cost_usd && item.estimated_cost_usd > 0) {
        parts.push(`≈ ${formatQuotaValueMoney(item.estimated_cost_usd, currency, cnyRate)}`);
      } else if (item.estimated_tokens && item.estimated_tokens > 0) {
        parts.push(`${formatTokens(item.estimated_tokens, language)} ${s.quotaValueTokenUnit}`);
      }
      return parts.join('  ');
    })
    .join('\n');
}

function HeroModelRow({
  item,
  isDark,
  isPrimary,
}: {
  item: QuotaValueModelShare;
  isDark: boolean;
  isPrimary: boolean;
}) {
  const { s } = useTranslation();
  const name = (item.display_name || item.model_id || '').trim();
  if (!name) return null;
  const levelLabel = formatReasoningLevelLabel(item.reasoning_level, s);
  const levelColor = reasoningToneColor(item.reasoning_level, isDark);
  const barWidth = Math.max(4, Math.min(100, Math.round(Math.max(0, item.share_ratio) * 100)));

  return (
    <div
      data-model-pill="true"
      data-reasoning-level={item.reasoning_level || ''}
      className="flex items-center justify-between gap-3 text-[13px] leading-snug"
    >
      <div className="flex min-w-0 items-baseline gap-1.5">
        <span
          className={`truncate ${
            isPrimary
              ? 'font-medium text-[var(--studio-text-primary)]'
              : 'font-normal text-[var(--studio-text-secondary)]'
          }`}
          title={name}
        >
          {name}
        </span>
        {levelLabel && (
          <span className="shrink-0 text-xs font-medium" style={{ color: levelColor }}>
            {levelLabel}
          </span>
        )}
      </div>

      <div className="flex shrink-0 items-center gap-2.5">
        <div
          aria-hidden="true"
          className="h-1.5 w-16 overflow-hidden rounded-full"
          style={{
            backgroundColor: isDark
              ? 'color-mix(in srgb, var(--md-sys-color-on-surface) 11%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-on-surface) 7%, transparent)',
          }}
        >
          <div
            className="h-full rounded-full transition-[width] duration-300 ease-out motion-reduce:transition-none"
            style={{
              width: `${barWidth}%`,
              backgroundColor: isPrimary
                ? 'var(--md-sys-color-primary)'
                : 'color-mix(in srgb, var(--md-sys-color-primary) 48%, transparent)',
            }}
          />
        </div>
        <span
          className={`w-9 text-right font-mono text-xs tabular-nums ${
            isPrimary
              ? 'font-semibold text-[var(--studio-text-primary)]'
              : 'text-[var(--studio-text-muted)]'
          }`}
        >
          {formatSharePercent(item.share_ratio)}
        </span>
      </div>
    </div>
  );
}

function SampleModelLine({
  item,
  isDark,
  isPrimary,
}: {
  item: QuotaValueModelShare;
  isDark: boolean;
  isPrimary: boolean;
}) {
  const { s } = useTranslation();
  const name = (item.display_name || item.model_id || '').trim();
  if (!name) return null;
  const levelLabel = formatReasoningLevelLabel(item.reasoning_level, s);
  const levelColor = reasoningToneColor(item.reasoning_level, isDark);

  return (
    <div
      data-model-pill="true"
      data-reasoning-level={item.reasoning_level || ''}
      className="flex items-baseline justify-between gap-3 text-[13px] leading-snug"
    >
      <div className="flex min-w-0 items-baseline gap-1.5">
        <span
          className={`truncate ${
            isPrimary
              ? 'font-medium text-[var(--studio-text-primary)]'
              : 'font-normal text-[var(--studio-text-secondary)]'
          }`}
          title={name}
        >
          {name}
        </span>
        {levelLabel && (
          <span className="shrink-0 text-xs font-medium" style={{ color: levelColor }}>
            {levelLabel}
          </span>
        )}
      </div>
      <span
        className={`shrink-0 font-mono tabular-nums text-xs ${
          isPrimary
            ? 'font-semibold text-[var(--studio-text-primary)]'
            : 'text-[var(--studio-text-muted)]'
        }`}
      >
        {formatSharePercent(item.share_ratio)}
      </span>
    </div>
  );
}

interface HeroModelUsageRowProps {
  models?: readonly QuotaValueModelShare[] | null;
  currency: UsageCurrency;
  cnyRate: number;
  isDark: boolean;
}

export const HeroModelUsageRow: React.FC<HeroModelUsageRowProps> = ({
  models,
  currency,
  cnyRate,
  isDark,
}) => {
  const translation = useTranslation();
  const { s, t } = translation;
  const valid = (models ?? []).filter((m) => (m.display_name || m.model_id || '').trim() !== '');
  if (valid.length === 0) return null;

  const visible = valid.slice(0, MAX_INLINE_MODEL_PILLS);
  const tooltipText = `${s.quotaValueModelsAriaLabel}\n${formatModelTooltipLines(valid, currency, cnyRate, translation)}`;

  return (
    <StudioTooltip text={tooltipText} position="above" maxWidth={340} className="w-full">
      <div
        data-hero-model-mix="true"
        className="mt-3.5 w-full space-y-2"
        aria-label={s.quotaValueModelsAriaLabel}
      >
        <div className="flex items-baseline justify-between gap-2 text-xs text-[var(--studio-text-muted)]">
          <span className="font-medium text-[var(--studio-text-secondary)]">
            {s.quotaValueModelsHeading}
          </span>
          {valid.length > visible.length && (
            <span className="tabular-nums">
              {t('quotaValueModelsTotalCount', { count: valid.length })}
            </span>
          )}
        </div>
        <div className="flex flex-col gap-1.5">
          {visible.map((item, idx) => (
            <HeroModelRow
              key={`${item.model_id}|${item.reasoning_level ?? ''}`}
              item={item}
              isDark={isDark}
              isPrimary={idx === 0}
            />
          ))}
        </div>
      </div>
    </StudioTooltip>
  );
};

interface SampleRowModelTagsProps {
  models?: readonly QuotaValueModelShare[] | null;
  isDark: boolean;
}

export const SampleRowModelTags: React.FC<SampleRowModelTagsProps> = ({ models, isDark }) => {
  const valid = (models ?? []).filter((m) => (m.display_name || m.model_id || '').trim() !== '');
  if (valid.length === 0) return null;

  return (
    <div
      data-sample-row-models="true"
      className="flex flex-col gap-1.5"
    >
      {valid.slice(0, MAX_INLINE_MODEL_PILLS).map((item, idx) => (
        <SampleModelLine
          key={`${item.model_id}|${item.reasoning_level ?? ''}`}
          item={item}
          isDark={isDark}
          isPrimary={idx === 0}
        />
      ))}
    </div>
  );
};
