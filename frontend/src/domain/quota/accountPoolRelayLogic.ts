import type { AccountInfo, AccountQuotaSnapshot } from '../../types';
import type { AccountPoolRelayConfig as RelayConfigSnapshot } from '../../types/ipc';
import { normalizeAccountPoolStrategy } from './accountPoolStrategy.ts';
import {
  type AccountPoolRelayConfig,
  DEFAULT_CANDIDATE_MIN_PERCENT,
  DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS,
  isAccountPoolMember,
  normalizedDisplayGroups,
  resolveQuotaPercent,
} from './types.ts';
import { representativeQuotaWindows } from './quotaBuckets.ts';
import type { SchedulingGroup } from './modelCapabilities.ts';
import { isPaidTier, resolveAccountTier } from './tierResolver.ts';

/** 兼容旧配置的缺省值，阈值和冷却时间与 Go NormalizeAccountPoolRelayConfig 一致。 */
export function normalizeRelayConfig(config?: RelayConfigSnapshot): AccountPoolRelayConfig {
  const threshold = config?.candidate_min_percent ?? 0;
  const cooldown = config?.rate_limit_cooldown_seconds ?? 0;
  return {
    enabled: config?.enabled ?? true,
    strategy: normalizeAccountPoolStrategy(config?.strategy),
    excluded_account_ids: config?.excluded_account_ids ?? [],
    candidate_min_percent: threshold >= 1 ? threshold : DEFAULT_CANDIDATE_MIN_PERCENT,
    rate_limit_cooldown_seconds: cooldown > 0 ? cooldown : DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS,
  };
}

export function normalizeExcludedAccountIDs(
  ids: string[] | undefined,
  accounts: AccountInfo[],
): Set<string> {
  if (!ids?.length) return new Set();
  const byEmail = new Map(
    accounts.map((account) => [
      String(account.profile?.email || '').trim().toLowerCase(),
      account.id,
    ]),
  );
  return new Set(
    ids
      .map((raw) => String(raw || '').trim())
      .filter(Boolean)
      .map((id) => byEmail.get(id.toLowerCase()) || id),
  );
}

export type RelayStandbyRank =
  | 'PRIMARY'
  | 'STANDBY'
  | 'INVALID_TOKEN'
  | 'EXCLUDED'
  | 'SERVING';

export interface RelayCandidateContext {
  quotas: Record<string, AccountQuotaSnapshot>;
  excludedIDs: Set<string>;
  servingIDs: Set<string>;
  topRelayAccountIDs: string[];
  schedulingGroup?: SchedulingGroup;
}

export function relayAccountPercents(snapshot: AccountQuotaSnapshot | undefined) {
  if (!snapshot || snapshot.isForbidden || snapshot.isError) return { gemini: null, claude: null };
  const groups = normalizedDisplayGroups(snapshot);
  const remaining = (family: SchedulingGroup) => {
    const { fiveHour, weekly } = representativeQuotaWindows(groups, family);
    if (!fiveHour && !weekly) return null;
    return Math.min(fiveHour ? resolveQuotaPercent(fiveHour) : 100, weekly ? resolveQuotaPercent(weekly) : 100);
  };
  return {
    gemini: remaining('gemini'),
    claude: isPaidTier(resolveAccountTier(snapshot)) ? remaining('claude') : null,
  };
}

export function isRelayTokenInvalid(
  account: AccountInfo,
  snapshot: AccountQuotaSnapshot | undefined
): boolean {
  return account.has_usable_credential !== true || !isAccountPoolMember(account, snapshot);
}

export function isConfiguredPoolAccount(
  account: AccountInfo,
  snapshot: AccountQuotaSnapshot | undefined,
  excludedIDs: Set<string>,
): boolean {
  return !isRelayTokenInvalid(account, snapshot) && !excludedIDs.has(account.id);
}

export function shouldShowPoolFilterOption(
  relayEnabled: boolean,
  relayDisableReason: RelayPoolDisableReason,
  selection: { selectedCount: number; allSelected: boolean },
): boolean {
  return relayEnabled && relayDisableReason === null && selection.selectedCount > 0 && !selection.allSelected;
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
  let selectableCount = 0;
  let selectedCount = 0;
  for (const account of candidates) {
    if (isRelayTokenInvalid(account, quotas[account.id])) continue;
    selectableCount++;
    if (!excludedIDs.has(account.id)) selectedCount++;
  }
  return {
    selectedCount,
    selectableCount,
    allSelected: selectableCount > 0 && selectedCount === selectableCount,
    noneSelected: selectableCount > 0 && selectedCount === 0,
  };
}

export function relayCandidateRank(
  account: AccountInfo,
  context: RelayCandidateContext,
  primaryStandbyID: string | null
): RelayStandbyRank {
  const snapshot = context.quotas[account.id];
  if (isRelayTokenInvalid(account, snapshot)) return 'INVALID_TOKEN';
  if (context.excludedIDs.has(account.id)) return 'EXCLUDED';
  if (context.servingIDs.has(account.id)) return 'SERVING';
  if (context.schedulingGroup && account.id === primaryStandbyID && context.topRelayAccountIDs.includes(account.id)) return 'PRIMARY';
  return 'STANDBY';
}

export function relayCandidateIDsInPriority(
  candidates: AccountInfo[],
  context: RelayCandidateContext
): string[] {
  if (!context.schedulingGroup) return [];
  const selectableIDs = new Set<string>();
  for (const account of candidates) {
    if (!context.servingIDs.has(account.id) &&
        isConfiguredPoolAccount(account, context.quotas[account.id], context.excludedIDs)) {
      selectableIDs.add(account.id);
    }
  }
  // The RPC already applied group-specific admission and ordering. Absence is not quota exhaustion.
  return context.topRelayAccountIDs.filter((id) => selectableIDs.has(id));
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
  let first: AccountInfo | undefined;
  for (const account of accounts) {
    if (!isConfiguredPoolAccount(account, quotas[account.id], excludedIDs)) continue;
    if (first) return null;
    first = account;
  }
  if (!first) return 'empty_pool';
  if (hostAccountIDs.has(first.id)) return 'host_only_pool';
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
