package com.yuzhiqiang.antigravity.proxy.activity

import com.yuzhiqiang.antigravity.contracts.port.SessionActivityProbe
import com.yuzhiqiang.antigravity.domain.model.ActivityExecutionState
import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow

/** 请求、待解析响应与工具间隙分别贡献活跃度；没有业务倒计时。 */
internal class SessionActivityTracker(
    private val probe: () -> SessionActivityProbe,
    private val maxUncertainSessions: Int = 1000,
    private val scope: CoroutineScope = CoroutineScope(Dispatchers.Default + SupervisorJob()),
    private val timeProvider: () -> Long = System::currentTimeMillis
) {
    private data class Request(
        val generation: Long,
        var accountId: String?,
        val sessionId: String?,
        val parentId: String?,
        val family: String?,
        val auxiliary: Boolean,
        val startedAt: Long,
        var networkPending: Boolean = true,
        var observationResolved: Boolean = false,
        var observationLost: Boolean = false,
        var hasTool: Boolean = false
    )
    companion object {
        private const val MAX_HOLD_DURATION_MS = 60_000L
    }

    private data class Hold(
        val request: Request,
        var status: SessionTurnStatus,
        val heldAt: Long
    )
    private class Watch(val token: Long, val since: Long) {
        var handle: AutoCloseable? = null
        var status: SessionTurnStatus? = null
        var hasWorkingEvidence = false
    }
    private val lock = Any()
    private val requests = linkedMapOf<String, Request>()
    private val holds = linkedMapOf<String, Hold>()
    private var cleanupJob: Job? = null
    private val watches = mutableMapOf<String, Watch>()
    private var nextToken = 0L
    private var generation = 0L
    private val starts = mutableMapOf<String, Long>()
    private val _activeAccounts = MutableStateFlow<Set<String>>(emptySet())
    private val _executionStates = MutableStateFlow<Map<String, ActivityExecutionState>>(emptyMap())
    val executionStates = _executionStates.asStateFlow()
    val activeAccounts = _activeAccounts.asStateFlow()
    private val _activeSessions = MutableStateFlow<Set<String>>(emptySet())
    val activeSessions = _activeSessions.asStateFlow()
    private val _uncertainSessions = MutableStateFlow<Map<String, Set<String>>>(emptyMap())
    val uncertainSessions = _uncertainSessions.asStateFlow()
    private val _activeStartTimes = MutableStateFlow<Map<String, Long>>(emptyMap())
    val activeStartTimes = _activeStartTimes.asStateFlow()

    fun start(id: String, accountId: String?, sessionId: String?, parentId: String?, family: String?, auxiliary: Boolean, startedAt: Long) {
        var previous: AutoCloseable? = null
        val watch = synchronized(lock) {
            requests[id] = Request(generation, accountId, sessionId, parentId, family, auxiliary, startedAt)
            val next = if (sessionId != null && !auxiliary) {
                // 同族下一次推理消费之前的工具结果；其他族与并发请求各保留归属。
                holds.entries.removeIf { it.value.request.sessionId == sessionId && it.value.request.family == family }
                previous = watches[sessionId]?.handle
                Watch(++nextToken, startedAt).also { watches[sessionId] = it }
            } else null
            publishLocked()
            next
        }
        previous?.close()
        if (sessionId != null && watch != null) {
            val handle = try {
                probe().watchSession(sessionId, watch.since) { status -> observe(sessionId, watch.token, status) }
            } catch (_: Exception) {
                observe(sessionId, watch.token, SessionTurnStatus.UNKNOWN)
                AutoCloseable {}
            }
            val accepted = synchronized(lock) {
                if (watches[sessionId] === watch) { watch.handle = handle; true } else false
            }
            if (!accepted) handle.close()
        }
        cleanupWatches()
    }

    fun tool(id: String) {
        synchronized(lock) {
            requests[id]?.hasTool = true
        }
    }

    fun resetTools(id: String) {
        synchronized(lock) { requests[id]?.hasTool = false }
    }

    fun route(id: String, accountId: String?) {
        synchronized(lock) {
            requests[id]?.accountId = accountId
            publishLocked()
        }
    }

    data class FinishResult(val endedAccount: String?, val observationPending: Boolean, val observationLost: Boolean)

    fun cancelSession(sessionId: String?) {
        if (sessionId.isNullOrBlank()) return
        val handle = synchronized(lock) {
            holds.entries.removeIf { it.value.request.sessionId == sessionId }
            requests.entries.removeIf { it.value.sessionId == sessionId }
            val removed = watches.remove(sessionId)?.handle
            publishLocked()
            removed
        }
        handle?.close()
        cleanupWatches()
    }

    /** 返回原子交接结果；观测回调不能改变调用方已经取得的 pending 判断。 */
    fun finish(id: String, hasTool: Boolean, observationComplete: Boolean, failed: Boolean): FinishResult? {
        val result = synchronized(lock) {
            val request = requests[id] ?: return@synchronized null
            val firstEnd = request.networkPending
            request.networkPending = false
            request.hasTool = request.hasTool || hasTool
            request.observationLost = request.observationLost || failed
            if (observationComplete) request.observationResolved = true
            if (request.observationResolved) completeLocked(id, request)
            publishLocked()
            FinishResult(if (firstEnd) request.accountId else null, !request.observationResolved, request.observationLost)
        }
        cleanupWatches()
        return result
    }

    /** Job 的异常/取消也必须释放 pending；只更新语义，不重复更新统计。 */
    fun observationEnded(id: String, lost: Boolean): Boolean {
        val networkEnded = synchronized(lock) {
            val request = requests[id] ?: return@synchronized false
            request.observationResolved = true
            request.observationLost = request.observationLost || lost
            if (!request.networkPending) completeLocked(id, request)
            publishLocked()
            !request.networkPending
        }
        cleanupWatches()
        return networkEnded
    }

    private fun completeLocked(id: String, request: Request) {
        requests.remove(id)
        if (request.generation != generation) return
        val sid = request.sessionId ?: return
        if (request.auxiliary) return
        val watch = watches[sid]
        val observed = watch?.status
        if (observed == SessionTurnStatus.COMPLETED || observed == SessionTurnStatus.ERROR_OR_ABORT) return
        // 没有后续工作证据的完整响应只释放请求，不留下一个未知任务。
        if (!request.hasTool && !request.observationLost && watch?.hasWorkingEvidence != true) return
        val status = if (observed != SessionTurnStatus.UNKNOWN && probe().isAvailable &&
            (observed == SessionTurnStatus.WORKING || (!request.observationLost && request.hasTool))) {
            SessionTurnStatus.WORKING
        } else SessionTurnStatus.UNKNOWN
        holds[id] = Hold(request, status, timeProvider())
    }

    private fun observe(sessionId: String, token: Long, status: SessionTurnStatus) {
        synchronized(lock) {
            val watch = watches[sessionId] ?: return@synchronized
            if (watch.token != token) return@synchronized
            watch.status = status
            if (status == SessionTurnStatus.WORKING) watch.hasWorkingEvidence = true
            when (status) {
                SessionTurnStatus.COMPLETED, SessionTurnStatus.ERROR_OR_ABORT ->
                    holds.entries.removeIf { it.value.request.sessionId == sessionId }
                SessionTurnStatus.WORKING, SessionTurnStatus.UNKNOWN ->
                    holds.values.filter { it.request.sessionId == sessionId }.forEach { it.status = status }
            }
            publishLocked()
        }
        cleanupWatches()
    }

    private fun publishLocked() {
        val now = timeProvider()
        holds.entries.removeIf { now - it.value.heldAt > MAX_HOLD_DURATION_MS }

        val uncertainIds = holds.values.filter { it.status == SessionTurnStatus.UNKNOWN }
            .mapNotNull { it.request.sessionId }.distinct()
        val excess = uncertainIds.size - maxUncertainSessions
        if (excess > 0) {
            val discard = uncertainIds.filter { sid -> requests.values.none { it.generation == generation && it.sessionId == sid } }.take(excess).toSet()
            holds.entries.removeIf { it.value.status == SessionTurnStatus.UNKNOWN && it.value.request.sessionId in discard }
        }
        val currentRequests = requests.filterValues { it.generation == generation }
        val executions = currentRequests.mapValues { (_, request) ->
            ActivityExecutionState(
                accountId = request.accountId,
                status = SessionTurnStatus.WORKING,
                requestPending = request.networkPending,
                modelFamily = request.family,
                sessionId = request.sessionId
            )
        } + holds.mapValues { (_, hold) ->
            ActivityExecutionState(
                accountId = hold.request.accountId,
                status = hold.status,
                modelFamily = hold.request.family,
                sessionId = hold.request.sessionId
            )
        }
        val active = currentRequests.values + holds.values.filter { it.status == SessionTurnStatus.WORKING }.map { it.request }
        val accounts = executions.values.filter { it.status == SessionTurnStatus.WORKING }.mapNotNullTo(mutableSetOf()) { it.accountId }
        val sessions = active.flatMapTo(mutableSetOf()) { listOfNotNull(it.sessionId, it.parentId) }
        starts.keys.retainAll(accounts)
        active.forEach { entry -> entry.accountId?.let { starts.putIfAbsent(it, entry.startedAt) } }
        _activeAccounts.value = accounts
        _activeSessions.value = sessions
        _activeStartTimes.value = starts.toMap()
        _executionStates.value = executions
        _uncertainSessions.value = holds.values.filter { it.status == SessionTurnStatus.UNKNOWN }
            .groupBy { requireNotNull(it.request.sessionId) }
            .mapValues { (_, entries) -> entries.mapNotNullTo(mutableSetOf()) { it.request.accountId } }
        ensureCleanupLoopLocked()
    }

    private fun ensureCleanupLoopLocked() {
        if (holds.isEmpty()) {
            cleanupJob?.cancel()
            cleanupJob = null
            return
        }
        if (cleanupJob?.isActive == true) return
        cleanupJob = scope.launch {
            while (isActive) {
                delay(1_000.milliseconds)
                val shouldContinue = synchronized(lock) {
                    val now = timeProvider()
                    val anyExpired = holds.values.any { now - it.heldAt > MAX_HOLD_DURATION_MS }
                    if (anyExpired) {
                        publishLocked()
                    }
                    if (holds.isEmpty()) {
                        cleanupJob = null
                        false
                    } else true
                }
                if (!shouldContinue) break
            }
        }
    }

    private fun cleanupWatches() {
        val removed = synchronized(lock) {
            val unused = watches.keys.filter { sid ->
                requests.values.none { it.generation == generation && it.sessionId == sid && !it.auxiliary } && holds.values.none { it.request.sessionId == sid }
            }
            unused.mapNotNull { watches.remove(it)?.handle }
        }
        removed.forEach { it.close() }
    }

    fun reset() {
        val handles = synchronized(lock) {
            cleanupJob?.cancel()
            cleanupJob = null
            val all = watches.values.mapNotNull { it.handle }
            watches.clear()
            // 已停止的请求不贡献活跃，仍允许网络/旁路 finally 收尾并释放关联。
            generation++
            holds.clear()
            starts.clear()
            publishLocked()
            all
        }
        handles.forEach { it.close() }
    }
}
