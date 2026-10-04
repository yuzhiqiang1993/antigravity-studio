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
 * 维系活跃模型会话的生命周期（0~4 个动态展开与平滑退场），
 * 并提供拟真演练模式（Demo Simulator）。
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

    private val _isDemoMode = MutableStateFlow(false)
    override val isDemoMode: StateFlow<Boolean> = _isDemoMode.asStateFlow()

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

    private var demoJob: Job? = null

    init {
        // 1. 监听真实日志变化，更新 traceLogs
        scope.launch {
            activityRepository.liveLogs.collect { logs ->
                if (!_isDemoMode.value) {
                    val privacy = activityRepository.isPrivacyMode.value
                    val traces = logs.take(50).map { log ->
                        logToTraceItem(log, privacy)
                    }
                    _traceLogs.value = traces
                    updateRealActiveSessions(logs, privacy)
                }
            }
        }

        // 2. 监听脱敏模式变化（无论是真实会话还是演练模式，均即时重算所有活跃会话与决策日志）
        scope.launch {
            activityRepository.isPrivacyMode.collect { privacy ->
                if (!_isDemoMode.value) {
                    val logs = activityRepository.liveLogs.value
                    _traceLogs.value = logs.take(50).map { logToTraceItem(it, privacy) }
                } else {
                    _traceLogs.update { list ->
                        list.map { item ->
                            val raw = traceRawAccounts[item.id] ?: item.accountOrProvider
                            val masked = if (privacy && (item.isOfficial || raw.contains("@"))) maskEmail(raw) else raw
                            item.copy(accountOrProvider = masked)
                        }
                    }
                }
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
                if (!_isDemoMode.value && _activeSessions.value.any { it.isStreaming }) {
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
        _isDemoMode,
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
        val demo = args[5] as Boolean
        @Suppress("UNCHECKED_CAST")
        val streamingMap = args[6] as Map<HostType, Boolean>
        @Suppress("UNCHECKED_CAST")
        val deliveredMap = args[7] as Map<HostType, Boolean>
        @Suppress("UNCHECKED_CAST")
        val proxyActiveMap = args[8] as Map<HostType, Boolean>
        val appConfig = args[9] as? AppConfig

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
            ),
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
            )
        )

        // 核心设计原则：只有开启了代理的宿主才展示；未开启代理绝不走中枢，不可在拓扑中展示。
        // 但如果有宿主正在通过中枢进行活跃会话通信或刚完成交付，说明其当前必然经过了中枢，必须在左侧展示！
        val activeHostsInSessions = sessions.map { it.sourceHost }.toSet()
        val hosts = if (demo) {
            allCandidateHosts
        } else {
            allCandidateHosts.filter { candidate ->
                proxyActiveMap[candidate.hostType] == true ||
                        activeHostsInSessions.contains(candidate.hostType) ||
                        streamingMap[candidate.hostType] == true ||
                        deliveredMap[candidate.hostType] == true
            }
        }

        RouteTopologyState(
            hosts = hosts,
            gatewayPort = if (port > 0) port else 8045,
            isGatewayRunning = isRunning,
            totalRequestsToday = if (demo && metrics.totalRequests == 0) 1104L else metrics.totalRequests.toLong(),
            avgLatencyText = if (demo && metrics.totalRequests == 0) "142 ms" else metrics.avgLatencyText,
            activeChannelsCount = sessions.count { it.isStreaming },
            routingStrategyName = if (demo) "智能接力" else strategyName,
            activeSessions = sessions,
            isDemoModeActive = demo,
            isPrivacyMode = privacy
        )
    }.stateIn(
        scope,
        SharingStarted.Eagerly,
        RouteTopologyState(hosts = emptyList())
    )

    /**
     * 切换拟真演练模式
     */
    override fun setDemoMode(enabled: Boolean) {
        if (_isDemoMode.value == enabled) return
        _isDemoMode.value = enabled
        if (enabled) {
            startDemoSimulation()
        } else {
            demoJob?.cancel()
            demoJob = null
            _activeSessions.value = emptyList()
            hostStreamingMap.value = emptyMap()
            hostDeliveredMap.value = emptyMap()
            // 恢复真实数据
            val logs = activityRepository.liveLogs.value
            val privacy = activityRepository.isPrivacyMode.value
            _traceLogs.value = logs.take(50).map { logToTraceItem(it, privacy) }
            updateRealActiveSessions(logs, privacy)
        }
    }

    private fun startDemoSimulation() {
        demoJob?.cancel()
        demoJob = scope.launch {
            val scenarios = listOf(
                DemoScenario(
                    host = HostType.IDE,
                    isOfficial = true,
                    accountOrProvider = "demo044@lab.test",
                    quotaText = "94% 配额",
                    model = "Gemini 3.8 Flash (High)",
                    tier = "High 推理",
                    durationMs = 2800L,
                    tokens = 842L
                ),
                DemoScenario(
                    host = HostType.EXTENSION,
                    isOfficial = false,
                    accountOrProvider = "magpie 供应商",
                    quotaText = "BYOK",
                    model = "GPT-6.1 Sol",
                    tier = "",
                    durationMs = 3600L,
                    tokens = 1120L
                ),
                DemoScenario(
                    host = HostType.APP,
                    isOfficial = true,
                    accountOrProvider = "workspace-ai@google.com",
                    quotaText = "88% 配额",
                    model = "Gemini 2.5 Pro (Medium)",
                    tier = "Medium 推理",
                    durationMs = 3200L,
                    tokens = 690L
                ),
                DemoScenario(
                    host = HostType.CLI,
                    isOfficial = false,
                    accountOrProvider = "magpie 供应商",
                    quotaText = "BYOK",
                    model = "Grok 4.7",
                    tier = "",
                    durationMs = 4200L,
                    tokens = 1450L
                )
            )

            var scenarioIndex = 0

            // 初始时先注入 1 个，随后依次流动
            while (isActive) {
                val current = scenarios[scenarioIndex % scenarios.size]
                scenarioIndex++

                val sessionId = "demo-${System.currentTimeMillis()}"

                val privacy = activityRepository.isPrivacyMode.value
                sessionRawAccounts[sessionId] = current.accountOrProvider
                val displayAccount = if (privacy && (current.isOfficial || current.accountOrProvider.contains("@"))) maskEmail(current.accountOrProvider) else current.accountOrProvider

                // 1. 发起会话（阶段 1：DISPATCHING 请求发射期，前 400ms）
                val newSession = ActiveSessionNodeState(
                    sessionId = sessionId,
                    sourceHost = current.host,
                    isOfficial = current.isOfficial,
                    accountEmailOrProvider = displayAccount,
                    quotaBadgeText = current.quotaText,
                    modelName = current.model,
                    inferenceTier = current.tier,
                    isStreaming = true,
                    isCompleted = false,
                    elapsedSeconds = 0.1f,
                    tokenCount = null,
                    exitAlpha = 1.0f,
                    startedAtMs = System.currentTimeMillis(),
                    completedAtMs = null,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING
                )

                // FIFO 保证最多 4 个
                val existing = _activeSessions.value.filter { it.exitAlpha > 0.05f }
                val updated = (existing + newSession).takeLast(4)
                _activeSessions.value = updated

                // 更新宿主状态为发流中
                hostStreamingMap.value = hostStreamingMap.value + (current.host to true)
                hostDeliveredMap.value = hostDeliveredMap.value + (current.host to false)

                // 启动单会话生命周期
                launch {
                    simulateSessionLifecycle(sessionId, current)
                }

                delay(3200L) // 间隔 3.2 秒触发下一条场景
            }
        }
    }

    private suspend fun simulateSessionLifecycle(
        sessionId: String,
        scenario: DemoScenario
    ) {
        // 阶段 1：请求发射期（持续 500ms，天蓝单次脉冲从宿主飞向模型）
        delay(500L)

        // 阶段 2：模型思考与首字等待期（持续 1400ms，宿主静默等待，模型端闪烁呼吸）
        _activeSessions.update { list ->
            list.map { s ->
                if (s.sessionId == sessionId) {
                    s.copy(
                        phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING,
                        elapsedSeconds = 0.8f
                    )
                } else s
            }
        }
        // 宿主发流状态关闭，进入静默等待
        hostStreamingMap.update { it + (scenario.host to false) }
        delay(1400L)

        // 阶段 3：流式回传期（核心主阶段，极光绿粒子由模型源源不断飞回宿主）
        val streamingDurationMs = (scenario.durationMs - 1900L).coerceAtLeast(1000L)
        val stepDelayMs = 250L
        val totalSteps = (streamingDurationMs / stepDelayMs).toInt().coerceAtLeast(1)

        for (i in 1..totalSteps) {
            delay(stepDelayMs)
            _activeSessions.update { list ->
                list.map { s ->
                    if (s.sessionId == sessionId) {
                        s.copy(
                            phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK,
                            elapsedSeconds = 1.9f + (i * stepDelayMs / 1000f),
                            tokenCount = (scenario.tokens * i / totalSteps)
                        )
                    } else s
                }
            }
        }

        // 阶段 4：回答完毕与交付留存
        _activeSessions.update { list ->
            list.map { s ->
                if (s.sessionId == sessionId) {
                    s.copy(
                        isStreaming = false,
                        isCompleted = true,
                        phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED,
                        elapsedSeconds = scenario.durationMs / 1000f,
                        tokenCount = scenario.tokens
                    )
                } else s
            }
        }

        // 宿主标记为交付成功
        hostStreamingMap.update { it + (scenario.host to false) }
        hostDeliveredMap.update { it + (scenario.host to true) }

        // 追加一条决策日志
        val privacy = activityRepository.isPrivacyMode.value
        traceRawAccounts[sessionId] = scenario.accountOrProvider
        val displayAccount = if (privacy && (scenario.isOfficial || scenario.accountOrProvider.contains("@"))) maskEmail(scenario.accountOrProvider) else scenario.accountOrProvider

        val traceItem = DecisionTraceItem(
            id = sessionId,
            timestamp = System.currentTimeMillis(),
            sourceHost = scenario.host,
            strategy = "智能接力调度",
            accountOrProvider = displayAccount,
            modelName = scenario.model,
            inferenceTier = scenario.tier,
            statusCode = 200,
            firstTokenMs = 1400L,
            durationMs = scenario.durationMs,
            isOfficial = scenario.isOfficial,
            isPending = false
        )
        _traceLogs.update { (listOf(traceItem) + it).take(50) }

        // 交付后停留 2.5 秒供观察
        delay(2500L)

        // 平滑淡出（exitAlpha 1.0f -> 0.0f）
        val fadeSteps = 5
        for (f in 1..fadeSteps) {
            delay(50L)
            _activeSessions.update { list ->
                list.map { s ->
                    if (s.sessionId == sessionId) {
                        s.copy(exitAlpha = 1.0f - (f.toFloat() / fadeSteps))
                    } else s
                }
            }
        }

        // 移除卡片
        _activeSessions.update { list -> list.filterNot { it.sessionId == sessionId } }
        sessionRawAccounts.remove(sessionId)
        hostDeliveredMap.update { it + (scenario.host to false) }
    }

    private val realSessionJobs = mutableMapOf<String, Job>()

    private fun updateRealActiveSessions(logs: List<ActivityLog>, isPrivacy: Boolean) {
        val now = System.currentTimeMillis()
        val latestLogMap = logs.distinctBy { it.id }.associateBy { it.id }
        val currentList = _activeSessions.value.toMutableList()

        // 1. 处理已经在列表中的会话状态流转
        for (i in currentList.indices) {
            val session = currentList[i]
            val log = latestLogMap[session.sessionId]

            if (session.isStreaming && log != null && !log.isPending) {
                // 请求刚完成：进入交付完成态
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
            }
        }

        // 2. 检查是否有新增的 Pending 日志需要入池（最多保留 4 个并发会话）
        val pendingLogs = logs.filter { it.isPending }.distinctBy { it.id }.take(4)
        for (log in pendingLogs) {
            if (currentList.none { it.sessionId == log.id }) {
                val host = parseHostType(log.clientSource)
                val isOfficial = log.isOfficialPassthrough || log.providerName.isNullOrBlank()
                val rawAccount = if (isOfficial) (log.routedAccountEmail ?: "google-account") else (log.providerName ?: "BYOK")
                sessionRawAccounts[log.id] = rawAccount
                val displayAccount = if (isPrivacy && (isOfficial || rawAccount.contains("@"))) maskEmail(rawAccount) else rawAccount
                val modelName = resolveLogModelDisplayName(log)
                val inferenceTier = resolveLogInferenceTier(log)

                val newSession = ActiveSessionNodeState(
                    sessionId = log.id,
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
                    startedAtMs = if (log.timestamp > 0) log.timestamp else now,
                    completedAtMs = null,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING
                )
                // 保证最多 4 个
                if (currentList.size >= 4) {
                    currentList.removeAt(0)
                }
                currentList.add(newSession)
            }
        }

        // 3. 兜底保护：若刚刚完成了极快请求（小于 1.5 秒内发生且从未进过 pending），也允许其显化反向回传
        if (currentList.size < 4) {
            val recentlyCompletedLogs = logs.filter { !it.isPending && (now - it.timestamp) < 1500L }
                .distinctBy { it.id }
                .take(4 - currentList.size)
            for (log in recentlyCompletedLogs) {
                if (currentList.none { it.sessionId == log.id }) {
                    val host = parseHostType(log.clientSource)
                    val isOfficial = log.isOfficialPassthrough || log.providerName.isNullOrBlank()
                    val rawAccount = if (isOfficial) (log.routedAccountEmail ?: "google-account") else (log.providerName ?: "BYOK")
                    sessionRawAccounts[log.id] = rawAccount
                    val displayAccount = if (isPrivacy && (isOfficial || rawAccount.contains("@"))) maskEmail(rawAccount) else rawAccount
                    val modelName = resolveLogModelDisplayName(log)
                    val inferenceTier = resolveLogInferenceTier(log)

                    val completedSession = ActiveSessionNodeState(
                        sessionId = log.id,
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
                        startedAtMs = log.timestamp,
                        completedAtMs = now
                    )
                    currentList.add(completedSession)
                    hostDeliveredMap.update { it + (host to true) }
                    scheduleSessionRetirement(log.id, host)
                }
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
            // 反向回传阶段保留 2400ms，保证绿色响应脉冲完整飞回宿主
            delay(2400L)
            // 平滑淡出 300ms (5 步)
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
        demoJob?.cancel()
        realSessionJobs.values.forEach { it.cancel() }
        realSessionJobs.clear()
        coordinatorJob.cancel()
    }

    private data class DemoScenario(
        val host: HostType,
        val isOfficial: Boolean,
        val accountOrProvider: String,
        val quotaText: String,
        val model: String,
        val tier: String,
        val durationMs: Long,
        val tokens: Long
    )
}
