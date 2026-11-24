import React from 'react';
import { StudioTierBadge } from '../components/StudioTierBadge';
import { familyQuotaBuckets, lowestQuota } from '../domain/quota/quotaBuckets';
import { resolveAccountTierBadge, tierBadgeStyle } from '../domain/quota/tierBadgeStyle';
import type { ResolvedTier } from '../domain/quota/tierResolver';
import { quotaColorVar, type PoolWindowQuota } from '../domain/quota/types';
import type {
  AccountInfo,
  AccountQuotaSnapshot,
  ModelQuotaInfo,
} from '../types';
import type { TrayCopy } from './trayTokens';
import {
  TrayDispatchRowItem,
  compactDispatchReason,
  compactMinuteTime,
  compactSourceLabel,
  type TrayDispatchRowItemProps,
} from './TrayDispatchRowItem';

export {
  TrayDispatchRowItem,
  compactDispatchReason,
  compactMinuteTime,
  compactSourceLabel,
  type TrayDispatchRowItemProps,
};

export function normalizeExcludedSet(
  excludedIds: string[] | undefined,
  accounts: AccountInfo[],
): Set<string> {
  const byEmail = new Map(
    accounts.map((account) => [
      String(account.profile?.email || '').trim().toLowerCase(),
      account.id,
    ]),
  );
  return new Set(
    (excludedIds || [])
      .map((raw) => String(raw || '').trim())
      .filter(Boolean)
      .map((id) => byEmail.get(id.toLowerCase()) || id),
  );
}

export function formatSlotPercent(slot: ModelQuotaInfo): number {
  if (slot.isExhausted) return 0;
  if (typeof slot.remainingFraction === 'number' && Number.isFinite(slot.remainingFraction)) {
    const clamped = Math.max(0, Math.min(1, slot.remainingFraction));
    const pct = Math.round(clamped * 100);
    return pct === 0 && clamped > 0 ? 1 : pct;
  }
  if (typeof slot.percentage === 'number' && Number.isFinite(slot.percentage)) {
    return Math.round(Math.max(0, Math.min(100, slot.percentage)));
  }
  return 0;
}

export function renderTierBadge(
  tier: ResolvedTier | null,
  options?: {
    snapshot?: AccountQuotaSnapshot;
    fallbackTier?: string | null;
    isDark?: boolean;
    size?: 'xs' | 'sm' | 'md';
  },
) {
  if (!tier && !options?.snapshot && !options?.fallbackTier) return null;
  const isDark = options?.isDark === true;
  const badge = options?.snapshot
    ? resolveAccountTierBadge(options.snapshot, options.fallbackTier ?? tier, isDark)
    : null;
  const finalTier = badge?.tier ?? tier;
  if (!finalTier) return null;
  const label =
    finalTier === 'ULTRA'
      ? 'Ultra'
      : finalTier === 'ENTERPRISE'
        ? 'Enterprise'
        : finalTier === 'PRO'
          ? 'Pro'
          : 'Free';
  const style = badge?.style ?? tierBadgeStyle(finalTier, isDark);
  return <StudioTierBadge tier={finalTier} label={label} style={style} size={options?.size ?? 'xs'} />;
}

export interface QuotaSummaryDisplay {
  text: string;
  tone: 'error' | 'warn' | 'muted' | 'normal';
}

export function buildAccountQuotaDisplay(
  acc: AccountInfo,
  quotaSnap: AccountQuotaSnapshot | undefined,
  copy: TrayCopy,
): QuotaSummaryDisplay {
  const isClaudeRep =
    acc.gemini_status === 'RESTRICTED' && acc.claude_status !== 'RESTRICTED';
  const repFamily = isClaudeRep ? 'claude' : 'gemini';

  if (
    acc.has_usable_credential === false ||
    String(acc.status || '').trim().toUpperCase() === 'EXPIRED'
  ) {
    return { text: copy.dispatch.credentialExpired, tone: 'error' };
  }

  const isForbidden = Boolean(
    quotaSnap?.isForbidden ||
      (quotaSnap as { is_forbidden?: boolean } | undefined)?.is_forbidden,
  );
  if (isForbidden) {
    return { text: copy.dispatch.forbidden403, tone: 'error' };
  }

  if (!quotaSnap) {
    return { text: copy.dispatch.pendingFetch, tone: 'muted' };
  }

  const groups = quotaSnap.groups ?? [];
  const fiveHour = lowestQuota(familyQuotaBuckets(groups, repFamily, '5h'));
  const weekly = lowestQuota(familyQuotaBuckets(groups, repFamily, 'weekly'));

  const parts: string[] = [];
  let minPct = 100;
  if (fiveHour) {
    const pct = formatSlotPercent(fiveHour);
    minPct = Math.min(minPct, pct);
    parts.push(`${copy.dispatch.fiveHourPrefix} ${pct}%`);
  }
  if (weekly) {
    const pct = formatSlotPercent(weekly);
    minPct = Math.min(minPct, pct);
    parts.push(`${copy.dispatch.weeklyPrefix} ${pct}%`);
  }

  if (parts.length === 0) {
    return {
      text: quotaSnap.isError ? copy.dispatch.fetchError : '—',
      tone: quotaSnap.isError ? 'warn' : 'muted',
    };
  }

  return {
    text: parts.join(' · '),
    tone: minPct <= 5 ? 'error' : minPct <= 15 ? 'warn' : 'normal',
  };
}

export function formatCompactPoolPercent(rawPercent: number): string {
  if (!Number.isFinite(rawPercent) || rawPercent <= 0) return '0%';
  const clamped = Math.min(100, rawPercent);
  const rounded = Math.round(clamped);
  return `${rounded === 0 ? 1 : rounded}%`;
}

export const PoolWindowValue: React.FC<{
  label: string;
  quota: PoolWindowQuota | null;
}> = ({ label, quota }) => {
  const pct = quota?.overallPercentage ?? 0;
  return (
    <span className="inline-flex items-baseline gap-1 whitespace-nowrap">
      <span className="text-[11px] font-medium text-[var(--studio-text-secondary)]">
        {label}
      </span>
      <span
        className="font-mono text-[11.5px] font-bold tabular-nums"
        style={{
          color: quota != null ? quotaColorVar(pct) : 'var(--studio-text-muted)',
        }}
      >
        {quota != null ? formatCompactPoolPercent(pct) : '--'}
      </span>
    </span>
  );
};
