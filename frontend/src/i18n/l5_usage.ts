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
  usageModelSearchPlaceholder: '搜索模型名称或 ID...',
  usageFilterNoMatch: '无匹配模型',
  usageFilterReset: '重置',
  usageFilterSelectedReset: '已选 $count 项 · 重置',
  usageFilterMatchCount: '匹配 $count 项',
  usageFilterSelectMatched: '全选匹配项',
  usageFilterDeselectMatched: '取消匹配项',
  usageFilterClearTooltip: '重置筛选',
  usageFilterSelectedPrefix: '已选 $count 项：$items',
} as const;

export const L5_USAGE_EN = {
  studioDateRangeInvalid: 'Enter a valid date and time.',
  studioDateRangeReversed: 'The end time must be after the start time.',
  studioDateRangeStartInFuture: 'The start time cannot be in the future.',
  usageModelSearchPlaceholder: 'Search model name or ID...',
  usageFilterNoMatch: 'No matching models',
  usageFilterReset: 'Reset',
  usageFilterSelectedReset: '$count selected · Reset',
  usageFilterMatchCount: '$count matched',
  usageFilterSelectMatched: 'Select matched',
  usageFilterDeselectMatched: 'Deselect matched',
  usageFilterClearTooltip: 'Reset filter',
  usageFilterSelectedPrefix: '$count selected: $items',
} as const;
