import { dictionaryFor } from '../../i18n/lookup.ts';
import type { AccountQuotaSnapshot, BankedQuotaReset } from '../../types';

type ModelCongestionLevel = 'CONGESTED' | 'HIGH_TRAFFIC';

/** 返回当前未过期且剩余次数大于 0 的重置券，可核销项与更早到期项排在前面。 */
export function getActiveBankedResets(
  snapshot: AccountQuotaSnapshot | null | undefined,
  nowMs: number = Date.now(),
): BankedQuotaReset[] {
  const resets = snapshot?.bankedResets;
  if (!resets || resets.length === 0) return [];
  return resets
    .filter((item) => {
      if (!item || !item.resetId || item.remainingCount <= 0) return false;
      if (item.expireTimeEpochSeconds && item.expireTimeEpochSeconds > 0) {
        return item.expireTimeEpochSeconds * 1000 > nowMs;
      }
      return true;
    })
    .slice()
    .sort((a, b) => {
      if (a.claimable !== b.claimable) return a.claimable ? -1 : 1;
      const aExp = a.expireTimeEpochSeconds && a.expireTimeEpochSeconds > 0
        ? a.expireTimeEpochSeconds
        : Number.MAX_SAFE_INTEGER;
      const bExp = b.expireTimeEpochSeconds && b.expireTimeEpochSeconds > 0
        ? b.expireTimeEpochSeconds
        : Number.MAX_SAFE_INTEGER;
      return aExp - bExp;
    });
}

/** 统计当前可核销重置券总次数与全部未过期重置券总次数。 */
export function countAvailableBankedResets(
  snapshot: AccountQuotaSnapshot | null | undefined,
  nowMs: number = Date.now(),
): { claimableCount: number; activeCount: number } {
  const active = getActiveBankedResets(snapshot, nowMs);
  let claimableCount = 0;
  let activeCount = 0;
  for (const item of active) {
    activeCount += item.remainingCount;
    if (item.claimable) {
      claimableCount += item.remainingCount;
    }
  }
  return { claimableCount, activeCount };
}

/** 将重置券上的 bucketIds 映射为可读配额桶描述。 */
export function describeBankedResetCoverage(
  reset: BankedQuotaReset,
  snapshot: AccountQuotaSnapshot | null | undefined,
  s = dictionaryFor(),
): string[] {
  const bucketIDs = reset.bucketIds;
  if (!bucketIDs || bucketIDs.length === 0) return [];
  const labelById = new Map<string, string>();
  for (const group of snapshot?.groups || []) {
    const groupLabel = group.displayName || group.id;
    if (group.id && groupLabel && !labelById.has(group.id)) {
      labelById.set(group.id, groupLabel);
    }
    for (const bucket of group.buckets || []) {
      if (!bucket.id) continue;
      const base = bucket.displayName || groupLabel || bucket.id;
      const win = bucket.window === 'weekly' ? s.accountsPoolQuotaWeeklyLabel
        : bucket.window === '5h' ? s.accountsPoolQuotaFiveHourLabel : '';
      labelById.set(bucket.id, win ? `${base} (${win})` : base);
    }
  }
  return bucketIDs.map((id) => labelById.get(id) || id);
}

/** 对齐宿主 Hub 逻辑：若涉及额度桶全部未耗尽且剩余均 >= 20%，提示核销可能浪费权益。 */
export function hasQuotaToSpareForReset(
  reset: BankedQuotaReset,
  snapshot: AccountQuotaSnapshot | null | undefined,
  threshold: number = 0.2,
): boolean {
  const groups = snapshot?.groups;
  if (!groups || groups.length === 0) return false;
  const targetIDs = new Set((reset.bucketIds || []).map((id) => id.trim()).filter(Boolean));
  const candidates = groups.flatMap((group) => {
    const groupMatch = Boolean(group.id && targetIDs.has(group.id));
    return (group.buckets || []).filter((bucket) => {
      if (bucket.disabled) return false;
      if (targetIDs.size === 0) return true;
      return groupMatch || targetIDs.has(bucket.id);
    });
  });
  if (candidates.length === 0) return false;
  return candidates.every((bucket) => !bucket.isExhausted && bucket.remainingFraction >= threshold);
}

type AvailabilityIndex = Map<Record<string, string>, Map<string, string>>;

/** 同一批快照只在需要忽略大小写时建立索引，保持原有的首条命中顺序。 */
function lookupCaseInsensitive(states: Record<string, string>, lower: string, index: AvailabilityIndex) {
  let folded = index.get(states);
  if (!folded) {
    folded = new Map();
    for (const [key, value] of Object.entries(states)) {
      const normalized = key.toLowerCase();
      if (!folded.has(normalized)) folded.set(normalized, value);
    }
    index.set(states, folded);
  }
  return folded.get(lower);
}

/** 汇总所有账号快照中指定官方模型的最高拥堵级别；仅用于展示，不影响调度选号。 */
export function resolveModelCongestionState(
  modelId: string,
  snapshots: AccountQuotaSnapshot[],
  index: AvailabilityIndex = new Map(),
): ModelCongestionLevel | null {
  const target = modelId.trim();
  if (!target || snapshots.length === 0) return null;
  const targetLower = target.toLowerCase();
  let hasHighTraffic = false;

  for (const snapshot of snapshots) {
    if (!snapshot || snapshot.isError || snapshot.isForbidden) continue;
    const availabilities = snapshot.modelAvailabilities;
    if (!availabilities) continue;

    const exact = Object.prototype.hasOwnProperty.call(availabilities, target) && availabilities[target];
    const rawState = exact || lookupCaseInsensitive(availabilities, targetLower, index);
    const normalized = rawState ? rawState.trim().toUpperCase() : '';
    if (normalized === 'CONGESTED') {
      return 'CONGESTED';
    }
    if (normalized === 'HIGH_TRAFFIC') {
      hasHighTraffic = true;
    }
  }

  return hasHighTraffic ? 'HIGH_TRAFFIC' : null;
}

/** 汇总同组多个候选模型 ID 的最高上游拥堵级别；用于官方模型卡展示。 */
export function resolveGroupCongestionState(
  modelIds: Array<string | null | undefined>,
  snapshots: AccountQuotaSnapshot[],
  index: AvailabilityIndex = new Map(),
): ModelCongestionLevel | null {
  let hasHighTraffic = false;
  const seen = new Set<string>();
  for (const rawId of modelIds) {
    const id = rawId?.trim();
    if (!id || seen.has(id)) continue;
    seen.add(id);
    const state = resolveModelCongestionState(id, snapshots, index);
    if (state === 'CONGESTED') return 'CONGESTED';
    if (state === 'HIGH_TRAFFIC') hasHighTraffic = true;
  }
  return hasHighTraffic ? 'HIGH_TRAFFIC' : null;
}

/** 用于同一批官方模型卡片，额度快照更新后重新创建。 */
export function createCongestionLookup(snapshots: AccountQuotaSnapshot[]) {
  const index: AvailabilityIndex = new Map();
  return (modelIds: Array<string | null | undefined>) => resolveGroupCongestionState(modelIds, snapshots, index);
}
