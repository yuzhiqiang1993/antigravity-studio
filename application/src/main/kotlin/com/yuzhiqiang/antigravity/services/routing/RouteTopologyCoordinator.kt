package com.yuzhiqiang.antigravity.services.routing

import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.contracts.app.host.HostService
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.routing.ActiveSessionNodeState
import com.yuzhiqiang.antigravity.domain.model.routing.DecisionTraceItem
import com.yuzhiqiang.antigravity.domain.model.routing.HostCompactNodeState
import com.yuzhiqiang.antigravity.domain.model.routing.RouteTopologyState
import com.yuzhiqiang.antigravity.contracts.app.routing.RouteTopologyService
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.ModelIdentity
import com.yuzhiqiang.antigravity.domain.model.ReasoningLevel
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import java.util.concurrent.ConcurrentHashMap
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.*

/**
 * 路由状态全景与链路协调器
 *
 * 聚合 ActivityRepository 与 HostService，
 * 维系活跃模型会话的生命周期（动态展开与即时平滑退场，无并发上限）。
 */
class RouteTopologyCoordinator(
    private val activityRepository: ActivityRepository,
    private val hostService: HostService,
    private val configRepository: ConfigRepository? = null,
    externalScope: CoroutineScope? = null
) : RouteTopologyService {
    private val coordinatorJob = SupervisorJob(externalScope?.coroutineContext?.job)
    private val scope = CoroutineScope(
        (externalScope?.coroutineContext ?: Dispatchers.Default) + coordinatorJob
    )

    // 活跃会话与决策日志的原始邮箱映射（保证脱敏开关任意切换时可无损还原与切换）
    private val sessionRawAccounts = ConcurrentHashMap<String, String>()
    private val traceRawAccounts = ConcurrentHashMap<String, String>()

    private val _activeSessions = MutableStateFlow<List<ActiveSessionNodeState>>(emptyList())
    override val activeSessions: StateFlow<List<ActiveSessionNodeState>> = _activeSessions.asStateFlow()

    private val _traceLogs = MutableStateFlow<List<DecisionTraceItem>>(emptyList())
    override val traceLogs: StateFlow<List<DecisionTraceItem>> = _traceLogs.asStateFlow()

    // 宿主流式与交付状态覆盖映射
    private val hostStreamingMap = MutableStateFlow<Map<HostType, Boolean>>(emptyMap())
    private val hostDeliveredMap = MutableStateFlow<Map<HostType, Boolean>>(emptyMap())

    // 宿主代理接入激活状态映射（未激活的宿主不经过中枢，不在左侧展示）
    private val hostProxyActiveMap = MutableStateFlow<Map<HostType, Boolean>>(emptyMap())

    override fun updateHostProxyActiveStates(activeStates: Map<HostType, Boolean>) {
        hostProxyActiveMap.value = activeStates
    }

    init {
        // 1. 监听真实日志变化，更新 traceLogs
        scope.launch {
            activityRepository.liveLogs.collect { logs ->
                val privacy = activityRepository.isPrivacyMode.value
                val traces = logs.take(50).map { log ->
                    logToTraceItem(log, privacy)
                }
                _traceLogs.value = traces
                updateRealActiveSessions(logs, privacy)
            }
        }

        // 2. 监听脱敏模式变化，即时重算所有活跃会话与决策日志
        scope.launch {
            activityRepository.isPrivacyMode.collect { privacy ->
                val logs = activityRepository.liveLogs.value
                _traceLogs.value = logs.take(50).map { logToTraceItem(it, privacy) }
                _activeSessions.update { list ->
                    list.map { s ->
                        val raw = sessionRawAccounts[s.sessionId] ?: s.accountEmailOrProvider
                        val masked = if (privacy && (s.isOfficial || raw.contains("@"))) maskEmail(raw) else raw
                        s.copy(accountEmailOrProvider = masked)
                    }
                }
            }
        }

        // 3. 高精度时钟自驱动：即使网络请求挂起未产生新日志，也自动按时间推演 发射 -> 思考 -> 回传 生命周期
        scope.launch {
            while (isActive) {
                delay(120L)
                if (_activeSessions.value.any { it.isStreaming }) {
                    val logs = activityRepository.liveLogs.value
                    val privacy = activityRepository.isPrivacyMode.value
                    updateRealActiveSessions(logs, privacy)
                }
            }
        }
    }

    /**
     * 响应式拓扑总状态流
     */
    override val topologyState: StateFlow<RouteTopologyState> = combine(
        hostService.isProxyRunning,
        hostService.actualProxyPort,
        activityRepository.proxySummaryMetrics,
        activityRepository.isPrivacyMode,
        _activeSessions,
        hostStreamingMap,
        hostDeliveredMap,
        hostProxyActiveMap,
        configRepository?.configState ?: MutableStateFlow(AppConfig())
    ) { args: Array<Any?> ->
        val isRunning = args[0] as Boolean
        val port = args[1] as Int
        val metrics = args[2] as com.yuzhiqiang.antigravity.domain.model.ProxySummaryMetrics
        val privacy = args[3] as Boolean
        @Suppress("UNCHECKED_CAST")
        val sessions = args[4] as List<ActiveSessionNodeState>
        @Suppress("UNCHECKED_CAST")
        val streamingMap = args[5] as Map<HostType, Boolean>
        @Suppress("UNCHECKED_CAST")
        val deliveredMap = args[6] as Map<HostType, Boolean>
        @Suppress("UNCHECKED_CAST")
        val proxyActiveMap = args[7] as Map<HostType, Boolean>
        val appConfig = args[8] as? AppConfig

        val relayConfig = appConfig?.accountPoolRelayConfig
        val strategyName = if (relayConfig?.enabled == false) {
            "未启用"
        } else {
            when (relayConfig?.strategy) {
                AccountPoolRelayStrategy.STICKY_SESSION -> "会话隔离"
                AccountPoolRelayStrategy.ROUND_ROBIN -> "负载均衡"
                else -> "智能接力"
            }
        }

        // 提取各宿主主导的会话阶段
        val hostPhases = sessions.associate { it.sourceHost to it.phase }

        val allCandidateHosts = listOf(
            HostCompactNodeState(
                hostType = HostType.APP,
                title = "Antigravity 2.0",
                portOrEndpoint = "端口: ${if (port > 0) port else 8080}",
                isProxyActive = true,
                isStreaming = hostPhases[HostType.APP] == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING ||
                        hostPhases[HostType.APP] == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK ||
                        streamingMap[HostType.APP] == true,
                isDelivered = deliveredMap[HostType.APP] ?: false,
                latencyMs = 90L,
                phase = hostPhases[HostType.APP]
            ),
            HostCompactNodeState(
                hostType = HostType.EXTENSION,
                title = "VS Code 插件",
                portOrEndpoint = "端口: ${if (port > 0) port else 3000}",
                isProxyActive = true,
                isStreaming = hostPhases[HostType.EXTENSION] == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING ||
                        hostPhases[HostType.EXTENSION] == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK ||
                        streamingMap[HostType.EXTENSION] == true,
                isDelivered = deliveredMap[HostType.EXTENSION] ?: false,
                latencyMs = 310L,
                phase = hostPhases[HostType.EXTENSION]
            ),
            HostCompactNodeState(
                hostType = HostType.CLI,
                title = "Antigravity CLI",
                portOrEndpoint = "UDS Socket",
                isProxyActive = true,
                isStreaming = hostPhases[HostType.CLI] == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING ||
                        hostPhases[HostType.CLI] == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK ||
                        streamingMap[HostType.CLI] == true,
                isDelivered = deliveredMap[HostType.CLI] ?: false,
                latencyMs = 240L,
                phase = hostPhases[HostType.CLI]
            ),
            HostCompactNodeState(
                hostType = HostType.IDE,
                title = "Antigravity IDE",
                portOrEndpoint = "端口: ${if (port > 0) port else 5173}",
                isProxyActive = true,
                isStreaming = hostPhases[HostType.IDE] == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING ||
                        hostPhases[HostType.IDE] == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK ||
                        streamingMap[HostType.IDE] == true,
                isDelivered = deliveredMap[HostType.IDE] ?: false,
                latencyMs = 120L,
                phase = hostPhases[HostType.IDE]
            )
        )

        // 核心设计原则：只有开启了代理的宿主才展示；未开启代理绝不走中枢，不可在拓扑中展示。
        // 但如果有宿主正在通过中枢进行活跃会话通信或刚完成交付，说明其当前必然经过了中枢，必须在左侧展示！
        // 展示顺序严格固定为自上而下：2.0 -> VS Code -> CLI -> IDE
        val activeHostsInSessions = sessions.map { it.sourceHost }.toSet()
        val hosts = allCandidateHosts.filter { candidate ->
            proxyActiveMap[candidate.hostType] == true ||
                    activeHostsInSessions.contains(candidate.hostType) ||
                    streamingMap[candidate.hostType] == true ||
                    deliveredMap[candidate.hostType] == true
        }.sortedBy { it.hostType.displayOrder }

        RouteTopologyState(
            hosts = hosts,
            gatewayPort = if (port > 0) port else 8045,
            isGatewayRunning = isRunning,
            totalRequestsToday = metrics.totalRequests.toLong(),
            avgLatencyText = metrics.avgLatencyText,
            activeChannelsCount = sessions.count { it.isStreaming },
            routingStrategyName = strategyName,
            activeSessions = sessions,
            isPrivacyMode = privacy
        )
    }.stateIn(
        scope,
        SharingStarted.Eagerly,
        RouteTopologyState(hosts = emptyList())
    )

    private val realSessionJobs = mutableMapOf<String, Job>()
    private val handledCompletedLogIds = java.util.Collections.synchronizedSet(LinkedHashSet<String>())

    private fun markLogCompleted(logId: String) {
        if (handledCompletedLogIds.size > 300) {
            val iterator = handledCompletedLogIds.iterator()
            repeat(100) {
                if (iterator.hasNext()) {
                    iterator.next()
                    iterator.remove()
                }
            }
        }
        handledCompletedLogIds.add(logId)
    }

    private fun ActivityLog.effectiveSessionId(): String =
        sessionId?.trim()?.takeIf { it.isNotBlank() } ?: id

    private fun ActivityLog.isAuxiliaryTask(): Boolean =
        compressionState == com.yuzhiqiang.antigravity.domain.model.ContextCompressionState.TITLE_GENERATION ||
            compressionState == com.yuzhiqiang.antigravity.domain.model.ContextCompressionState.TERMINAL_CLASSIFIER ||
            compressionState == com.yuzhiqiang.antigravity.domain.model.ContextCompressionState.WEB_SEARCH

    private fun updateRealActiveSessions(logs: List<ActivityLog>, isPrivacy: Boolean) {
        val now = System.currentTimeMillis()
        val mainLogs = logs.filterNot { it.isAuxiliaryTask() }
        val latestLogMap = mainLogs.distinctBy { it.effectiveSessionId() }.associateBy { it.effectiveSessionId() }
        val latestLogById = mainLogs.distinctBy { it.id }.associateBy { it.id }
        val currentList = _activeSessions.value.toMutableList()

        // 1. 处理已经在列表中的会话状态流转
        for (i in currentList.indices) {
            val session = currentList[i]
            val log = latestLogMap[session.sessionId] ?: latestLogById[session.sessionId]

            if (session.isStreaming && log != null && !log.isPending) {
                // 请求刚完成：进入交付完成态
                markLogCompleted(log.id)
                currentList[i] = session.copy(
                    isStreaming = false,
                    isCompleted = true,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED,
                    completedAtMs = now,
                    tokenCount = log.outputTokens ?: session.tokenCount,
                    elapsedSeconds = (log.durationMs / 1000f).coerceAtLeast(0.5f)
                )
                hostStreamingMap.update { it + (session.sourceHost to false) }
                hostDeliveredMap.update { it + (session.sourceHost to true) }

                scheduleSessionRetirement(session.sessionId, session.sourceHost)
            } else if (session.isStreaming && log != null && log.isPending) {
                // 持续处理中：根据经过时长推断阶段
                val elapsed = ((now - session.startedAtMs) / 1000f).coerceAtLeast(0.1f)
                val currentPhase = when {
                    elapsed < 0.5f -> com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING
                    (log.outputTokens == null || log.outputTokens == 0L) || elapsed < 1.8f -> com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING
                    else -> com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK
                }
                currentList[i] = session.copy(
                    phase = currentPhase,
                    elapsedSeconds = elapsed,
                    tokenCount = log.outputTokens ?: session.tokenCount
                )
            } else if (session.isStreaming && log == null) {
                // 日志已经被展示缓冲淘汰，检查是否已达到最大超时阈值（10分钟）
                val sessionElapsed = now - session.startedAtMs
                if (sessionElapsed > MAX_SESSION_TIMEOUT_MS) {
                    currentList[i] = session.copy(
                        isStreaming = false,
                        isCompleted = true,
                        phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED,
                        completedAtMs = now
                    )
                    hostStreamingMap.update { it + (session.sourceHost to false) }
                    scheduleSessionRetirement(session.sessionId, session.sourceHost)
                } else {
                    val elapsedSec = (sessionElapsed / 1000f).coerceAtLeast(0.1f)
                    val currentPhase = when {
                        elapsedSec < 0.5f -> com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING
                        elapsedSec < 1.8f -> com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING
                        else -> com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK
                    }
                    currentList[i] = session.copy(
                        phase = currentPhase,
                        elapsedSeconds = elapsedSec
                    )
                }
            }
        }

        // 2. 检查是否有新增的 Pending 日志需要入池（不做并发数量上限截断，过滤辅助任务）
        val pendingLogs = mainLogs.filter { it.isPending }.distinctBy { it.effectiveSessionId() }
        for (log in pendingLogs) {
            val sid = log.effectiveSessionId()
            val existingIndex = currentList.indexOfFirst { it.sessionId == sid }
            if (existingIndex >= 0) {
                val existing = currentList[existingIndex]
                // 仅当会话原先处于非发流态（如已完成态交付中或空闲）时，才作为新一轮发流重置 DISPATCHING
                // 若已处于正在发流状态，Step 1 已在实时推演其 phase 与 elapsedSeconds，绝不可在此处倒退重置为 DISPATCHING！
                if (!existing.isStreaming || existing.isCompleted) {
                    realSessionJobs[sid]?.cancel()
                    val host = parseHostType(log.clientSource)
                    val isOfficial = log.isOfficialPassthrough || log.providerName.isNullOrBlank()
                    val rawAccount = if (isOfficial) (log.routedAccountEmail ?: sessionRawAccounts[sid] ?: "google-account") else (log.providerName ?: sessionRawAccounts[sid] ?: "BYOK")
                    sessionRawAccounts[sid] = rawAccount
                    val displayAccount = if (isPrivacy && (isOfficial || rawAccount.contains("@"))) maskEmail(rawAccount) else rawAccount
                    val modelName = resolveLogModelDisplayName(log)
                    val inferenceTier = resolveLogInferenceTier(log)

                    currentList[existingIndex] = existing.copy(
                        sourceHost = host,
                        isOfficial = isOfficial,
                        accountEmailOrProvider = displayAccount,
                        quotaBadgeText = if (isOfficial) "官方池" else "BYOK",
                        modelName = modelName,
                        inferenceTier = inferenceTier,
                        isStreaming = true,
                        isCompleted = false,
                        phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING,
                        startedAtMs = if (log.timestamp > 0 && kotlin.math.abs(now - log.timestamp) < 30_000L) log.timestamp else now,
                        completedAtMs = null,
                        tokenCount = log.outputTokens ?: existing.tokenCount,
                        exitAlpha = 1.0f
                    )
                }
            } else {
                val host = parseHostType(log.clientSource)
                val isOfficial = log.isOfficialPassthrough || log.providerName.isNullOrBlank()
                val rawAccount = if (isOfficial) (log.routedAccountEmail ?: "google-account") else (log.providerName ?: "BYOK")
                sessionRawAccounts[sid] = rawAccount
                val displayAccount = if (isPrivacy && (isOfficial || rawAccount.contains("@"))) maskEmail(rawAccount) else rawAccount
                val modelName = resolveLogModelDisplayName(log)
                val inferenceTier = resolveLogInferenceTier(log)

                val newSession = ActiveSessionNodeState(
                    sessionId = sid,
                    sourceHost = host,
                    isOfficial = isOfficial,
                    accountEmailOrProvider = displayAccount,
                    quotaBadgeText = if (isOfficial) "官方池" else "BYOK",
                    modelName = modelName,
                    inferenceTier = inferenceTier,
                    isStreaming = true,
                    isCompleted = false,
                    elapsedSeconds = 0.1f,
                    tokenCount = log.outputTokens,
                    exitAlpha = 1.0f,
                    startedAtMs = if (log.timestamp > 0 && kotlin.math.abs(now - log.timestamp) < 30_000L) log.timestamp else now,
                    completedAtMs = null,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING
                )
                currentList.add(newSession)
            }
        }

        // 3. 兜底保护：若刚刚完成了极快请求（小于 1.5 秒内发生且从未进过 pending），也允许其显化反向回传（不做并发数量上限截断）
        val recentlyCompletedLogs = logs.filter { !it.isPending && (now - it.timestamp) < 1500L && it.id !in handledCompletedLogIds }
            .distinctBy { it.effectiveSessionId() }
        for (log in recentlyCompletedLogs) {
            markLogCompleted(log.id)
            val sid = log.effectiveSessionId()
            val existingIndex = currentList.indexOfFirst { it.sessionId == sid }
            if (existingIndex >= 0) {
                val existing = currentList[existingIndex]
                if (!existing.isStreaming) {
                    // 该会话已在完成态，原位刷新其最新完成指标并重置退休计划
                    realSessionJobs[sid]?.cancel()
                    currentList[existingIndex] = existing.copy(
                        elapsedSeconds = (log.durationMs / 1000f).coerceAtLeast(0.5f),
                        tokenCount = log.outputTokens ?: existing.tokenCount,
                        completedAtMs = now,
                        exitAlpha = 1.0f
                    )
                    scheduleSessionRetirement(sid, existing.sourceHost)
                }
            } else {
                val host = parseHostType(log.clientSource)
                val isOfficial = log.isOfficialPassthrough || log.providerName.isNullOrBlank()
                val rawAccount = if (isOfficial) (log.routedAccountEmail ?: "google-account") else (log.providerName ?: "BYOK")
                sessionRawAccounts[sid] = rawAccount
                val displayAccount = if (isPrivacy && (isOfficial || rawAccount.contains("@"))) maskEmail(rawAccount) else rawAccount
                val modelName = resolveLogModelDisplayName(log)
                val inferenceTier = resolveLogInferenceTier(log)

                val completedSession = ActiveSessionNodeState(
                    sessionId = sid,
                    sourceHost = host,
                    isOfficial = isOfficial,
                    accountEmailOrProvider = displayAccount,
                    quotaBadgeText = if (isOfficial) "官方池" else "BYOK",
                    modelName = modelName,
                    inferenceTier = inferenceTier,
                    isStreaming = false,
                    isCompleted = true,
                    elapsedSeconds = (log.durationMs / 1000f).coerceAtLeast(0.5f),
                    tokenCount = log.outputTokens,
                    exitAlpha = 1.0f,
                    startedAtMs = if (log.timestamp > 0 && kotlin.math.abs(now - log.timestamp) < 30_000L) log.timestamp else now,
                    completedAtMs = now,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED
                )
                currentList.add(completedSession)
                hostDeliveredMap.update { it + (host to true) }
                scheduleSessionRetirement(sid, host)
            }
        }

        _activeSessions.value = currentList

        // 4. 同步宿主发流标记
        val streamingHosts = currentList.filter { it.isStreaming }.map { it.sourceHost }.toSet()
        hostStreamingMap.value = HostType.entries.associateWith { streamingHosts.contains(it) }
    }

    private fun scheduleSessionRetirement(sessionId: String, host: HostType) {
        realSessionJobs[sessionId]?.cancel()
        realSessionJobs[sessionId] = scope.launch {
            // 平滑淡出 300ms (5 步) 后立即退场，不额外延时留存
            val fadeSteps = 5
            for (f in 1..fadeSteps) {
                delay(60L)
                _activeSessions.update { list ->
                    list.map { item ->
                        if (item.sessionId == sessionId) {
                            item.copy(exitAlpha = 1.0f - (f.toFloat() / fadeSteps))
                        } else item
                    }
                }
            }
            // 彻底移除该会话
            _activeSessions.update { list -> list.filterNot { it.sessionId == sessionId } }
            val remainingDeliveredForHost = _activeSessions.value.any { it.sourceHost == host && it.isCompleted }
            if (!remainingDeliveredForHost) {
                hostDeliveredMap.update { it + (host to false) }
            }
            realSessionJobs.remove(sessionId)
            sessionRawAccounts.remove(sessionId)
        }
    }

    private fun logToTraceItem(log: ActivityLog, isPrivacy: Boolean = false): DecisionTraceItem {
        val isOfficial = log.isOfficialPassthrough || log.providerName.isNullOrBlank()
        val rawAccount = if (isOfficial) (log.routedAccountEmail ?: "google-account") else (log.providerName ?: "BYOK")
        traceRawAccounts[log.id] = rawAccount
        val displayAccount = if (isPrivacy && (isOfficial || rawAccount.contains("@"))) maskEmail(rawAccount) else rawAccount
        val model = resolveLogModelDisplayName(log)
        val tier = resolveLogInferenceTier(log)

        return DecisionTraceItem(
            id = log.id,
            timestamp = log.timestamp,
            sourceHost = parseHostType(log.clientSource),
            strategy = log.routingStrategy?.name ?: "SWRR 轮询",
            accountOrProvider = displayAccount,
            modelName = model,
            inferenceTier = tier,
            statusCode = log.statusCode,
            firstTokenMs = log.firstTokenMs,
            durationMs = log.durationMs,
            isOfficial = isOfficial,
            isPending = log.isPending
        )
    }

    /**
     * 对齐日志模块（ActivityLogRow）：
     * 优先采用 modelIdentity.detailedDisplayName（已自动适配 High / Medium / X-High 等推理档位后缀），
     * 兜底采用 displayName 或 primaryModelId。
     */
    private fun resolveLogModelDisplayName(log: ActivityLog): String {
        return log.modelIdentity?.detailedDisplayName
            ?: log.modelIdentity?.displayName
            ?: log.modelIdentity?.primaryModelId
            ?: "gemini-3.8-flash"
    }

    /**
     * 与 ActivityModelIdentity 对齐的推理等级解析，
     * 绝不盲目兜底为不存在的 Fast，无档位则返回空。
     */
    private fun resolveLogInferenceTier(log: ActivityLog): String {
        val identity = log.modelIdentity ?: return ""
        val idToCheck = (identity.catalogModelId
            ?: identity.variantId
            ?: identity.requestedModelId
            ?: identity.primaryModelId.orEmpty()).lowercase()
        val level = identity.reasoningProfile?.level ?: ModelIdentity.REASONING_LEVEL_PRIORITY.firstOrNull { l ->
            val suffixStandard = "-${l.name.lowercase().replace('_', '-')}"
            val suffixAlt = "-${l.label.lowercase()}"
            idToCheck.endsWith(suffixStandard) || idToCheck.endsWith(suffixAlt)
        }
        return if (level != null && level != ReasoningLevel.OFF) {
            "${level.label} 推理"
        } else {
            ""
        }
    }

    internal fun parseHostType(clientSource: String?): HostType {
        if (clientSource == null) return HostType.IDE
        val lower = clientSource.lowercase().trim()
        return when {
            // 1. VS Code / 扩展类插件及第三方编辑器插件生态优先匹配（防止包含 ide 字样被误判为官方 IDE）
            lower.contains("vs code") ||
                    lower.contains("vscode") ||
                    lower.contains("visual studio code") ||
                    lower.contains("visual_studio_code") ||
                    lower.contains("extension") ||
                    lower.contains("cockpit") ||
                    lower.contains("plugin") ||
                    lower.contains("jetbrains") ||
                    lower.contains("intellij") ||
                    lower.contains("idea") ||
                    lower.contains("pycharm") ||
                    lower.contains("webstorm") ||
                    lower.contains("android studio") ||
                    lower.contains("zed") ||
                    lower.contains("xcode") -> HostType.EXTENSION

            // 2. CLI 终端工具
            lower.contains("cli") ||
                    lower.contains("agy") ||
                    lower.contains("terminal") -> HostType.CLI

            // 3. 独立 App 端 (Antigravity 2.0 / Hub / Desktop)
            lower.contains("app") ||
                    lower.contains("2.0") ||
                    lower.contains("hub") ||
                    lower.contains("desktop") -> HostType.APP

            // 4. 官方 IDE
            lower.contains("ide") -> HostType.IDE

            else -> HostType.IDE
        }
    }

    private fun maskEmail(email: String): String {
        val atIndex = email.indexOf('@')
        if (atIndex <= 1) return "***@***"
        val user = email.substring(0, atIndex)
        val domain = email.substring(atIndex)
        val maskedUser = if (user.length > 3) user.substring(0, 3) + "***" else user.first() + "***"
        return "$maskedUser$domain"
    }

    override fun close() {
        realSessionJobs.values.forEach { it.cancel() }
        realSessionJobs.clear()
        handledCompletedLogIds.clear()
        sessionRawAccounts.clear()
        coordinatorJob.cancel()
    }

    companion object {
        private const val MAX_SESSION_TIMEOUT_MS = 600_000L
    }
}
