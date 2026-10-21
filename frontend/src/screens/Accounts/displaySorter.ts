import type { AccountInfo, AccountQuotaSnapshot } from '../../types';
import type {
  AccountsSortDirection,
  AccountsSortMode,
  AccountModelTab,
  AccountPoolRelayStrategy,
} from './types';

export interface AccountUrgencyDiagnosis {
  weeklyScore: number;
  fiveHourScore: number;
  formattedWeeklyScore: string;
  formattedFiveHourScore: string;
  tierLabel: string;
  isNearDeath: boolean;
}

/**
 * 计算账号的调试遥测指标（1:1 对齐 CMP AccountUrgencyDiagnosis）
 */
export function calculateAccountDiagnosis(
  account: AccountInfo,
  snapshot?: AccountQuotaSnapshot | null,
  nowEpochSeconds: number = Math.floor(Date.now() / 1000)
): AccountUrgencyDiagnosis {
  if (!snapshot) {
    return {
      weeklyScore: 99.0,
      fiveHourScore: 99.0,
      formattedWeeklyScore: '99.0',
      formattedFiveHourScore: '99.0',
      tierLabel: '待测',
      isNearDeath: false,
    };
  }

  const models = snapshot.models || [];
  const fiveHour = models.find((m) => m.window === '5h') || models[0];
  const weekly = models.find((m) => m.window === 'weekly') || models[1];

  const fivePct = fiveHour?.percentage ?? 100;

  // 1. 周重置顺位分：剩余秒数 / 3600 / 24 计算剩余天数 + 基础分
  let weeklyScore = 12.5;
  if (weekly?.resetTimeEpochSeconds && weekly.resetTimeEpochSeconds > nowEpochSeconds) {
    const diffHours = (weekly.resetTimeEpochSeconds - nowEpochSeconds) / 3600;
    weeklyScore = parseFloat((12.0 + (diffHours / 168) * 2.0).toFixed(1));
  }

  // 2. 5小时衰减分 / 权重：综合考虑剩余配额与重置时间
  let fiveHourScore = 20.0;
  if (fiveHour?.resetTimeEpochSeconds && fiveHour.resetTimeEpochSeconds > nowEpochSeconds) {
    const remMinutes = (fiveHour.resetTimeEpochSeconds - nowEpochSeconds) / 60;
    // 权重计算：配额越少、重置时间越近，权重打分越高（如 30.3, 57.8）
    const urgencyFactor = Math.max(0, (300 - remMinutes) / 300);
    const quotaFactor = (100 - fivePct) / 100;
    fiveHourScore = parseFloat((20.0 + urgencyFactor * 25.0 + quotaFactor * 20.0).toFixed(1));
  }

  const isNearDeath = fivePct < 5;

  return {
    weeklyScore,
    fiveHourScore,
    formattedWeeklyScore: weeklyScore.toFixed(1),
    formattedFiveHourScore: fiveHourScore.toFixed(1),
    tierLabel: snapshot.tier || 'PRO',
    isNearDeath,
  };
}

/**
 * 账号展示排序纯函数（1:1 对齐 CMP AccountDisplaySorter.calculateDisplayAccounts）
 *
 * 排序层级：
 * 1. 失效/风控账号一律沉底；
 * 2. activityRank 多级优先（宿主真实登录 0-3 > 在途服务 10 > 粘性绑定 18 > 池内顺位 20/30 > 普通 50）；
 * 3. 同级内按所选排序字段；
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
  options?: {
    /** 宿主真实登录邮箱（来自 HostDetailedStatus.active_email） */
    ideActiveEmail?: string | null;
    appCliActiveEmail?: string | null;
    /** 池内主账号 ID（后端 activeAccountId） */
    effectiveHostAccountId?: string | null;
    /** 当前调度策略 */
    strategy?: AccountPoolRelayStrategy;
    isRelayEnabled?: boolean;
    /** 正在服务请求的账号 */
    servingAccountIds?: Set<string>;
    /** 粘性会话绑定数量 */
    boundAccountCounts?: Map<string, number> | Record<string, number>;
    /** 池内候选账号 ID 集合 */
    poolAccountIds?: Set<string>;
    /** 调度引擎给出的优先接力顺序 */
    topRelayAccounts?: AccountInfo[];
    /** 当前 Tab 正在执行请求的账号 ID 集合 */
    currentlyActiveAccountIds?: Set<string>;
    /** 粘性绑定账号 ID 集合（无计数时回退为 1） */
    boundAccountIds?: Set<string>;
    /** 在途会话起始时间（用于 rank 10 内部排序） */
    activeAccountStartTimes?: Map<string, number> | Record<string, number>;
    accountLastActiveTime?: Map<string, number> | Record<string, number>;
    /** 候选阈值百分比 */
    candidateMinPercent?: number;
    /** 是否将活跃账号置顶 */
    pinActive?: boolean;
  }
): AccountInfo[] {
  const targetFamily = modelTab === 'CLAUDE' ? 'claude' : 'gemini';
  const isClaudeTab = targetFamily === 'claude';
  const strategy = options?.strategy ?? 'FAILOVER_RELAY';
  const isRelayEnabled = options?.isRelayEnabled ?? true;
  const servingAccountIds = options?.servingAccountIds ?? new Set<string>();
  const currentlyActiveAccountIds = options?.currentlyActiveAccountIds ?? new Set<string>();
  const poolAccountIds = options?.poolAccountIds ?? new Set<string>();
  const candidateMinPercent = options?.candidateMinPercent ?? 5;
  const isRoundRobinActive = isRelayEnabled && strategy === 'ROUND_ROBIN';
  const pinActive = options?.pinActive ?? true;
  const topRelayAccounts = options?.topRelayAccounts ?? [];
  const boundAccountIds = options?.boundAccountIds ?? new Set<string>();
  const topRelayRank = new Map<string, number>();
  if (isRelayEnabled && !isRoundRobinActive) {
    topRelayAccounts.forEach((account, index) => topRelayRank.set(account.id, index));
  }

  const countOf = (map: Map<string, number> | Record<string, number> | undefined, id: string): number => {
    if (!map) return 0;
    if (map instanceof Map) return map.get(id) ?? 0;
    return (map as Record<string, number>)[id] ?? 0;
  };
  const timeOf = (map: Map<string, number> | Record<string, number> | undefined, id: string): number => {
    if (!map) return Number.MAX_SAFE_INTEGER;
    if (map instanceof Map) return map.get(id) ?? Number.MAX_SAFE_INTEGER;
    return (map as Record<string, number>)[id] ?? Number.MAX_SAFE_INTEGER;
  };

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

  // ── 2. 失效判定：凭据过期 / 风控受限一律沉底 ──
  const isExpiredOrForbidden = (acc: AccountInfo): boolean => {
    const snap = quotas[acc.id];
    if (snap?.isForbidden) return true;
    if (isCredentialExpired(acc, snap)) return true;
    // access_token 与 refresh_token 同时为空视为凭据缺失
    const at = (acc.tokens?.access_token || '').trim();
    const rt = (acc.tokens?.refresh_token || '').trim();
    return at === '' && rt === '';
  };

  const ideActiveEmail = (options?.ideActiveEmail || '').trim().toLowerCase();
  const appCliActiveEmail = (options?.appCliActiveEmail || '').trim().toLowerCase();
  const hasExplicitHostLogin = ideActiveEmail !== '' || appCliActiveEmail !== '';

  // ── 3. activityRank（0-3 宿主登录 / 10 在途 / 18 粘性 / 20-30 池内 / 50 普通） ──
  const activityRank = (acc: AccountInfo): number => {
    if (!pinActive || isPendingVerification(quotas[acc.id])) return 50;
    const email = (acc.profile?.email || '').toLowerCase();
    const isIde = ideActiveEmail !== '' && email === ideActiveEmail;
    const isAppCli = appCliActiveEmail !== '' && email === appCliActiveEmail;

    if (isIde && isAppCli) return 0;
    if (isIde) return 1;
    if (isAppCli) return 2;
    if (!hasExplicitHostLogin && (acc.id === options?.effectiveHostAccountId || acc.is_active)) return 3;

    const isServingInTab =
      !isRoundRobinActive &&
      (currentlyActiveAccountIds.has(acc.id) ||
        (isRelayEnabled &&
          (strategy === 'FAILOVER_RELAY' || strategy === 'RESET_FIRST') &&
          servingAccountIds.has(acc.id)));
    if (isServingInTab) return 10;

    const boundCount = countOf(options?.boundAccountCounts, acc.id) || (boundAccountIds.has(acc.id) ? 1 : 0);
    if (isRelayEnabled && strategy === 'STICKY_SESSION' && boundCount > 0) {
      return 18;
    }
    if ((sortMode === 'DEFAULT' || (isClaudeTab && sortMode === 'CLAUDE_PRIORITY')) && isRelayEnabled) {
      const inPool = poolAccountIds.size === 0 || poolAccountIds.has(acc.id);
      if (inPool && topRelayRank.has(acc.id)) return 20;
      if (poolAccountIds.size > 0 && poolAccountIds.has(acc.id)) return 30;
    }
    return 50;
  };

  // ── 4. 字段排序 ──
  const quotaSlot = (acc: AccountInfo, window: '5h' | 'weekly') => {
    const snap = quotas[acc.id];
    if (!snap) return null;
    // 优先分组桶（真实窗口），回退 models
    const groups = (snap.groups || []).filter(
      (g) => (g.family || '').toLowerCase() === targetFamily
    );
    for (const g of groups) {
      for (const b of g.buckets || []) {
        if (b.window === window) return b;
      }
    }
    return (
      (snap.models || []).find(
        (m) =>
          m.window === window &&
          ((m.family || '').toLowerCase() === targetFamily ||
            (!m.family && (m.id || '').toLowerCase().includes(targetFamily)))
      ) || null
    );
  };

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
    const weeklyA = quotaSlotsForFamily(quotas[a.id], targetFamily, 'weekly').sort(
      (left, right) => {
        const leftExhausted = left.isExhausted ? 0 : left.remainingFraction;
        const rightExhausted = right.isExhausted ? 0 : right.remainingFraction;
        return leftExhausted - rightExhausted ||
          (left.resetTimeEpochSeconds ?? Number.MAX_SAFE_INTEGER) -
            (right.resetTimeEpochSeconds ?? Number.MAX_SAFE_INTEGER);
      }
    )[0];
    const weeklyB = quotaSlotsForFamily(quotas[b.id], targetFamily, 'weekly').sort(
      (left, right) => {
        const leftExhausted = left.isExhausted ? 0 : left.remainingFraction;
        const rightExhausted = right.isExhausted ? 0 : right.remainingFraction;
        return leftExhausted - rightExhausted ||
          (left.resetTimeEpochSeconds ?? Number.MAX_SAFE_INTEGER) -
            (right.resetTimeEpochSeconds ?? Number.MAX_SAFE_INTEGER);
      }
    )[0];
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

    const remainingA =
      weeklyA?.remainingFraction ??
      fiveHourA.map((slot) => slot.remainingFraction).sort((left, right) => left - right)[0] ??
      0;
    const remainingB =
      weeklyB?.remainingFraction ??
      fiveHourB.map((slot) => slot.remainingFraction).sort((left, right) => left - right)[0] ??
      0;
    if (remainingA !== remainingB) return remainingB - remainingA;

    const fiveA = fiveHourA.map((slot) => slot.remainingFraction).sort((left, right) => left - right)[0] ?? 0;
    const fiveB = fiveHourB.map((slot) => slot.remainingFraction).sort((left, right) => left - right)[0] ?? 0;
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
        // KMP 在降序方向下使用 priorityComparator.compare(b, a)。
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
    // 沉底：凭据失效 / 风控
    const sinkA = isExpiredOrForbidden(a) ? 1 : 0;
    const sinkB = isExpiredOrForbidden(b) ? 1 : 0;
    if (sinkA !== sinkB) return sinkA - sinkB;

    const rankA = activityRank(a);
    const rankB = activityRank(b);
    if (rankA !== rankB) return rankA - rankB;

    // 同级内部：rank 10 按在途起始时间，rank 18 按绑定数，其余按字段
    if (rankA === 10) {
      const tA = timeOf(options?.activeAccountStartTimes, a.id) !== Number.MAX_SAFE_INTEGER
        ? timeOf(options?.activeAccountStartTimes, a.id)
        : timeOf(options?.accountLastActiveTime, a.id);
      const tB = timeOf(options?.activeAccountStartTimes, b.id) !== Number.MAX_SAFE_INTEGER
        ? timeOf(options?.activeAccountStartTimes, b.id)
        : timeOf(options?.accountLastActiveTime, b.id);
      if (tA !== tB) return tA - tB;
    } else if (rankA === 18) {
      const cA = countOf(options?.boundAccountCounts, a.id) || (boundAccountIds.has(a.id) ? 1 : 0);
      const cB = countOf(options?.boundAccountCounts, b.id) || (boundAccountIds.has(b.id) ? 1 : 0);
      if (cA !== cB) return cB - cA;
    } else if (rankA === 20) {
      const orderA = topRelayRank.get(a.id) ?? Number.MAX_SAFE_INTEGER;
      const orderB = topRelayRank.get(b.id) ?? Number.MAX_SAFE_INTEGER;
      if (orderA !== orderB) return orderA - orderB;
    }

    const knownA = hasKnownField(a);
    const knownB = hasKnownField(b);
    if (knownA !== knownB) return knownA ? -1 : 1;

    let field = compareField(a, b);
    if (field !== 0) return field;

    const addedA = a.added_at ?? 0;
    const addedB = b.added_at ?? 0;
    if (addedA !== addedB) return addedA - addedB;
    return (a.id || '').localeCompare(b.id || '');
  });

  return list;
}

function quotaSlotsForFamily(
  snapshot: AccountQuotaSnapshot | null | undefined,
  family: string,
  window: '5h' | 'weekly'
): any[] {
  if (!snapshot) return [];
  const groups = (snapshot.groups || [])
    .filter((group) => (group.family || '').toLowerCase() === family)
    .flatMap((group) => group.buckets || [])
    .filter((bucket) => bucket.window === window);
  if (groups.length > 0) return groups;
  return (snapshot.models || []).filter(
    (model) =>
      model.window === window &&
      ((model.family || '').toLowerCase() === family ||
        (!model.family && (model.id || '').toLowerCase().includes(family)))
  );
}

function isPendingVerification(snapshot?: AccountQuotaSnapshot | null): boolean {
  if (!snapshot?.isForbidden) return false;
  const message = (snapshot.errorMessage || '').toLowerCase();
  const networkError =
    message.includes('timed out') ||
    message.includes('timeout') ||
    message.includes('connectexception') ||
    message.includes('unknownhost') ||
    message.includes('connection refused');
  const credentialExpired =
    message.includes('401') ||
    message.includes('unauthorized') ||
    message.includes('invalid_grant') ||
    message.includes('token expired') ||
    message.includes('token 已失效') ||
    message.includes('token revoked');
  return !networkError && !credentialExpired;
}

function isCredentialExpired(
  account: AccountInfo,
  snapshot?: AccountQuotaSnapshot | null
): boolean {
  if (String(account.status || '').toUpperCase() === 'EXPIRED') return true;
  if (!snapshot) return false;
  const message = (snapshot.errorMessage || '').toLowerCase();
  return (
    message.includes('401') ||
    message.includes('unauthorized') ||
    message.includes('invalid_grant') ||
    message.includes('token expired') ||
    message.includes('token 已失效') ||
    message.includes('token revoked')
  );
}

function isEligibleForDisplayPriority(
  snapshot: AccountQuotaSnapshot | null | undefined,
  family: string,
  thresholdPercent: number,
  nowEpochSeconds: number
): boolean {
  if (!snapshot || snapshot.isForbidden || snapshot.isError) return false;
  const weeklySlots = quotaSlotsForFamily(snapshot, family, 'weekly');
  const fiveHourSlots = quotaSlotsForFamily(snapshot, family, '5h');
  const allSlots = [...weeklySlots, ...fiveHourSlots];
  if (allSlots.length === 0) return false;
  if (allSlots.some((slot) => typeof slot.resetTimeEpochSeconds === 'number' && slot.resetTimeEpochSeconds <= nowEpochSeconds)) {
    return false;
  }
  if (!allSlots.some((slot) => typeof slot.resetTimeEpochSeconds === 'number' && slot.resetTimeEpochSeconds > nowEpochSeconds)) {
    return false;
  }
  if (!allSlots.some((slot) => Number.isFinite(slot.remainingFraction) && slot.remainingFraction > 0 && slot.remainingFraction <= 1 && slot.percentage > 0)) {
    return false;
  }
  if (weeklySlots.length === 0) {
    const threshold = Math.max(0, thresholdPercent) / 100;
    return fiveHourSlots.every(
      (slot) =>
        !slot.isExhausted &&
        slot.percentage > thresholdPercent &&
        Number.isFinite(slot.remainingFraction) &&
        slot.remainingFraction > threshold &&
        slot.remainingFraction <= 1
    );
  }
  return true;
}
