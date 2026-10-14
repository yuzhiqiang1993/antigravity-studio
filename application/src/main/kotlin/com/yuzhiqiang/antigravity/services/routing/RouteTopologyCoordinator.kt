package com.yuzhiqiang.antigravity.services.routing

import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.contracts.app.host.HostObservationService
import com.yuzhiqiang.antigravity.contracts.app.host.HostService
import com.yuzhiqiang.antigravity.contracts.app.routing.RouteTopologyService
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.routing.*
import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import com.yuzhiqiang.antigravity.i18n.currentStrings
import kotlinx.coroutines.*

import kotlinx.coroutines.flow.*
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlin.time.Duration.Companion.milliseconds

/**
 * 路由拓扑与活跃请求链路协调器。
 *
 * 跟踪实时请求生命周期，动态聚合宿主环境（IDE/CLI/APP）、代理路由决策链、
 * 账号调度命中轨迹与退场淡出动效，对外暴露高内聚的拓扑状态流。
 *
 * 架构规范：
 * - 宿主状态统一订阅自 [HostObservationService]，彻底斩断 UI 层反向倒灌状态。
 * - 内部状态受 [stateMutex] 保护，避免高频网络请求流导致并发竞态。
 * - 支持外部注入 [externalScope] 并建立层次化 [SupervisorJob]，保证退场协程优雅可控。
 *
 * @param activityRepository 请求活动日志仓储
 * @param hostService 宿主服务
 * @param configRepository 全局配置仓储
 * @param quotaService 配额服务
 * @param hostObservationService 宿主观测服务（单向真理源）
 * @param externalScope 外部协程作用域（可选）
 */
class RouteTopologyCoordinator(
    private val activityRepository: ActivityRepository,
    private val hostService: HostService,
    private val configRepository: ConfigRepository? = null,
    private val quotaService: com.yuzhiqiang.antigravity.contracts.app.account.QuotaService? = null,
    private val hostObservationService: HostObservationService? = null,
    private val parentSessionQuery: com.yuzhiqiang.antigravity.contracts.port.ParentSessionQuery? = null,
    private val sampleIntervalMs: Long = 0L,
    private val sharingStarted: SharingStarted = SharingStarted.Eagerly,
    externalScope: CoroutineScope? = null
) : RouteTopologyService {
    /** 退场淡出步数（每步间隔 RETIREMENT_STEP_DELAY_MS，总时长 = 步数 × 间隔） */
    private companion object {
        const val RETIREMENT_STEPS = 5
        const val RETIREMENT_STEP_DELAY_MS = 60L
    }
    private val coordinatorJob = SupervisorJob(externalScope?.coroutineContext?.job)
    private val scope = CoroutineScope((externalScope?.coroutineContext ?: Dispatchers.Default) + coordinatorJob)
    private val stateMutex = Mutex()
    private val requests = linkedMapOf<String, ActiveSessionNodeState>()
    private val retirementJobs = mutableMapOf<String, Job>()
    private val handledCompletedLogIds = linkedSetOf<String>()
    private val _activeSessions = MutableStateFlow<List<ActiveSessionNodeState>>(emptyList())
    override val activeSessions = _activeSessions.asStateFlow()
    private val hostProxyActiveMap = MutableStateFlow<Map<HostType, Boolean>>(emptyMap())
    internal var refreshCount: Long = 0L
        private set

    private val activeAttributions = combine(
        activityRepository.requestLogs,
        activityRepository.isPrivacyMode
    ) { logs, privacy ->
        logs.asSequence()
            .filter { it.isPending && it.isTopologyGenerationRequest() }
            .distinctBy { it.id }
            .sortedByDescending { it.timestamp }
            .map { log -> formatAttribution(log, privacy) }
            .toList()
    }.stateIn(scope, sharingStarted, emptyList())

    override fun updateHostProxyActiveStates(activeStates: Map<HostType, Boolean>) {
        hostProxyActiveMap.value = activeStates
    }

    init {
        scope.launch {
            val combinedFlow = combine(
                activityRepository.liveLogs,
                activityRepository.requestLogs,
                activityRepository.executionStates,
                activityRepository.isPrivacyMode
            ) { _, _, _, _ -> Unit }

            if (sampleIntervalMs > 0L) {
                combinedFlow.conflate().collect {
                    refresh()
                    delay(sampleIntervalMs.milliseconds)
                }
            } else {
                combinedFlow.collect { refresh() }
            }
        }
        // 按需条件秒表：仅当存在活跃或退场会话时每 120ms 推进一次 elapsedSeconds 秒表，完全空闲时协程挂起零轮询
        scope.launch {
            _activeSessions
                .map { it.isNotEmpty() }
                .distinctUntilChanged()
                .collectLatest { hasSessions ->
                    if (hasSessions) {
                        while (currentCoroutineContext().isActive) {
                            delay(120L)
                            refresh()
                        }
                    }
                }
        }
        quotaService?.let { qs -> scope.launch { qs.quotaSnapshots.collect { refresh() } } }
        hostObservationService?.let { obs ->
            scope.launch {
                combine(
                    obs.ideStatus,
                    obs.appStatus,
                    obs.cliStatus,
                    obs.extensionStatus
                ) { ide, app, cli, ext ->
                    mapOf(
                        HostType.IDE to ide.isProxyActive,
                        HostType.APP to app.isProxyActive,
                        HostType.CLI to cli.isProxyActive,
                        HostType.EXTENSION to ext.isProxyActive
                    )
                }.collect { activeMap ->
                    hostProxyActiveMap.value = activeMap
                }
            }
        }
    }

    override val topologyState: StateFlow<RouteTopologyState> = combine(
        hostService.isProxyRunning, hostService.actualProxyPort, activityRepository.proxySummaryMetrics,
        activityRepository.isPrivacyMode, _activeSessions, hostProxyActiveMap,
        configRepository?.configState ?: MutableStateFlow(AppConfig()),
        activityRepository.liveLogs, activeAttributions
    ) { args: Array<Any?> ->
        val isRunning = args[0] as Boolean
        val port = args[1] as Int
        val metrics = args[2] as ProxySummaryMetrics
        val privacy = args[3] as Boolean
        @Suppress("UNCHECKED_CAST") val sessions = args[4] as List<ActiveSessionNodeState>
        @Suppress("UNCHECKED_CAST") val proxyActiveMap = args[5] as Map<HostType, Boolean>
        val relayConfig = (args[6] as AppConfig).accountPoolRelayConfig
        @Suppress("UNCHECKED_CAST") val liveLogs = args[7] as List<ActivityLog>
        @Suppress("UNCHECKED_CAST") val currentAttributions = args[8] as List<RouteAttributionSummary>
        val strategyName = if (!relayConfig.enabled) "DISABLED" else relayConfig.strategy.name

        val hostPhases = sessions.filter { it.sourceHost != null }.groupBy { it.sourceHost }
            .mapValues { (_, values) -> values.map { it.phase }.dominantFlowPhase() }
        val hosts = createDefaultHostNodes().filter {
            proxyActiveMap[it.hostType] == true || hostPhases.containsKey(it.hostType)
        }.map { host ->
            val phase = hostPhases[host.hostType]
            host.copy(portOrEndpoint = when (host.hostType) {
                HostType.CLI -> "UDS Socket"
                else -> currentStrings().topologyPortLabel(if (port > 0) port else 8045)
            }, phase = phase, isStreaming = phase == SessionFlowPhase.STREAMING_BACK,
                isDelivered = phase == SessionFlowPhase.COMPLETED)

        }.sortedBy { it.hostType.displayOrder }
        val relevantLogs = liveLogs.filter { it.isTopologyGenerationRequest() }.ifEmpty { liveLogs }
        val recentAttributions = relevantLogs.take(5).map { formatAttribution(it, privacy) }
        val latestAttribution = currentAttributions.firstOrNull() ?: recentAttributions.firstOrNull()

        RouteTopologyState(hosts = hosts, gatewayPort = if (port > 0) port else 8045,
            isGatewayRunning = isRunning, totalRequestsToday = metrics.totalRequests.toLong(),
            avgLatencyText = metrics.avgLatencyText, activeChannelsCount = sessions.count { it.isStreaming },
            routingStrategyName = strategyName, activeSessions = sessions, isPrivacyMode = privacy,
            latestAttribution = latestAttribution, recentAttributions = recentAttributions,
            activeAttributions = currentAttributions)
    }.stateIn(scope, sharingStarted, RouteTopologyState(hosts = emptyList()))

    private suspend fun refresh() = stateMutex.withLock {
        refreshCount++
        val now = System.currentTimeMillis()
        val privacy = activityRepository.isPrivacyMode.value
        // 展示缓冲只生成决策流水，网络生命周期只消费共享请求快照。
        // 但 Hold 中仍为 WORKING 的会话不应被移除，保持与账号卡片活跃态同步。
        val heldSessionIds = activityRepository.executionStates.value.values
            .filter { it.status == SessionTurnStatus.WORKING && !it.sessionId.isNullOrBlank() }
            .mapNotNull { it.sessionId }
            .toSet()
        val excludedIds = activityRepository.requestLogs.value
            .filterNot { it.isTopologyGenerationRequest() }
            .filter { log -> val sid = log.sessionId?.trim()?.takeIf { it.isNotEmpty() } ?: log.id; sid !in heldSessionIds }
            .map { it.id }
        for (id in excludedIds) {
            requests.remove(id)
            retirementJobs.remove(id)?.cancel()
        }
        val logs = activityRepository.requestLogs.value
            .distinctBy { it.id }
            .filter { log ->
                log.isTopologyGenerationRequest() ||
                    (log.sessionId?.trim()?.takeIf { it.isNotEmpty() } ?: log.id) in heldSessionIds
            }
        val currentIds = logs.map { it.id }.toSet()
        for (log in logs) {
            val previous = requests[log.id]
            if (previous == null && (log.id in handledCompletedLogIds ||
                    (!log.isPending && now - log.timestamp !in 0L..1500L))) continue
            val node = logToSession(log, privacy, now, previous)
            requests[log.id] = node
            if (!log.isPending && log.id !in handledCompletedLogIds) {
                handledCompletedLogIds.add(log.id)
                scheduleRequestRetirement(log.id)
            } else if (log.isPending) {
                handledCompletedLogIds.remove(log.id)
                retirementJobs.remove(log.id)?.cancel()
            }
        }
        // 快照缺席只能表达未知，不能虚构失败、成功或回传。
        for ((id, previous) in requests.toMap()) {
            if (id in currentIds || !previous.isStreaming) continue
            val pending = activityRepository.executionStates.value[id]?.requestPending == true
            requests[id] = previous.copy(phase = SessionFlowPhase.UNKNOWN, isStreaming = pending,
                isCompleted = false, elapsedSeconds = ((now - previous.startedAtMs) / 1000f).coerceAtLeast(0f))
            if (!pending && id !in handledCompletedLogIds) {
                handledCompletedLogIds.add(id)
                scheduleRequestRetirement(id)
            }
        }

        // 孤儿会话安全回收：若节点既无 pending 网络请求也无 active executionState，限期安全移出
        for ((id, node) in requests.toMap()) {
            val isPendingNetwork = node.isStreaming ||
                (id in currentIds && logs.any { it.id == id && it.isPending }) ||
                (activityRepository.executionStates.value[id]?.requestPending == true)
            val isWorkingExecution = (node.sessionId in heldSessionIds) ||
                activityRepository.executionStates.value.values.any {
                    it.status == SessionTurnStatus.WORKING &&
                        !it.sessionId.isNullOrBlank() && it.sessionId == node.sessionId
                } ||
                (activityRepository.executionStates.value[id]?.status == SessionTurnStatus.WORKING)

            if (!isPendingNetwork && !isWorkingExecution) {
                val job = retirementJobs[id]
                val completedAt = node.completedAtMs ?: node.startedAtMs
                if (job == null || !job.isActive) {
                    if (now - completedAt > 1500L) {
                        requests.remove(id)
                        retirementJobs.remove(id)
                    } else if (id !in handledCompletedLogIds || job == null) {
                        handledCompletedLogIds.add(id)
                        scheduleRequestRetirement(id)
                    }
                } else if (now - completedAt > 3000L) {
                    requests.remove(id)
                    retirementJobs.remove(id)?.cancel()
                }
            }
        }

        // 保留当前快照与退场请求的去重身份，旧终态不因时钟或配额刷新重新出现。
        handledCompletedLogIds.retainAll(currentIds + requests.keys)
        publishSessions()
    }

    private fun ActivityLog.flowPhase(): SessionFlowPhase {
        val delivered = firstTokenMs != null || firstTextMs != null ||
            requestPhase == ActivityRequestPhase.RECEIVING_RESPONSE || requestPhase == ActivityRequestPhase.TOOL_DELIVERED
        val failed = !errorMessage.isNullOrBlank() || !errorSource.isNullOrBlank()
        if (isPending) return when {
            delivered -> SessionFlowPhase.STREAMING_BACK
            requestPhase in setOf(ActivityRequestPhase.WAITING_UPSTREAM, ActivityRequestPhase.WAITING_MODEL,
                ActivityRequestPhase.PREPARING_TOOL, ActivityRequestPhase.RETRYING) -> SessionFlowPhase.THINKING
            else -> SessionFlowPhase.DISPATCHING
        }
        return when {
            delivered && (statusCode !in 200..299 || failed) -> SessionFlowPhase.INTERRUPTED
            statusCode == 499 -> SessionFlowPhase.CANCELLED
            statusCode >= 400 || failed -> SessionFlowPhase.FAILED
            statusCode !in 200..299 -> SessionFlowPhase.UNKNOWN
            delivered -> SessionFlowPhase.COMPLETED
            else -> SessionFlowPhase.FINISHED
        }
    }

    private fun logToSession(log: ActivityLog, privacy: Boolean, now: Long, previous: ActiveSessionNodeState?): ActiveSessionNodeState {
        val official = log.isOfficialPassthrough || log.providerName.isNullOrBlank()
        val rawAccount = if (official) log.routedAccountEmail?.trim()?.takeIf { it.isNotEmpty() }
            ?: log.hostAccountEmail?.trim()?.takeIf { it.isNotEmpty() } ?: "google-account"
            else log.providerName ?: "BYOK"
        val percent = if (official) resolveFiveHourQuotaPercent(log, rawAccount) else null
        val source = log.resolvedClientSource()
        val phase = log.flowPhase()
        val started = previous?.startedAtMs ?: log.timestamp.takeIf { it > 0L } ?: now
        return ActiveSessionNodeState(sessionId = log.sessionId?.trim()?.takeIf { it.isNotEmpty() } ?: log.id,
            sourceHost = source.hostType, isOfficial = official,
            accountEmailOrProvider = if (privacy && (official || rawAccount.contains("@"))) maskEmail(rawAccount) else rawAccount,
            quotaBadgeText = if (!official) "BYOK" else if (percent != null) "5h $percent%" else "官方池",
            fiveHourQuotaPercent = percent, modelName = resolveLogModelDisplayName(log), inferenceTier = resolveLogInferenceTier(log),
            requestId = log.id, isStreaming = log.isPending, isCompleted = phase == SessionFlowPhase.COMPLETED || phase == SessionFlowPhase.FINISHED,
            elapsedSeconds = (if (log.isPending) (now - started).coerceAtLeast(0L) else log.durationMs) / 1000f,
            tokenCount = log.outputTokens, exitAlpha = previous?.exitAlpha ?: 1f, startedAtMs = started,
            completedAtMs = if (log.isPending) null else previous?.completedAtMs ?: now,
            phase = phase, clientSourceName = source.displayName,
            isSubagent = log.isSubagent || (!log.sessionId.isNullOrBlank() && parentSessionQuery?.resolveParentSessionId(log.sessionId) != null),
            isActivelyWorking = previous?.isActivelyWorking ?: false
        )
    }

    private fun formatAttribution(log: ActivityLog, privacy: Boolean): RouteAttributionSummary {
        val formatted = RouteAttributionFormatter.format(log, privacy)
        val isSub = log.isSubagent || (!log.sessionId.isNullOrBlank() && parentSessionQuery?.resolveParentSessionId(log.sessionId) != null)
        return if (isSub != formatted.isSubagent) formatted.copy(isSubagent = isSub) else formatted
    }

    private fun publishSessions() {
        // 读取 SessionActivityTracker 的 Hold 机制：工具间隙时仍保持 WORKING 的会话 ID
        val heldSessionIds = activityRepository.executionStates.value.values
            .filter { it.status == SessionTurnStatus.WORKING && !it.sessionId.isNullOrBlank() }
            .mapNotNull { it.sessionId }
            .toSet()

        val workingExecutions = activityRepository.executionStates.value.entries
            .filter { it.value.status == SessionTurnStatus.WORKING }
        val workingSessionIds = workingExecutions.mapNotNull { it.value.sessionId?.trim()?.takeIf { s -> s.isNotEmpty() } }.toSet()
        val workingRequestKeys = workingExecutions.map { it.key }.toSet()

        _activeSessions.value = requests.values.groupBy { it.sessionId }.values.flatMap { group ->
            val inFlight = group.filter { it.isStreaming }
            val visible = inFlight.ifEmpty {
                val latestStart = group.maxOf { item -> item.startedAtMs }
                listOf(group.last { it.startedAtMs == latestStart })
            }
            visible.groupBy { "${it.accountEmailOrProvider}@@${it.modelName}" }.values.map { modelGroup ->
                val phase = modelGroup.map { it.phase }.dominantFlowPhase()
                val dominant = modelGroup.filter { it.phase == phase }.maxByOrNull { it.startedAtMs } ?: modelGroup.last()
                // Hold 覆盖：工具间隙时 Hold 机制保持该会话为 WORKING，防止跑马灯闪断
                val isHeld = dominant.sessionId in heldSessionIds
                val isActivelyWorking = modelGroup.any { item ->
                    item.sessionId in workingSessionIds ||
                    item.requestId in workingRequestKeys ||
                    item.sessionId in workingRequestKeys ||
                    (item.isStreaming && workingExecutions.isEmpty() && activityRepository.executionStates.value.isEmpty())
                }
                dominant.copy(
                    isStreaming = modelGroup.any { it.isStreaming } || isHeld,
                    isCompleted = modelGroup.all { it.isCompleted } && !isHeld,
                    exitAlpha = modelGroup.maxOf { it.exitAlpha },
                    tokenCount = modelGroup.mapNotNull { it.tokenCount }.takeIf { it.isNotEmpty() }?.sum(),
                    phase = if (isHeld && phase?.isInFlight != true) SessionFlowPhase.THINKING else (phase ?: dominant.phase),
                    isActivelyWorking = isActivelyWorking
                )
            }
        }
    }

    private fun scheduleRequestRetirement(requestId: String) {
        retirementJobs[requestId]?.cancel()
        retirementJobs[requestId] = scope.launch {
            var step = 0
            while (step < RETIREMENT_STEPS) {
                delay(RETIREMENT_STEP_DELAY_MS)
                stateMutex.withLock {
                    val request = requests[requestId] ?: return@launch
                    // Hold 保护：会话仍在工具间隙 Hold 中时，跳过本轮不推进退场步数
                    val isHeld = activityRepository.executionStates.value.values
                        .any { it.status == SessionTurnStatus.WORKING && !it.sessionId.isNullOrBlank() && it.sessionId == request.sessionId }
                    if (request.isStreaming || isHeld) {
                        if (step > 0) {
                            step = 0
                            requests[requestId] = request.copy(exitAlpha = 1f)
                            publishSessions()
                        }
                        return@withLock
                    }
                    if (requestId !in handledCompletedLogIds) {
                        handledCompletedLogIds.add(requestId)
                    }
                    step++
                    requests[requestId] = request.copy(exitAlpha = 1f - step.toFloat() / RETIREMENT_STEPS)
                    if (step == RETIREMENT_STEPS) {
                        requests.remove(requestId)
                        retirementJobs.remove(requestId)
                    }
                    publishSessions()
                }
            }
        }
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
            ?: "Unknown Model"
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

    private fun maskEmail(email: String): String {
        val atIndex = email.indexOf('@')
        if (atIndex <= 1) return "***@***"
        val user = email.substring(0, atIndex)
        val domain = email.substring(atIndex)
        val maskedUser = if (user.length > 3) user.substring(0, 3) + "***" else user.first() + "***"
        return "$maskedUser$domain"
    }

    private fun resolveFiveHourQuotaPercent(log: ActivityLog, accountEmail: String): Int? {
        val snapshots = quotaService?.quotaSnapshots?.value ?: return null
        val accountId = log.routedAccountId?.trim()?.takeIf { it.isNotEmpty() }
        val snapshot = if (accountId != null) {
            snapshots[accountId] ?: snapshots.values.firstOrNull {
                it.accountId.trim().equals(accountId, ignoreCase = true)
            }
        } else {
            snapshots.values.firstOrNull { it.email.trim().equals(accountEmail, ignoreCase = true) }
        } ?: return null

        val identity = log.modelIdentity ?: return null
        val model = identity.primaryModelId?.takeIf { it.isNotBlank() }
            ?: identity.displayName?.takeIf { it.isNotBlank() } ?: return null
        val family = com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot.resolveModelFamily(model)
            ?: return null
        val quota = snapshot.fiveHourQuotasForFamily(family, model).firstOrNull {
            it.window == com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow.FIVE_HOUR &&
                (it.family.isNullOrBlank() || it.family.equals(family, ignoreCase = true)) &&
                !(family == "gemini" &&
                    ((model.contains("flash", ignoreCase = true) && it.id.contains("pro", ignoreCase = true)) ||
                        (model.contains("pro", ignoreCase = true) && it.id.contains("flash", ignoreCase = true))))
        }
        return quota?.percentage
    }

    override fun close() {
        coordinatorJob.cancel()
    }
}
