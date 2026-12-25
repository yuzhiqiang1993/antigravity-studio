import React from 'react';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { useTranslation } from '../../../i18n';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import {
  formatQuotaPercent,
  inferUltraTierFromSnapshot,
  maskEmail,
  quotaColorVar,
  type PoolMemberQuotaItem,
  type UltraTierPreference,
} from '../../../domain/quota/types';
import { resolveAccountTierBadge } from '../../../domain/quota/tierBadgeStyle';
import { AccountTierBadge } from '../../../components/shared/AccountTierBadge';

interface PoolQuotaMemberListProps {
  members: PoolMemberQuotaItem[];
  accountsById: Map<string, AccountInfo>;
  quotas: Record<string, AccountQuotaSnapshot>;
  servingAccountIds?: ReadonlySet<string>;
  isPrivacyMode: boolean;
  isDark: boolean;
  onSelectUltraTier?: ((acc: AccountInfo, ultraTier: UltraTierPreference) => void) | null;
}

function statusDotColor(member: PoolMemberQuotaItem, isServing: boolean): string {
  if (isServing) return 'var(--md-sys-color-primary)';
  if (member.status === 'weekly_locked' || member.status === 'exhausted') {
    return 'var(--studio-status-error)';
  }
  if (member.status === 'below_threshold') return 'var(--studio-status-warning)';
  if (member.status === 'unsynced') return 'var(--studio-text-muted)';
  return 'var(--studio-status-success)';
}

function renderQuotaCell(
  prefix: string,
  percent: number | null,
  options: { locked?: boolean; lockedLabel?: string },
) {
  if (percent == null) {
    return (
      <span className="font-mono text-[11px] tabular-nums text-[var(--studio-text-muted)]">
        {prefix} --
      </span>
    );
  }
  const color = options.locked ? 'var(--studio-text-muted)' : quotaColorVar(percent);
  return (
    <span className="inline-flex items-baseline gap-0.5 whitespace-nowrap font-mono text-[11px] tabular-nums">
      <span className="font-sans text-[10px] text-[var(--studio-text-muted)]">{prefix}</span>
      <span className={`font-semibold ${options.locked ? 'line-through opacity-75' : ''}`} style={{ color }}>
        {formatQuotaPercent(percent)}%
      </span>
      {options.locked && options.lockedLabel && (
        <span
          className="ml-0.5 rounded px-1 py-px font-sans text-[9.5px] font-semibold leading-none"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--studio-status-error) 14%, transparent)',
            color: 'var(--studio-text-error)',
          }}
        >
          {options.lockedLabel}
        </span>
      )}
    </span>
  );
}

export const PoolQuotaMemberList: React.FC<PoolQuotaMemberListProps> = ({
  members,
  accountsById,
  quotas,
  servingAccountIds,
  isPrivacyMode,
  isDark,
  onSelectUltraTier,
}) => {
  const { t } = useTranslation();
  if (members.length === 0) return null;
  const hasUltra = members.some((m) => m.tier === 'ULTRA');

  return (
    <div
      className="flex flex-col gap-1.5 border-t pt-2.5"
      style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)' }}
    >
      <div className="flex items-center justify-between gap-2">
        <span className="text-[11px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>
          {t('accountsPoolQuotaMembersTitle', { count: members.length })}
        </span>
        <span className="text-[10.5px]" style={{ color: 'var(--studio-text-muted)' }}>
          {hasUltra && onSelectUltraTier
            ? t('accountsPoolQuotaMembersUltraHint')
            : t('accountsPoolQuotaMembersWeightHint')}
        </span>
      </div>

      <div
        className="max-h-[196px] divide-y overflow-y-auto overscroll-contain rounded-lg border"
        style={{
          backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface) ${isDark ? 45 : 70}%, transparent)`,
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)',
        }}
      >
        {members.map((member) => (
          <PoolMemberRow
            key={member.accountId}
            member={member}
            account={accountsById.get(member.accountId)}
            snapshot={quotas[member.accountId]}
            isServing={servingAccountIds?.has(member.accountId) ?? false}
            isPrivacyMode={isPrivacyMode}
            isDark={isDark}
            onSelectUltraTier={onSelectUltraTier}
          />
        ))}
      </div>
    </div>
  );
};

function PoolMemberRow({ member, account, snapshot, isServing, isPrivacyMode, isDark, onSelectUltraTier }: Pick<
  PoolQuotaMemberListProps, 'isPrivacyMode' | 'isDark' | 'onSelectUltraTier'
> & {
  member: PoolMemberQuotaItem;
  account?: AccountInfo;
  snapshot?: AccountQuotaSnapshot;
  isServing: boolean;
}) {
  const { s, t } = useTranslation();
  const displayEmail = isPrivacyMode ? maskEmail(member.email) : member.email;
  const badge = resolveAccountTierBadge(snapshot, account?.profile?.tier ?? member.tier, isDark, account?.ultra_tier);
  const inferredUltra = badge.tier === 'ULTRA' ? inferUltraTierFromSnapshot(snapshot) : null;
  const isWeeklyLocked = member.status === 'weekly_locked';

  return (
    <div
      className="flex items-center justify-between gap-2 px-2.5 py-1.5"
      style={{
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 28%, transparent)',
      }}
    >
      <div className="flex min-w-0 flex-1 items-center gap-1.5">
        <span
          aria-hidden="true"
          className="h-1.5 w-1.5 shrink-0 rounded-full"
          style={{ backgroundColor: statusDotColor(member, isServing) }}
        />
        <StudioTooltip text={displayEmail} position="above" className="min-w-0">
          <span
            className="block truncate font-mono text-[11px] font-medium"
            style={{ color: 'var(--md-sys-color-on-surface)' }}
          >
            {displayEmail}
          </span>
        </StudioTooltip>
        <AccountTierBadge
          badge={badge}
          s={s}
          compact
          inferredUltraTier={inferredUltra}
          onSelectUltraTier={
            account && onSelectUltraTier
              ? (tier) => onSelectUltraTier(account, tier)
              : null
          }
        />
      </div>

      <div className="flex shrink-0 items-center gap-2">
        {member.status === 'unsynced' ? (
          <span className="text-[10.5px]" style={{ color: 'var(--studio-text-muted)' }}>
            {t('accountsPoolQuotaMemberUnsynced')}
          </span>
        ) : (
          <>
            {renderQuotaCell(t('accountsPoolQuotaFiveHourLabel'), member.fiveHourPercent, {
              locked: isWeeklyLocked,
              lockedLabel: t('accountsPoolQuotaMemberLocked'),
            })}
            {renderQuotaCell(t('accountsPoolQuotaWeeklyLabel'), member.weeklyPercent, {})}
          </>
        )}
      </div>
    </div>
  );
}
