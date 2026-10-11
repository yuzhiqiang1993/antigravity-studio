package com.yuzhiqiang.antigravity.i18n.sections

import com.yuzhiqiang.antigravity.domain.model.SpeedUnmeasurableReason
import com.yuzhiqiang.antigravity.domain.model.ActivityRequestPhase
import com.yuzhiqiang.antigravity.domain.model.HostToolStatus

interface ActivityStrings {
    // Activity Screen & Detail Dialog
    val activityTitle: String
    val activitySubtitle: String
    val activityClear: String
    val activityClearConfirmTitle: String
    val activityClearConfirmMessage: String
    val activityEmpty: String
    val activityEmptyDesc: String
    val activityNoMatchingLogs: String
    val activityNoMatchingDesc: String
    val activityPassthrough: String
    val activityRouted: String
    val activitySearchPlaceholder: String
    val activityTotal: String
    val activityTotalTooltip: String
    val activityFailedTotal: String
    val activityFailedTotalTooltip: String
    val activityAvgTtft: String
    val activityAvgTtftTooltip: String
    val activityAvgTps: String
    val activityAvgTpsTooltip: String
    val activityAvgE2eTpsTooltip: String
    val activityE2eBadge: String
    val activityTimingTitle: String
    val activityTimingWait: String
    val activityTimingDelivery: String
    val activityTimingFinish: String
    val activityTimingExplanation: String
    val activityAvgDuration: String
    val activityAvgDurationTooltip: String
    val activityCacheHitRate: String
    val activityCacheHitRateTooltip: String
    val activityModelLatencyDialogTitle: String
    val activityModelLatencyDialogSubtitle: String
    val activityModelLatencyActiveModels: String
    val activityModelLatencyOverallAvg: String
    val activityModelLatencyOverallAvgDuration: String
    val activityModelLatencyOverallAvgTps: String
    val activityModelLatencyEmpty: String
    val activityModelLatencyEmptyDesc: String
    val activityModelLatencyColAvgTtft: String
    val activityModelLatencyColAvgTps: String
    val activityModelLatencyColAvgDuration: String
    val activityModelLatencyMedian: String
    fun activityModelLatencyCallsCount(count: Int): String
    fun activityModelLatencyCompletedCalls(completed: Int, total: Int): String
    val activityFirstTextLabel: String
    val activityFirstTextExplanation: String
    val activityCostLabel: String
    val activityCostExplanation: String
    val activityCostLowerBound: String
    val activityCostUnpriced: String
    val activityCostLowConfidence: String
    val activityCacheWriteLabel: String
    val activityFirstTokenLabel: String
    val activityDurationLabel: String
    val activityPending: String
    val activityProcessing: String
    val activityToolProgressTitle: String
    val activityToolProgressExplanation: String
    val activityToolDelivered: String
    val activityToolNotDelivered: String
    val activityToolDuration: String
    fun activityRequestPhase(phase: ActivityRequestPhase): String
    fun activityHostToolStatus(status: HostToolStatus): String
    fun activityToolRequest(name: String): String
    val activityExecutionWorking: String
    val activityTagFilterTitle: String
    val activityFilterClients: String
    val activityFilterEndpoints: String
    val activityFilterRoutes: String
    val activityFilterStatuses: String
    val activityFilterAllOption: String
    val activityFilterSuccess: String
    val activityFilterFailedStatus: String
    val activityFilterRetried: String
    val activityFilterClientIde: String
    val activityFilterClientCli: String
    val activityFilterClientApp: String
    val activityFilterClientVsCode: String
    val activityFilterClientPlugin: String
    val activityFilterOtherClient: String
    val activityFilterEndpointSearch: String
    val activityFilterNoEndpoints: String
    val activityFilterNoRoutes: String
    val activityFilterResetAll: String
    val activityFilterOnlyAiChat: String
    val activityFilterTabAll: String
    val activityFilterTabAiChat: String
    val activityFilterTabSystem: String
    val activityFilterCoreBadge: String
    fun activityEndpointDisplayName(path: String): String
    val activityEndpointCompressionTask: String
    val activityEndpointTitleGen: String
    val activityEndpointTerminalClassifier: String
    val activityEndpointWebSearch: String
    val activityEndpointPendingResponse: String
    val activityEndpointChatResponse: String
    val activityEndpointCodeSearch: String
    val activityEndpointFileRead: String
    val activityEndpointCodeEdit: String
    val activityEndpointCommandExec: String
    val activityEndpointWebSearchTool: String
    val activityEndpointSubagent: String
    fun activityEndpointCustomTool(name: String): String
    val activityDetailContextStateLabel: String
    val activityDetailToolCall: String
    val activityContextNormal: String
    val activityContextCompressionTaskDesc: String
    val activityContextCompressedDesc: String
    val activityContextTitleGenDesc: String
    val activityContextTerminalClassifierDesc: String
    val activityContextWebSearchDesc: String
    fun activityFilterMatches(shown: Int, total: Int): String
    fun activityFilterSelectedDimension(label: String, count: Int): String
    val activityTokenInput: String
    val activityTokenThinking: String
    val activityTokenOutput: String
    val activityTokenCache: String
    val activityTokenTotal: String
    val activityDetailCacheHitRate: String
    val activityAutoScroll: String
    val activityUnknownProvider: String
    val activityDetailTitle: String
    val activityDetailRouteSection: String
    val activityDetailMethod: String
    val activityDetailPath: String
    val activityDetailDuration: String
    val activityDetailFirstToken: String
    val activityDetailTps: String
    val activityDetailThroughput: String
    fun activitySpeedUnmeasurableReason(reason: String): String
    val activityDetailTimestamp: String
    val activityDetailClientSource: String
    val activityDetailRouteMode: String
    val activityDetailPassthroughMode: String
    val activityDetailForwardMode: String
    val activityDetailTargetModel: String
    val activityDetailRequestedModel: String
    val activityDetailResponseModel: String
    val activityDetailProvider: String
    val activityDetailRoutedAccount: String
    val activityDetailRoutedAccountId: String
    val activityDetailHostAccount: String
    val activityDetailStrategy: String
    val activityDetailRouteStatus: String
    val activityDetailStrategyFailover: String
    val activityDetailStrategyExpiring: String
    val activityDetailStrategyRoundRobin: String
    val activityDetailStrategySticky: String
    val activityDetailStatusDirect: String
    val activityDetailStatusRelayed: String
    val activityDetailStatusExpiring: String
    val activityDetailStatusRoundRobin: String
    val activityDetailStatusSticky: String
    val activityDetailDecisionReason: String
    val activityDetailDecisionDetail: String
    val activityDetailDecisionCandidates: String
    fun activityTooltipDirect(host: String): String
    fun activityTooltipRelayed(host: String): String
    fun activityTooltipExpiring(host: String): String
    fun activityTooltipRoundRobin(host: String): String
    fun activityTooltipSticky(host: String): String
    val activitySessionId: String
    val activityDetailTokenSection: String
    val activityDetailPromptTokens: String
    val activityDetailCompletionTokens: String
    val activityDetailTotalTokens: String
    val activityDetailReasoningTokens: String
    val activityDetailCacheReadTokens: String
    val activityDetailUnattributedTokens: String
    val activityDetailErrorSection: String
    val activityDetailErrorSource: String
    val activityErrorSourceUpstreamResponse: String
    val activityErrorSourceUpstreamTransport: String
    val activityErrorSourceUpstreamProtocol: String
    val activityErrorSourceStudioAdapter: String
    val activityErrorSourceStudioProxy: String
    val activityRequestCancelled: String
    val activityErrorSourceDownstreamTransport: String
    val activityDetailCopyJson: String
    val activityDetailCopyCurl: String
    val activityDetailCurlCopied: String
    val activityDetailCopyError: String
    val activityDetailCopyUpstreamModel: String
    val activityRetryCount: String
    fun activityRetryBadge(count: Int): String
    val activityDetailDebugSection: String
    val activityDetailRequestHeaders: String
    val activityDetailRequestBody: String
    val activityDetailResponseHeaders: String
    val activityDetailResponseBody: String
    val activityDetailEmptyPayload: String
    val activityDetailFormatJson: String
    val activityDetailRawText: String
    val activityDetailCopyHeaders: String
    val activityDetailCopyBody: String
    val activityDetailShowFullPayload: String
    fun activityDetailPayloadTruncated(totalChars: Int, previewChars: Int): String

    // Pagination
    val activityPagePrev: String
    val activityPageNext: String
    val activityItemsPerPage: String
    fun activityTotalRecords(count: Int): String
    val activityBackToLive: String
}

object ActivityStringsZh : ActivityStrings {
    // Activity Screen & Detail Dialog
    override val activityTitle = "调用日志"
    override val activitySubtitle = "跨端请求审计、流式链路耗时与模型调用诊断"
    override val activityClear = "清空日志"
    override val activityClearConfirmTitle = "清空调用日志"
    override val activityClearConfirmMessage = "确定要清空全部调用日志吗？此操作不可恢复。"
    override val activityEmpty = "暂无请求日志"
    override val activityEmptyDesc = "当 Antigravity 发起模型代理调用时，此处将实时展示调用明细"
    override val activityNoMatchingLogs = "未找到匹配日志"
    override val activityNoMatchingDesc = "尝试输入其他关键词或清除筛选条件"
    override val activityPassthrough = "官方直连"
    override val activityRouted = "三方路由"
    override val activitySearchPlaceholder = "搜索接口、模型、服务商或错误..."
    override val activityTotal = "最近请求"
    override val activityTotalTooltip = "当前统计的最近请求数，点击查看全部"
    override val activityFailedTotal = "异常请求"
    override val activityFailedTotalTooltip = "调用失败或返回异常状态码的请求数，点击仅看失败"
    override val activityAvgTtft = "首字耗时"
    override val activityAvgTtftTooltip =
        "从请求开始到首批有效内容成功写出的平均耗时（含思考和工具内容），点击查看各模型测速"
    override val activityAvgTps = "输出速率"
    override val activityAvgTpsTooltip = "已完成流式请求的平均吐字速度 (TPS)，点击查看各模型测速"
    override val activityAvgE2eTpsTooltip =
        "当前筛选没有可测 TPS，展示成功且已完成请求的 E2E TPS 算术均值（每次输出 Token ÷ 总耗时）。点击查看模型统计，其中 TPS 仍只统计可测生成速率。"
    override val activityE2eBadge = "E2E"
    override val activityTimingTitle = "耗时分布"
    override val activityTimingWait = "首批内容前"
    override val activityTimingDelivery = "内容交付"
    override val activityTimingFinish = "收尾"
    override val activityTimingExplanation =
        "按代理实际交付时间划分，内容可能包含思考、正文和工具调用；目前无法单独区分排队、预填充与思考耗时。"
    override val activityAvgDuration = "会话耗时"
    override val activityAvgDurationTooltip = "从发出请求到全部内容接收完毕的平均耗时，点击查看各模型测速"
    override val activityCacheHitRate = "缓存命中率"
    override val activityCacheHitRateTooltip = "Prompt 输入中命中上下文缓存的 Token 占比"
    override val activityModelLatencyDialogTitle = "模型速度与耗时统计"
    override val activityModelLatencyDialogSubtitle =
        "首字是从请求开始到首批有效内容成功写出的耗时（包含思考和工具内容）；非流式请求不计入。"
    override val activityModelLatencyActiveModels = "模型数量"
    override val activityModelLatencyOverallAvg = "首字均值"
    override val activityModelLatencyOverallAvgDuration = "总耗时均值"
    override val activityModelLatencyOverallAvgTps = "平均生成速率"
    override val activityModelLatencyEmpty = "暂无模型耗时数据"
    override val activityModelLatencyEmptyDesc = "发起模型对话后，首字响应、生成速率与总耗时将自动汇总展示于此处"
    override val activityModelLatencyColAvgTtft = "首字响应 (TTFT)"
    override val activityModelLatencyColAvgTps = "平均生成速率 (TPS)"
    override val activityModelLatencyColAvgDuration = "会话总耗时"
    override val activityModelLatencyMedian = "中位数"
    override fun activityModelLatencyCallsCount(count: Int) = "$count 次调用"
    override fun activityModelLatencyCompletedCalls(completed: Int, total: Int) = "$completed / $total 次完成"
    override val activityFirstTextLabel = "首字"
    override val activityFirstTextExplanation =
        "从请求开始到首个内容或文字成功写出的耗时 (TTFT)。"
    override val activityCostLabel = "估算费用"
    override val activityCostExplanation = "按当前本地价格目录估算，历史记录随目录重算，不代表实际账单。"
    override val activityCostLowerBound = "用量或费率不完整，仅展示已知费用下限。"
    override val activityCostUnpriced = "未定价"
    override val activityCostLowConfidence = "定价可信度较低。"
    override val activityCacheWriteLabel = "缓存写入"
    override val activityFirstTokenLabel = "首字"
    override val activityDurationLabel = "总耗时"
    override val activityPending = "请求中"
    override val activityProcessing = "处理中..."
    override val activityToolProgressTitle = "工具执行"
    override val activityToolProgressExplanation =
        "记录模型发起的工具调用与执行耗时。"
    override val activityToolDelivered = "已发送"
    override val activityToolNotDelivered = "未发送"
    override val activityToolDuration = "执行耗时"
    override fun activityToolRequest(name: String) = "工具 · $name"
    override fun activityRequestPhase(phase: ActivityRequestPhase): String = when (phase) {
        ActivityRequestPhase.WAITING_UPSTREAM -> "等待上游响应"
        ActivityRequestPhase.WAITING_MODEL -> "等待模型继续"
        ActivityRequestPhase.RECEIVING_RESPONSE -> "接收模型响应"
        ActivityRequestPhase.PREPARING_TOOL -> "准备工具参数"
        ActivityRequestPhase.TOOL_DELIVERED -> "工具调用已发送"
        ActivityRequestPhase.RETRYING -> "等待重试"
    }

    override fun activityHostToolStatus(status: HostToolStatus): String = when (status) {
        HostToolStatus.QUEUED -> "排队中"
        HostToolStatus.RUNNING -> "正在执行"
        HostToolStatus.COMPLETED -> "执行完成"
        HostToolStatus.FAILED -> "执行失败"
        HostToolStatus.UNKNOWN -> "状态未知"
    }

    override val activityExecutionWorking = "会话执行中"
    override val activityTagFilterTitle = "日志筛选"
    override val activityFilterClients = "客户端"
    override val activityFilterEndpoints = "请求接口"
    override val activityFilterRoutes = "路由 / 服务商"
    override val activityFilterStatuses = "请求状态"
    override val activityFilterAllOption = "全部"
    override val activityFilterSuccess = "成功"
    override val activityFilterFailedStatus = "失败"
    override val activityFilterRetried = "有重试"
    override val activityFilterClientIde = "IDE"
    override val activityFilterClientCli = "CLI"
    override val activityFilterClientApp = "Antigravity 2.0"
    override val activityFilterClientVsCode = "VS Code"
    override val activityFilterClientPlugin = "插件"
    override val activityFilterOtherClient = "其他"
    override val activityFilterEndpointSearch = "搜索接口路径..."
    override val activityFilterNoEndpoints = "暂无匹配接口"
    override val activityFilterNoRoutes = "暂无路由记录"
    override val activityFilterResetAll = "重置全部"
    override val activityFilterOnlyAiChat = "仅看会话生成"
    override val activityFilterTabAll = "全部"
    override val activityFilterTabAiChat = "核心会话"
    override val activityFilterTabSystem = "系统通信"
    override val activityFilterCoreBadge = "核心生成"
    override fun activityEndpointDisplayName(path: String): String {
        val clean = path.trim().lowercase()
        return when {
            clean == "/" || clean.isEmpty() -> "服务连通性探测"
            clean == "/health" || clean == "/healthz" -> "服务健康检查"
            clean.contains("streamgeneratecontent") -> "流式内容生成"
            clean.contains("generatecontent") -> "内容生成 (非流式)"
            clean.contains("completecode") || clean.contains("inlinecompletion") || clean.contains("getcompletions") -> "代码智能补全"
            clean.contains("recordcodeassistmetrics") || clean.contains("recordmetrics") -> "指标数据上报"
            clean.contains("fetchavailablemodels") || clean.contains("models") -> "可用模型拉取"
            clean.contains("retrieveuserquotassummary") || clean.contains("quotas") -> "账号配额同步"
            clean.contains("fetchuserinfo") || clean.contains("userinfo") || clean.contains("getuserstatus") -> "用户资料同步"
            clean.contains("listexperiments") || clean.contains("experiments") -> "实验特性检测"
            clean.contains("cascadenuxes") || clean.contains("nuxes") -> "新手指引状态"
            clean.contains("loadcodeassist") -> "辅助模块配置"
            clean.contains("fetchadmincontrols") -> "企业策略拉取"
            else -> {
                val colonIdx = path.lastIndexOf(':')
                val fallback = if (colonIdx >= 0 && colonIdx < path.length - 1) {
                    path.substring(colonIdx + 1)
                } else {
                    path.removePrefix("/v1internal/").removePrefix("/v1/").removePrefix("/")
                }
                fallback.ifBlank { path.ifBlank { "/" } }
            }
        }
    }

    override val activityEndpointCompressionTask = "上下文压缩"
    override val activityEndpointTitleGen = "会话标题生成"
    override val activityEndpointTerminalClassifier = "终端交互检测"
    override val activityEndpointWebSearch = "联网搜索"
    override val activityEndpointPendingResponse = "正在响应"
    override val activityEndpointChatResponse = "会话回复"
    override val activityEndpointCodeSearch = "搜索代码"
    override val activityEndpointFileRead = "查看文件"
    override val activityEndpointCodeEdit = "修改代码"
    override val activityEndpointCommandExec = "执行命令"
    override val activityEndpointWebSearchTool = "网页搜索"
    override val activityEndpointSubagent = "子代理"
    override fun activityEndpointCustomTool(name: String) = "工具: $name"
    override val activityDetailContextStateLabel = "上下文状态"
    override val activityDetailToolCall = "智能体操作"
    override val activityContextNormal = "完整上下文"
    override val activityContextCompressionTaskDesc = "上下文压缩任务 (Checkpointer 摘要)"
    override val activityContextCompressedDesc = "运行于已压缩上下文 (含 Checkpoint 摘要)"
    override val activityContextTitleGenDesc = "会话标题自动生成"
    override val activityContextTerminalClassifierDesc = "终端交互等待检测 (后台分类器)"
    override val activityContextWebSearchDesc = "联网搜索任务 (搜索引擎 Query)"

    override fun activityFilterMatches(shown: Int, total: Int) = "匹配 $shown / $total 条"
    override fun activityFilterSelectedDimension(label: String, count: Int) = "$label $count"
    override val activityTokenInput = "输入"
    override val activityTokenThinking = "思考"
    override val activityTokenOutput = "输出"
    override val activityTokenCache = "缓存"
    override val activityTokenTotal = "总计"
    override val activityDetailCacheHitRate = "缓存命中率"
    override val activityAutoScroll = "自动滚动"
    override val activityUnknownProvider = "未知服务商"
    override val activityDetailTitle = "请求调用详情"
    override val activityDetailRouteSection = "路由与调用信息"
    override val activityDetailMethod = "请求方法"
    override val activityDetailPath = "完整请求路径"
    override val activityDetailDuration = "总响应耗时"
    override val activityDetailFirstToken = "首字响应耗时 (TTFT)"
    override val activityDetailTps = "生成速率 (TPS)"
    override val activityDetailThroughput = "端到端吞吐"
    override fun activitySpeedUnmeasurableReason(reason: String) = when (reason) {
        SpeedUnmeasurableReason.SINGLE_CHUNK -> "单包交付"
        SpeedUnmeasurableReason.BUFFERED_BURST -> "突发缓冲"
        SpeedUnmeasurableReason.NON_STREAMING -> "非流式传输"
        SpeedUnmeasurableReason.ZERO_TIME_SPAN -> "零时间跨度"
        SpeedUnmeasurableReason.ZERO_DURATION -> "耗时为零"
        SpeedUnmeasurableReason.MISSING_OBSERVATION -> "观测缺失"
        SpeedUnmeasurableReason.INSUFFICIENT_TOKENS -> "Token 不足"
        SpeedUnmeasurableReason.OBSERVATION_LOST -> "观测丢失"
        SpeedUnmeasurableReason.STATISTICS_PENDING -> "统计处理中"
        SpeedUnmeasurableReason.STATISTICS_OVERLOADED -> "统计过载"
        SpeedUnmeasurableReason.STATISTICS_FAILED -> "统计失败"
        SpeedUnmeasurableReason.CONTENT_LIMIT_EXCEEDED -> "内容超限"
        SpeedUnmeasurableReason.UNSUPPORTED_CONTENT -> "非文本内容"
        else -> reason
    }

    override val activityDetailTimestamp = "请求发起时间"
    override val activityDetailClientSource = "请求客户端"
    override val activityDetailRouteMode = "路由模式"
    override val activityDetailPassthroughMode = "官方直连透传"
    override val activityDetailForwardMode = "三方服务商转发 (BYOK)"
    override val activityDetailTargetModel = "目标匹配模型"
    override val activityDetailRequestedModel = "原始请求模型"
    override val activityDetailResponseModel = "上游响应模型"
    override val activityDetailProvider = "接入服务商"
    override val activityDetailRoutedAccount = "出口账号"
    override val activityDetailRoutedAccountId = "账号 ID"
    override val activityDetailHostAccount = "宿主主账号"
    override val activityDetailStrategy = "调度策略"
    override val activityDetailRouteStatus = "路由状态"
    override val activityDetailStrategyFailover = "故障转移 (Failover)"
    override val activityDetailStrategyExpiring = "重置优先 (Reset First)"
    override val activityDetailStrategyRoundRobin = "负载均衡 (Round Robin)"
    override val activityDetailStrategySticky = "粘性会话 (Sticky Session)"
    override val activityDetailStatusDirect = "主号稳定响应"
    override val activityDetailStatusRelayed = "故障转移接管"
    override val activityDetailStatusExpiring = "重置优先抢跑"
    override val activityDetailStatusRoundRobin = "负载均衡轮询"
    override val activityDetailStatusSticky = "粘性会话专属绑定"
    override val activityDetailDecisionReason = "选号决策"
    override val activityDetailDecisionDetail = "决策原由"
    override val activityDetailDecisionCandidates = "参选账号数"
    override fun activityTooltipDirect(host: String) = "主号稳定服务 · 账号：$host"
    override fun activityTooltipRelayed(host: String) = "故障转移接管 · 主号 $host 额度告急或限流，由备用号接力"
    override fun activityTooltipExpiring(host: String) = "重置优先抢跑 · 周额度清零更早，优先消耗防浪费 (主号 $host)"
    override fun activityTooltipRoundRobin(host: String) = "负载均衡轮询 · 请求轮流分发，均摊并发与限流风险"
    override fun activityTooltipSticky(host: String) = "粘性会话绑定 · 当前窗口已绑定专属账号，保持上下文连贯"
    override val activitySessionId = "会话 ID"
    override val activityDetailTokenSection = "Token 消耗明细"
    override val activityDetailPromptTokens = "输入 (Prompt)"
    override val activityDetailCompletionTokens = "输出 (Completion)"
    override val activityDetailTotalTokens = "总计 (Total)"
    override val activityDetailReasoningTokens = "推理 (Thinking)"
    override val activityDetailCacheReadTokens = "缓存读取 (Read)"
    override val activityDetailUnattributedTokens = "未归因 (Unattributed)"
    override val activityDetailErrorSection = "错误详情与服务端原始响应"
    override val activityDetailErrorSource = "错误来源"
    override val activityErrorSourceUpstreamResponse = "上游服务响应"
    override val activityErrorSourceUpstreamTransport = "上游网络传输"
    override val activityErrorSourceUpstreamProtocol = "上游响应格式异常"
    override val activityErrorSourceStudioAdapter = "Studio 协议适配"
    override val activityErrorSourceStudioProxy = "Studio 代理内部"
    override val activityRequestCancelled = "请求已取消"
    override val activityErrorSourceDownstreamTransport = "下游连接异常"
    override val activityDetailCopyJson = "复制完整 JSON"
    override val activityDetailCopyCurl = "复制 cURL"
    override val activityDetailCurlCopied = "已复制 cURL 调试命令"
    override val activityDetailCopyError = "复制错误信息"
    override val activityDetailCopyUpstreamModel = "复制上游模型"
    override val activityRetryCount = "重试次数"
    override fun activityRetryBadge(count: Int) = "重试 $count 次"
    override val activityDetailDebugSection = "调试明细 (Debug)"
    override val activityDetailRequestHeaders = "请求头 (Headers)"
    override val activityDetailRequestBody = "请求数据 (Body)"
    override val activityDetailResponseHeaders = "响应头 (Headers)"
    override val activityDetailResponseBody = "响应数据 (Body)"
    override val activityDetailEmptyPayload = "（无数据）"
    override val activityDetailFormatJson = "格式化 JSON"
    override val activityDetailRawText = "原始报文"
    override val activityDetailCopyHeaders = "复制请求头"
    override val activityDetailCopyBody = "复制数据"
    override val activityDetailShowFullPayload = "强制展示全文"
    override fun activityDetailPayloadTruncated(totalChars: Int, previewChars: Int) =
        "报文体量过大（共 $totalChars 字符），已截断预览前 $previewChars 字符以防止界面卡顿。可点击右上角复制完整报文。"

    // Pagination
    override val activityPagePrev = "上一页"
    override val activityPageNext = "下一页"
    override val activityItemsPerPage = "条/页"
    override fun activityTotalRecords(count: Int) = "共 $count 条"
    override val activityBackToLive = "回到最新实时"
}

object ActivityStringsEn : ActivityStrings {
    // Activity Screen & Detail Dialog
    override val activityTitle = "Activity Logs"
    override val activitySubtitle = "Cross-client request auditing, streaming latency, and model invocation diagnostics"
    override val activityClear = "Clear Logs"
    override val activityClearConfirmTitle = "Clear Activity Logs"
    override val activityClearConfirmMessage =
        "Are you sure you want to clear all activity logs? This action cannot be undone."
    override val activityEmpty = "No activity recorded"
    override val activityEmptyDesc =
        "When Antigravity routes requests through the proxy, detailed logs will appear here in real-time"
    override val activityNoMatchingLogs = "No matching logs found"
    override val activityNoMatchingDesc = "Try searching with different keywords or clearing active filters"
    override val activityPassthrough = "Official Passthrough"
    override val activityRouted = "Custom Route"
    override val activitySearchPlaceholder = "Search endpoint, model, provider, or error"
    override val activityTotal = "Recent requests"
    override val activityTotalTooltip = "Recent requests matching current filter; click to view all"
    override val activityFailedTotal = "Failed requests"
    override val activityFailedTotalTooltip = "Requests that failed or returned error status; click to filter failed"
    override val activityAvgTtft = "TTFT"
    override val activityAvgTtftTooltip =
        "Average time from request start to first content successfully written (including reasoning and tools); click for model details"
    override val activityAvgTps = "Output Speed"
    override val activityAvgTpsTooltip =
        "Average generation speed (TPS) of completed streaming requests; click to view breakdown by model"
    override val activityAvgE2eTpsTooltip =
        "No measurable TPS in this filter. Showing the arithmetic mean of E2E TPS for successful completed requests (output tokens / total duration per request). Model statistics retain generation TPS only."
    override val activityE2eBadge = "E2E"
    override val activityTimingTitle = "Latency breakdown"
    override val activityTimingWait = "Before first content"
    override val activityTimingDelivery = "Content delivery"
    override val activityTimingFinish = "Completion"
    override val activityTimingExplanation =
        "Based on content delivery at the proxy, including reasoning, answers and tool calls. Queueing, prefill and reasoning times cannot currently be separated."
    override val activityAvgDuration = "Duration"
    override val activityAvgDurationTooltip = "Average total response time; click to view breakdown by model"
    override val activityCacheHitRate = "Cache Hit Rate"
    override val activityCacheHitRateTooltip = "Percentage of prompt tokens served from context cache"
    override val activityModelLatencyDialogTitle = "Model Speed & Latency"
    override val activityModelLatencyDialogSubtitle =
        "TTFT measures request arrival to first content written (including queueing and reasoning). Non-streaming requests are excluded."
    override val activityModelLatencyActiveModels = "Models"
    override val activityModelLatencyOverallAvg = "Avg TTFT"
    override val activityModelLatencyOverallAvgDuration = "Avg Duration"
    override val activityModelLatencyOverallAvgTps = "Avg Generation TPS"
    override val activityModelLatencyEmpty = "No model latency recorded"
    override val activityModelLatencyEmptyDesc =
        "TTFT, generation TPS, and session duration will be summarized here after model requests"
    override val activityModelLatencyColAvgTtft = "TTFT"
    override val activityModelLatencyColAvgTps = "Avg Generation TPS"
    override val activityModelLatencyColAvgDuration = "Total Duration"
    override val activityModelLatencyMedian = "Median"
    override fun activityModelLatencyCallsCount(count: Int) = "$count calls"
    override fun activityModelLatencyCompletedCalls(completed: Int, total: Int) = "$completed / $total completed"
    override val activityFirstTextLabel = "TTFT"
    override val activityFirstTextExplanation =
        "Elapsed time from request start to the first successfully written token or content (TTFT)."
    override val activityCostLabel = "Estimated cost"
    override val activityCostExplanation =
        "Estimated using the current local price catalog, including historical requests. Not an actual bill."
    override val activityCostLowerBound = "Usage or pricing is incomplete; only a known cost lower bound is shown."
    override val activityCostUnpriced = "Unpriced"
    override val activityCostLowConfidence = "Pricing confidence is low."
    override val activityCacheWriteLabel = "Cache write"
    override val activityFirstTokenLabel = "TTFT"
    override val activityDurationLabel = "Total"
    override val activityPending = "Processing"
    override val activityProcessing = "In progress..."
    override val activityToolProgressTitle = "Tool Execution"
    override val activityToolProgressExplanation =
        "Track tool calls dispatched by the model and execution latency."
    override val activityToolDelivered = "Delivered"
    override val activityToolNotDelivered = "Not Delivered"
    override val activityToolDuration = "Duration"
    override fun activityToolRequest(name: String) = "Tool · $name"
    override fun activityRequestPhase(phase: ActivityRequestPhase): String = when (phase) {
        ActivityRequestPhase.WAITING_UPSTREAM -> "Waiting for upstream"
        ActivityRequestPhase.WAITING_MODEL -> "Waiting for model"
        ActivityRequestPhase.RECEIVING_RESPONSE -> "Receiving response"
        ActivityRequestPhase.PREPARING_TOOL -> "Preparing tool arguments"
        ActivityRequestPhase.TOOL_DELIVERED -> "Tool call delivered"
        ActivityRequestPhase.RETRYING -> "Retrying"
    }

    override fun activityHostToolStatus(status: HostToolStatus): String = when (status) {
        HostToolStatus.QUEUED -> "Queued"
        HostToolStatus.RUNNING -> "Running"
        HostToolStatus.COMPLETED -> "Completed"
        HostToolStatus.FAILED -> "Failed"
        HostToolStatus.UNKNOWN -> "Unknown"
    }

    override val activityExecutionWorking = "Session working"
    override val activityTagFilterTitle = "Log Filter"
    override val activityFilterClients = "Clients"
    override val activityFilterEndpoints = "Endpoints"
    override val activityFilterRoutes = "Routes / Providers"
    override val activityFilterStatuses = "Request Status"
    override val activityFilterAllOption = "All"
    override val activityFilterSuccess = "Successful"
    override val activityFilterFailedStatus = "Failed"
    override val activityFilterRetried = "Retried"
    override val activityFilterClientIde = "IDE"
    override val activityFilterClientCli = "CLI"
    override val activityFilterClientApp = "Antigravity 2.0"
    override val activityFilterClientVsCode = "VS Code"
    override val activityFilterClientPlugin = "Plugin"
    override val activityFilterOtherClient = "Other"
    override val activityFilterEndpointSearch = "Search endpoint path"
    override val activityFilterNoEndpoints = "No matching endpoints"
    override val activityFilterNoRoutes = "No route records"
    override val activityFilterResetAll = "Reset All"
    override val activityFilterOnlyAiChat = "AI Sessions Only"
    override val activityFilterTabAll = "All"
    override val activityFilterTabAiChat = "Core Sessions"
    override val activityFilterTabSystem = "System Calls"
    override val activityFilterCoreBadge = "Core Gen"
    override fun activityEndpointDisplayName(path: String): String {
        val clean = path.trim().lowercase()
        return when {
            clean == "/" || clean.isEmpty() -> "Service Health Probe"
            clean == "/health" || clean == "/healthz" -> "Health Check"
            clean.contains("streamgeneratecontent") -> "Stream Generate Content"
            clean.contains("generatecontent") -> "Generate Content"
            clean.contains("completecode") || clean.contains("inlinecompletion") || clean.contains("getcompletions") -> "Code Completion"
            clean.contains("recordcodeassistmetrics") || clean.contains("recordmetrics") -> "Metrics Report"
            clean.contains("fetchavailablemodels") || clean.contains("models") -> "Fetch Models"
            clean.contains("retrieveuserquotassummary") || clean.contains("quotas") -> "Quota Summary"
            clean.contains("fetchuserinfo") || clean.contains("userinfo") || clean.contains("getuserstatus") -> "Fetch User Info"
            clean.contains("listexperiments") || clean.contains("experiments") -> "List Experiments"
            clean.contains("cascadenuxes") || clean.contains("nuxes") -> "Onboarding Guides"
            clean.contains("loadcodeassist") -> "Load Code Assist"
            clean.contains("fetchadmincontrols") -> "Admin Controls"
            else -> {
                val colonIdx = path.lastIndexOf(':')
                val fallback = if (colonIdx >= 0 && colonIdx < path.length - 1) {
                    path.substring(colonIdx + 1)
                } else {
                    path.removePrefix("/v1internal/").removePrefix("/v1/").removePrefix("/")
                }
                fallback.ifBlank { path.ifBlank { "/" } }
            }
        }
    }

    override val activityEndpointCompressionTask = "Context Compression"
    override val activityEndpointTitleGen = "Title Generation"
    override val activityEndpointTerminalClassifier = "Terminal Interaction Check"
    override val activityEndpointWebSearch = "Web Search"
    override val activityEndpointPendingResponse = "Responding"
    override val activityEndpointChatResponse = "Chat Response"
    override val activityEndpointCodeSearch = "Search Code"
    override val activityEndpointFileRead = "View File"
    override val activityEndpointCodeEdit = "Edit Code"
    override val activityEndpointCommandExec = "Run Command"
    override val activityEndpointWebSearchTool = "Web Search"
    override val activityEndpointSubagent = "Subagent"
    override fun activityEndpointCustomTool(name: String) = "Tool: $name"
    override val activityDetailContextStateLabel = "Context State"
    override val activityDetailToolCall = "Agent Action"
    override val activityContextNormal = "Full Context"
    override val activityContextCompressionTaskDesc = "Compression Task (Checkpointer Summary)"
    override val activityContextCompressedDesc = "Running on Compressed Context (with Checkpoint Summary)"
    override val activityContextTitleGenDesc = "Auto Conversation Title Generation"
    override val activityContextTerminalClassifierDesc = "Terminal Interaction Wait Classifier"
    override val activityContextWebSearchDesc = "Web Search Task (Search Engine Query)"

    override fun activityFilterMatches(shown: Int, total: Int) = "$shown of $total matching"
    override fun activityFilterSelectedDimension(label: String, count: Int) = "$label: $count"
    override val activityTokenInput = "Input"
    override val activityTokenThinking = "Thinking"
    override val activityTokenOutput = "Output"
    override val activityTokenCache = "Cache"
    override val activityTokenTotal = "Total"
    override val activityDetailCacheHitRate = "Cache Hit Rate"
    override val activityAutoScroll = "Auto Scroll"
    override val activityUnknownProvider = "Unknown Provider"
    override val activityDetailTitle = "Request Activity Details"
    override val activityDetailRouteSection = "Route & Invocation Details"
    override val activityDetailMethod = "HTTP Method"
    override val activityDetailPath = "Full Request Path"
    override val activityDetailDuration = "Total Response Latency"
    override val activityDetailFirstToken = "Time to First Token (TTFT)"
    override val activityDetailTps = "Generation Speed (TPS)"
    override val activityDetailThroughput = "End-to-End Throughput"
    override fun activitySpeedUnmeasurableReason(reason: String) = when (reason) {
        SpeedUnmeasurableReason.SINGLE_CHUNK -> "Single Chunk"
        SpeedUnmeasurableReason.BUFFERED_BURST -> "Buffered Burst"
        SpeedUnmeasurableReason.NON_STREAMING -> "Non-Streaming"
        SpeedUnmeasurableReason.ZERO_TIME_SPAN -> "Zero Time Span"
        SpeedUnmeasurableReason.ZERO_DURATION -> "Zero Duration"
        SpeedUnmeasurableReason.MISSING_OBSERVATION -> "Missing Observation"
        SpeedUnmeasurableReason.INSUFFICIENT_TOKENS -> "Insufficient Tokens"
        SpeedUnmeasurableReason.OBSERVATION_LOST -> "Observation Lost"
        SpeedUnmeasurableReason.STATISTICS_PENDING -> "Statistics Pending"
        SpeedUnmeasurableReason.STATISTICS_OVERLOADED -> "Statistics Overloaded"
        SpeedUnmeasurableReason.STATISTICS_FAILED -> "Statistics Failed"
        SpeedUnmeasurableReason.CONTENT_LIMIT_EXCEEDED -> "Content Limit Exceeded"
        SpeedUnmeasurableReason.UNSUPPORTED_CONTENT -> "Unsupported Content"
        else -> reason
    }

    override val activityDetailTimestamp = "Request Start Time"
    override val activityDetailClientSource = "Client Source"
    override val activityDetailRouteMode = "Route Mode"
    override val activityDetailPassthroughMode = "Official Direct (Cloud Code Passthrough)"
    override val activityDetailForwardMode = "Custom Forward (BYOK Forward)"
    override val activityDetailTargetModel = "Target Model"
    override val activityDetailRequestedModel = "Requested Model"
    override val activityDetailResponseModel = "Upstream Response Model"
    override val activityDetailProvider = "Upstream Provider"
    override val activityDetailRoutedAccount = "Routed Account"
    override val activityDetailRoutedAccountId = "Account ID"
    override val activityDetailHostAccount = "Host Account"
    override val activityDetailStrategy = "Dispatch Strategy"
    override val activityDetailRouteStatus = "Routing Status"
    override val activityDetailStrategyFailover = "Failover"
    override val activityDetailStrategyExpiring = "Reset First"
    override val activityDetailStrategyRoundRobin = "Round Robin"
    override val activityDetailStrategySticky = "Sticky Session"
    override val activityDetailStatusDirect = "Primary Account Serving"
    override val activityDetailStatusRelayed = "Failover Takeover"
    override val activityDetailStatusExpiring = "Reset First Sprint"
    override val activityDetailStatusRoundRobin = "Round Robin Rotation"
    override val activityDetailStatusSticky = "Sticky Session Binding"
    override val activityDetailDecisionReason = "Routing Decision"
    override val activityDetailDecisionDetail = "Decision Details"
    override val activityDetailDecisionCandidates = "Accounts evaluated"
    override fun activityTooltipDirect(host: String) = "Primary host account serving: $host"
    override fun activityTooltipRelayed(host: String) = "Failover takeover: primary $host low quota or rate-limited"
    override fun activityTooltipExpiring(host: String) = "Reset first sprint: weekly quota expires sooner (primary $host)"
    override fun activityTooltipRoundRobin(host: String) = "Round robin: requests rotated across healthy accounts"
    override fun activityTooltipSticky(host: String) = "Sticky session: dedicated binding for this conversation"
    override val activitySessionId = "Session ID"
    override val activityDetailTokenSection = "Token Usage Metrics (Unmasked)"
    override val activityDetailPromptTokens = "Prompt Tokens"
    override val activityDetailCompletionTokens = "Completion Tokens"
    override val activityDetailTotalTokens = "Total Tokens"
    override val activityDetailReasoningTokens = "Thinking Tokens"
    override val activityDetailCacheReadTokens = "Cache Read Tokens"
    override val activityDetailUnattributedTokens = "Unattributed Tokens"
    override val activityDetailErrorSection = "Error Details & Upstream Response"
    override val activityDetailErrorSource = "Error Source"
    override val activityErrorSourceUpstreamResponse = "Upstream provider response"
    override val activityErrorSourceUpstreamTransport = "Upstream network transport"
    override val activityErrorSourceUpstreamProtocol = "Invalid upstream response format"
    override val activityErrorSourceStudioAdapter = "Studio protocol adapter"
    override val activityErrorSourceStudioProxy = "Studio proxy internals"
    override val activityRequestCancelled = "Request cancelled"
    override val activityErrorSourceDownstreamTransport = "Downstream connection failure"
    override val activityDetailCopyJson = "Copy Full JSON"
    override val activityDetailCopyCurl = "Copy cURL"
    override val activityDetailCurlCopied = "cURL debug command copied"
    override val activityDetailCopyError = "Copy Error Message"
    override val activityDetailCopyUpstreamModel = "Copy Upstream Model"
    override val activityRetryCount = "Retry Count"
    override fun activityRetryBadge(count: Int) = "Retry ×$count"
    override val activityDetailDebugSection = "Debug Details"
    override val activityDetailRequestHeaders = "Request Headers"
    override val activityDetailRequestBody = "Request Body"
    override val activityDetailResponseHeaders = "Response Headers"
    override val activityDetailResponseBody = "Response Body"
    override val activityDetailEmptyPayload = "(Empty)"
    override val activityDetailFormatJson = "Format JSON"
    override val activityDetailRawText = "Raw Text"
    override val activityDetailCopyHeaders = "Copy Headers"
    override val activityDetailCopyBody = "Copy Body"
    override val activityDetailShowFullPayload = "Render Full Payload"
    override fun activityDetailPayloadTruncated(totalChars: Int, previewChars: Int) =
        "Payload is too large ($totalChars chars). Showing first $previewChars chars to maintain smooth rendering. Use Copy button for complete payload."

    // Pagination
    override val activityPagePrev = "Prev"
    override val activityPageNext = "Next"
    override val activityItemsPerPage = "/ page"
    override fun activityTotalRecords(count: Int) = "$count logs"
    override val activityBackToLive = "Back to Live"
}
