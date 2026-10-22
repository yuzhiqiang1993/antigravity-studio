import type { TierGroup } from './tierResolver.ts';

/** 概览统计支持的四个分组（顺序即展示顺序）。 */
export const TIER_GROUP_ORDER: TierGroup[] = ['ULTRA', 'PRO', 'FREE', 'UNAVAILABLE'];

export interface TierOverviewBucket {
  window?: string | null;
  percentage?: number | null;
  isExhausted?: boolean | null;
  resetTimeEpochSeconds?: number | null;
}

export interface TierOverviewGroup {
  buckets?: TierOverviewBucket[] | null;
}

/** 单账号参与统计所需的快照字段。 */
export interface TierOverviewSample {
  group: TierGroup;
  groups?: TierOverviewGroup[] | null;
  models?: TierOverviewBucket[] | null;
}

export interface TierGroupSummary {
  group: TierGroup;
  count: number;
  avgWeekly: number | null;
  avgFiveHour: number | null;
  nextWeeklyReset: number | null;
}

function clampPercentage(bucket: TierOverviewBucket): number {
  if (bucket.isExhausted) return 0;
  return Math.min(Math.max(Number(bucket.percentage ?? 0), 0), 100);
}

/** 优先取配额分组里的真实窗口，缺失时回退到模型级配额。 */
function bucketsOf(sample: TierOverviewSample, window: 'weekly' | '5h'): TierOverviewBucket[] {
  const fromGroups = (sample.groups || [])
    .flatMap((group) => group.buckets || [])
    .filter((bucket) => bucket.window === window);
  if (fromGroups.length > 0) return fromGroups;
  return (sample.models || []).filter((bucket) => bucket.window === window);
}

/**
 * 按层级汇总账号数、周/5h 平均余量与最近一次周额度重置时间。
 *
 * 每个账号先取该窗口下最差的模型族余量，再对账号求平均；
 * 没有对应窗口数据的账号不参与该项平均。
 */
export function summarizeTierGroups(
  samples: TierOverviewSample[],
  nowEpochSeconds: number
): TierGroupSummary[] {
  return TIER_GROUP_ORDER.map((group) => {
    const scoped = samples.filter((sample) => sample.group === group);
    let weeklySum = 0;
    let weeklyCount = 0;
    let fiveHourSum = 0;
    let fiveHourCount = 0;
    let nextWeeklyReset: number | null = null;

    for (const sample of scoped) {
      const weekly = bucketsOf(sample, 'weekly');
      if (weekly.length > 0) {
        weeklySum += Math.min(...weekly.map(clampPercentage));
        weeklyCount += 1;
        for (const bucket of weekly) {
          const reset = Number(bucket.resetTimeEpochSeconds || 0);
          if (reset > nowEpochSeconds && (nextWeeklyReset === null || reset < nextWeeklyReset)) {
            nextWeeklyReset = reset;
          }
        }
      }

      const fiveHour = bucketsOf(sample, '5h');
      if (fiveHour.length > 0) {
        fiveHourSum += Math.min(...fiveHour.map(clampPercentage));
        fiveHourCount += 1;
      }
    }

    return {
      group,
      count: scoped.length,
      avgWeekly: weeklyCount > 0 ? Math.round(weeklySum / weeklyCount) : null,
      avgFiveHour: fiveHourCount > 0 ? Math.round(fiveHourSum / fiveHourCount) : null,
      nextWeeklyReset,
    };
  });
}
