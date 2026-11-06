/**
 * Usage（用量统计）与日期区间选择器词条。
 *
 * 归属：Usage 页面（`screens/Usage/**`）及共享日期区间选择器。
 * 契约：`L5_USAGE_ZH` 与 `L5_USAGE_EN` 的 key 集合必须一致，且不与 `zh_CN.ts` / `en_US.ts` 重复。
 */
export const L5_USAGE_ZH = {
  studioDateRangeInvalid: '请输入有效的日期和时间。',
  studioDateRangeReversed: '结束时间必须晚于开始时间。',
  studioDateRangeStartInFuture: '开始时间不能晚于当前时刻。',
} as const;

export const L5_USAGE_EN = {
  studioDateRangeInvalid: 'Enter a valid date and time.',
  studioDateRangeReversed: 'The end time must be after the start time.',
  studioDateRangeStartInFuture: 'The start time cannot be in the future.',
} as const;
