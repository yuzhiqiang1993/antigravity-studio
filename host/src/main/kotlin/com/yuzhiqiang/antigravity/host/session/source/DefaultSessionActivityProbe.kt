package com.yuzhiqiang.antigravity.host.session.source

import com.yuzhiqiang.antigravity.contracts.port.SessionActivityProbe
import com.yuzhiqiang.antigravity.core.concurrency.runCatchingCancellable
import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.*
import java.io.File
import java.nio.file.Files
import java.nio.file.attribute.BasicFileAttributes

/** 共享轮询只在文件变化时解析；时间间隔和容量仅控制观测资源。 */
class DefaultSessionActivityProbe(
    private val userHomeDirProvider: () -> File = { File(System.getProperty("user.home") ?: "") },
    private val scope: CoroutineScope = CoroutineScope(Dispatchers.IO + SupervisorJob()),
    private val pollIntervalMs: Long = 600L,
    private val maxTrackedSessions: Int = 1000
) : SessionActivityProbe {
    private val probeJob = SupervisorJob(scope.coroutineContext[Job])
    private val probeScope = CoroutineScope(scope.coroutineContext + probeJob)
    private class Watch(val startedAt: Long, val notify: (SessionTurnStatus) -> Unit) {
        var source: String? = null
        var length = -1L
        var modified = -1L
        var baselineStep: Long? = null
        var lastStep: Long? = null
        var status: SessionTurnStatus? = null

        /** 最后一次看到记录变化的累计耗时；用于判断转录是否已经不再增长。 */
        var silenceSince = -1L

        /** 尾记录承诺的下一步等待上限；null 表示已有定论，不再参与静默判定。 */
        var graceMillis: Long? = null

        /** 命中转录路径记忆缓存，避免每次轮询重复探测 16 个候选路径。 */
        var cachedFile: File? = null

        /** 上次轮询时间，用于静止会话退避。 */
        var lastPollTime = -1L
    }
    private val lock = Any()
    private val watches = linkedMapOf<String, Watch>()
    private var pollingJob: Job? = null
    private var closed = false

    /** 轮询循环的累计耗时：生产即真实流逝时间，测试中随虚拟时间推进。 */
    private var elapsedMillis = 0L
    private val toolExecutionReader by lazy { HostToolExecutionReader() }

    override suspend fun readToolExecutions(sessionId: String, callIds: Set<String>, startedAtMillis: Long) =
        toolExecutionReader.read(sessionId, callIds, startedAtMillis)
    private val candidateRoots = listOf(
        ".gemini/antigravity/brain", ".gemini/antigravity-ide/brain",
        ".gemini/antigravity-cli/brain", ".antigravity/brain"
    )
    private val candidateSubPaths = listOf(
        ".system_generated/logs/transcript.jsonl", ".system_generated/logs/transcript_full.jsonl",
        "transcript.jsonl", "transcript_full.jsonl"
    )

    init {
        require(pollIntervalMs > 0 && maxTrackedSessions > 0)
    }

    private fun resolveTranscriptFile(sessionId: String, watch: Watch? = null): File? {
        if (!isValidSessionId(sessionId)) return null
        val cached = watch?.cachedFile
        if (cached != null && cached.isFile && cached.canRead() && cached.length() > 0L) {
            return cached
        }
        val home = userHomeDirProvider()
        val found = candidateRoots.flatMap { root ->
            candidateSubPaths.map { File(home, "$root/$sessionId/$it") }
        }.filter { it.isFile && it.canRead() && it.length() > 0L }.maxByOrNull { it.lastModified() }
        if (watch != null) {
            watch.cachedFile = found
        }
        return found
    }

    override fun probeSessionStatus(sessionId: String): SessionTurnStatus =
        resolveTranscriptFile(sessionId)?.let(TranscriptTailScanner::scanStatus) ?: SessionTurnStatus.UNKNOWN

    override fun watchSession(sessionId: String, startedAtMillis: Long, onStatus: (SessionTurnStatus) -> Unit): AutoCloseable {
        require(isValidSessionId(sessionId)) { "非法会话 ID" }
        val watch = Watch(startedAtMillis, onStatus)
        val evicted = synchronized(lock) {
            check(!closed) { "会话观测器已关闭" }
            watches[sessionId] = watch
            val removed = if (watches.size > maxTrackedSessions) {
                val key = watches.keys.first()
                watches.remove(key)
            } else null
            if (pollingJob?.isActive != true) {
                pollingJob = probeScope.launch {
                    while (isActive) {
                        val now = elapsedMillis
                        val batch = synchronized(lock) {
                            if (watches.isEmpty()) { pollingJob = null; null } else watches.toMap()
                        } ?: break
                        for ((sid, entry) in batch) {
                            try {
                                poll(sid, entry, now)
                            } catch (e: CancellationException) {
                                throw e
                            } catch (_: Exception) {
                                entry.source = null
                                entry.baselineStep = null
                                entry.lastStep = null
                                entry.graceMillis = null
                                publish(sid, entry, SessionTurnStatus.UNKNOWN)
                            }
                        }
                        elapsedMillis = now + pollIntervalMs
                        delay(pollIntervalMs.milliseconds)
                    }
                }
            }
            removed
        }
        evicted?.let { notifySafely(it, SessionTurnStatus.UNKNOWN) }
        return AutoCloseable { synchronized(lock) { if (watches[sessionId] === watch) watches.remove(sessionId) } }
    }

    private fun poll(sessionId: String, watch: Watch, now: Long) {
        if (watch.status == SessionTurnStatus.COMPLETED && watch.lastPollTime > 0L && now - watch.lastPollTime < 2400L) {
            return
        }
        watch.lastPollTime = now
        val file = resolveTranscriptFile(sessionId, watch)
        if (file == null) {
            watch.cachedFile = null
            if (watch.source != null) publish(sessionId, watch, SessionTurnStatus.UNKNOWN)
            watch.source = null
            watch.baselineStep = null
            watch.lastStep = null
            watch.graceMillis = null
            return
        }
        val attrs = Files.readAttributes(file.toPath(), BasicFileAttributes::class.java)
        val source = "${file.absolutePath}:${attrs.fileKey()}"
        val replaced = watch.source != null && (source != watch.source || attrs.size() < watch.length)
        val unchanged = source == watch.source && attrs.size() == watch.length &&
            attrs.lastModifiedTime().toMillis() == watch.modified
        if (unchanged) {
            judgeStall(sessionId, watch, now)
            return
        }
        watch.source = source
        watch.length = attrs.size()
        watch.modified = attrs.lastModifiedTime().toMillis()
        watch.silenceSince = now
        if (replaced) {
            watch.cachedFile = null
            watch.baselineStep = null
            watch.lastStep = null
            publish(sessionId, watch, SessionTurnStatus.UNKNOWN)
        }
        val observation = TranscriptTailScanner.scanObservation(file)
        watch.graceMillis = observation.followUpGraceMillis
        if (!observation.sourceAvailable) {
            watch.cachedFile = null
            watch.source = null
            watch.baselineStep = null
            watch.lastStep = null
            watch.graceMillis = null
            publish(sessionId, watch, SessionTurnStatus.UNKNOWN)
            return
        }
        // 半行、未知格式不覆盖已有证据，也不能回退读取之前的终态。
        if (observation.status == SessionTurnStatus.UNKNOWN) return
        val step = observation.stepIndex
        val baseline = watch.baselineStep
        val last = watch.lastStep
        watch.lastStep = step
        if (last != null && step != null && step < last) {
            watch.baselineStep = step
            publish(sessionId, watch, SessionTurnStatus.UNKNOWN)
            return
        }
        if (baseline == null) watch.baselineStep = step
        // 宿主可先创建步骤再发起请求；较早的创建时间不能否决基准后的进展。
        val current = (observation.createdAtMillis?.let { it >= watch.startedAt } == true) ||
            (baseline != null && step != null && step > baseline)
        if (!current) return
        publish(sessionId, watch, observation.status)
    }

    /**
     * 转录不再增长时的兜底判定。
     *
     * 宿主报错退出、被关掉或用户点了停止之后，转录就停在最后一条记录上，不再写入任何东西，
     * 而那条记录本身看上去仍然像「执行中」。尾记录形态给出的等待上限一旦用尽，
     * 就说明这一轮已经停住：这里只降为「无法确认」而不判成失败，
     * 宿主后续补写记录时会自行恢复。
     */
    private fun judgeStall(sessionId: String, watch: Watch, now: Long) {
        val grace = watch.graceMillis ?: return
        if (watch.silenceSince < 0L || now - watch.silenceSince < grace) return
        watch.graceMillis = null
        publish(sessionId, watch, SessionTurnStatus.UNKNOWN)
    }

    private fun publish(sessionId: String, watch: Watch, status: SessionTurnStatus) {
        val valid = synchronized(lock) {
            if (watches[sessionId] !== watch || watch.status == status) false
            else { watch.status = status; true }
        }
        if (valid) notifySafely(watch, status)
    }

    private fun notifySafely(watch: Watch, status: SessionTurnStatus) {
        runCatchingCancellable { watch.notify(status) }.onFailure { error ->
            AppLog.w("SessionActivityProbe", error) { "会话观测回调失败" }
        }
    }

    override fun close() {
        synchronized(lock) {
            closed = true
            watches.clear()
            pollingJob?.cancel()
            pollingJob = null
        }
        probeJob.cancel()
    }
}
