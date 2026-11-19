import type { AccountInfo, AccountQuotaSnapshot, ModelQuotaInfo } from '../../types';
import { resolveTierGroup } from './tierResolver.ts';
import { argonQuotaDisplay, isArgonQuota } from './argonQuota.ts';
import { familyQuotaBuckets, lowestQuota } from './quotaBuckets.ts';
import { normalizedDisplayGroups } from './types.ts';
import type { SchedulingGroup } from './modelCapabilities';
import type {
  AccountsSortDirection,
  AccountsSortMode,
  AccountModelTab,
} from './types';

export interface AccountUrgencyDiagnosis {
  weeklyScore: number | null;
  fiveHourScore: number | null;
  combinedScore: number | null;
  formattedWeeklyScore: string;
  formattedFiveHourScore: string;
  formattedCombinedScore: string;
}

/** 与 Go pool.WeeklyUrgencyScore / FiveHourUrgencyScore 同口径，不是 SWRR 最终权重。 */
interface QuotaUrgencyScores {
  weekly: number | null;
  fiveHour: number | null;
  combined: number | null;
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

/**
 * 账号展示排序：先区分可用性和真实运行态，再按所选字段比较。
 *
 * 排序层级：
 * 1. 当前登录账号始终最前，不受额度耗尽、权限状态和排序方向影响；
 * 2. 其余不可用账号沉底，不受活跃状态和升降序影响；
 * 3. 有活跃会话的账号优先于普通账号，不将主号或历史绑定当作真实运行态；
 * 4. 普通账号按选号顺位排列：先有候选资格，再按紧迫度从高到低；
 * 5. 最后按 addedAt、id 稳定兜底。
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
  options?: {
    /** 已解析的运行中/宽限期宿主邮箱；显式空列表不采用旧主号或合并邮箱兜底。 */
    activeHostEmails?: string[];
    /** 旧调用方兼容字段；新调用方使用 activeHostEmails。 */
    ideActiveEmail?: string | null;
    appCliActiveEmail?: string | null;
    /** 未提供宿主列表且旧邮箱为空时使用的兜底主号账号 ID。 */
    fallbackHostAccountId?: string | null;
    /** 当前 Tab 正在执行请求的账号 ID 集合 */
    currentlyActiveAccountIds?: Set<string>;
    /** 候选阈值百分比 */
    candidateMinPercent?: number;
    /** 是否将活跃账号置顶 */
    pinActive?: boolean;
  }
): AccountInfo[] {
  const targetFamily = modelTab === 'CLAUDE' ? 'claude' : 'gemini';
  const currentlyActiveAccountIds = options?.currentlyActiveAccountIds ?? new Set<string>();
  const candidateMinPercent = options?.candidateMinPercent ?? 5;
  const pinActive = options?.pinActive ?? true;

  // ── 1. 过滤 ──
  const query = searchQuery.trim().toLowerCase();
  const list = accounts.filter((acc) => {
    if (selectedTag != null && selectedTag !== '') {
      if (selectedTag === '__UNTAGGED__') {
        if (acc.tags && acc.tags.length > 0) return false;
      } else if (!(acc.tags || []).includes(selectedTag)) {
        return false;
      }
    }
    if (query === '') return true;
    const email = (acc.profile?.email || '').toLowerCase();
    const name = (acc.profile?.name || '').toLowerCase();
    const note = (acc.custom_note || '').toLowerCase();
    const tags = (acc.tags || []).join(' ').toLowerCase();
    return email.includes(query) || name.includes(query) || note.includes(query) || tags.includes(query);
  });

  // ── 2. 不可用账号沉底；未拉取额度不等于不可用 ──
  const isUnavailable = (acc: AccountInfo): boolean => {
    const snap = quotas[acc.id];
    if (resolveTierGroup(snap, acc.status) === 'UNAVAILABLE' || snap?.isError) return true;
    if (String(acc.status || '').trim().toUpperCase() === 'ERROR') return true;
    if (targetFamily === 'claude' && acc.claude_status === 'RESTRICTED') return true;
    if (acc.has_usable_credential !== true) return true;
    return (['weekly', '5h'] as const).some((window) => {
      const slots = quotaSlotsForFamily(snap, targetFamily, window);
      return slots.length > 0 && slots.every((slot) => slot.isExhausted || slot.percentage <= 0 || slot.remainingFraction <= 0);
    });
  };

  const activeHostEmails = new Set((options?.activeHostEmails ?? [options?.ideActiveEmail, options?.appCliActiveEmail])
    .map((email) => (email || '').trim().toLowerCase()).filter(Boolean));
  // 与上面的 ?? 一致：只有未提供宿主列表时才允许兜底主号。
  const fallbackHostAccountId = options?.activeHostEmails == null && activeHostEmails.size === 0
    ? options?.fallbackHostAccountId ?? null : null;

  // ── 3. 固定优先级只看真实登录与活跃会话，不依赖调度策略 ──
  const isHostAccount = (acc: AccountInfo): boolean => {
    const email = (acc.profile?.email || '').trim().toLowerCase();
    return Boolean(email && activeHostEmails.has(email)) ||
      Boolean(fallbackHostAccountId && acc.id === fallbackHostAccountId);
  };
  const activityRank = (acc: AccountInfo): number => {
    if (!pinActive) return 2;
    if (isHostAccount(acc)) return 0;
    return currentlyActiveAccountIds.has(acc.id) ? 1 : 2;
  };

  // ── 4. 字段排序 ──
  const quotaSlot = (acc: AccountInfo, window: '5h' | 'weekly') =>
    lowestQuota(quotaSlotsForFamily(quotas[acc.id], targetFamily, window));

  const resetOf = (acc: AccountInfo, window: '5h' | 'weekly'): number => {
    const slot = quotaSlot(acc, window);
    return slot?.resetTimeEpochSeconds ?? Number.MAX_SAFE_INTEGER;
  };
  const remainOf = (acc: AccountInfo, window: '5h' | 'weekly'): number => {
    const slot = quotaSlot(acc, window);
    if (!slot) return 0;
    if (slot.isExhausted) return 0;
    const f = slot.remainingFraction;
    return typeof f === 'number' && Number.isFinite(f) ? f : (slot.percentage ?? 0) / 100;
  };

  const claudeWeight = (status?: string): number => {
    switch (status) {
      case 'AVAILABLE':
        return 0;
      case 'RATE_LIMITED':
        return 1;
      case 'UNTESTED':
        return 2;
      case 'RESTRICTED':
        return 3;
      default:
        return 4;
    }
  };

  const compareWeeklyPriority = (a: AccountInfo, b: AccountInfo): number => {
    const weeklyA = quotaSlot(a, 'weekly');
    const weeklyB = quotaSlot(b, 'weekly');
    const fiveHourA = quotaSlotsForFamily(quotas[a.id], targetFamily, '5h');
    const fiveHourB = quotaSlotsForFamily(quotas[b.id], targetFamily, '5h');

    const exhaustedA = weeklyA
      ? weeklyA.isExhausted || weeklyA.percentage <= 0 || weeklyA.remainingFraction <= 0
      : fiveHourA.length > 0 &&
        fiveHourA.every((slot) => slot.isExhausted || slot.percentage <= 0 || slot.remainingFraction <= 0);
    const exhaustedB = weeklyB
      ? weeklyB.isExhausted || weeklyB.percentage <= 0 || weeklyB.remainingFraction <= 0
      : fiveHourB.length > 0 &&
        fiveHourB.every((slot) => slot.isExhausted || slot.percentage <= 0 || slot.remainingFraction <= 0);
    if (exhaustedA !== exhaustedB) return exhaustedA ? 1 : -1;

    const resetA =
      (weeklyA?.resetTimeEpochSeconds && weeklyA.resetTimeEpochSeconds > nowEpochSeconds
        ? weeklyA.resetTimeEpochSeconds
        : undefined) ??
      fiveHourA
        .map((slot) => slot.resetTimeEpochSeconds)
        .filter((value): value is number => typeof value === 'number' && value > nowEpochSeconds)
        .sort((left, right) => left - right)[0] ??
      Number.MAX_SAFE_INTEGER;
    const resetB =
      (weeklyB?.resetTimeEpochSeconds && weeklyB.resetTimeEpochSeconds > nowEpochSeconds
        ? weeklyB.resetTimeEpochSeconds
        : undefined) ??
      fiveHourB
        .map((slot) => slot.resetTimeEpochSeconds)
        .filter((value): value is number => typeof value === 'number' && value > nowEpochSeconds)
        .sort((left, right) => left - right)[0] ??
      Number.MAX_SAFE_INTEGER;
    if ((resetA === Number.MAX_SAFE_INTEGER) !== (resetB === Number.MAX_SAFE_INTEGER)) {
      return resetA === Number.MAX_SAFE_INTEGER ? 1 : -1;
    }
    if (resetA !== resetB) return resetA - resetB;

    const fiveA = lowestQuota(fiveHourA)?.remainingFraction ?? 0;
    const fiveB = lowestQuota(fiveHourB)?.remainingFraction ?? 0;
    const remainingA = weeklyA?.remainingFraction ?? fiveA;
    const remainingB = weeklyB?.remainingFraction ?? fiveB;
    if (remainingA !== remainingB) return remainingB - remainingA;

    return fiveB - fiveA;
  };

  const compareField = (a: AccountInfo, b: AccountInfo): number => {
    const sign = direction === 'ASC' ? 1 : -1;
    switch (sortMode) {
      case 'EMAIL_ASC':
        return sign * (a.profile?.email || a.id).toLowerCase().localeCompare((b.profile?.email || b.id).toLowerCase());
      case 'CLAUDE_AVAILABILITY':
        return sign * (claudeWeight(a.claude_status) - claudeWeight(b.claude_status));
      case 'GEMINI_FIVE_HOUR_QUOTA_DESC':
        return sign * (remainOf(a, '5h') - remainOf(b, '5h'));
      case 'GEMINI_WEEKLY_QUOTA_DESC':
        return sign * (remainOf(a, 'weekly') - remainOf(b, 'weekly'));
      case 'GEMINI_FIVE_HOUR_RESET_ASC':
        return sign * (resetOf(a, '5h') - resetOf(b, '5h'));
      case 'GEMINI_WEEKLY_RESET_ASC':
        return sign * (resetOf(a, 'weekly') - resetOf(b, 'weekly'));
      case 'CLAUDE_PRIORITY':
      case 'DEFAULT':
      default: {
        // 紧迫度已在前一步决定主次序；方向只影响紧迫度相同时的重置顺位打平。
        const priority = compareWeeklyPriority(a, b);
        return direction === 'DESC' ? -priority : priority;
      }
    }
  };

  const eligibleForPriority = new Map<string, boolean>();
  for (const account of list) {
    eligibleForPriority.set(
      account.id,
      isEligibleForDisplayPriority(
        quotas[account.id],
        targetFamily,
        candidateMinPercent,
        nowEpochSeconds
      )
    );
  }
  const hasKnownField = (account: AccountInfo): boolean => {
    switch (sortMode) {
      case 'DEFAULT':
      case 'CLAUDE_PRIORITY':
        return eligibleForPriority.get(account.id) === true;
      case 'EMAIL_ASC':
      case 'CLAUDE_AVAILABILITY':
        return true;
      case 'GEMINI_FIVE_HOUR_QUOTA_DESC':
      case 'GEMINI_FIVE_HOUR_RESET_ASC':
        return quotaSlot(account, '5h') != null;
      case 'GEMINI_WEEKLY_QUOTA_DESC':
      case 'GEMINI_WEEKLY_RESET_ASC':
        return quotaSlot(account, 'weekly') != null;
      default:
        return false;
    }
  };

  // ── 5. 多级排序 ──
  list.sort((a, b) => {
    if (pinActive) {
      const hostA = isHostAccount(a);
      const hostB = isHostAccount(b);
      if (hostA !== hostB) return hostA ? -1 : 1;
    }

    const sinkA = isUnavailable(a) ? 1 : 0;
    const sinkB = isUnavailable(b) ? 1 : 0;
    if (sinkA !== sinkB) return sinkA - sinkB;

    const rankA = activityRank(a);
    const rankB = activityRank(b);
    if (rankA !== rankB) return rankA - rankB;

    const knownA = hasKnownField(a);
    const knownB = hasKnownField(b);
    if (knownA !== knownB) return knownA ? -1 : 1;

    // 选号顺位：紧迫度越高越靠前，缺有效窗口的账号排在同层末尾。
    if (sortMode === 'DEFAULT' || sortMode === 'CLAUDE_PRIORITY') {
      const urgencyA = quotaUrgencyScores(quotas[a.id], targetFamily, nowEpochSeconds).combined;
      const urgencyB = quotaUrgencyScores(quotas[b.id], targetFamily, nowEpochSeconds).combined;
      if (urgencyA !== urgencyB) {
        if (urgencyA === null) return 1;
        if (urgencyB === null) return -1;
        return urgencyB - urgencyA;
      }
    }

    const field = compareField(a, b);
    if (field !== 0) return field;

    const addedA = a.added_at ?? 0;
    const addedB = b.added_at ?? 0;
    if (addedA !== addedB) return addedA - addedB;
    return (a.id || '').localeCompare(b.id || '');
  });

  return list;
}

/**
 * 构造锁定排序的完整 ID 快照：
 * 保留全量排序的槽位结构，将当前屏幕可见卡片对应的槽位按可见顺序回填，
 * 确保点击锁定瞬间无位移，且清空搜索/筛选后其余卡片保持原本全局位置。
 */
export function buildLockedOrderSnapshot(
  renderedIds: readonly string[],
  allSortedIds: readonly string[],
): string[] {
  const renderedUnique: string[] = [];
  const renderedSet = new Set<string>();
  for (const id of renderedIds) {
    if (!renderedSet.has(id)) {
      renderedSet.add(id);
      renderedUnique.push(id);
    }
  }
  const result: string[] = [];
  const seenAll = new Set<string>();
  const emitted = new Set<string>();
  let renderedCursor = 0;
  for (const id of allSortedIds) {
    if (seenAll.has(id)) continue;
    seenAll.add(id);
    const target = renderedSet.has(id) ? renderedUnique[renderedCursor++] : id;
    if (target !== undefined && !emitted.has(target)) {
      emitted.add(target);
      result.push(target);
    }
  }
  while (renderedCursor < renderedUnique.length) {
    const id = renderedUnique[renderedCursor++];
    if (!emitted.has(id)) {
      emitted.add(id);
      result.push(id);
    }
  }
  return result;
}

/**
 * 按锁定时的账号 ID 快照重排展示列表；锁定后新增的账号保持当前顺序追加在末尾。
 */
export function applyLockedAccountOrder<T extends { id: string }>(
  items: readonly T[],
  lockedOrder: readonly string[],
): T[] {
  if (items.length <= 1 || lockedOrder.length === 0) {
    return [...items];
  }
  const indexById = new Map<string, number>();
  for (let i = 0; i < lockedOrder.length; i++) {
    const id = lockedOrder[i];
    if (!indexById.has(id)) {
      indexById.set(id, i);
    }
  }
  return [...items].sort((a, b) => {
    const indexA = indexById.get(a.id);
    const indexB = indexById.get(b.id);
    if (indexA !== undefined && indexB !== undefined) return indexA - indexB;
    if (indexA !== undefined) return -1;
    if (indexB !== undefined) return 1;
    return 0;
  });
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
      ? snapshot.groups.flatMap((group) => group.id?.toLowerCase() === 'gemini-argon'
        ? group.buckets || [] : (group.buckets || []).filter(isArgonQuota))
      : (snapshot.models || []).filter(isArgonQuota);
    return buckets.filter((bucket) => !bucket.disabled && bucket.window === window);
  }
  return familyQuotaBuckets(normalizedDisplayGroups(snapshot), family, window);
}


function isEligibleForDisplayPriority(
  snapshot: AccountQuotaSnapshot | null | undefined,
  family: string,
  thresholdPercent: number,
  nowEpochSeconds: number
): boolean {
  if (!snapshot || snapshot.isForbidden || snapshot.isError) return false;
  // 与 Go IsEligibleForWeeklyResetSelection 的配额证据条件一致；不推测冷却或熔断状态。
  const weekly = lowestQuota(quotaSlotsForFamily(snapshot, family, 'weekly'));
  if (!weekly || weekly.isExhausted || !Number.isFinite(weekly.remainingFraction) ||
    weekly.remainingFraction <= 0 || weekly.remainingFraction > 1 ||
    !Number.isFinite(weekly.resetTimeEpochSeconds) || !weekly.resetTimeEpochSeconds ||
    weekly.resetTimeEpochSeconds <= nowEpochSeconds) return false;
  const fiveHours = quotaSlotsForFamily(snapshot, family, '5h');
  const threshold = (thresholdPercent < 1 ? 5 : thresholdPercent) / 100;
  return fiveHours.every((slot) =>
    !slot.isExhausted && Number.isFinite(slot.remainingFraction) &&
    slot.remainingFraction > threshold && slot.remainingFraction <= 1
  );
}
