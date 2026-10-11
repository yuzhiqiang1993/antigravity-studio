package com.yuzhiqiang.antigravity.domain.model.routing

import com.yuzhiqiang.antigravity.domain.model.host.HostType

fun createDefaultHostNodes(): List<HostCompactNodeState> = listOf(
    HostCompactNodeState(
        hostType = HostType.APP,
        title = "Antigravity 2.0",
        portOrEndpoint = "端口: 8080",
        isProxyActive = true
    ),
    HostCompactNodeState(
        hostType = HostType.EXTENSION,
        title = "VS Code 插件",
        portOrEndpoint = "端口: 3000",
        isProxyActive = true
    ),
    HostCompactNodeState(
        hostType = HostType.CLI,
        title = "Antigravity CLI",
        portOrEndpoint = "UDS Socket",
        isProxyActive = true
    ),
    HostCompactNodeState(
        hostType = HostType.IDE,
        title = "Antigravity IDE",
        portOrEndpoint = "端口: 5173",
        isProxyActive = true
    )
)

/**
 * 拓扑全景快照状态（不可变对象，驱动 UI 渲染）
 */
data class RouteTopologyState(
    val hosts: List<HostCompactNodeState> = createDefaultHostNodes(),
    val gatewayPort: Int = 8045,
    val isGatewayRunning: Boolean = true,
    val totalRequestsToday: Long = 0L,
    val avgLatencyText: String = "--",
    val activeChannelsCount: Int = 0,
    val routingStrategyName: String = "故障转移",
    val activeSessions: List<ActiveSessionNodeState> = emptyList(),
    val isPrivacyMode: Boolean = false,
    val latestAttribution: RouteAttributionSummary? = null,
    val recentAttributions: List<RouteAttributionSummary> = emptyList(),
    val activeAttributions: List<RouteAttributionSummary> = emptyList()
)

/**
 * 左侧宿主微卡状态
 */
data class HostCompactNodeState(
    val hostType: HostType,
    val title: String,
    val portOrEndpoint: String,
    val isProxyActive: Boolean,
    val isStreaming: Boolean = false,
    val isDelivered: Boolean = false,
    val latencyMs: Long = 120L,
    val phase: SessionFlowPhase? = null
)

/** 请求阶段仅来自代理观察；代理写出不能证明宿主已经渲染。 */
enum class SessionFlowPhase {
    DISPATCHING, THINKING, STREAMING_BACK, COMPLETED,
    FINISHED, FAILED, CANCELLED, INTERRUPTED, UNKNOWN;

    val isInFlight: Boolean get() = this in setOf(DISPATCHING, THINKING, STREAMING_BACK)
    val hasDeliveredReply: Boolean get() = this == STREAMING_BACK || this == COMPLETED

}

/** 宿主、会话与模型卡片使用相同优先级，活跃传输优先于终态。 */
fun Iterable<SessionFlowPhase>.dominantFlowPhase(): SessionFlowPhase? =
    minByOrNull { when (it) {
        SessionFlowPhase.STREAMING_BACK -> 0
        SessionFlowPhase.THINKING -> 1
        SessionFlowPhase.DISPATCHING -> 2
        SessionFlowPhase.INTERRUPTED -> 3
        SessionFlowPhase.FAILED -> 4
        SessionFlowPhase.CANCELLED -> 5
        SessionFlowPhase.UNKNOWN -> 6
        SessionFlowPhase.COMPLETED -> 7
        SessionFlowPhase.FINISHED -> 8
    } }

/**
 * 右侧活跃模型会话微卡状态
 */
data class ActiveSessionNodeState(
    val sessionId: String,
    val sourceHost: HostType?,
    val isOfficial: Boolean,
    val accountEmailOrProvider: String,
    val quotaBadgeText: String, // 如 "5h 92%" 或 "BYOK"
    val fiveHourQuotaPercent: Int? = null, // 官方模型 5 小时额度百分比 (0~100)
    val modelName: String,     // 如 "gemini-3.8-flash"
    val inferenceTier: String,  // 如 "Fast 推理"
    val isStreaming: Boolean,
    val isCompleted: Boolean,
    val elapsedSeconds: Float,
    val tokenCount: Long? = null,
    val exitAlpha: Float = 1.0f, // 退场过渡透明度
    val startedAtMs: Long = 0L,
    val completedAtMs: Long? = null,
    val phase: SessionFlowPhase = when {
        isCompleted -> SessionFlowPhase.COMPLETED
        isStreaming -> SessionFlowPhase.DISPATCHING
        else -> SessionFlowPhase.THINKING
    },
    val clientSourceName: String = "Unknown Client",
    val requestId: String = sessionId,
    val isSubagent: Boolean = false
) {
    val topologySlotKey: String
        get() = "$sessionId@@$accountEmailOrProvider@@$modelName"

    val targetCardKey: String
        get() = "${sourceHost?.name ?: clientSourceName}@@${accountEmailOrProvider}@@${modelName}@@${isSubagent}"
}

/**
 * 右侧目标节点卡片状态（按 宿主 + 账号 + 模型 聚合）
 * 同一个宿主、账号和模型聚合为一张卡片
 */
data class TargetAccountModelNodeState(
    val key: String,
    val accountEmailOrProvider: String,
    val modelName: String,
    val inferenceTier: String,
    val isOfficial: Boolean,
    val quotaBadgeText: String,
    val fiveHourQuotaPercent: Int? = null, // 官方模型 5 小时额度百分比 (0~100)
    val activeSessionCount: Int,
    val isStreaming: Boolean,
    val isCompleted: Boolean,
    val elapsedSeconds: Float,
    val tokenCount: Long? = null,
    val exitAlpha: Float = 1.0f,
    val sessionIds: List<String> = emptyList(),
    val phase: SessionFlowPhase = if (isCompleted) SessionFlowPhase.COMPLETED else SessionFlowPhase.STREAMING_BACK,
    val clientSourceNames: List<String> = emptyList(),
    val sourceHost: HostType? = null,
    val isSubagent: Boolean = false
)

/**
 * 将活跃会话列表按 (宿主, 账号, 模型) 聚合为目标卡片列表
 */
fun List<ActiveSessionNodeState>.aggregateByAccountAndModel(): List<TargetAccountModelNodeState> {
    if (isEmpty()) return emptyList()
    val groups = LinkedHashMap<String, MutableList<ActiveSessionNodeState>>()
    for (session in this) {
        val key = session.targetCardKey
        groups.getOrPut(key) { mutableListOf() }.add(session)
    }
    return groups.map { (key, sessionList) ->
        val first = sessionList.first()
        val isAnyStreaming = sessionList.any { it.isStreaming }
        val isAllCompleted = sessionList.all { it.isCompleted }
        val maxElapsed = sessionList.maxOfOrNull { it.elapsedSeconds } ?: first.elapsedSeconds
        val totalTokens = sessionList.mapNotNull { it.tokenCount }.takeIf { it.isNotEmpty() }?.sum()
        val maxAlpha = sessionList.maxOfOrNull { it.exitAlpha } ?: 1.0f
        val quotaPercent = sessionList.mapNotNull { it.fiveHourQuotaPercent }.firstOrNull()

        val dominantPhase = sessionList.map { it.phase }.dominantFlowPhase() ?: first.phase
        val distinctSessions = sessionList.map { it.sessionId }.distinct()

        TargetAccountModelNodeState(
            key = key,
            accountEmailOrProvider = first.accountEmailOrProvider,
            modelName = first.modelName,
            inferenceTier = first.inferenceTier,
            isOfficial = first.isOfficial,
            quotaBadgeText = first.quotaBadgeText,
            fiveHourQuotaPercent = quotaPercent,
            activeSessionCount = distinctSessions.size,
            isStreaming = isAnyStreaming,
            isCompleted = !isAnyStreaming && isAllCompleted,
            elapsedSeconds = maxElapsed,
            tokenCount = totalTokens,
            exitAlpha = maxAlpha,
            sessionIds = distinctSessions,
            phase = dominantPhase,
            clientSourceNames = sessionList.map { it.clientSourceName }.distinct(),
            sourceHost = first.sourceHost,
            isSubagent = sessionList.any { it.isSubagent }
        )
    }
}

/**
 * 光粒子飞行脉冲包
 */
data class RouteFlightPacket(
    val id: String,
    val sourceHostIndex: Int, // 0..3 对应左侧 4 宿主
    val targetSessionIndex: Int, // 0..3 对应右侧活跃会话
    val phase: PacketPhase,
    val progress: Float = 0f, // 0.0f .. 1.0f
    val isOfficial: Boolean = true
)

enum class PacketPhase {
    HOST_TO_HUB,      // 宿主 -> 中枢
    HUB_TO_MODEL,     // 中枢 -> 模型会话
    MODEL_TO_HUB,     // 模型生成完成/吐字 -> 回传中枢
    HUB_TO_HOST       // 中枢 -> 宿主完成交付
}

/**
 * 底部决策日志条目
 */
data class DecisionTraceItem(
    val id: String,
    val timestamp: Long,
    val sourceHost: HostType?,
    val strategy: String,
    val accountOrProvider: String,
    val modelName: String,
    val inferenceTier: String,
    val statusCode: Int,
    val firstTokenMs: Long? = null,
    val durationMs: Long = 0L,
    val isOfficial: Boolean = true,
    val isPending: Boolean = false,
    val clientSourceName: String = "Unknown Client",
    val selectionDecision: AccountSelectionDecision? = null
)
