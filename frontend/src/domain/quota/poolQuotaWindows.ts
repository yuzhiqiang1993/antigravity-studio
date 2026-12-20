import type { ModelQuotaInfo } from '../../types';
import { clampQuotaPercent2 } from './quotaFormat.ts';

export interface PoolWindowQuota {
  remainingSum: number;
  validAccounts: number;
  /** 按 Free=0.25×、Pro=1×、Ultra=5×/20× 折算后的剩余净等效 Pro 容量 */
  remainingWeight: number;
  /** 按 Free=0.25×、Pro=1×、Ultra=5×/20× 折算后的总等效 Pro 容量 */
  totalWeight: number;
  /** 以 1 Pro = 100% 累加的净可调度剩余百分比（开启调度时已扣除每号阈值保留区） */
  remainingCapacityPercent: number;
  /** 以 1 Pro = 100% 累加的可调度容量上限百分比（开启调度时单 Pro 上限为 100 - threshold） */
  totalCapacityPercent: number;
  /** 高于换号阈值且未被周额度锁死的可调度账号数 */
  schedulableAccounts: number;
  /** 0 < 余量 <= 换号阈值 的受限账号数 */
  belowThresholdAccounts: number;
  /** 5h 未耗尽但因周耗尽或周低于阈值而锁死的账号数 */
  weeklyLockedAccounts: number;
  /** 真正耗尽（0%）的账号数 */
  exhaustedAccounts: number;
  /** 受限/耗尽账号中最早的重置时间戳（Unix 秒） */
  earliestResetAt: number | null;
  overallPercentage: number;
}

/** 格式化容量百分比上限/微弱余量数值（保留至多 2 位小数并去掉多余尾零）。 */
export function formatPoolCapacityNumber(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '0';
  const rounded = Math.round(value * 100) / 100;
  return rounded.toFixed(2).replace(/\.?0+$/, '');
}

/**
 * 格式化 Pro 累加百分比数值（不含 `%` 符号，1 Pro = 100%）：
 * - 无可用净余量返回 "0"，真正满额返回上限值（如 "855"、"2300"、"23.75"）；
 * - 微弱正余量（<1%）保留至多 2 位小数（最低 "0.01"），避免伪装成 "0%"；
 * - 未真正满额时四舍五入不越过上限（如 2299.6/2300 显示 "2299"），避免伪装成满额。
 */
export function formatPoolCapacityPercent(
  quota: Pick<PoolWindowQuota, 'remainingCapacityPercent' | 'totalCapacityPercent' | 'overallPercentage'>,
): string {
  const { remainingCapacityPercent: raw, totalCapacityPercent: total, overallPercentage } = quota;
  if (!Number.isFinite(raw) || raw <= 0 || overallPercentage <= 0) return '0';
  if (overallPercentage >= 100 || raw >= total) return formatPoolCapacityNumber(total);
  if (raw < 1) {
    const clamped = Math.min(total, Math.max(0.01, Math.round(raw * 100) / 100));
    return formatPoolCapacityNumber(clamped);
  }
  const rounded = Math.round(raw);
  const maxNotFull = Math.max(1, Math.floor(total - 1e-9));
  return String(Math.min(rounded, maxNotFull));
}

export interface WindowAccumulator {
  weightedSum: number;
  validAccounts: number;
  totalWeight: number;
  schedulableAccounts: number;
  belowThresholdAccounts: number;
  weeklyLockedAccounts: number;
  exhaustedAccounts: number;
  fullAccounts: number;
  earliestResetAt: number | null;
}

export function createWindowAccumulator(): WindowAccumulator {
  return {
    weightedSum: 0,
    validAccounts: 0,
    totalWeight: 0,
    schedulableAccounts: 0,
    belowThresholdAccounts: 0,
    weeklyLockedAccounts: 0,
    exhaustedAccounts: 0,
    fullAccounts: 0,
    earliestResetAt: null,
  };
}

export function resolveFutureResetSec(bucket: ModelQuotaInfo | null, nowSec: number): number | null {
  if (!bucket) return null;
  const raw = Number.isFinite(bucket.resetTimeEpochSeconds)
    ? bucket.resetTimeEpochSeconds!
    : bucket.resetTimeIso
      ? Math.floor(Date.parse(bucket.resetTimeIso) / 1000)
      : NaN;
  return Number.isFinite(raw) && raw > nowSec ? raw : null;
}

function recordEarliestReset(acc: WindowAccumulator, resetAt: number | null) {
  if (resetAt == null) return;
  if (acc.earliestResetAt == null || resetAt < acc.earliestResetAt) {
    acc.earliestResetAt = resetAt;
  }
}

export function finalizeWindow(acc: WindowAccumulator, unitCapacityPercent = 100): PoolWindowQuota | null {
  if (acc.validAccounts <= 0 || acc.totalWeight <= 0 || unitCapacityPercent <= 0) return null;
  const totalWeight = Math.round(acc.totalWeight * 100) / 100;
  const maxWeightedSum = acc.totalWeight * unitCapacityPercent;
  const totalCapacityPercent = Math.round(maxWeightedSum * 100) / 100;
  const remainingWeight = Math.round((acc.weightedSum / 100) * 100) / 100;
  const remainingSum = Math.round(acc.weightedSum * 100) / 100;
  const trulyFull = acc.fullAccounts === acc.validAccounts;
  const trulyExhausted = acc.weightedSum <= 0;
  const remainingCapacityPercent = trulyExhausted
    ? 0
    : trulyFull
      ? totalCapacityPercent
      : Math.min(totalCapacityPercent, Math.max(0, remainingSum));
  const rawRatioPercent = trulyExhausted ? 0 : (acc.weightedSum / maxWeightedSum) * 100;
  return {
    remainingSum,
    validAccounts: acc.validAccounts,
    remainingWeight: trulyExhausted ? 0 : Math.min(totalWeight, Math.max(0, remainingWeight)),
    totalWeight,
    remainingCapacityPercent,
    totalCapacityPercent,
    schedulableAccounts: acc.schedulableAccounts,
    belowThresholdAccounts: acc.belowThresholdAccounts,
    weeklyLockedAccounts: acc.weeklyLockedAccounts,
    exhaustedAccounts: acc.exhaustedAccounts,
    earliestResetAt: acc.earliestResetAt,
    overallPercentage: clampQuotaPercent2(rawRatioPercent, {
      trulyFull,
      trulyExhausted,
    }),
  };
}

export function recordWindowSample(
  acc: WindowAccumulator,
  rawPercent: number,
  weight: number,
  opts: {
    exhausted: boolean;
    weeklyLocked?: boolean;
    belowThreshold: boolean;
    full: boolean;
    resetAt: number | null;
  },
) {
  acc.weightedSum += rawPercent * weight;
  acc.validAccounts += 1;
  acc.totalWeight += weight;
  if (opts.weeklyLocked) {
    acc.weeklyLockedAccounts += 1;
  } else if (opts.exhausted) {
    acc.exhaustedAccounts += 1;
  } else if (opts.belowThreshold) {
    acc.belowThresholdAccounts += 1;
  } else {
    acc.schedulableAccounts += 1;
  }
  if (opts.weeklyLocked || opts.exhausted || opts.belowThreshold) {
    recordEarliestReset(acc, opts.resetAt);
  }
  if (opts.full) acc.fullAccounts += 1;
}
