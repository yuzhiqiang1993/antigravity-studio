import type { TranslationContext } from '../../i18n/types';
import type { AccountInfo, AccountQuotaSnapshot, QuotaGroup } from '../../types';
import { hasExpiredCredential } from './accountAnomaly.ts';
import { familyQuotaBuckets, lowestQuota } from './quotaBuckets.ts';
import { proStandardBadgeStyle, resolveAccountTierBadge, type AccountTierBadgeMeta } from './tierBadgeStyle.ts';
import { isClaudeEligibleAccount, normalizedDisplayGroups } from './types.ts';

/** 解析与账号卡片一致的 Tier 徽章元数据；认证失效或既无快照又无资料档位时不展示 */
export function resolveWakeAccountTierBadge(
  account: AccountInfo,
  snapshot: AccountQuotaSnapshot | null | undefined,
  isDark: boolean,
): AccountTierBadgeMeta | null {
  if (hasExpiredCredential(account.status, snapshot)) return null;
  if (!snapshot && !account.profile?.tier) return null;

  const badge = resolveAccountTierBadge(snapshot, account.profile?.tier, isDark, account.ultra_tier);
  if (!snapshot && badge.tier === 'PRO' && account.claude_status === 'RESTRICTED') {
    return {
      ...badge,
      style: proStandardBadgeStyle(isDark),
      tooltipKey: 'accountsTierProGeminiOnlyTooltip',
    };
  }
  return badge;
}

function activeWindow(groups: QuotaGroup[], family: 'gemini' | 'claude', now: number) {
  return lowestQuota(familyQuotaBuckets(groups, family, '5h').filter(
    (bucket) => (bucket.resetTimeEpochSeconds ?? 0) > now,
  ));
}

/** 紧凑倒计时格式化（如 '3d 5h', '12h 30m', '< 1m'）；未设置或已过期返回 null */
function formatCompactCountdown(
  resetTimeEpochSeconds: number | null | undefined,
  nowEpochSeconds: number
): string | null {
  if (!resetTimeEpochSeconds || resetTimeEpochSeconds <= nowEpochSeconds) return null;
  const seconds = resetTimeEpochSeconds - nowEpochSeconds;
  const totalMinutes = Math.floor(seconds / 60);
  const hours = Math.floor(totalMinutes / 60);
  const minutes = totalMinutes % 60;
  const days = Math.floor(hours / 24);
  const remHours = hours % 24;
  if (days > 0) return remHours > 0 ? `${days}d ${remHours}h` : `${days}d`;
  if (hours > 0) return minutes > 0 ? `${hours}h ${minutes}m` : `${hours}h`;
  if (minutes > 0) return `${minutes}m`;
  return '< 1m';
}

export interface FamilyStatusMeta {
  text: string;
  tone: 'active' | 'inactive' | 'unavailable';
}

/** 向导各步共用真实的 5H 窗口，单次显示只归并一次额度分组。 */
export function wakeWindowStatuses(
  account: AccountInfo | null | undefined,
  snapshot: AccountQuotaSnapshot | null | undefined,
  now: number,
  t: TranslationContext['t'],
  showClaude = true,
): { gemini: FamilyStatusMeta; claude: FamilyStatusMeta } {
  if (!account) {
    const automatic: FamilyStatusMeta = { text: `5H · ${t('accountsWakeTargetAutoDetectBadge')}`, tone: 'inactive' };
    return { gemini: automatic, claude: automatic };
  }

  const groups = normalizedDisplayGroups(snapshot);
  const status = (family: 'gemini' | 'claude'): FamilyStatusMeta => {
    const countdown = formatCompactCountdown(activeWindow(groups, family, now)?.resetTimeEpochSeconds, now);
    return {
      text: `5H · ${countdown ?? t('accountsWakeWindowInactive')}`,
      tone: countdown ? 'active' : 'inactive',
    };
  };

  return {
    gemini: status('gemini'),
    claude: showClaude && isClaudeEligibleAccount(account, snapshot)
      ? status('claude')
      : { text: t('accountsWakeTargetSkippedReason'), tone: 'unavailable' },
  };
}

/** 筛选在当前已启用唤醒目标下存在未激活配额窗口的账号 ID 列表。 */
export function collectInactiveWakeAccountIds(
  accounts: AccountInfo[],
  quotas: Record<string, AccountQuotaSnapshot>,
  options: {
    wakeGemini: boolean;
    wakeClaude: boolean;
    nowEpochSeconds?: number;
  },
): string[] {
  const now = options.nowEpochSeconds ?? Math.floor(Date.now() / 1000);
  const inactiveIds: string[] = [];

  for (const acc of accounts) {
    const snapshot = quotas[acc.id];
    if (!snapshot) {
      inactiveIds.push(acc.id);
      continue;
    }
    const groups = normalizedDisplayGroups(snapshot);
    const inactive =
      (options.wakeGemini && !activeWindow(groups, 'gemini', now)) ||
      (options.wakeClaude && isClaudeEligibleAccount(acc, snapshot) &&
        !activeWindow(groups, 'claude', now));
    if (inactive) inactiveIds.push(acc.id);
  }

  return inactiveIds;
}
