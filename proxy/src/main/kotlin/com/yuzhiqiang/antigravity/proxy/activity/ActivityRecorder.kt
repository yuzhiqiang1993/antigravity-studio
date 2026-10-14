package com.yuzhiqiang.antigravity.proxy.activity

import com.yuzhiqiang.antigravity.contracts.port.LiveActivityBuffer
import com.yuzhiqiang.antigravity.domain.model.SpeedUnmeasurableReason
import com.yuzhiqiang.antigravity.proxy.tokenizer.PerformanceTextBuffer

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityRequestPhase
import com.yuzhiqiang.antigravity.domain.model.ActivityToolCall
import com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity
import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState
import com.yuzhiqiang.antigravity.domain.model.calculateSpeedMetrics
import com.yuzhiqiang.antigravity.domain.service.withResponseModelId
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import java.util.UUID
import java.util.concurrent.ConcurrentHashMap

object ActivityRecorder : LiveActivityBuffer {
    @Volatile private var persistenceSink: ((ActivityLog) -> Unit)? = null
    @Volatile var parentSessionQuery: com.yuzhiqiang.antigravity.contracts.port.ParentSessionQuery =
        com.yuzhiqiang.antigravity.contracts.port.ParentSessionQuery { null }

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
    private val _requestLogs = MutableStateFlow<List<ActivityLog>>(emptyList())
    override val requestLogs: StateFlow<List<ActivityLog>> = _requestLogs.asStateFlow()

    private fun publishRequest(log: ActivityLog) {
        _requestLogs.update { current ->
            val next = listOf(log) + current.filterNot { it.id == log.id }
            next.filter { it.isPending } + next.filterNot { it.isPending }.take(MAX_LOGS)
        }
    }

    private fun updateRequest(id: String, transform: (ActivityLog) -> ActivityLog) {
        _requestLogs.update { current ->
            val next = current.map { if (it.id == id) transform(it) else it }
            next.filter { it.isPending } + next.filterNot { it.isPending }.take(MAX_LOGS)
        }
    }

    // ── 在途请求解耦存储（无论是否被 50 条展示缓冲淘汰，全量保留在途记录） ──
    private val inFlightLogs = ConcurrentHashMap<String, ActivityLog>()
    private val pendingPerformanceLogs = ConcurrentHashMap<String, ActivityLog>()

    private val sessionTracker = SessionActivityTracker(probe = { sessionActivityProbe })
    override val executionStates = sessionTracker.executionStates
    override val activeServingAccountIds = sessionTracker.activeAccounts
    override val activeSessionIds = sessionTracker.activeSessions
    override val uncertainSessionAccounts = sessionTracker.uncertainSessions
    override val activeAccountStartTimes = sessionTracker.activeStartTimes
    private val _accountLastActiveTime = MutableStateFlow<Map<String, Long>>(emptyMap())
    override val accountLastActiveTime: StateFlow<Map<String, Long>> = _accountLastActiveTime.asStateFlow()

    private const val MAX_IN_FLIGHT_LOGS = 500
    private const val IN_FLIGHT_TTL_MS = 600_000L // 10 分钟超时，防止孤儿连接永久滞留

    @Synchronized
    internal fun pruneInFlightCaches(now: Long = System.currentTimeMillis()) {
        val cutoff = now - IN_FLIGHT_TTL_MS
        val iterator = inFlightLogs.entries.iterator()
        while (iterator.hasNext()) {
            val entry = iterator.next()
            if (entry.value.timestamp < cutoff) {
                iterator.remove()
            }
        }
        if (inFlightLogs.size > MAX_IN_FLIGHT_LOGS) {
            val toRemove = inFlightLogs.entries
                .sortedBy { it.value.timestamp }
                .take(inFlightLogs.size - MAX_IN_FLIGHT_LOGS)
            for (e in toRemove) {
                inFlightLogs.remove(e.key)
            }
        }

        _requestLogs.update { current ->
            current.filter { !it.isPending || inFlightLogs.containsKey(it.id) }
        }

        val perfIterator = pendingPerformanceLogs.entries.iterator()
        while (perfIterator.hasNext()) {
            val entry = perfIterator.next()
            if (entry.value.timestamp < cutoff) {
                perfIterator.remove()
            }
        }
        if (pendingPerformanceLogs.size > MAX_IN_FLIGHT_LOGS) {
            val toRemove = pendingPerformanceLogs.entries
                .sortedBy { it.value.timestamp }
                .take(pendingPerformanceLogs.size - MAX_IN_FLIGHT_LOGS)
            for (e in toRemove) {
                pendingPerformanceLogs.remove(e.key)
            }
        }
    }

    /** 普通代理停止可 reset 后重用；应用永久退出由 probe.close 释放 scope。 */
    @Synchronized
    fun resetActiveTracking() {
        sessionTracker.reset()
        inFlightLogs.clear()
        pendingPerformanceLogs.clear()
        _requestLogs.value = emptyList()
    }

    /** 宿主进程退出时仅重置活跃会话与挂起请求，保留界面历史日志快照。 */
    @Synchronized
    fun resetActiveSessions() {
        sessionTracker.reset()
        inFlightLogs.clear()
        pendingPerformanceLogs.clear()
    }

    private const val MAX_PAYLOAD_CHARS = 16_000 // 约 16KB 字符限制，历史完整数据由 Room DB 持久层保留
    private const val IGNORED_LOG_ID = "__ignored_probe__"

    // 公共写入口在同一对象锁内同步三种保留窗口；快照变换不携带外部副作用。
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
    @Synchronized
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
        requestBody: String? = null,
        selectionDecision: com.yuzhiqiang.antigravity.domain.model.routing.AccountSelectionDecision? = null
    ): String {
        if (isIgnoredProbe(method, path)) {
            return IGNORED_LOG_ID
        }
        val id = UUID.randomUUID().toString()
        val cleanAccountId = routedAccountId?.takeIf { it.isNotBlank() }
        val cleanSessionId = sessionId?.takeIf { it.isNotBlank() }
        val parentSessionId = if (cleanSessionId != null) {
            parentSessionQuery.resolveParentSessionId(cleanSessionId)
        } else null
        val isSubagent = !parentSessionId.isNullOrBlank()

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
            selectionDecision = selectionDecision,
            compressionState = compressionState,
            checkpointIndex = checkpointIndex,
            toolCallName = toolCallName,
            requestHeaders = requestHeaders,
            requestBody = sanitizePayload(requestBody),
            isSubagent = isSubagent
        )
        inFlightLogs[id] = newLog
        publishRequest(newLog)
        if (inFlightLogs.size > MAX_IN_FLIGHT_LOGS) {
            pruneInFlightCaches()
        }
        _logs.update { current ->
            val next = ArrayList<ActivityLog>(minOf(current.size + 1, MAX_LOGS))
            next.add(newLog)
            val limit = minOf(current.size, MAX_LOGS - 1)
            for (i in 0 until limit) {
                next.add(current[i])
            }
            next
        }

        val now = if (timestamp > 0L) timestamp else System.currentTimeMillis()
        sessionTracker.start(
            id, cleanAccountId, cleanSessionId, parentSessionId,
            com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot.resolveModelFamily(modelIdentity?.primaryModelId),
            compressionState in setOf(ContextCompressionState.TITLE_GENERATION, ContextCompressionState.WEB_SEARCH,
                ContextCompressionState.TERMINAL_CLASSIFIER, ContextCompressionState.COMPRESSION_TASK), now
        )
        if (cleanAccountId != null) _accountLastActiveTime.update { it + (cleanAccountId to now) }
        return id
    }

    /**
     * 流式产生首字时，原位更新首字耗时
     */
    @Synchronized
    fun updateFirstText(id: String, firstTextMs: Long) {
        updateRequest(id) { it.copy(firstTextMs = firstTextMs) }
        inFlightLogs.computeIfPresent(id) { _, log -> log.copy(firstTextMs = firstTextMs) }
        updateLogById(id) { it.copy(firstTextMs = firstTextMs) }
    }

    @Synchronized
    fun updateFirstToken(id: String, firstTokenMs: Long) {
        updateRequest(id) { it.copy(firstTokenMs = firstTokenMs) }
        inFlightLogs.computeIfPresent(id) { _, log -> log.copy(firstTokenMs = firstTokenMs) }
        updateLogById(id) { it.copy(firstTokenMs = firstTokenMs) }
    }

    /**
     * 流式响应中途解析出真实上游模型时，原位更新在途日志与展示流的模型身份
     */
    @Synchronized
    fun updateResponseModelId(id: String, responseModelId: String) {
        val cleanModel = responseModelId.trim().takeIf { it.isNotEmpty() } ?: return
        val merge: (ActivityLog) -> ActivityLog = { current ->
            if (current.modelIdentity?.responseModelId == cleanModel) {
                current
            } else {
                val updatedIdentity = current.modelIdentity?.copy(responseModelId = cleanModel)
                    ?: com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity(responseModelId = cleanModel)
                current.copy(modelIdentity = updatedIdentity)
            }
        }
        updateRequest(id, merge)
        inFlightLogs.computeIfPresent(id) { _, log -> merge(log) }
        updateLogById(id, merge)
    }

    /**
     * 流式传输中途检测到工具调用时，原位更新工具名称与结构化目标特征
     */
    @Synchronized
    fun updateToolCallName(
        id: String,
        toolCallName: String,
        target: String? = null,
        summary: String? = null,
        callId: String? = null,
        deliveredAtMillis: Long? = System.currentTimeMillis()
    ) {
        val toolCall = com.yuzhiqiang.antigravity.domain.model.ActivityToolCall(
            choiceIndex = 0,
            index = 0,
            id = callId,
            name = toolCallName,
            deliveredAtMillis = deliveredAtMillis ?: System.currentTimeMillis(),
            target = target,
            summary = summary
        )
        val merge: (ActivityLog) -> ActivityLog = { current ->
            val existingCalls = current.toolCalls
            val mergedCalls = if (existingCalls.isEmpty()) {
                listOf(toolCall)
            } else {
                existingCalls.mapIndexed { idx, c ->
                    if (idx == 0) {
                        c.copy(
                            id = callId ?: c.id,
                            name = toolCallName,
                            deliveredAtMillis = deliveredAtMillis ?: c.deliveredAtMillis ?: System.currentTimeMillis(),
                            target = target ?: c.target,
                            summary = summary ?: c.summary
                        )
                    } else c
                }
            }
            current.copy(
                toolCallName = toolCallName,
                toolCalls = mergedCalls
            )
        }

        updateRequest(id, merge)
        sessionTracker.tool(id)
        inFlightLogs.computeIfPresent(id) { _, current -> merge(current) }
        updateLogById(id, merge)
    }

    /**
     * 触发重试时，原位更新该条请求的已重试次数
     */
    @Synchronized
    fun updateRetryCount(id: String, retryCount: Int) {
        updateRequest(id) { it.copy(retryCount = retryCount) }
        inFlightLogs.computeIfPresent(id) { _, log -> log.copy(retryCount = retryCount) }
        updateLogById(id) { it.copy(retryCount = retryCount) }
    }

    private fun updateProgress(id: String, transform: (ActivityLog) -> ActivityLog) {
        updateRequest(id, transform)
        inFlightLogs.computeIfPresent(id) { _, log -> transform(log) }
        updateLogById(id, transform)
    }

    @Synchronized
    fun updateRequestPhase(id: String, phase: ActivityRequestPhase) {
        updateProgress(id) { it.copy(requestPhase = phase) }
    }

    /** 未交付的尝试重试时，清除其工具身份，避免旧名称污染下一次响应。 */
    @Synchronized
    fun beginStreamAttempt(id: String, afterTools: Boolean = false) {
        sessionTracker.resetTools(id)
        updateProgress(id) { log ->
            log.copy(requestPhase = if (afterTools) ActivityRequestPhase.WAITING_MODEL else ActivityRequestPhase.WAITING_UPSTREAM,
                toolCallName = null, toolCalls = emptyList())
        }
    }

    @Synchronized
    fun updateToolProgress(id: String, tool: ActivityToolCall) {
        updateProgress(id) { log ->
            val index = log.toolCalls.indexOfFirst { it.choiceIndex == tool.choiceIndex && it.index == tool.index }
            val previous = log.toolCalls.getOrNull(index)
            val merged = tool.copy(
                id = tool.id ?: previous?.id,
                name = tool.name.ifBlank { previous?.name.orEmpty() },
                deliveredAtMillis = tool.deliveredAtMillis ?: previous?.deliveredAtMillis
            )
            val calls = log.toolCalls.toMutableList().apply {
                if (index < 0) add(merged) else set(index, merged)
            }
            log.copy(toolCalls = calls, requestPhase = if (merged.deliveredAtMillis != null)
                ActivityRequestPhase.TOOL_DELIVERED else ActivityRequestPhase.PREPARING_TOOL)
        }
    }

    /**
     * 触发故障转移换号重试时，原位更新该条请求的服务账号与接力状态
     */
    @Synchronized
    fun updateRoutedAccount(
        id: String,
        accountId: String?,
        accountEmail: String?,
        isRelayed: Boolean,
        routingStrategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy? = null,
        selectionDecision: com.yuzhiqiang.antigravity.domain.model.routing.AccountSelectionDecision? = null
    ) {
        updateRequest(id) {
            it.copy(
                routedAccountId = accountId,
                routedAccountEmail = accountEmail,
                isRelayed = isRelayed,
                routingStrategy = routingStrategy ?: it.routingStrategy,
                selectionDecision = selectionDecision ?: it.selectionDecision
            )
        }
        inFlightLogs.computeIfPresent(id) { _, current ->
            current.copy(
                routedAccountId = accountId,
                routedAccountEmail = accountEmail,
                isRelayed = isRelayed,
                routingStrategy = routingStrategy ?: current.routingStrategy,
                selectionDecision = selectionDecision ?: current.selectionDecision
            )
        }
        updateLogById(id) {
            it.copy(
                routedAccountId = accountId,
                routedAccountEmail = accountEmail,
                isRelayed = isRelayed,
                routingStrategy = routingStrategy ?: it.routingStrategy,
                selectionDecision = selectionDecision ?: it.selectionDecision
            )
        }
        sessionTracker.route(id, accountId?.takeIf { it.isNotBlank() })
        accountId?.takeIf { it.isNotBlank() }?.let { account ->
            _accountLastActiveTime.update { it + (account to System.currentTimeMillis()) }
        }
    }

    /**
     * 异步端口反查完成后，原位更新日志的客户端来源标识。
     * 若日志已完成流式并落库，同步更新 SQLite 数据库。
     */
    @Synchronized
    fun updateClientSource(id: String, clientSource: String) {
        updateRequest(id) { it.copy(clientSource = clientSource) }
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
                ?.withResponseModelId(params.responseModelId, params.modelRegistry ?: com.yuzhiqiang.antigravity.domain.service.ModelIdentityRegistry.empty()),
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
            firstTextMs = params.firstTextMs ?: log.firstTextMs,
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
            selectionDecision = params.selectionDecision ?: log.selectionDecision,
            toolCallName = params.toolCallName ?: log.toolCallName,
            responseHeaders = params.responseHeaders ?: log.responseHeaders,
            responseBody = sanitizePayload(params.responseBody) ?: log.responseBody,
            diagnostics = if (params.diagnostics.isNotEmpty()) params.diagnostics else log.diagnostics,
            isSubagent = log.isSubagent || ((params.sessionId ?: log.sessionId)?.takeIf { it.isNotBlank() }?.let {
                parentSessionQuery.resolveParentSessionId(it) != null
            } ?: false),
            isPending = false
        )
    }

    /**
     * 请求完成或异常中断时，原位更新该条日志为完成态（强类型参数对象）。
     */
    @Synchronized
    fun finishActivity(params: ActivityFinishParams) {
        val id = params.id
        updateRequest(id) { buildFinishedLog(it, params) }
        val previousLog = _logs.value.firstOrNull { it.id == id }
        val inFlight = if (params.observationComplete) inFlightLogs.remove(id) else inFlightLogs[id]
        val inLogsFinished = updateLogById(id) { buildFinishedLog(it, params) }
        val finishedLog = inLogsFinished ?: inFlight?.let { buildFinishedLog(it, params) }
        if (!params.observationComplete && finishedLog != null) inFlightLogs[id] = finishedLog
        params.routedAccountId?.takeIf { it.isNotBlank() }?.let { sessionTracker.route(id, it) }
        val hasTool = !params.toolCallName.isNullOrBlank() || !finishedLog?.toolCallName.isNullOrBlank()
        val isCancelled = params.statusCode == 499 ||
                params.errorSource == com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource.REQUEST_CANCELLED.name ||
                params.errorMessage?.contains("取消", ignoreCase = true) == true
        if (isCancelled) {
            sessionTracker.cancelSession(params.sessionId ?: finishedLog?.sessionId)
        }
        val isFailed = params.statusCode >= 400 || params.observationLost || isCancelled
        val result = sessionTracker.finish(
            id, hasTool,
            params.observationComplete, isFailed
        )
        val observationAlreadyEnded = !params.observationComplete && result?.observationPending == false
        if (observationAlreadyEnded) inFlightLogs.remove(id)
        val finishedAccountId = result?.endedAccount
        if (finishedAccountId != null) {
            _accountLastActiveTime.update { it + (finishedAccountId to System.currentTimeMillis()) }
        }
        // 解析期间由 inFlightLogs 持有；只有最终分词阶段需要统计占位。
        if (params.observationComplete && params.speedUnmeasurableReason == SpeedUnmeasurableReason.STATISTICS_PENDING && finishedLog != null) {
            pendingPerformanceLogs[id] = finishedLog
        }
        if ((params.persistToDatabase || observationAlreadyEnded) && (finishedLog != previousLog || inFlight != null)) {
            finishedLog?.let { persist(if (observationAlreadyEnded && result.observationLost)
                it.copy(speedUnmeasurableReason = SpeedUnmeasurableReason.OBSERVATION_LOST) else it) }
        }
    }

    @Synchronized
    fun completeObservation(id: String, lost: Boolean) {
        if (!sessionTracker.observationEnded(id, lost)) return
        if (lost) updateRequest(id) { it.copy(speedUnmeasurableReason = SpeedUnmeasurableReason.OBSERVATION_LOST) }
        // 取消路径没有第二次统计回填，仍要释放已结束 HTTP 的记录。
        val ended = inFlightLogs[id]?.takeUnless { it.isPending }
        if (ended != null && inFlightLogs.remove(id, ended) && lost) {
            persist(ended.copy(speedUnmeasurableReason = SpeedUnmeasurableReason.OBSERVATION_LOST))
        }
    }

    /**
     * 请求完成或异常中断时，原位更新该条日志为完成态（参数委托兼容方法）。
     */
    @Synchronized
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
        firstTextMs: Long? = null,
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
        persistToDatabase: Boolean = true,
        observationComplete: Boolean = true,
        observationLost: Boolean = false,
        modelRegistry: com.yuzhiqiang.antigravity.domain.service.ModelIdentityRegistry? = null,
        diagnostics: List<com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnostic> = emptyList()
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
                firstTextMs = firstTextMs,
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
                persistToDatabase = persistToDatabase,
                observationComplete = observationComplete,
                observationLost = observationLost,
                modelRegistry = modelRegistry,
                diagnostics = diagnostics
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

    @Synchronized
    private fun updatePerformance(id: String, total: Long?, first: Long?, reason: String?, meaningfulChunkCount: Int? = null) {
        updateRequest(id) { applyPerformance(it, total, first, reason, meaningfulChunkCount) }
        val updated = updateLogById(id) { log ->
            applyPerformance(log, total, first, reason, meaningfulChunkCount)
        }
        val pending = pendingPerformanceLogs.remove(id)
        val finalLog = updated ?: pending?.let { log ->
            applyPerformance(log, total, first, reason, meaningfulChunkCount)
        }
        finalLog?.let(::persist)
    }

    @Synchronized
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
        val cleanSessionId = sessionId?.takeIf { it.isNotBlank() }
        val isSubagent = if (cleanSessionId != null) {
            parentSessionQuery.resolveParentSessionId(cleanSessionId) != null
        } else false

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
            responseBody = sanitizePayload(responseBody),
            isSubagent = isSubagent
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
        publishRequest(newLog)
        persist(newLog)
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

    @Synchronized
    override fun clear() {
        _requestLogs.update { current -> current.filter { it.isPending } }
        _logs.value = emptyList()
        // 在途记录与会话贡献继续存在，后续结束仍能正常统计。
    }

    private fun sanitizePayload(payload: String?): String? {
        if (payload == null) return null
        if (payload.length <= MAX_PAYLOAD_CHARS) return payload
        return payload.substring(0, MAX_PAYLOAD_CHARS) +
                "\n\n... [Truncated: ${payload.length - MAX_PAYLOAD_CHARS} chars omitted for performance]"
    }
}
