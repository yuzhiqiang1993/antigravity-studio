import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import {
  isAccountPoolMember,
  normalizedDisplayGroups,
  resolveQuotaPercent,
} from '../types.ts';
import { argonQuotaDisplay } from '../argonQuota.ts';
import type { SchedulingGroup } from '../modelCapabilities.ts';

export type RelayStandbyRank =
  | 'PRIMARY'
  | 'SECONDARY'
  | 'STANDBY'
  | 'LOW_QUOTA'
  | 'INVALID_TOKEN'
  | 'EXCLUDED'
  | 'SERVING';

export interface RelayCandidateContext {
  quotas: Record<string, AccountQuotaSnapshot>;
  excludedIDs: Set<string>;
  servingIDs: Set<string>;
  topRelayAccountIDs: string[];
  schedulingGroup?: SchedulingGroup;
  candidateMinPercent: number;
}

function isProAccount(account: AccountInfo, snapshot?: AccountQuotaSnapshot): boolean {
  if (snapshot) {
    // 先看快照的付费计划证据，绝不回退到账号资料的静态默认值。
    const paid = String(snapshot.paidTierId || '').toLowerCase();
    if (paid) {
      if (paid === 'free-tier') return false;
      return /pro|ultra|enterprise/.test(paid);
    }
    if (snapshot.isPro) return true;
    const tier = String(snapshot.tier || '').toUpperCase();
    return tier === 'PRO' || tier === 'ULTRA' || tier === 'ENTERPRISE';
  }
  const tier = String(account.profile?.tier || '').toUpperCase();
  return tier === 'PRO' || tier === 'ULTRA' || tier === 'ENTERPRISE';
}

function familyBuckets(
  snapshot: AccountQuotaSnapshot | undefined,
  family: 'gemini' | 'claude',
  window?: '5h' | 'weekly'
) {
  const buckets =
    normalizedDisplayGroups(snapshot).find(
      (group) => (group.family || '').toLowerCase() === family
    )?.buckets || [];
  return window ? buckets.filter((bucket) => bucket.window === window) : buckets;
}

function percentOf(buckets: ReturnType<typeof familyBuckets>): number | null {
  if (buckets.length === 0) return null;
  return Math.min(...buckets.map((bucket) => resolveQuotaPercent(bucket)));
}

export function relayAccountPercent(
  account: AccountInfo,
  snapshot: AccountQuotaSnapshot | undefined,
  family: SchedulingGroup
): number | null {
  if (!snapshot || snapshot.isForbidden || snapshot.isError) return null;
  if (family === 'claude' && !isProAccount(account, snapshot)) return null;
  if (family === 'gemini-argon') {
    const argon = argonQuotaDisplay(snapshot);
    if (argon?.state === 'independent' && argon.weekly) return percentOf([argon.weekly]);
    return argon?.state === 'shared' ? percentOf(familyBuckets(snapshot, 'gemini')) : null;
  }
  return percentOf(familyBuckets(snapshot, family));
}

export function relayAccountMinPercent(
  account: AccountInfo,
  snapshot: AccountQuotaSnapshot | undefined,
  group?: SchedulingGroup,
): number | null {
  return group ? relayAccountPercent(account, snapshot, group) : null;
}

export function isRelayTokenInvalid(
  account: AccountInfo,
  snapshot: AccountQuotaSnapshot | undefined
): boolean {
  if (account.has_usable_credential !== true) return true;
  return !isAccountPoolMember(account, snapshot, new Set());
}

export function relaySuspensionMessageKeys(reason: string, strategy: string) {
  switch (reason.toUpperCase()) {
    case 'RATE_LIMITED':
      return { label: 'accountsBadgeSuspendedRateLimitedLabel', tooltip: 'accountsBadgeSuspendedRateLimitedTooltip' } as const;
    case 'QUOTA_LOW':
      return { label: 'accountsBadgeSuspendedQuotaLowLabel', tooltip: 'accountsBadgeSuspendedQuotaLowTooltip' } as const;
    case 'PREEMPTIVE':
      if (strategy === 'RESET_FIRST') {
        return { label: 'accountsBadgeSuspendedPreemptiveLabel', tooltip: 'accountsBadgeSuspendedPreemptiveTooltip' } as const;
      }
  }
  return { label: 'accountsBadgeSuspendedFailoverLabel', tooltip: 'accountsBadgeSuspendedFailoverTooltip' } as const;
}

export function relayCandidateSelectionState(
  candidates: AccountInfo[],
  quotas: Record<string, AccountQuotaSnapshot>,
  excludedIDs: Set<string>
) {
  const selectable = candidates.filter((account) => !isRelayTokenInvalid(account, quotas[account.id]));
  const selectedCount = selectable.filter((account) => !excludedIDs.has(account.id)).length;
  return {
    selectedCount,
    selectableCount: selectable.length,
    allSelected: selectable.length > 0 && selectedCount === selectable.length,
    noneSelected: selectable.length > 0 && selectedCount === 0,
  };
}

export function relayCandidateRank(
  account: AccountInfo,
  context: RelayCandidateContext,
  primaryStandbyID: string | null
): RelayStandbyRank {
  const snapshot = context.quotas[account.id];
  if (isRelayTokenInvalid(account, snapshot)) return 'INVALID_TOKEN';
  if (!isAccountPoolMember(account, snapshot, context.excludedIDs)) return 'EXCLUDED';
  if (context.servingIDs.has(account.id)) return 'SERVING';
  if (context.schedulingGroup && account.id === primaryStandbyID && context.topRelayAccountIDs.includes(account.id)) return 'PRIMARY';
  return 'STANDBY';
}

export function relayCandidateIDsInPriority(
  candidates: AccountInfo[],
  context: RelayCandidateContext
): string[] {
  if (!context.schedulingGroup) return [];
  const selectableIDs = new Set(candidates.filter((account) =>
    !context.servingIDs.has(account.id) &&
    !isRelayTokenInvalid(account, context.quotas[account.id]) &&
    isAccountPoolMember(account, context.quotas[account.id], context.excludedIDs)
  ).map((account) => account.id));
  // The RPC already applied group-specific admission and ordering. Absence is not quota exhaustion.
  return context.topRelayAccountIDs.filter((id) => selectableIDs.has(id));
}

/**
 * 对齐 CMP getAccountWeeklyPercent：聚合账号全部模型族的周窗口，
 * 任一族耗尽即视为 0，否则取最小剩余百分比。
 */
export function relayAccountWeeklyPercentAcrossFamilies(
  snapshot: AccountQuotaSnapshot | undefined
): number {
  if (!snapshot || snapshot.isForbidden || snapshot.isError) return 0;
  const weekly = normalizedDisplayGroups(snapshot).flatMap((group) =>
    group.buckets.filter((bucket) => bucket.window === 'weekly')
  );
  return weekly.length > 0 ? (percentOf(weekly) ?? 100) : 100;
}

export function relayCandidateSearchText(account: AccountInfo): string {
  return [
    account.profile?.email || '',
    account.profile?.name || '',
    account.custom_note || '',
    ...(account.tags || []),
  ]
    .join(' ')
    .toLowerCase();
}

export type RelayPoolDisableReason =
  | 'no_accounts'
  | 'single_account'
  | 'empty_pool'
  | 'host_only_pool'
  | null;

export function resolveRelayPoolDisableReason(
  accounts: AccountInfo[],
  quotas: Record<string, AccountQuotaSnapshot>,
  excludedIDs: Set<string>,
  hostAccountIDs: Set<string>,
): RelayPoolDisableReason {
  if (accounts.length === 0) return 'no_accounts';
  if (accounts.length < 2) return 'single_account';
  const poolMembers = accounts.filter(
    (account) => !isRelayTokenInvalid(account, quotas[account.id]) && !excludedIDs.has(account.id)
  );
  if (poolMembers.length === 0) return 'empty_pool';
  if (poolMembers.length === 1 && hostAccountIDs.has(poolMembers[0].id)) {
    return 'host_only_pool';
  }
  return null;
}

export function relayDisableReasonTooltipKey(reason: Exclude<RelayPoolDisableReason, null>) {
  switch (reason) {
    case 'single_account':
      return 'accountsRelaySingleAccountTooltip' as const;
    case 'empty_pool':
      return 'accountsRelayEmptyPoolTooltip' as const;
    case 'host_only_pool':
      return 'accountsRelayHostOnlyPoolTooltip' as const;
    default:
      return 'accountsRelayNoAccountsTooltip' as const;
  }
}
