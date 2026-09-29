package com.yuzhiqiang.antigravity.host.session.source

import com.yuzhiqiang.antigravity.contracts.port.SessionActivityProbe
import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.*
import java.io.File
import java.util.concurrent.ConcurrentHashMap

/**
 * 默认会话转录活跃度探测与监听器
 */
class DefaultSessionActivityProbe(
    private val userHomeDirProvider: () -> File = { File(System.getProperty("user.home") ?: "") },
    private val scope: CoroutineScope = CoroutineScope(Dispatchers.IO + SupervisorJob())
) : SessionActivityProbe {

    private val activeWatchJobs = ConcurrentHashMap<String, Job>()

    private fun resolveTranscriptFile(sessionId: String): File? {
        if (sessionId.isBlank()) return null
        val home = userHomeDirProvider()
        // 1. 标准路径: ~/.gemini/antigravity/brain/<sessionId>/.system_generated/logs/transcript.jsonl
        val primary = File(home, ".gemini/antigravity/brain/$sessionId/.system_generated/logs/transcript.jsonl")
        if (primary.exists()) return primary

        // 2. 备选根路径: ~/.gemini/antigravity/brain/<sessionId>/transcript.jsonl
        val secondary = File(home, ".gemini/antigravity/brain/$sessionId/transcript.jsonl")
        if (secondary.exists()) return secondary

        return primary // 即使文件尚未创建，也返回首选位置供探测
    }

    override fun probeSessionStatus(sessionId: String): SessionTurnStatus {
        val file = resolveTranscriptFile(sessionId) ?: return SessionTurnStatus.UNKNOWN
        return TranscriptTailScanner.scanStatus(file)
    }

    override fun watchSession(sessionId: String, onTurnDone: () -> Unit): AutoCloseable {
        if (sessionId.isBlank()) return AutoCloseable {}

        // 取消该会话之前的监听任务
        activeWatchJobs.remove(sessionId)?.cancel()

        val file = resolveTranscriptFile(sessionId)
        val job = scope.launch {
            var lastStatus = SessionTurnStatus.WORKING
            val startTime = System.currentTimeMillis()
            val maxWatchDurationMs = 10 * 60 * 1000L // 单次监听上限 10 分钟安全网

            try {
                while (isActive) {
                    delay(600L) // 600ms 轻量增量探测
                    if (System.currentTimeMillis() - startTime > maxWatchDurationMs) {
                        AppLog.d("SessionActivityProbe") { "会话 [$sessionId] 监听达到 10 分钟上限安全网，自动退出" }
                        onTurnDone()
                        break
                    }

                    val currentStatus = if (file != null && file.exists()) {
                        TranscriptTailScanner.scanStatus(file)
                    } else {
                        SessionTurnStatus.UNKNOWN
                    }

                    if (currentStatus == SessionTurnStatus.COMPLETED || currentStatus == SessionTurnStatus.ERROR_OR_ABORT) {
                        AppLog.d("SessionActivityProbe") { "会话 [$sessionId] 转录日志进入终态: $currentStatus，触发 onTurnDone" }
                        onTurnDone()
                        break
                    }
                    lastStatus = currentStatus
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Throwable) {
                AppLog.w("SessionActivityProbe", e) { "监听会话 [$sessionId] 异常: ${e.message}" }
            } finally {
                activeWatchJobs.remove(sessionId)
            }
        }

        activeWatchJobs[sessionId] = job

        return AutoCloseable {
            activeWatchJobs.remove(sessionId, job)
            job.cancel()
        }
    }
}
