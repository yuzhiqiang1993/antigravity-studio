import type { AccountInfo, AccountQuotaSnapshot, ModelQuotaInfo } from '../../types';
import { resolveTierGroup } from '../../domain/quota/tierResolver.ts';
import { argonQuotaDisplay, isArgonQuota, isIndependentArgonGroup } from '../../domain/quota/argonQuota.ts';
import { familyQuotaBuckets, lowestQuota } from '../../domain/quota/quotaBuckets.ts';
import { normalizedDisplayGroups } from '../../domain/quota/types.ts';
import type { SchedulingGroup } from '../../domain/quota/modelCapabilities';
import type {
  AccountsSortDirection,
  AccountsSortMode,
  AccountModelTab,
} from '../../domain/quota/types';

export interface AccountUrgencyDiagnosis {
  weeklyScore: number | null;
  fiveHourScore: number | null;
  combinedScore: number | null;
  formattedWeeklyScore: string;
  formattedFiveHourScore: string;
  formattedCombinedScore: string;
}

export interface DisplaySortOptions {
  /** 已解析的运行中/宽限期宿主邮箱；显式空列表不采用旧主号或合并邮箱兜底。 */
  activeHostEmails?: string[];
  /** 旧调用方兼容字段；新调用方使用 activeHostEmails。 */
  ideActiveEmail?: string | null;
  appCliActiveEmail?: string | null;
  /** 未提供宿主列表且旧邮箱为空时使用的兜底主号账号 ID。 */
  fallbackHostAccountId?: string | null;
  /** 候选阈值百分比 */
  candidateMinPercent?: number;
  /** 是否将当前宿主登录账号置顶（仅固定宿主登录态，不因瞬时在途请求插队移位） */
  pinActive?: boolean;
}

/** 与 Go pool.WeeklyUrgencyScore / FiveHourUrgencyScore 同口径，不是 SWRR 最终权重。 */
interface QuotaUrgencyScores {
  weekly: number | null;
  fiveHour: number | null;
  combined: number | null;
}

interface AccountSortEntry {
  account: AccountInfo;
  isHost: boolean;
  isUnavailable: boolean;
  hasKnownField: boolean;
  urgencyCombined: number | null;
  weeklyExhausted: boolean;
  weeklyPriorityReset: number;
  weeklyPriorityRemaining: number;
  fiveHourRawRemaining: number;
  fieldNumeric: number;
  emailKey: string;
  addedAt: number;
  id: string;
}

const CLAUDE_STATUS_WEIGHT: Record<string, number> = {
  AVAILABLE: 0,
  RATE_LIMITED: 1,
  UNTESTED: 2,
  RESTRICTED: 3,
};

function claudeStatusWeight(status?: string): number {
  return (status && status in CLAUDE_STATUS_WEIGHT) ? CLAUDE_STATUS_WEIGHT[status] : 4;
}

function isSlotExhausted(slot: ModelQuotaInfo): boolean {
  return slot.isExhausted || slot.percentage <= 0 || slot.remainingFraction <= 0;
}

function slotRemainingValue(slot: ModelQuotaInfo | null | undefined): number {
  if (!slot || slot.isExhausted) return 0;
  const fraction = slot.remainingFraction;
  return typeof fraction === 'number' && Number.isFinite(fraction)
    ? fraction
    : (slot.percentage ?? 0) / 100;
}

function quotaUrgencyScores(
  snapshot: AccountQuotaSnapshot | null | undefined,
  family: SchedulingGroup,
  nowEpochSeconds: number
): QuotaUrgencyScores {
  const score = (window: 'weekly' | '5h'): number | null => {
    if (!snapshot || snapshot.isForbidden || snapshot.isError) return null;
    const quota = lowestQuota(quotaSlotsForFamily(snapshot, family, window));
    const seconds = (quota?.resetTimeEpochSeconds ?? 0) - nowEpochSeconds;
    if (!quota || !Number.isFinite(seconds) || seconds <= 0) return null;
    const fraction = quota.remainingFraction;
    if (!Number.isFinite(fraction) || fraction < 0 || fraction > 1) return null;
    // Argon 使用实际余量，不能把取整为 0% 的非零余额视为耗尽。
    if (quota.isExhausted || fraction === 0 || (family !== 'gemini-argon' && quota.percentage <= 0)) return 0;
    return fraction * 100 * (window === 'weekly' ? 86400 : 3600) / Math.max(seconds, 60);
  };
  const weekly = score('weekly');
  const fiveHour = score('5h');
  return {
    weekly,
    fiveHour,
    // Go CombinedUrgencyScore：5h 分 + 周分 * 1.5；两者都无有效证据时不可比较。
    combined: weekly === null && fiveHour === null ? null : (fiveHour ?? 0) + (weekly ?? 0) * 1.5,
  };
}

export function calculateAccountDiagnosis(
  snapshot: AccountQuotaSnapshot | null | undefined,
  family: SchedulingGroup,
  nowEpochSeconds: number = Math.floor(Date.now() / 1000)
): AccountUrgencyDiagnosis {
  const scores = quotaUrgencyScores(snapshot, family, nowEpochSeconds);
  return {
    weeklyScore: scores.weekly,
    fiveHourScore: scores.fiveHour,
    combinedScore: scores.combined,
    formattedWeeklyScore: scores.weekly?.toFixed(1) ?? '—',
    formattedFiveHourScore: scores.fiveHour?.toFixed(1) ?? '—',
    formattedCombinedScore: scores.combined?.toFixed(1) ?? '—',
  };
}

function matchesAccountFilter(
  acc: AccountInfo,
  normalizedQuery: string,
  selectedTag: string | null
): boolean {
  if (selectedTag != null && selectedTag !== '') {
    if (selectedTag === '__UNTAGGED__') {
      if (acc.tags && acc.tags.length > 0) return false;
    } else if (!(acc.tags || []).includes(selectedTag)) {
      return false;
    }
  }
  if (normalizedQuery === '') return true;
  const email = (acc.profile?.email || '').toLowerCase();
  const name = (acc.profile?.name || '').toLowerCase();
  const note = (acc.custom_note || '').toLowerCase();
  const tags = (acc.tags || []).join(' ').toLowerCase();
  return email.includes(normalizedQuery) ||
    name.includes(normalizedQuery) ||
    note.includes(normalizedQuery) ||
    tags.includes(normalizedQuery);
}

function createHostAccountMatcher(options?: DisplaySortOptions): (acc: AccountInfo) => boolean {
  const activeHostEmails = new Set(
    (options?.activeHostEmails ?? [options?.ideActiveEmail, options?.appCliActiveEmail])
      .map((email) => (email || '').trim().toLowerCase())
      .filter(Boolean)
  );
  // 与上面的 ?? 一致：只有未提供宿主列表时才允许兜底主号。
  const fallbackHostAccountId =
    options?.activeHostEmails == null && activeHostEmails.size === 0
      ? options?.fallbackHostAccountId ?? null
      : null;

  return (acc: AccountInfo): boolean => {
    const email = (acc.profile?.email || '').trim().toLowerCase();
    return Boolean(email && activeHostEmails.has(email)) ||
      Boolean(fallbackHostAccountId && acc.id === fallbackHostAccountId);
  };
}

function earliestFutureReset(slots: ModelQuotaInfo[], nowEpochSeconds: number): number | undefined {
  let earliest = Number.MAX_SAFE_INTEGER;
  for (const slot of slots) {
    const ts = slot.resetTimeEpochSeconds;
    if (typeof ts === 'number' && ts > nowEpochSeconds && ts < earliest) {
      earliest = ts;
    }
  }
  return earliest === Number.MAX_SAFE_INTEGER ? undefined : earliest;
}

function isAccountDisplayUnavailable(
  account: AccountInfo,
  snapshot: AccountQuotaSnapshot | undefined,
  targetFamily: 'gemini' | 'claude',
  weeklySlots: ModelQuotaInfo[],
  fiveHourSlots: ModelQuotaInfo[]
): boolean {
  return (
    resolveTierGroup(snapshot, account.status) === 'UNAVAILABLE' ||
    Boolean(snapshot?.isError) ||
    String(account.status || '').trim().toUpperCase() === 'ERROR' ||
    (targetFamily === 'claude' && account.claude_status === 'RESTRICTED') ||
    (targetFamily === 'gemini' && account.gemini_status === 'RESTRICTED') ||
    account.has_usable_credential !== true ||
    (weeklySlots.length > 0 && weeklySlots.every(isSlotExhausted)) ||
    (fiveHourSlots.length > 0 && fiveHourSlots.every(isSlotExhausted))
  );
}

function buildAccountSortEntry(
  account: AccountInfo,
  snapshot: AccountQuotaSnapshot | undefined,
  targetFamily: 'gemini' | 'claude',
  sortMode: AccountsSortMode,
  candidateMinPercent: number,
  nowEpochSeconds: number,
  isHostAccount: (acc: AccountInfo) => boolean
): AccountSortEntry {
  const weeklySlots = quotaSlotsForFamily(snapshot, targetFamily, 'weekly');
  const fiveHourSlots = quotaSlotsForFamily(snapshot, targetFamily, '5h');
  const weeklyLowest = lowestQuota(weeklySlots);
  const fiveHourLowest = lowestQuota(fiveHourSlots);

  const isUnavailable = isAccountDisplayUnavailable(
    account,
    snapshot,
    targetFamily,
    weeklySlots,
    fiveHourSlots
  );

  const isPriorityMode = sortMode === 'DEFAULT' || sortMode === 'CLAUDE_PRIORITY';
  let hasKnownField = false;
  let fieldNumeric = 0;
  switch (sortMode) {
    case 'DEFAULT':
    case 'CLAUDE_PRIORITY':
      hasKnownField = isEligibleForDisplayPriority(
        snapshot,
        weeklyLowest,
        fiveHourSlots,
        candidateMinPercent,
        nowEpochSeconds
      );
      break;
    case 'EMAIL_ASC':
      hasKnownField = true;
      break;
    case 'CLAUDE_AVAILABILITY':
      hasKnownField = true;
      fieldNumeric = claudeStatusWeight(account.claude_status);
      break;
    case 'GEMINI_FIVE_HOUR_QUOTA_DESC':
      hasKnownField = fiveHourLowest != null;
      fieldNumeric = slotRemainingValue(fiveHourLowest);
      break;
    case 'GEMINI_WEEKLY_QUOTA_DESC':
      hasKnownField = weeklyLowest != null;
      fieldNumeric = slotRemainingValue(weeklyLowest);
      break;
    case 'GEMINI_FIVE_HOUR_RESET_ASC':
      hasKnownField = fiveHourLowest != null;
      fieldNumeric = fiveHourLowest?.resetTimeEpochSeconds ?? Number.MAX_SAFE_INTEGER;
      break;
    case 'GEMINI_WEEKLY_RESET_ASC':
      hasKnownField = weeklyLowest != null;
      fieldNumeric = weeklyLowest?.resetTimeEpochSeconds ?? Number.MAX_SAFE_INTEGER;
      break;
    default:
      hasKnownField = false;
      break;
  }

  const weeklyExhausted = weeklyLowest
    ? isSlotExhausted(weeklyLowest)
    : fiveHourSlots.length > 0 && fiveHourSlots.every(isSlotExhausted);

  const weeklyResetValid =
    weeklyLowest?.resetTimeEpochSeconds && weeklyLowest.resetTimeEpochSeconds > nowEpochSeconds
      ? weeklyLowest.resetTimeEpochSeconds
      : undefined;
  const weeklyPriorityReset =
    weeklyResetValid ?? earliestFutureReset(fiveHourSlots, nowEpochSeconds) ?? Number.MAX_SAFE_INTEGER;
  const fiveHourRawRemaining = fiveHourLowest?.remainingFraction ?? 0;
  const weeklyPriorityRemaining = weeklyLowest?.remainingFraction ?? fiveHourRawRemaining;

  return {
    account,
    isHost: isHostAccount(account),
    isUnavailable,
    hasKnownField,
    urgencyCombined: isPriorityMode
      ? quotaUrgencyScores(snapshot, targetFamily, nowEpochSeconds).combined
      : null,
    weeklyExhausted,
    weeklyPriorityReset,
    weeklyPriorityRemaining,
    fiveHourRawRemaining,
    fieldNumeric,
    emailKey: (account.profile?.email || account.id).toLowerCase(),
    addedAt: account.added_at ?? 0,
    id: account.id || '',
  };
}

function compareWeeklyPriorityEntries(a: AccountSortEntry, b: AccountSortEntry): number {
  if (a.weeklyExhausted !== b.weeklyExhausted) return a.weeklyExhausted ? 1 : -1;
  const noResetA = a.weeklyPriorityReset === Number.MAX_SAFE_INTEGER;
  const noResetB = b.weeklyPriorityReset === Number.MAX_SAFE_INTEGER;
  if (noResetA !== noResetB) return noResetA ? 1 : -1;
  if (a.weeklyPriorityReset !== b.weeklyPriorityReset) {
    return a.weeklyPriorityReset - b.weeklyPriorityReset;
  }
  if (a.weeklyPriorityRemaining !== b.weeklyPriorityRemaining) {
    return b.weeklyPriorityRemaining - a.weeklyPriorityRemaining;
  }
  return b.fiveHourRawRemaining - a.fiveHourRawRemaining;
}

function compareEntryField(
  a: AccountSortEntry,
  b: AccountSortEntry,
  sortMode: AccountsSortMode,
  direction: AccountsSortDirection
): number {
  const sign = direction === 'ASC' ? 1 : -1;
  switch (sortMode) {
    case 'EMAIL_ASC':
      return sign * a.emailKey.localeCompare(b.emailKey);
    case 'CLAUDE_AVAILABILITY':
    case 'GEMINI_FIVE_HOUR_QUOTA_DESC':
    case 'GEMINI_WEEKLY_QUOTA_DESC':
    case 'GEMINI_FIVE_HOUR_RESET_ASC':
    case 'GEMINI_WEEKLY_RESET_ASC':
      return sign * (a.fieldNumeric - b.fieldNumeric);
    case 'CLAUDE_PRIORITY':
    case 'DEFAULT':
    default: {
      // 紧迫度已在前一步决定主次序；方向只影响紧迫度相同时的重置顺位打平。
      const priority = compareWeeklyPriorityEntries(a, b);
      return direction === 'DESC' ? -priority : priority;
    }
  }
}

/**
 * 账号展示排序：排序位置仅由稳定维度决定，与瞬时在途活跃会话解耦（活跃状态由卡片流光与状态点体现）。
 *
 * 排序层级：
 * 1. 当前宿主登录账号置顶（`pinActive` 开启时），不受额度耗尽、权限状态和排序方向影响；
 * 2. 其余不可用账号沉底，不受升降序影响；
 * 3. 有候选资格 / 字段有效的账号优先，再按所选排序字段比较（默认选号顺位按紧迫度降序）；
 * 4. 最后按 addedAt、id 稳定兜底。
 */
export function calculateDisplayAccounts(
  accounts: AccountInfo[],
  searchQuery: string,
  sortMode: AccountsSortMode,
  direction: AccountsSortDirection,
  quotas: Record<string, AccountQuotaSnapshot>,
  selectedTag: string | null,
  modelTab: AccountModelTab,
  nowEpochSeconds: number = Math.floor(Date.now() / 1000),
  options?: DisplaySortOptions
): AccountInfo[] {
  const targetFamily = modelTab === 'CLAUDE' ? 'claude' : 'gemini';
  const candidateMinPercent = options?.candidateMinPercent ?? 5;
  const pinActive = options?.pinActive ?? true;
  const query = searchQuery.trim().toLowerCase();
  const isHostAccount = createHostAccountMatcher(options);
  const isPriorityMode = sortMode === 'DEFAULT' || sortMode === 'CLAUDE_PRIORITY';

  // Schwartzian Transform：先过滤并为每个账号仅计算一次排序元数据，避免 sort 比较器重复扫描配额组。
  const entries: AccountSortEntry[] = [];
  for (const acc of accounts) {
    if (!matchesAccountFilter(acc, query, selectedTag)) continue;
    entries.push(
      buildAccountSortEntry(
        acc,
        quotas[acc.id],
        targetFamily,
        sortMode,
        candidateMinPercent,
        nowEpochSeconds,
        isHostAccount
      )
    );
  }

  entries.sort((a, b) => {
    if (pinActive && a.isHost !== b.isHost) {
      return a.isHost ? -1 : 1;
    }

    if (a.isUnavailable !== b.isUnavailable) {
      return a.isUnavailable ? 1 : -1;
    }

    if (a.hasKnownField !== b.hasKnownField) {
      return a.hasKnownField ? -1 : 1;
    }

    // 选号顺位：紧迫度越高越靠前，缺有效窗口的账号排在同层末尾。
    if (isPriorityMode && a.urgencyCombined !== b.urgencyCombined) {
      if (a.urgencyCombined === null) return 1;
      if (b.urgencyCombined === null) return -1;
      return b.urgencyCombined - a.urgencyCombined;
    }

    const field = compareEntryField(a, b, sortMode, direction);
    if (field !== 0) return field;

    if (a.addedAt !== b.addedAt) return a.addedAt - b.addedAt;
    return a.id.localeCompare(b.id);
  });

  return entries.map((entry) => entry.account);
}

export type ActivePromotionPartitionOptions = Pick<
  DisplaySortOptions,
  'ideActiveEmail' | 'appCliActiveEmail' | 'activeHostEmails' | 'fallbackHostAccountId' | 'pinActive'
>;

/**
 * 运行态热滞留稳定分区（O(N)）：
 * 在静态排序与筛选结果之上，将正在活跃或处于热滞留期的非宿主账号按首次上浮序号（FIFO）
 * 提升到「宿主登录账号之后、其余闲置可用账号之前」，同时保留其余不可用/耗尽账号沉底。
 */
export function applyActivePromotionOrder(
  accounts: AccountInfo[],
  promotedOrder: ReadonlyMap<string, number>,
  quotas: Record<string, AccountQuotaSnapshot>,
  modelTab: AccountModelTab = 'GEMINI',
  options?: ActivePromotionPartitionOptions
): AccountInfo[] {
  if (accounts.length <= 1 || promotedOrder.size === 0) {
    return accounts;
  }

  const pinActive = options?.pinActive ?? true;
  if (!pinActive) {
    return accounts;
  }

  const targetFamily: 'gemini' | 'claude' = modelTab === 'CLAUDE' ? 'claude' : 'gemini';
  const isHostAccount = createHostAccountMatcher(options);

  const hostAccounts: AccountInfo[] = [];
  const promotedEntries: Array<{ account: AccountInfo; seq: number }> = [];
  const regularAccounts: AccountInfo[] = [];
  const unavailableAccounts: AccountInfo[] = [];

  for (const account of accounts) {
    if (isHostAccount(account)) {
      hostAccounts.push(account);
      continue;
    }

    const seq = promotedOrder.get(account.id);
    if (seq !== undefined) {
      promotedEntries.push({ account, seq });
      continue;
    }

    const snapshot = quotas[account.id];
    const weeklySlots = quotaSlotsForFamily(snapshot, targetFamily, 'weekly');
    const fiveHourSlots = quotaSlotsForFamily(snapshot, targetFamily, '5h');
    const unavailable = isAccountDisplayUnavailable(
      account,
      snapshot,
      targetFamily,
      weeklySlots,
      fiveHourSlots
    );

    if (unavailable) {
      unavailableAccounts.push(account);
    } else {
      regularAccounts.push(account);
    }
  }

  if (promotedEntries.length === 0) {
    return accounts;
  }

  promotedEntries.sort((a, b) => a.seq - b.seq);
  const next = [
    ...hostAccounts,
    ...promotedEntries.map((entry) => entry.account),
    ...regularAccounts,
    ...unavailableAccounts,
  ];

  // 顺序未变时保留原数组引用，避免下游无效重渲染。
  if (next.length === accounts.length && next.every((acc, index) => acc.id === accounts[index].id)) {
    return accounts;
  }
  return next;
}

function quotaSlotsForFamily(
  snapshot: AccountQuotaSnapshot | null | undefined,
  family: string,
  window: '5h' | 'weekly'
): ModelQuotaInfo[] {
  if (!snapshot) return [];
  if (family === 'gemini-argon') {
    const argon = argonQuotaDisplay(snapshot);
    if (argon?.state === 'shared') return quotaSlotsForFamily(snapshot, 'gemini', window);
    if (argon?.state !== 'independent') return [];
    // summary 存在时只读独立池，不拿具体模型的 5h 标记制造窗口。
    const buckets = snapshot.groups?.length
      ? snapshot.groups.flatMap((group) => isIndependentArgonGroup(group)
        ? group.buckets || [] : (group.buckets || []).filter(isArgonQuota))
      : (snapshot.models || []).filter(isArgonQuota);
    return buckets.filter((bucket) => !bucket.disabled && bucket.window === window);
  }
  return familyQuotaBuckets(normalizedDisplayGroups(snapshot), family, window);
}

function isEligibleForDisplayPriority(
  snapshot: AccountQuotaSnapshot | null | undefined,
  weekly: ModelQuotaInfo | null | undefined,
  fiveHours: ModelQuotaInfo[],
  thresholdPercent: number,
  nowEpochSeconds: number
): boolean {
  if (!snapshot || snapshot.isForbidden || snapshot.isError) return false;
  // 与 Go IsEligibleForWeeklyResetSelection 的配额证据条件一致；不推测冷却或熔断状态。
  if (!weekly || weekly.isExhausted || !Number.isFinite(weekly.remainingFraction) ||
    weekly.remainingFraction <= 0 || weekly.remainingFraction > 1 ||
    !Number.isFinite(weekly.resetTimeEpochSeconds) || !weekly.resetTimeEpochSeconds ||
    weekly.resetTimeEpochSeconds <= nowEpochSeconds) return false;
  const threshold = (thresholdPercent < 1 ? 5 : thresholdPercent) / 100;
  return fiveHours.every((slot) =>
    !slot.isExhausted && Number.isFinite(slot.remainingFraction) &&
    slot.remainingFraction > threshold && slot.remainingFraction <= 1
  );
}
