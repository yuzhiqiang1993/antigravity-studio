/**
 * L5 攻坚线 —— Activity（调用日志）页面增量 i18n 词条。
 *
 * 归属：仅 Activity 页面（`screens/Activity/**`）使用。
 * 契约：`L5_ACTIVITY_ZH` 与 `L5_ACTIVITY_EN` 的 **key 集合必须完全一致**，
 *       且不得与 `zh_CN.ts` / `en_US.ts` 中的既有 key 重复（重复即覆盖，属缺陷）。
 *
 * 模板占位符支持三种写法，由 `useTranslation().t(key, params)` 统一替换：
 *   - `$count`            （CMP 原生写法，词边界安全）
 *   - `${seconds}`        （CMP 模板字符串写法）
 *   - `{{param}}`         （既有字典写法）
 */
export const L5_ACTIVITY_ZH = {
  // 页面标题与操作区
  activityPageTitle: '调用日志',
  activityFilterButton: '日志筛选',
  activityLatencyStatsButton: '延迟统计',
  activityAutoScrollButton: '自动滚动',
  activityClearLogsButton: '清空日志',

  // 指标卡
  activityMetricTotal: '筛选内请求',
  activityMetricScopeTooltip: '统计当前筛选条件下的全部日志，不受分页影响',
  activityMetricE2eBadge: 'E2E',
  activityMetricFailed: '异常请求',
  activityMetricFirstToken: '首字耗时',
  activityMetricTps: '输出速率',
  activityMetricDuration: '会话耗时',
  activityMetricCacheHit: '缓存命中率',
  activityMetricFailedFilterTitle: '点击筛选失败请求 (4xx / 5xx)',
  activityMetricTotalFilterTitle: '点击查看全部请求',
  activityMetricLatencyDrillTitle: '点击查看模型延迟统计下钻',

  // 行内徽章与 tooltip
  activityStrategyRelay: '故障转移',
  activityStrategySticky: '粘性会话',
  activityStrategyRoundRobin: '负载均衡',
  activityStrategyResetFirst: '重置优先',
  activityBadgeSubagent: '子代理',
  activityBadgeSubagentTitle: '该请求来自子代理（Subagent）会话',
  activityBadgeCopyIdTitle: '点击复制完整 ID',
  activityBadgeSessionTitle: '会话',
  activityLatencyTierInstant: '极快',
  activityLatencyTierFast: '快',
  activityLatencyTierNormal: '一般',
  activityLatencyTierSlow: '慢',
  activityTokenTooltip: '输入 $input · 输出 $output · 缓存读取 $cache',
  activityDefaultAccount: '默认账号',

  // 筛选弹窗增量
  activityFilterStatusPending: '在途 pending',
  activityFilterStatusRetried: '重试 retried',
  activityFilterEndpointsHint: '按端点分类快速筛选',

  // 详情抽屉增量
  activityDetailStatusPrefix: '上游返回状态码',
  activityDetailOfficialAccount: '官方直连',
  activityDetailUnknownHost: '未知宿主',
  activityDetailUnrecorded: '未记录',
  activityDetailRequestId: '请求 ID',
  activityDetailStickySession: '粘性会话',
  activityDetailStall: '流式卡顿',
  activityDetailStallCount: '$count 次',
  activityDetailStallMaxGap: '最大间隔',
  activityDetailTimingTitle: '时延与吞吐细分',
  activityDetailGenerationDuration: '生成吐字耗时',
  activityDetailStallDetected: '观测到流式传输卡顿 $count 次',
  activityDetailStallDetail: '卡顿累计时长 $duration · 最大单分片等待间隔 $gap',
  activityDetailSavings: '缓存节省',

  // 生成速率不可测原因（1:1 对齐 CMP `activitySpeedUnmeasurableReason` 的分支文案）
  activitySpeedReasonSingleChunk: '单包交付',
  activitySpeedReasonBufferedBurst: '突发缓冲',
  activitySpeedReasonNonStreaming: '非流式传输',
  activitySpeedReasonZeroTimeSpan: '零时间跨度',
  activitySpeedReasonZeroDuration: '耗时为零',
  activitySpeedReasonMissingObservation: '观测缺失',
  activitySpeedReasonInsufficientTokens: 'Token 不足',
  activitySpeedReasonUnsupportedContent: '非文本内容',
  activitySpeedReasonUnknown: '未知原因',
  activityDetailOpenNetworkSettings: '打开网络设置',
  activityDetailHeadersTitle: '请求 / 响应 Headers',
  activityDetailPayloadTitle: '请求报文与模型响应',
  activityDetailPayloadLoading: '正在检索存储报文...',
  activityDetailPayloadDisabled: '该请求没有可用的持久化报文（可能已被保留期清理）',
  activityDetailUnidentifiedModel: '未标识模型',
  activityToolCount: '共 $count 个动作',

  // 模型耗时弹窗：模型对比筛选
  activityModelLatencyFilterSearch: '搜索模型',
  activityModelLatencyFilterNoMatch: '无匹配模型',
  activityModelLatencyFilterSelectAll: '全选',
  activityModelLatencyFilterClear: '清空',
  activityModelLatencyFilterEmpty: '未选择模型',
  activityModelLatencyFilterEmptyDesc: '在上方模型列表中勾选要对比的模型',
  activityModelLatencySortRequests: '调用量',
  activityModelLatencySortTtft: '首字',
  activityModelLatencySortTps: '速率',
  activityModelLatencySortDuration: '耗时',
  activityModelLatencySortRequestsTitle: '按调用次数从多到少排序',
  activityModelLatencySortTtftTitle: '按首字均值从快到慢排序',
  activityModelLatencySortTpsTitle: '按平均生成速率从高到低排序',
  activityModelLatencySortDurationTitle: '按总耗时均值从短到长排序',

  // 模型耗时弹窗：视图切换与对比表
  activityModelLatencyViewCards: '卡片',
  activityModelLatencyViewCompare: '对比',
  activityModelLatencyViewCompareHint: '至少选择 2 个模型才能对比',
  activityModelLatencyViewBest: '最佳',
  activityModelLatencyViewBestHint: '至少保留 1 个模型才能查看最佳',
  activityModelLatencyBest: '最佳',
  activityModelLatencyBestLead: '领先次优 $delta',
  activityModelLatencyBestTie: '与次优持平',
  activityModelLatencyBestSingle: '仅 1 个模型有该指标数据',
  activityModelLatencyColCalls: '调用次数',
  activityModelLatencyCompletedOnly: '完成 $count',
} as const;

export const L5_ACTIVITY_EN = {
  // Page header and action bar
  activityPageTitle: 'Activity Log',
  activityFilterButton: 'Filters',
  activityLatencyStatsButton: 'Latency',
  activityAutoScrollButton: 'Auto Scroll',
  activityClearLogsButton: 'Clear Logs',

  // Metric cards
  activityMetricTotal: 'Filtered Requests',
  activityMetricScopeTooltip: 'Aggregates every log matching the current filters, independent of pagination',
  activityMetricE2eBadge: 'E2E',
  activityMetricFailed: 'Failed Requests',
  activityMetricFirstToken: 'First Token',
  activityMetricTps: 'Throughput',
  activityMetricDuration: 'Avg Duration',
  activityMetricCacheHit: 'Cache Hit Rate',
  activityMetricFailedFilterTitle: 'Click to filter failed requests (4xx / 5xx)',
  activityMetricTotalFilterTitle: 'Click to view all requests',
  activityMetricLatencyDrillTitle: 'Click to open model latency drill-down',

  // Row badges and tooltips
  activityStrategyRelay: 'Failover',
  activityStrategySticky: 'Sticky Session',
  activityStrategyRoundRobin: 'Round Robin',
  activityStrategyResetFirst: 'Reset First',
  activityBadgeSubagent: 'Subagent',
  activityBadgeSubagentTitle: 'This request came from a Subagent session',
  activityBadgeCopyIdTitle: 'Click to copy full ID',
  activityBadgeSessionTitle: 'Session',
  activityLatencyTierInstant: 'Instant',
  activityLatencyTierFast: 'Fast',
  activityLatencyTierNormal: 'Normal',
  activityLatencyTierSlow: 'Slow',
  activityTokenTooltip: 'Input $input · Output $output · Cache read $cache',
  activityDefaultAccount: 'Default Account',

  // Filter dialog extras
  activityFilterStatusPending: 'In-flight (pending)',
  activityFilterStatusRetried: 'Retried',
  activityFilterEndpointsHint: 'Quick filter by endpoint category',

  // Detail drawer extras
  activityDetailStatusPrefix: 'Upstream returned status',
  activityDetailOfficialAccount: 'Official passthrough',
  activityDetailUnknownHost: 'Unknown host',
  activityDetailUnrecorded: 'Not recorded',
  activityDetailRequestId: 'Request ID',
  activityDetailStickySession: 'Sticky session',
  activityDetailStall: 'Stream stalls',
  activityDetailStallCount: '$count stalls',
  activityDetailStallMaxGap: 'Max gap',
  activityDetailTimingTitle: 'Latency & Throughput',
  activityDetailGenerationDuration: 'Generation duration',
  activityDetailStallDetected: 'Observed $count stream stalls',
  activityDetailStallDetail: 'Total stall time $duration · max chunk gap $gap',
  activityDetailSavings: 'Cache savings',

  // Speed-unmeasurable reasons (mirrors CMP `activitySpeedUnmeasurableReason` branches)
  activitySpeedReasonSingleChunk: 'Single chunk',
  activitySpeedReasonBufferedBurst: 'Buffered burst',
  activitySpeedReasonNonStreaming: 'Non-streaming',
  activitySpeedReasonZeroTimeSpan: 'Zero time span',
  activitySpeedReasonZeroDuration: 'Zero duration',
  activitySpeedReasonMissingObservation: 'Missing observation',
  activitySpeedReasonInsufficientTokens: 'Insufficient tokens',
  activitySpeedReasonUnsupportedContent: 'Unsupported content',
  activitySpeedReasonUnknown: 'Unknown reason',
  activityDetailOpenNetworkSettings: 'Open network settings',
  activityDetailHeadersTitle: 'Request / Response Headers',
  activityDetailPayloadTitle: 'Request & Model Response',
  activityDetailPayloadLoading: 'Loading stored payload...',
  activityDetailPayloadDisabled: 'No stored payload for this request (it may have been pruned by the retention window)',
  activityDetailUnidentifiedModel: 'Unidentified model',
  activityToolCount: '$count actions',

  // Model latency dialog: comparison filter
  activityModelLatencyFilterSearch: 'Search models',
  activityModelLatencyFilterNoMatch: 'No matching models',
  activityModelLatencyFilterSelectAll: 'Select all',
  activityModelLatencyFilterClear: 'Clear',
  activityModelLatencyFilterEmpty: 'No models selected',
  activityModelLatencyFilterEmptyDesc: 'Pick the models to compare from the list above',
  activityModelLatencySortRequests: 'Calls',
  activityModelLatencySortTtft: 'TTFT',
  activityModelLatencySortTps: 'TPS',
  activityModelLatencySortDuration: 'Duration',
  activityModelLatencySortRequestsTitle: 'Sort by call count, highest first',
  activityModelLatencySortTtftTitle: 'Sort by average TTFT, fastest first',
  activityModelLatencySortTpsTitle: 'Sort by average generation TPS, highest first',
  activityModelLatencySortDurationTitle: 'Sort by average total duration, shortest first',

  // Model latency dialog: view switch & comparison table
  activityModelLatencyViewCards: 'Cards',
  activityModelLatencyViewCompare: 'Compare',
  activityModelLatencyViewCompareHint: 'Select at least 2 models to compare',
  activityModelLatencyViewBest: 'Best',
  activityModelLatencyViewBestHint: 'Keep at least 1 model to see the best',
  activityModelLatencyBest: 'Best',
  activityModelLatencyBestLead: '$delta ahead of runner-up',
  activityModelLatencyBestTie: 'Tied with runner-up',
  activityModelLatencyBestSingle: 'Only one model has data',
  activityModelLatencyColCalls: 'Calls',
  activityModelLatencyCompletedOnly: '$count completed',
} as const;
