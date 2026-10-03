package com.yuzhiqiang.antigravity.domain.model.routing

import com.yuzhiqiang.antigravity.domain.model.host.HostType

fun createDefaultHostNodes(): List<HostCompactNodeState> = listOf(
    HostCompactNodeState(
        hostType = HostType.IDE,
        title = "Antigravity IDE",
        portOrEndpoint = "端口: 5173",
        isProxyActive = true
    ),
    HostCompactNodeState(
        hostType = HostType.APP,
        title = "Antigravity 2.0",
        portOrEndpoint = "端口: 8080",
        isProxyActive = true
    ),
    HostCompactNodeState(
        hostType = HostType.CLI,
        title = "Antigravity CLI",
        portOrEndpoint = "UDS Socket",
        isProxyActive = true
    ),
    HostCompactNodeState(
        hostType = HostType.EXTENSION,
        title = "VS Code 插件",
        portOrEndpoint = "端口: 3000",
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
    val avgLatencyText: String = "142 ms",
    val activeChannelsCount: Int = 0,
    val routingStrategyName: String = "智能接力",
    val activeSessions: List<ActiveSessionNodeState> = emptyList(),
    val isDemoModeActive: Boolean = false,
    val isPrivacyMode: Boolean = false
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

/**
 * 大模型会话生命周期四阶段（100% 还原真实流式数据流向）
 */
enum class SessionFlowPhase {
    /** 阶段 1：请求发射期（0.0s ~ 0.4s），宿主发出 Prompt，天蓝粒子顺流经中枢飞向模型 */
    DISPATCHING,

    /** 阶段 2：思考与首字等待期（0.4s ~ 1.5s），宿主发流完毕、静默等待，管线就绪，模型端思考 */
    THINKING,

    /** 阶段 3：流式响应回传期（1.5s ~ 结束），模型持续吐字，极光绿 Token 光斑反向回传宿主 */
    STREAMING_BACK,

    /** 阶段 4：生成完毕交付留存期（留存 1.5s），回答完毕，已交付，光缆平滑淡出退出 */
    COMPLETED
}

/**
 * 右侧活跃模型会话微卡状态
 */
data class ActiveSessionNodeState(
    val sessionId: String,
    val sourceHost: HostType,
    val isOfficial: Boolean,
    val accountEmailOrProvider: String,
    val quotaBadgeText: String, // 如 "92% 配额" 或 "BYOK"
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
        isStreaming -> SessionFlowPhase.STREAMING_BACK
        else -> SessionFlowPhase.THINKING
    }
)

/**
 * 右侧目标节点卡片状态（按 账号 + 模型 聚合）
 * 同一个账号和模型只展示一张卡片，无论并发多少个会话
 */
data class TargetAccountModelNodeState(
    val key: String,
    val accountEmailOrProvider: String,
    val modelName: String,
    val inferenceTier: String,
    val isOfficial: Boolean,
    val quotaBadgeText: String,
    val activeSessionCount: Int,
    val isStreaming: Boolean,
    val isCompleted: Boolean,
    val elapsedSeconds: Float,
    val tokenCount: Long? = null,
    val exitAlpha: Float = 1.0f,
    val sessionIds: List<String> = emptyList(),
    val phase: SessionFlowPhase = if (isCompleted) SessionFlowPhase.COMPLETED else SessionFlowPhase.STREAMING_BACK
)

/**
 * 将活跃会话列表按 (账号, 模型) 聚合为目标卡片列表
 */
fun List<ActiveSessionNodeState>.aggregateByAccountAndModel(): List<TargetAccountModelNodeState> {
    if (isEmpty()) return emptyList()
    val groups = LinkedHashMap<String, MutableList<ActiveSessionNodeState>>()
    for (session in this) {
        val key = "${session.accountEmailOrProvider}@@${session.modelName}"
        groups.getOrPut(key) { mutableListOf() }.add(session)
    }
    return groups.map { (key, sessionList) ->
        val first = sessionList.first()
        val isAnyStreaming = sessionList.any { it.isStreaming }
        val isAllCompleted = sessionList.all { it.isCompleted }
        val maxElapsed = sessionList.maxOfOrNull { it.elapsedSeconds } ?: first.elapsedSeconds
        val totalTokens = sessionList.mapNotNull { it.tokenCount }.takeIf { it.isNotEmpty() }?.sum()
        val maxAlpha = sessionList.maxOfOrNull { it.exitAlpha } ?: 1.0f

        val dominantPhase = when {
            sessionList.any { it.phase == SessionFlowPhase.STREAMING_BACK } -> SessionFlowPhase.STREAMING_BACK
            sessionList.any { it.phase == SessionFlowPhase.THINKING } -> SessionFlowPhase.THINKING
            sessionList.any { it.phase == SessionFlowPhase.DISPATCHING } -> SessionFlowPhase.DISPATCHING
            else -> SessionFlowPhase.COMPLETED
        }

        TargetAccountModelNodeState(
            key = key,
            accountEmailOrProvider = first.accountEmailOrProvider,
            modelName = first.modelName,
            inferenceTier = first.inferenceTier,
            isOfficial = first.isOfficial,
            quotaBadgeText = first.quotaBadgeText,
            activeSessionCount = sessionList.size,
            isStreaming = isAnyStreaming,
            isCompleted = !isAnyStreaming && isAllCompleted,
            elapsedSeconds = maxElapsed,
            tokenCount = totalTokens,
            exitAlpha = maxAlpha,
            sessionIds = sessionList.map { it.sessionId },
            phase = dominantPhase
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
    val sourceHost: HostType,
    val strategy: String,
    val accountOrProvider: String,
    val modelName: String,
    val inferenceTier: String,
    val statusCode: Int,
    val firstTokenMs: Long? = null,
    val durationMs: Long = 0L,
    val isOfficial: Boolean = true,
    val isPending: Boolean = false
)
