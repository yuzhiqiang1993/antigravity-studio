package com.yuzhiqiang.antigravity.proxy.activity

import com.yuzhiqiang.antigravity.contracts.port.LiveActivityBuffer
import com.yuzhiqiang.antigravity.domain.model.SpeedUnmeasurableReason
import com.yuzhiqiang.antigravity.proxy.tokenizer.PerformanceTextBuffer

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity
import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState
import com.yuzhiqiang.antigravity.domain.model.calculateSpeedMetrics
import com.yuzhiqiang.antigravity.domain.service.withResponseModelId
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import java.util.UUID
import java.util.concurrent.ConcurrentHashMap

object ActivityRecorder : LiveActivityBuffer {
    @Volatile private var persistenceSink: ((ActivityLog) -> Unit)? = null
    @Volatile var parentSessionQuery: com.yuzhiqiang.antigravity.contracts.port.ParentSessionQuery =
        com.yuzhiqiang.antigravity.contracts.port.ParentSessionQuery { null }
    @Volatile var modelRegistryProvider: () -> com.yuzhiqiang.antigravity.domain.service.ModelIdentityRegistry =
        com.yuzhiqiang.antigravity.domain.service.ModelIdentityRegistry::empty

    @Volatile var sessionActivityProbe: com.yuzhiqiang.antigravity.contracts.port.SessionActivityProbe =
        com.yuzhiqiang.antigravity.contracts.port.SessionActivityProbe.NO_OP

    override fun setPersistenceSink(sink: (ActivityLog) -> Unit) {
        persistenceSink = sink
    }

    override fun clearPersistenceSink(sink: (ActivityLog) -> Unit) {
        if (persistenceSink === sink) persistenceSink = null
    }

    private fun persist(log: ActivityLog) {
        persistenceSink?.invoke(log)
    }
    const val MAX_LOGS = 50
    override val capacity: Int get() = MAX_LOGS
    private val _logs = MutableStateFlow<List<ActivityLog>>(emptyList())
    override val logs: StateFlow<List<ActivityLog>> = _logs.asStateFlow()

    // ── 在途请求解耦存储（无论是否被 50 条展示缓冲淘汰，全量保留在途记录） ──
    private val inFlightLogs = ConcurrentHashMap<String, ActivityLog>()
    private val pendingPerformanceLogs = ConcurrentHashMap<String, ActivityLog>()

    // ── 活跃服务账号追踪（per-request 级别，精确追踪请求生命周期） ──
    // logId -> (accountId?, sessionId?, parentSessionId?), 仅在请求 in-flight 期间存在条目
    private data class ActiveRequest(
        val accountId: String?,
        val sessionId: String?,
        val parentSessionId: String? = null
    )
    private val requestServingMap = ConcurrentHashMap<String, ActiveRequest>()
    private val _activeServingAccountIds = MutableStateFlow<Set<String>>(emptySet())
    /** 当前有 pending 请求正在使用额度的账号 ID 集合（请求结束自动移除） */
    override val activeServingAccountIds: StateFlow<Set<String>> = _activeServingAccountIds.asStateFlow()
    private val _activeSessionIds = MutableStateFlow<Set<String>>(emptySet())
    /** 当前有 pending 请求的会话 ID 集合（请求结束自动移除） */
    override val activeSessionIds: StateFlow<Set<String>> = _activeSessionIds.asStateFlow()

    // ── 智能体 Working 状态与会话转录监听追踪 ──
    // sessionId -> AutoCloseable (监听句柄)
    private val sessionWatchHandles = ConcurrentHashMap<String, AutoCloseable>()
    // sessionId -> accountId
    private val sessionWatchAccounts = ConcurrentHashMap<String, String>()

    // ── 账号最近活跃时间戳（持久记录账号最后一次处理请求的时间，排序稳定不回跳） ──
    private val _accountLastActiveTime = MutableStateFlow<Map<String, Long>>(emptyMap())
    /** 账号最后活跃（被请求命中）的时间戳映射 accountId -> epochMillis */
    override val accountLastActiveTime: StateFlow<Map<String, Long>> = _accountLastActiveTime.asStateFlow()

    // ── 记录当前处于活跃中的账号开始活跃的时间戳（用于活跃账号内部先来后到排序） ──
    private val accountActiveStartTime = ConcurrentHashMap<String, Long>()
    private val _activeAccountStartTimes = MutableStateFlow<Map<String, Long>>(emptyMap())
    /** 当前活跃账号进入活跃的时间戳映射 accountId -> epochMillis */
    override val activeAccountStartTimes: StateFlow<Map<String, Long>> = _activeAccountStartTimes.asStateFlow()

    // ── 会话保活缓冲（Grace Period Hysteresis，避免本地 Tool Call 间隙动画闪烁） ──
    internal var activeGracePeriodMs: Long = 3500L
    private val trackingLock = Any()
    private val accountGraceJobs = ConcurrentHashMap<String, Job>()
    private val sessionGraceJobs = ConcurrentHashMap<String, Job>()
    private val graceScope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

    private fun scheduleAccountGraceLocked(accountId: String) {
        accountGraceJobs.remove(accountId)?.cancel()
        if (activeGracePeriodMs > 0L) {
            var job: Job? = null
            job = graceScope.launch {
                delay(activeGracePeriodMs)
                synchronized(trackingLock) {
                    if (!coroutineContext.isActive) return@synchronized
                    // 严格比对持有对象，防止旧 Job 唤醒误删后发的有效 Job 或最新资历
                    if (accountGraceJobs[accountId] !== job) return@synchronized
                    if (requestServingMap.values.none { it.accountId == accountId } && !sessionWatchAccounts.containsValue(accountId)) {
                        accountGraceJobs.remove(accountId, job)
                        accountActiveStartTime.remove(accountId)
                        updateActiveTrackingLocked()
                    }
                }
            }
            accountGraceJobs[accountId] = job
        } else {
            accountActiveStartTime.remove(accountId)
        }
    }

    private fun scheduleSessionGraceLocked(sessionId: String) {
        sessionGraceJobs.remove(sessionId)?.cancel()
        if (activeGracePeriodMs > 0L) {
            var job: Job? = null
            job = graceScope.launch {
                delay(activeGracePeriodMs)
                synchronized(trackingLock) {
                    if (!coroutineContext.isActive) return@synchronized
                    // 严格比对持有对象，防止旧 Job 唤醒误删后发的有效 Job
                    if (sessionGraceJobs[sessionId] !== job) return@synchronized
                    if (requestServingMap.values.none { it.sessionId == sessionId || it.parentSessionId == sessionId } && !sessionWatchHandles.containsKey(sessionId)) {
                        sessionGraceJobs.remove(sessionId, job)
                        updateActiveTrackingLocked()
                    }
                }
            }
            sessionGraceJobs[sessionId] = job
        }
    }

    private fun onSessionTurnCompleted(sessionId: String, parentSessionId: String?, accountId: String) {
        synchronized(trackingLock) {
            sessionWatchHandles.remove(sessionId)?.close()
            sessionWatchAccounts.remove(sessionId)
            if (parentSessionId != null) {
                sessionWatchHandles.remove(parentSessionId)?.close()
                sessionWatchAccounts.remove(parentSessionId)
            }

            // 检查该账号是否还有其他在途请求或正在监听的会话
            val hasInFlight = requestServingMap.values.any { it.accountId == accountId }
            val hasOtherWatch = sessionWatchAccounts.values.any { it == accountId }
            if (!hasInFlight && !hasOtherWatch) {
                scheduleAccountGraceLocked(accountId)
            }

            // 检查会话
            val hasInFlightSession = requestServingMap.values.any { it.sessionId == sessionId }
            val hasOtherSessionWatch = sessionWatchHandles.containsKey(sessionId)
            if (!hasInFlightSession && !hasOtherSessionWatch) {
                scheduleSessionGraceLocked(sessionId)
            }
            if (parentSessionId != null) {
                val hasInFlightParent = requestServingMap.values.any {
                    it.sessionId == parentSessionId || it.parentSessionId == parentSessionId
                }
                val hasOtherParentWatch = sessionWatchHandles.containsKey(parentSessionId)
                if (!hasInFlightParent && !hasOtherParentWatch) {
                    scheduleSessionGraceLocked(parentSessionId)
                }
            }

            updateActiveTrackingLocked()
        }
    }

    private fun updateActiveTrackingLocked() {
        val inFlight = requestServingMap.values
        val currentAccountIds = inFlight.mapNotNullTo(mutableSetOf()) { it.accountId }
        currentAccountIds.addAll(accountGraceJobs.filterValues { it.isActive }.keys)
        currentAccountIds.addAll(sessionWatchAccounts.values)

        val currentSessionIds = inFlight.mapNotNullTo(mutableSetOf()) { it.sessionId }
        inFlight.mapNotNullTo(currentSessionIds) { it.parentSessionId }
        currentSessionIds.addAll(sessionGraceJobs.filterValues { it.isActive }.keys)
        currentSessionIds.addAll(sessionWatchHandles.keys)

        _activeServingAccountIds.value = currentAccountIds
        _activeSessionIds.value = currentSessionIds

        accountActiveStartTime.keys.retainAll(currentAccountIds)
        _activeAccountStartTimes.value = accountActiveStartTime.toMap()
    }

    private const val MAX_PAYLOAD_CHARS = 16_000 // 约 16KB 字符限制，历史完整数据由 Room DB 持久层保留
    private const val IGNORED_LOG_ID = "__ignored_probe__"

    private inline fun updateLogById(id: String, crossinline transform: (ActivityLog) -> ActivityLog): ActivityLog? {
        if (id == IGNORED_LOG_ID) return null
        var updatedLog: ActivityLog? = null
        _logs.update { current ->
            val index = current.indexOfFirst { it.id == id }
            if (index < 0) return@update current
            val existing = current[index]
            val updated = transform(existing)
            if (updated == existing) {
                updatedLog = existing
                return@update current
            }
            val next = ArrayList(current)
            updatedLog = updated
            next[index] = updated
            next
        }
        return updatedLog
    }


    internal fun isIgnoredProbe(method: String, path: String): Boolean {
        val trimmed = path.trim().lowercase()
        val isProbePath = trimmed == "/" || trimmed.isEmpty() || trimmed == "/health" || trimmed == "/healthz"
        return isProbePath && (method.equals("GET", ignoreCase = true) || method.equals("HEAD", ignoreCase = true))
    }

    /**
     * 请求刚到达时立即调用，生成一条处于 isPending = true 状态的日志并推送到列表头部
     */
    fun startActivity(
        method: String,
        path: String,
        modelIdentity: ActivityModelIdentity? = null,
        clientSource: String? = null,
        providerName: String?,
        isOfficialPassthrough: Boolean,
        timestamp: Long = System.currentTimeMillis(),
        sessionId: String? = null,
        hostAccountEmail: String? = null,
        routedAccountId: String? = null,
        routedAccountEmail: String? = null,
        routingStrategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy? = null,
        isRelayed: Boolean = false,
        compressionState: ContextCompressionState = ContextCompressionState.NONE,
        checkpointIndex: Int? = null,
        toolCallName: String? = null,
        requestHeaders: Map<String, String>? = null,
        requestBody: String? = null
    ): String {
        if (isIgnoredProbe(method, path)) {
            return IGNORED_LOG_ID
        }
        val id = UUID.randomUUID().toString()
        val newLog = ActivityLog(
            id = id,
            timestamp = timestamp,
            method = method,
            path = path,
            modelIdentity = modelIdentity,
            clientSource = clientSource,
            providerName = providerName,
            statusCode = 0,
            durationMs = 0L,
            isOfficialPassthrough = isOfficialPassthrough,
            isPending = true,
            sessionId = sessionId,
            hostAccountEmail = hostAccountEmail,
            routedAccountId = routedAccountId,
            routedAccountEmail = routedAccountEmail,
            routingStrategy = routingStrategy,
            isRelayed = isRelayed,
            compressionState = compressionState,
            checkpointIndex = checkpointIndex,
            toolCallName = toolCallName,
            requestHeaders = requestHeaders,
            requestBody = sanitizePayload(requestBody)
        )
        inFlightLogs[id] = newLog
        _logs.update { current ->
            val next = ArrayList<ActivityLog>(minOf(current.size + 1, MAX_LOGS))
            next.add(newLog)
            val limit = minOf(current.size, MAX_LOGS - 1)
            for (i in 0 until limit) {
                next.add(current[i])
            }
            next
        }
        val cleanAccountId = routedAccountId?.takeIf { it.isNotBlank() }
        val cleanSessionId = sessionId?.takeIf { it.isNotBlank() }
        val parentSessionId = if (cleanSessionId != null) {
            parentSessionQuery.resolveParentSessionId(cleanSessionId)
        } else null

        if (cleanAccountId != null || cleanSessionId != null || parentSessionId != null) {
            val now = if (timestamp > 0L) timestamp else System.currentTimeMillis()
            synchronized(trackingLock) {
                if (cleanAccountId != null) {
                    accountGraceJobs.remove(cleanAccountId)?.cancel()
                    accountActiveStartTime.putIfAbsent(cleanAccountId, now)
                }
                if (cleanSessionId != null) {
                    sessionGraceJobs.remove(cleanSessionId)?.cancel()
                }
                if (parentSessionId != null) {
                    sessionGraceJobs.remove(parentSessionId)?.cancel()
                }
                requestServingMap[id] = ActiveRequest(cleanAccountId, cleanSessionId, parentSessionId)
                updateActiveTrackingLocked()
            }
            if (cleanAccountId != null) {
                _accountLastActiveTime.update { it + (cleanAccountId to now) }
            }
        }
        return id
    }

    /**
     * 流式产生首字时，原位更新首字耗时
     */
    fun updateFirstToken(id: String, firstTokenMs: Long) {
        inFlightLogs.computeIfPresent(id) { _, log -> log.copy(firstTokenMs = firstTokenMs) }
        updateLogById(id) { it.copy(firstTokenMs = firstTokenMs) }
    }

    /**
     * 流式传输中途检测到工具调用时，原位更新工具名称
     */
    fun updateToolCallName(id: String, toolCallName: String) {
        inFlightLogs.computeIfPresent(id) { _, current ->
            if (current.toolCallName == null) current.copy(toolCallName = toolCallName) else current
        }
        updateLogById(id) { current ->
            if (current.toolCallName == null) current.copy(toolCallName = toolCallName) else current
        }
    }

    /**
     * 触发重试时，原位更新该条请求的已重试次数
     */
    fun updateRetryCount(id: String, retryCount: Int) {
        inFlightLogs.computeIfPresent(id) { _, log -> log.copy(retryCount = retryCount) }
        updateLogById(id) { it.copy(retryCount = retryCount) }
    }

    /**
     * 触发故障转移换号重试时，原位更新该条请求的服务账号与接力状态
     */
    fun updateRoutedAccount(
        id: String,
        accountId: String?,
        accountEmail: String?,
        isRelayed: Boolean,
        routingStrategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy? = null
    ) {
        inFlightLogs.computeIfPresent(id) { _, current ->
            current.copy(
                routedAccountId = accountId,
                routedAccountEmail = accountEmail,
                isRelayed = isRelayed,
                routingStrategy = routingStrategy ?: current.routingStrategy
            )
        }
        updateLogById(id) {
            it.copy(
                routedAccountId = accountId,
                routedAccountEmail = accountEmail,
                isRelayed = isRelayed,
                routingStrategy = routingStrategy ?: it.routingStrategy
            )
        }
        // 更新活跃追踪：换号时旧账号进入冷却，新账号取消冷却并进入活跃
        val now = System.currentTimeMillis()
        var targetAccountId: String? = null
        var previousAccountId: String? = null
        synchronized(trackingLock) {
            val oldReq = requestServingMap[id]
            val oldAccountId = oldReq?.accountId
            val sessionId = oldReq?.sessionId ?: inFlightLogs[id]?.sessionId?.takeIf { it.isNotBlank() } ?: _logs.value.firstOrNull { it.id == id }?.sessionId?.takeIf { it.isNotBlank() }
            val parentSessionId = oldReq?.parentSessionId ?: (if (sessionId != null) parentSessionQuery.resolveParentSessionId(sessionId) else null)

            if (!accountId.isNullOrBlank()) {
                targetAccountId = accountId
                requestServingMap[id] = ActiveRequest(accountId, sessionId, parentSessionId)
                accountGraceJobs.remove(accountId)?.cancel()
                accountActiveStartTime.putIfAbsent(accountId, now)

                if (oldAccountId != null && oldAccountId != accountId) {
                    previousAccountId = oldAccountId
                    val hasOtherOld = requestServingMap.values.any { it.accountId == oldAccountId }
                    val hasOtherWatch = sessionWatchAccounts.values.any { it == oldAccountId }
                    if (!hasOtherOld && !hasOtherWatch) {
                        scheduleAccountGraceLocked(oldAccountId)
                    }
                }
            } else {
                requestServingMap.remove(id)
                if (oldAccountId != null) {
                    previousAccountId = oldAccountId
                    val hasOtherOld = requestServingMap.values.any { it.accountId == oldAccountId }
                    val hasOtherWatch = sessionWatchAccounts.values.any { it == oldAccountId }
                    if (!hasOtherOld && !hasOtherWatch) {
                        scheduleAccountGraceLocked(oldAccountId)
                    }
                }
                if (sessionId != null) {
                    val hasOtherSession = requestServingMap.values.any { it.sessionId == sessionId }
                    val isWatching = sessionWatchHandles.containsKey(sessionId)
                    if (!hasOtherSession && !isWatching) {
                        scheduleSessionGraceLocked(sessionId)
                    }
                }
                if (parentSessionId != null && parentSessionId != sessionId) {
                    val hasOtherParent = requestServingMap.values.any {
                        it.sessionId == parentSessionId || it.parentSessionId == parentSessionId
                    }
                    val isWatching = sessionWatchHandles.containsKey(parentSessionId)
                    if (!hasOtherParent && !isWatching) {
                        scheduleSessionGraceLocked(parentSessionId)
                    }
                }
            }
            updateActiveTrackingLocked()
        }
        targetAccountId?.let { id ->
            _accountLastActiveTime.update { it + (id to now) }
        }
        previousAccountId?.let { id ->
            _accountLastActiveTime.update { it + (id to now) }
        }
    }

    /**
     * 异步端口反查完成后，原位更新日志的客户端来源标识。
     * 若日志已完成流式并落库，同步更新 SQLite 数据库。
     */
    fun updateClientSource(id: String, clientSource: String) {
        val inFlight = inFlightLogs.computeIfPresent(id) { _, log ->
            log.copy(clientSource = clientSource)
        }
        val pendingPerf = pendingPerformanceLogs.computeIfPresent(id) { _, log ->
            log.copy(clientSource = clientSource)
        }
        val updated = updateLogById(id) { log ->
            log.copy(clientSource = clientSource)
        }
        val effective = updated ?: pendingPerf ?: inFlight
        effective?.let {
            if (!it.isPending) {
                persist(it)
            }
        }
    }

    private fun buildFinishedLog(log: ActivityLog, params: ActivityFinishParams): ActivityLog {
        val resolvedFirstTokenMs = params.firstTokenMs ?: log.firstTokenMs
        val resolvedLastTokenMs = params.lastTokenMs ?: log.lastTokenMs
        val resolvedOutputTokens = params.usage?.outputTokens ?: log.outputTokens
        val resolvedPerfOutputTokens = params.performanceOutputTokens ?: log.performanceOutputTokens
        val resolvedFirstChunkPerfTokens = params.firstChunkPerformanceTokens ?: log.firstChunkPerformanceTokens

        val effectiveOutputTokens = resolvedPerfOutputTokens
        val effectiveFirstChunkTokens = resolvedFirstChunkPerfTokens

        val speedMetrics = calculateSpeedMetrics(
            outputTokens = effectiveOutputTokens,
            firstChunkTokens = effectiveFirstChunkTokens,
            firstTokenMs = resolvedFirstTokenMs,
            lastTokenMs = resolvedLastTokenMs,
            durationMs = params.durationMs,
            isStreaming = params.isStreaming,
            meaningfulChunkCount = params.meaningfulChunkCount
        )
        val finalUnmeasurableReason = params.speedUnmeasurableReason ?: speedMetrics.unmeasurableReason
        return log.copy(
            statusCode = params.statusCode,
            durationMs = params.durationMs,
            modelIdentity = (params.modelIdentity ?: log.modelIdentity)
                ?.withResponseModelId(params.responseModelId, modelRegistryProvider()),
            providerName = params.providerName ?: log.providerName,
            errorMessage = params.errorMessage,
            errorSource = params.errorSource,
            inputTokens = params.usage?.inputTokens ?: log.inputTokens,
            outputTokens = resolvedOutputTokens,
            cacheReadTokens = params.usage?.cacheReadTokens ?: log.cacheReadTokens,
            cacheWriteTokens = params.usage?.cacheWriteTokens ?: log.cacheWriteTokens,
            reasoningTokens = params.usage?.reasoningTokens ?: log.reasoningTokens,
            unattributedTokens = params.usage?.unattributedTokens ?: log.unattributedTokens,
            totalTokens = params.usage?.totalTokens ?: log.totalTokens,
            firstTokenMs = resolvedFirstTokenMs,
            lastTokenMs = resolvedLastTokenMs,
            generationDurationMs = speedMetrics.generationDurationMs.takeIf { finalUnmeasurableReason == null },
            tokensPerSecond = speedMetrics.tokensPerSecond.takeIf { finalUnmeasurableReason == null },
            timePerOutputTokenMs = speedMetrics.timePerOutputTokenMs.takeIf { finalUnmeasurableReason == null },
            performanceOutputTokens = resolvedPerfOutputTokens,
            firstChunkPerformanceTokens = resolvedFirstChunkPerfTokens,
            speedMetricsVersion = speedMetrics.speedMetricsVersion,
            speedUnmeasurableReason = finalUnmeasurableReason,
            maxChunkGapMs = params.maxChunkGapMs ?: log.maxChunkGapMs,
            stallCount = (params.stallCount ?: log.stallCount).coerceAtLeast(0),
            stallDurationMs = (params.stallDurationMs ?: log.stallDurationMs)?.coerceAtLeast(0L),
            retryCount = if (params.retryCount > 0) params.retryCount else log.retryCount,
            sessionId = params.sessionId ?: log.sessionId,
            hostAccountEmail = params.hostAccountEmail ?: log.hostAccountEmail,
            routedAccountId = params.routedAccountId ?: log.routedAccountId,
            routedAccountEmail = params.routedAccountEmail ?: log.routedAccountEmail,
            isRelayed = params.isRelayed || log.isRelayed,
            toolCallName = params.toolCallName ?: log.toolCallName,
            responseHeaders = params.responseHeaders ?: log.responseHeaders,
            responseBody = sanitizePayload(params.responseBody) ?: log.responseBody,
            isPending = false
        )
    }

    /**
     * 请求完成或异常中断时，原位更新该条日志为完成态（强类型参数对象）。
     */
    fun finishActivity(params: ActivityFinishParams) {
        val id = params.id
        val inFlight = inFlightLogs.remove(id)
        val inLogsFinished = updateLogById(id) { buildFinishedLog(it, params) }
        val finishedLog = inLogsFinished ?: inFlight?.let { buildFinishedLog(it, params) }
        // 请求结束，移除物理在途追踪，并启动会话保活缓冲（Grace Period Hysteresis）
        val finishNow = System.currentTimeMillis()
        var trackedAccountId: String? = null
        synchronized(trackingLock) {
            val req = requestServingMap.remove(id)
            if (req != null) {
                trackedAccountId = req.accountId
                val accountId = req.accountId
                val sid = req.sessionId

                val effectiveAccountId = if (!params.routedAccountId.isNullOrBlank() && params.routedAccountId != accountId) {
                    params.routedAccountId
                } else {
                    accountId
                }

                val effectiveSessionId = params.sessionId?.takeIf { it.isNotBlank() } ?: sid
                val parentSid = req.parentSessionId ?: (effectiveSessionId?.let {
                    parentSessionQuery.resolveParentSessionId(it)
                })

                val hasToolCall = !params.toolCallName.isNullOrBlank() || !finishedLog?.toolCallName.isNullOrBlank()
                val probeStatus = effectiveSessionId?.let { sessionActivityProbe.probeSessionStatus(it) } ?: com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus.UNKNOWN
                val isWorking = hasToolCall || probeStatus == com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus.WORKING

                if (isWorking && effectiveSessionId != null && effectiveAccountId != null) {
                    val watchTargetSid = effectiveSessionId
                    val watchTargetAccId = effectiveAccountId
                    sessionWatchAccounts[watchTargetSid] = watchTargetAccId
                    if (parentSid != null) {
                        sessionWatchAccounts[parentSid] = watchTargetAccId
                    }

                    if (!sessionWatchHandles.containsKey(watchTargetSid)) {
                        val handle = sessionActivityProbe.watchSession(watchTargetSid) {
                            onSessionTurnCompleted(watchTargetSid, parentSid, watchTargetAccId)
                        }
                        sessionWatchHandles[watchTargetSid] = handle
                    }
                } else {
                    if (effectiveSessionId != null) {
                        sessionWatchHandles.remove(effectiveSessionId)?.close()
                        sessionWatchAccounts.remove(effectiveSessionId)
                    }
                    if (parentSid != null) {
                        sessionWatchHandles.remove(parentSid)?.close()
                        sessionWatchAccounts.remove(parentSid)
                    }
                    if (accountId != null) {
                        val hasOtherAccountRequests = requestServingMap.values.any { it.accountId == accountId }
                        val hasOtherWatch = sessionWatchAccounts.values.any { it == accountId }
                        if (!hasOtherAccountRequests && !hasOtherWatch) {
                            scheduleAccountGraceLocked(accountId)
                        }
                    }

                    if (effectiveAccountId != null && effectiveAccountId != accountId) {
                        val hasOtherEffective = requestServingMap.values.any { it.accountId == effectiveAccountId }
                        val hasOtherWatch = sessionWatchAccounts.values.any { it == effectiveAccountId }
                        if (!hasOtherEffective && !hasOtherWatch) {
                            scheduleAccountGraceLocked(effectiveAccountId)
                        }
                    }

                    if (effectiveSessionId != null) {
                        val hasOtherSessionRequests = requestServingMap.values.any { it.sessionId == effectiveSessionId }
                        val isWatching = sessionWatchHandles.containsKey(effectiveSessionId)
                        if (!hasOtherSessionRequests && !isWatching) {
                            scheduleSessionGraceLocked(effectiveSessionId)
                        }
                    }
                    if (sid != null && sid != effectiveSessionId) {
                        val hasOtherSid = requestServingMap.values.any { it.sessionId == sid }
                        val isWatching = sessionWatchHandles.containsKey(sid)
                        if (!hasOtherSid && !isWatching) {
                            scheduleSessionGraceLocked(sid)
                        }
                    }
                    if (parentSid != null && parentSid != effectiveSessionId && parentSid != sid) {
                        val hasOtherParentRequests = requestServingMap.values.any {
                            it.sessionId == parentSid || it.parentSessionId == parentSid
                        }
                        val isWatching = sessionWatchHandles.containsKey(parentSid)
                        if (!hasOtherParentRequests && !isWatching) {
                            scheduleSessionGraceLocked(parentSid)
                        }
                    }
                }

                updateActiveTrackingLocked()
            }
        }
        val finishedAccountId = trackedAccountId
        if (finishedAccountId != null) {
            val finalAccountId = params.routedAccountId?.takeIf { it.isNotBlank() }
            if (finalAccountId != null && finalAccountId != finishedAccountId) {
                _accountLastActiveTime.update { it + (finishedAccountId to finishNow) + (finalAccountId to finishNow) }
            } else {
                _accountLastActiveTime.update { it + (finishedAccountId to finishNow) }
            }
        }
        if (params.speedUnmeasurableReason == SpeedUnmeasurableReason.STATISTICS_PENDING && finishedLog != null) {
            pendingPerformanceLogs[id] = finishedLog
        }
        if (params.persistToDatabase) {
            finishedLog?.let(::persist)
        }
    }

    /**
     * 请求完成或异常中断时，原位更新该条日志为完成态（参数委托兼容方法）。
     */
    fun finishActivity(
        id: String,
        statusCode: Int,
        durationMs: Long,
        modelIdentity: ActivityModelIdentity? = null,
        responseModelId: String? = null,
        providerName: String? = null,
        errorMessage: String? = null,
        errorSource: String? = null,
        usage: NeutralUsage? = null,
        firstTokenMs: Long? = null,
        lastTokenMs: Long? = null,
        maxChunkGapMs: Long? = null,
        stallCount: Int? = null,
        stallDurationMs: Long? = null,
        retryCount: Int = 0,
        sessionId: String? = null,
        hostAccountEmail: String? = null,
        routedAccountId: String? = null,
        routedAccountEmail: String? = null,
        isRelayed: Boolean = false,
        meaningfulChunkCount: Int? = null,
        performanceOutputTokens: Long? = null,
        firstChunkPerformanceTokens: Long? = null,
        speedUnmeasurableReason: String? = null,
        isStreaming: Boolean = true,
        toolCallName: String? = null,
        responseHeaders: Map<String, String>? = null,
        responseBody: String? = null,
        persistToDatabase: Boolean = true
    ) {
        finishActivity(
            ActivityFinishParams(
                id = id,
                statusCode = statusCode,
                durationMs = durationMs,
                modelIdentity = modelIdentity,
                responseModelId = responseModelId,
                providerName = providerName,
                errorMessage = errorMessage,
                errorSource = errorSource,
                usage = usage,
                firstTokenMs = firstTokenMs,
                lastTokenMs = lastTokenMs,
                maxChunkGapMs = maxChunkGapMs,
                stallCount = stallCount,
                stallDurationMs = stallDurationMs,
                retryCount = retryCount,
                sessionId = sessionId,
                hostAccountEmail = hostAccountEmail,
                routedAccountId = routedAccountId,
                routedAccountEmail = routedAccountEmail,
                isRelayed = isRelayed,
                meaningfulChunkCount = meaningfulChunkCount,
                performanceOutputTokens = performanceOutputTokens,
                firstChunkPerformanceTokens = firstChunkPerformanceTokens,
                speedUnmeasurableReason = speedUnmeasurableReason,
                isStreaming = isStreaming,
                toolCallName = toolCallName,
                responseHeaders = responseHeaders,
                responseBody = responseBody,
                persistToDatabase = persistToDatabase
            )
        )
    }

    /** 转发已结束；缓冲区所有权交给后台任务，此后调用方不得继续追加。 */
    internal fun completePerformanceAsync(
        id: String,
        text: PerformanceTextBuffer,
        firstChunk: PerformanceTextBuffer?,
        meaningfulChunkCount: Int? = null
    ) {
        if (!ActivityStatisticsWorker.submit {
            try {
                val total = text.countTokens()
                val first = firstChunk?.countTokens()
                updatePerformance(id, total, first,
                    if (text.exceededLimit) SpeedUnmeasurableReason.CONTENT_LIMIT_EXCEEDED
                    else if (total == null) SpeedUnmeasurableReason.INSUFFICIENT_TOKENS else null,
                    meaningfulChunkCount = meaningfulChunkCount)
            } catch (error: Exception) {
                updatePerformance(id, null, null, SpeedUnmeasurableReason.STATISTICS_FAILED)
            }
        }) {
            updatePerformance(id, null, null, SpeedUnmeasurableReason.STATISTICS_OVERLOADED)
        }
    }

    private fun applyPerformance(
        log: ActivityLog,
        total: Long?,
        first: Long?,
        reason: String?,
        meaningfulChunkCount: Int? = null
    ): ActivityLog {
        val speed = calculateSpeedMetrics(
            total, log.durationMs, log.firstTokenMs, log.lastTokenMs,
            firstChunkTokens = first,
            meaningfulChunkCount = meaningfulChunkCount
        )
        return log.copy(
            performanceOutputTokens = total,
            firstChunkPerformanceTokens = first,
            tokensPerSecond = speed.tokensPerSecond.takeIf { reason == null },
            timePerOutputTokenMs = speed.timePerOutputTokenMs.takeIf { reason == null },
            generationDurationMs = speed.generationDurationMs.takeIf { reason == null },
            speedMetricsVersion = speed.speedMetricsVersion,
            speedUnmeasurableReason = reason ?: speed.unmeasurableReason
        )
    }

    private fun updatePerformance(id: String, total: Long?, first: Long?, reason: String?, meaningfulChunkCount: Int? = null) {
        val updated = updateLogById(id) { log ->
            applyPerformance(log, total, first, reason, meaningfulChunkCount)
        }
        val pending = pendingPerformanceLogs.remove(id)
        val finalLog = updated ?: pending?.let { log ->
            applyPerformance(log, total, first, reason, meaningfulChunkCount)
        }
        finalLog?.let(::persist)
    }

    fun record(
        method: String,
        path: String,
        modelIdentity: ActivityModelIdentity? = null,
        clientSource: String? = null,
        providerName: String?,
        statusCode: Int,
        durationMs: Long,
        isOfficialPassthrough: Boolean,
        timestamp: Long = System.currentTimeMillis(),
        errorMessage: String? = null,
        errorSource: String? = null,
        usage: NeutralUsage? = null,
        firstTokenMs: Long? = null,
        lastTokenMs: Long? = null,
        maxChunkGapMs: Long? = null,
        stallCount: Int = 0,
        stallDurationMs: Long? = null,
        retryCount: Int = 0,
        sessionId: String? = null,
        routedAccountId: String? = null,
        routedAccountEmail: String? = null,
        routingStrategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy? = null,
        isRelayed: Boolean = false,
        compressionState: ContextCompressionState = ContextCompressionState.NONE,
        checkpointIndex: Int? = null,
        meaningfulChunkCount: Int? = null,
        performanceOutputTokens: Long? = null,
        firstChunkPerformanceTokens: Long? = null,
        speedUnmeasurableReason: String? = null,
        isStreaming: Boolean = true,
        toolCallName: String? = null,
        requestHeaders: Map<String, String>? = null,
        requestBody: String? = null,
        responseHeaders: Map<String, String>? = null,
        responseBody: String? = null
    ) {
        if (isIgnoredProbe(method, path)) return
        val effectiveOutputTokens = performanceOutputTokens
        val speedMetrics = calculateSpeedMetrics(
            outputTokens = effectiveOutputTokens,
            firstChunkTokens = firstChunkPerformanceTokens,
            firstTokenMs = firstTokenMs,
            lastTokenMs = lastTokenMs,
            durationMs = durationMs,
            isStreaming = isStreaming,
            meaningfulChunkCount = meaningfulChunkCount
        )
        val finalUnmeasurableReason = speedUnmeasurableReason ?: speedMetrics.unmeasurableReason
        val newLog = ActivityLog(
            id = UUID.randomUUID().toString(),
            timestamp = timestamp,
            method = method,
            path = path,
            modelIdentity = modelIdentity,
            clientSource = clientSource,
            providerName = providerName,
            statusCode = statusCode,
            durationMs = durationMs,
            isOfficialPassthrough = isOfficialPassthrough,
            isPending = false,
            errorMessage = errorMessage,
            errorSource = errorSource,
            inputTokens = usage?.inputTokens,
            outputTokens = usage?.outputTokens,
            cacheReadTokens = usage?.cacheReadTokens,
            cacheWriteTokens = usage?.cacheWriteTokens,
            reasoningTokens = usage?.reasoningTokens,
            unattributedTokens = usage?.unattributedTokens,
            totalTokens = usage?.totalTokens,
            firstTokenMs = firstTokenMs,
            lastTokenMs = lastTokenMs,
            generationDurationMs = speedMetrics.generationDurationMs.takeIf { finalUnmeasurableReason == null },
            tokensPerSecond = speedMetrics.tokensPerSecond.takeIf { finalUnmeasurableReason == null },
            timePerOutputTokenMs = speedMetrics.timePerOutputTokenMs.takeIf { finalUnmeasurableReason == null },
            performanceOutputTokens = performanceOutputTokens,
            firstChunkPerformanceTokens = firstChunkPerformanceTokens,
            speedMetricsVersion = speedMetrics.speedMetricsVersion,
            speedUnmeasurableReason = finalUnmeasurableReason,
            maxChunkGapMs = maxChunkGapMs,
            stallCount = stallCount.coerceAtLeast(0),
            stallDurationMs = stallDurationMs?.coerceAtLeast(0L),
            retryCount = retryCount,
            sessionId = sessionId,
            routedAccountId = routedAccountId,
            routedAccountEmail = routedAccountEmail,
            routingStrategy = routingStrategy,
            isRelayed = isRelayed,
            compressionState = compressionState,
            checkpointIndex = checkpointIndex,
            toolCallName = toolCallName,
            requestHeaders = requestHeaders,
            requestBody = sanitizePayload(requestBody),
            responseHeaders = responseHeaders,
            responseBody = sanitizePayload(responseBody)
        )
        _logs.update { current ->
            val next = ArrayList<ActivityLog>(minOf(current.size + 1, MAX_LOGS))
            next.add(newLog)
            val limit = minOf(current.size, MAX_LOGS - 1)
            for (i in 0 until limit) {
                next.add(current[i])
            }
            next
        }
        persist(newLog)
    }


    fun preloadLogs(historicalLogs: List<ActivityLog>) {
        preload(historicalLogs)
    }

    override fun preload(historicalLogs: List<ActivityLog>) {
        if (historicalLogs.isEmpty()) return
        _logs.update { current ->
            if (current.isEmpty()) {
                historicalLogs.take(MAX_LOGS)
            } else {
                val currentIds = current.map { it.id }.toSet()
                val newItems = historicalLogs.filter { it.id !in currentIds }
                (current + newItems).take(MAX_LOGS)
            }
        }
        val histTimes = mutableMapOf<String, Long>()
        for (log in historicalLogs) {
            val accId = log.routedAccountId
            if (!accId.isNullOrBlank()) {
                val cur = histTimes[accId] ?: 0L
                if (log.timestamp > cur) {
                    histTimes[accId] = log.timestamp
                }
            }
        }
        if (histTimes.isNotEmpty()) {
            _accountLastActiveTime.update { current ->
                histTimes + current // 内存中已有更新优先
            }
        }
    }

    override fun clear() {
        _logs.value = emptyList()
        inFlightLogs.clear()
        pendingPerformanceLogs.clear()
        synchronized(trackingLock) {
            sessionWatchHandles.values.forEach { runCatching { it.close() } }
            sessionWatchHandles.clear()
            sessionWatchAccounts.clear()
            accountGraceJobs.values.forEach { it.cancel() }
            accountGraceJobs.clear()
            sessionGraceJobs.values.forEach { it.cancel() }
            sessionGraceJobs.clear()
            requestServingMap.clear()
            accountActiveStartTime.clear()
            _activeServingAccountIds.value = emptySet()
            _activeSessionIds.value = emptySet()
            _activeAccountStartTimes.value = emptyMap()
            _accountLastActiveTime.value = emptyMap()
        }
    }


    private fun sanitizePayload(payload: String?): String? {
        if (payload == null) return null
        if (payload.length <= MAX_PAYLOAD_CHARS) return payload
        return payload.substring(0, MAX_PAYLOAD_CHARS) +
                "\n\n... [Truncated: ${payload.length - MAX_PAYLOAD_CHARS} chars omitted for performance]"
    }
}
