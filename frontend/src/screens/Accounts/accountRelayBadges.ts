import type { AccountInfo } from '../../types';
import type { TranslationContext } from '../../i18n';
import type { AccountRuntimeSession } from '../../domain/quota/accountActivity';
import { runtimeSchedulingGroup } from '../../domain/quota/modelCapabilities.ts';
import { relaySuspensionMessageKeys } from '../../domain/quota/accountPoolRelayLogic.ts';
import { maskEmail, type AccountCardState, type AccountServingStrategy } from '../../domain/quota/types.ts';

const EMPTY_RELAY_MAP = new Map<string, NonNullable<AccountCardState['relayByGroup']>>();

export interface AccountHostActivity {
  isIdeActive: boolean;
  isAppActive: boolean;
  isAppCliActive: boolean;
}

export function resolveAccountHostActivity(
  account: Pick<AccountInfo, 'profile'>,
  resolvedHostEmails: Record<string, string>,
): AccountHostActivity {
  const accEmail = (account.profile?.email || '').trim().toLowerCase();
  const matchesHostEmail = (email: string | undefined) => Boolean(accEmail && accEmail === email);
  const isIdeActive = matchesHostEmail(resolvedHostEmails.ide);
  const isAppActive = matchesHostEmail(resolvedHostEmails.app);
  const isAppCliActive = [
    resolvedHostEmails.app,
    resolvedHostEmails.cli,
    resolvedHostEmails.vscode,
    resolvedHostEmails.app_cli,
  ].some(matchesHostEmail);
  return { isIdeActive, isAppActive, isAppCliActive };
}

export function buildAccountRelayBadges(
  accounts: AccountInfo[],
  activeTabRelays: AccountRuntimeSession[],
  resolvedHostEmails: Record<string, string>,
  candidateMinPercent: number,
  isPrivacyMode: boolean,
  t: TranslationContext['t'],
): Map<string, NonNullable<AccountCardState['relayByGroup']>> {
  if (activeTabRelays.length === 0) return EMPTY_RELAY_MAP;
  const emailById = new Map<string, string>();
  for (const account of accounts) {
    emailById.set(account.id, account.profile?.email || String(account.id));
  }
  const groups = ['gemini', 'gemini-argon', 'claude'] as const;
  const relaysByGroup = {
    gemini: activeTabRelays.filter((assignment) => runtimeSchedulingGroup(assignment) === 'gemini'),
    'gemini-argon': activeTabRelays.filter((assignment) => runtimeSchedulingGroup(assignment) === 'gemini-argon'),
    claude: activeTabRelays.filter((assignment) => runtimeSchedulingGroup(assignment) === 'claude'),
  };
  const involvedIds = new Set<string>();
  for (const assignment of activeTabRelays) {
    const sid = String(assignment.serving_account_id || assignment.servingAccountId || '');
    const hid = String(assignment.host_account_id || assignment.hostAccountId || '');
    if (sid) involvedIds.add(sid);
    if (hid) involvedIds.add(hid);
  }
  const map = new Map<string, NonNullable<AccountCardState['relayByGroup']>>();
  for (const acc of accounts) {
    if (!involvedIds.has(acc.id)) continue;
    const { isIdeActive, isAppCliActive } = resolveAccountHostActivity(acc, resolvedHostEmails);
    const isHostAccount = isIdeActive || isAppCliActive;

    const relayByGroup: NonNullable<AccountCardState['relayByGroup']> = {};
    for (const group of groups) {
      const groupRelays = relaysByGroup[group];
      const targetRelay = isHostAccount
        ? groupRelays.find((assignment) => (assignment.host_account_id || assignment.hostAccountId) === acc.id)
        : undefined;
      const status: NonNullable<AccountCardState['relayByGroup']>[typeof group] = {
        isServing: groupRelays.some((assignment) => (assignment.serving_account_id || assignment.servingAccountId) === acc.id),
        servingStrategies: groupRelays
          .filter((assignment) => (assignment.serving_account_id || assignment.servingAccountId) === acc.id)
          .map((assignment) => assignment.routing_strategy as AccountServingStrategy),
      };
      if (targetRelay) {
        const servingId = String(targetRelay.serving_account_id || targetRelay.servingAccountId || '');
        const servingEmail = emailById.get(servingId) || servingId;
        const keys = relaySuspensionMessageKeys(
          String(targetRelay.suspended_reason || targetRelay.suspendedReason || ''),
          String(targetRelay.routing_strategy || '')
        );
        status.suspendedBadgeLabel = t(keys.label);
        status.suspendedTooltip = t(keys.tooltip, {
          threshold: candidateMinPercent,
          servingEmail: isPrivacyMode ? maskEmail(servingEmail) : servingEmail,
        });
      }
      relayByGroup[group] = status;
    }
    map.set(acc.id, relayByGroup);
  }
  return map;
}
