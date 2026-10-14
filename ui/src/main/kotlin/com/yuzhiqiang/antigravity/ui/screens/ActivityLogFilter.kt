package com.yuzhiqiang.antigravity.ui.screens

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.AgentActionClassifier
import com.yuzhiqiang.antigravity.domain.model.AgentActionType
import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState
import com.yuzhiqiang.antigravity.domain.model.primaryToolTarget
import com.yuzhiqiang.antigravity.domain.model.primaryToolSummary
import com.yuzhiqiang.antigravity.i18n.StringsEn
import com.yuzhiqiang.antigravity.i18n.currentStrings

internal const val OFFICIAL_ROUTE_KEY = "__official_passthrough__"
internal const val UNKNOWN_ROUTE_KEY = "__unknown_provider__"

internal enum class ActivityClientKind {
    IDE,
    CLI,
    APP,
    VSCODE,
    PLUGIN,
    OTHER
}

internal enum class ActivityStatusKind {
    SUCCESS,
    FAILED,
    PENDING,
    RETRIED;

    fun matches(log: ActivityLog): Boolean = when (this) {
        SUCCESS -> !log.isPending && log.statusCode in 200..399
        FAILED -> !log.isPending && log.statusCode >= 400
        PENDING -> log.isPending
        RETRIED -> log.retryCount > 0
    }
}

/**
 * 接口业务语义分类
 */
internal enum class ActivityEndpointCategory {
    AI_CHAT,      // 核心大模型会话/生成 (streamGenerateContent, generateContent 等)
    CODE_ASSIST,  // 代码智能补全 (completeCode 等)
    SYSTEM        // 系统通信、指标打点、心跳轮询 (recordMetrics, fetchModels, quotas 等)
}

internal data class ActivityEndpointInfo(
    val rawPath: String,
    val displayName: String,
    val category: ActivityEndpointCategory,
    val description: String
)

internal object ActivityEndpointRegistry {
    fun resolve(path: String, isEnglish: Boolean = (currentStrings() === StringsEn)): ActivityEndpointInfo {
        val clean = cleanEndpointDisplayPath(path).lowercase()
        return when {
            clean == "/" || clean.isEmpty() -> ActivityEndpointInfo(
                rawPath = path,
                displayName = if (isEnglish) "Connectivity Ping" else "服务连通性探测",
                category = ActivityEndpointCategory.SYSTEM,
                description = if (isEnglish) "Client connectivity and liveness check" else "客户端网络连通与存活探测"
            )

            clean == "health" || clean == "healthz" -> ActivityEndpointInfo(
                rawPath = path,
                displayName = if (isEnglish) "Health Check" else "服务健康检查",
                category = ActivityEndpointCategory.SYSTEM,
                description = if (isEnglish) "Proxy service health status check" else "代理服务运行状态健康检查"
            )

            clean.contains("streamgeneratecontent") -> ActivityEndpointInfo(
                rawPath = path,
                displayName = if (isEnglish) "Stream Generation" else "流式内容生成",
                category = ActivityEndpointCategory.AI_CHAT,
                description = if (isEnglish) "Model chat and streaming text generation" else "核心大模型对话与流式文本生成"
            )

            clean.contains("generatecontent") -> ActivityEndpointInfo(
                rawPath = path,
                displayName = if (isEnglish) "Content Generation" else "内容生成 (非流式)",
                category = ActivityEndpointCategory.AI_CHAT,
                description = if (isEnglish) "Single-turn text generation" else "大模型单次文本生成"
            )

            clean.contains("completecode") || clean.contains("inlinecompletion") || clean.contains("getcompletions") -> ActivityEndpointInfo(
                rawPath = path,
                displayName = if (isEnglish) "Code Completion" else "代码智能补全",
                category = ActivityEndpointCategory.CODE_ASSIST,
                description = if (isEnglish) "Editor code completion and generation" else "编辑器代码补全与续写"
            )

            clean.contains("recordcodeassistmetrics") || clean.contains("recordmetrics") -> ActivityEndpointInfo(
                rawPath = path,
                displayName = if (isEnglish) "Telemetry Report" else "指标数据上报",
                category = ActivityEndpointCategory.SYSTEM,
                description = if (isEnglish) "Client metrics and performance telemetry" else "客户端性能监控与埋点"
            )

            clean.contains("fetchavailablemodels") || clean.contains("models") -> ActivityEndpointInfo(
                rawPath = path,
                displayName = if (isEnglish) "Available Models" else "可用模型拉取",
                category = ActivityEndpointCategory.SYSTEM,
                description = if (isEnglish) "Fetch supported model catalog" else "获取支持的模型目录"
            )

            clean.contains("retrieveuserquotassummary") || clean.contains("quotas") -> ActivityEndpointInfo(
                rawPath = path,
                displayName = if (isEnglish) "Quota Sync" else "账号配额同步",
                category = ActivityEndpointCategory.SYSTEM,
                description = if (isEnglish) "Query active account quotas" else "查询当前生效账号配额"
            )

            clean.contains("fetchuserinfo") || clean.contains("userinfo") || clean.contains("getuserstatus") -> ActivityEndpointInfo(
                rawPath = path,
                displayName = if (isEnglish) "User Profile" else "用户资料同步",
                category = ActivityEndpointCategory.SYSTEM,
                description = if (isEnglish) "Fetch user account profile" else "用户账号信息获取"
            )

            clean.contains("listexperiments") || clean.contains("experiments") -> ActivityEndpointInfo(
                rawPath = path,
                displayName = if (isEnglish) "Experiment Flags" else "实验特性检测",
                category = ActivityEndpointCategory.SYSTEM,
                description = if (isEnglish) "Sync rollout experiment flags" else "灰度特性开关同步"
            )

            clean.contains("cascadenuxes") || clean.contains("nuxes") -> ActivityEndpointInfo(
                rawPath = path,
                displayName = if (isEnglish) "Onboarding Guide" else "新手指引状态",
                category = ActivityEndpointCategory.SYSTEM,
                description = if (isEnglish) "Onboarding guide and status" else "新功能引导与打点"
            )

            clean.contains("loadcodeassist") -> ActivityEndpointInfo(
                rawPath = path,
                displayName = if (isEnglish) "Assist Config" else "辅助模块配置",
                category = ActivityEndpointCategory.SYSTEM,
                description = if (isEnglish) "Load IDE assist configuration" else "IDE 辅助配置加载"
            )

            clean.contains("fetchadmincontrols") -> ActivityEndpointInfo(
                rawPath = path,
                displayName = if (isEnglish) "Admin Controls" else "企业策略拉取",
                category = ActivityEndpointCategory.SYSTEM,
                description = if (isEnglish) "Admin control policies" else "管理员控制策略"
            )

            else -> ActivityEndpointInfo(
                rawPath = path,
                displayName = cleanEndpointDisplayPath(path),
                category = if (clean.contains("chat") || clean.contains("generate") || clean.contains("complet")) {
                    ActivityEndpointCategory.AI_CHAT
                } else {
                    ActivityEndpointCategory.SYSTEM
                },
                description = if (clean.contains("chat") || clean.contains("generate") || clean.contains("complet")) {
                    if (isEnglish) "AI generation request" else "大模型生成请求"
                } else {
                    if (isEnglish) "General system request" else "通用系统请求"
                }
            )
        }
    }
}


internal data class ActivityLogFilter(
    val clients: Set<ActivityClientKind> = emptySet(),
    val endpoints: Set<String> = emptySet(),
    val routes: Set<String> = emptySet(),
    val statuses: Set<ActivityStatusKind> = emptySet(),
    val compressionStates: Set<ContextCompressionState> = emptySet(),
    val onlyAiChat: Boolean = false
) {
    val activeCount: Int
        get() = clients.size + endpoints.size + routes.size + statuses.size + compressionStates.size + (if (onlyAiChat) 1 else 0)

    val isActive: Boolean
        get() = activeCount > 0
}



internal fun filterActivityLogs(
    logs: List<ActivityLog>,
    query: String,
    filter: ActivityLogFilter,
    additionalSearchTerms: (ActivityLog) -> List<String> = { emptyList() }
): List<ActivityLog> {
    val normalizedQuery = query.trim().lowercase()
    val hasQuery = normalizedQuery.isNotEmpty()

    return logs.filter { log ->
        // 短路过滤：优先执行轻量布尔判断
        if (filter.onlyAiChat && !log.isAiChatRequest()) return@filter false
        if (filter.compressionStates.isNotEmpty() && log.compressionState !in filter.compressionStates) return@filter false
        if (filter.clients.isNotEmpty() && log.clientKind() !in filter.clients) return@filter false
        if (filter.endpoints.isNotEmpty() && log.path !in filter.endpoints) return@filter false
        if (filter.routes.isNotEmpty() && log.routeKey() !in filter.routes) return@filter false
        if (filter.statuses.isNotEmpty() && !filter.statuses.any { it.matches(log) }) return@filter false
        if (!hasQuery) return@filter true

        // 仅在命中前置条件且有搜索词时进行字符串匹配（短路优先匹配常见字段）
        matchesLogQuery(log, normalizedQuery, additionalSearchTerms)
    }
}

private fun matchesLogQuery(
    log: ActivityLog,
    normalizedQuery: String,
    additionalSearchTerms: (ActivityLog) -> List<String>
): Boolean {
    if (log.method.lowercase().contains(normalizedQuery)) return true
    if (log.path.lowercase().contains(normalizedQuery)) return true
    if (log.statusCode.toString().contains(normalizedQuery)) return true
    if (log.clientSource?.lowercase()?.contains(normalizedQuery) == true) return true
    if (log.providerName?.lowercase()?.contains(normalizedQuery) == true) return true
    if (log.errorMessage?.lowercase()?.contains(normalizedQuery) == true) return true
    if (log.errorSource?.lowercase()?.contains(normalizedQuery) == true) return true

    if (log.compressionState == ContextCompressionState.COMPRESSION_TASK) {
        if ("上下文压缩".contains(normalizedQuery) || "checkpoint".contains(normalizedQuery) || "压缩任务".contains(normalizedQuery)) return true
    }
    if (log.compressionState == ContextCompressionState.COMPRESSED) {
        if ("压缩上下文".contains(normalizedQuery) || "已压缩".contains(normalizedQuery) || "checkpoint".contains(normalizedQuery)) return true
    }
    if (log.compressionState == ContextCompressionState.TITLE_GENERATION) {
        if ("会话标题".contains(normalizedQuery) || "title".contains(normalizedQuery)) return true
    }
    if (log.compressionState == ContextCompressionState.TERMINAL_CLASSIFIER) {
        if ("终端交互".contains(normalizedQuery) || "终端输入".contains(normalizedQuery) || "终端".contains(normalizedQuery) || "terminal".contains(normalizedQuery) || "stdin".contains(normalizedQuery) || "interaction".contains(normalizedQuery)) return true
    }
    if (log.compressionState == ContextCompressionState.WEB_SEARCH) {
        if ("联网搜索".contains(normalizedQuery) || "搜索".contains(normalizedQuery) || "search".contains(normalizedQuery)) return true
    }

    log.toolCallName?.let { toolName ->
        if (toolName.lowercase().contains(normalizedQuery)) return true
        val actionType = AgentActionClassifier.classify(toolName)
        when (actionType) {
            AgentActionType.CODE_SEARCH -> if ("代码检索".contains(normalizedQuery) || "代码搜索".contains(normalizedQuery) || "search".contains(normalizedQuery) || "grep".contains(normalizedQuery)) return true
            AgentActionType.FILE_READ -> if ("文件阅读".contains(normalizedQuery) || "查看文件".contains(normalizedQuery) || "view".contains(normalizedQuery) || "read".contains(normalizedQuery)) return true
            AgentActionType.CODE_EDIT -> if ("代码编辑".contains(normalizedQuery) || "修改代码".contains(normalizedQuery) || "edit".contains(normalizedQuery) || "write".contains(normalizedQuery)) return true
            AgentActionType.COMMAND_EXEC -> if ("命令执行".contains(normalizedQuery) || "终端命令".contains(normalizedQuery) || "command".contains(normalizedQuery) || "run".contains(normalizedQuery)) return true
            AgentActionType.WEB_SEARCH -> if ("联网检索".contains(normalizedQuery) || "web".contains(normalizedQuery)) return true
            AgentActionType.SUBAGENT -> if ("委派代理".contains(normalizedQuery) || "子代理".contains(normalizedQuery) || "subagent".contains(normalizedQuery)) return true
            AgentActionType.CUSTOM_TOOL -> if ("工具".contains(normalizedQuery) || "tool".contains(normalizedQuery)) return true
            AgentActionType.CHAT_RESPONSE -> {}
        }
    }
    if (log.isSubagent) {
        if ("子代理".contains(normalizedQuery) || "subagent".contains(normalizedQuery)) return true
    }
    if (log.primaryToolTarget?.lowercase()?.contains(normalizedQuery) == true) return true
    if (log.primaryToolSummary?.lowercase()?.contains(normalizedQuery) == true) return true
    if (log.toolCallName == null && log.isAiChatRequest()) {
        if (log.isPending) {
            if ("正在响应".contains(normalizedQuery) || "响应中".contains(normalizedQuery) || "responding".contains(normalizedQuery)) return true
        } else {
            if ("会话回复".contains(normalizedQuery) || "对话回复".contains(normalizedQuery) || "chat".contains(normalizedQuery) || "response".contains(normalizedQuery)) return true
        }
    }

    val endpointInfo = ActivityEndpointRegistry.resolve(log.path)
    if (endpointInfo.displayName.lowercase().contains(normalizedQuery)) return true
    if (endpointInfo.description.lowercase().contains(normalizedQuery)) return true

    if (log.modelIdentity?.searchTerms?.any { it.lowercase().contains(normalizedQuery) } == true) return true
    if (additionalSearchTerms(log).any { it.lowercase().contains(normalizedQuery) }) return true

    return false
}


