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

    private val candidateRoots = listOf(
        ".gemini/antigravity/brain",
        ".gemini/antigravity-ide/brain",
        ".gemini/antigravity-cli/brain",
        ".antigravity/brain"
    )

    private val candidateSubPaths = listOf(
        ".system_generated/logs/transcript.jsonl",
        ".system_generated/logs/transcript_full.jsonl",
        "transcript.jsonl",
        "transcript_full.jsonl"
    )

    private fun resolveTranscriptFile(sessionId: String): File? {
        if (sessionId.isBlank()) return null
        val home = userHomeDirProvider()
        for (root in candidateRoots) {
            for (sub in candidateSubPaths) {
                val candidate = File(home, "$root/$sessionId/$sub")
                if (candidate.exists() && candidate.length() > 0L) {
                    return candidate
                }
            }
        }
        // 默认返回主路径作为首选位置
        return File(home, ".gemini/antigravity/brain/$sessionId/.system_generated/logs/transcript.jsonl")
    }

    override fun probeSessionStatus(sessionId: String): SessionTurnStatus {
        val file = resolveTranscriptFile(sessionId) ?: return SessionTurnStatus.UNKNOWN
        return TranscriptTailScanner.scanStatus(file)
    }

    override fun watchSession(sessionId: String, onTurnDone: () -> Unit): AutoCloseable {
        if (sessionId.isBlank()) return AutoCloseable {}

        // 取消该会话之前的监听任务
        activeWatchJobs.remove(sessionId)?.cancel()

        val job = scope.launch {
            var lastFileLength = -1L
            var lastFileModified = -1L
            var lastActiveTimestamp = System.currentTimeMillis()
            val startTime = System.currentTimeMillis()
            val maxWatchDurationMs = 10 * 60 * 1000L // 总体最大 10 分钟兜底安全网
            val maxIdleWithoutFileMs = 4000L // 文件不存在时最多等 4 秒
            val maxIdleWithoutChangeMs = 20000L // 文件无任何写入最多等 20 秒

            try {
                while (isActive) {
                    delay(600L) // 600ms 轻量增量探测
                    val now = System.currentTimeMillis()

                    if (now - startTime > maxWatchDurationMs) {
                        AppLog.d("SessionActivityProbe") { "会话 [$sessionId] 监听达到 10 分钟上限安全网，自动退出" }
                        onTurnDone()
                        break
                    }

                    val file = resolveTranscriptFile(sessionId)
                    if (file == null || !file.exists() || file.length() <= 0L) {
                        if (now - startTime > maxIdleWithoutFileMs) {
                            AppLog.d("SessionActivityProbe") { "会话 [$sessionId] 未检测到转录文件落盘，自动退出监听" }
                            onTurnDone()
                            break
                        }
                        continue
                    }

                    // 检查文件是否有变动
                    val currentLength = file.length()
                    val currentModified = file.lastModified()
                    if (currentLength != lastFileLength || currentModified != lastFileModified) {
                        lastFileLength = currentLength
                        lastFileModified = currentModified
                        lastActiveTimestamp = now
                    } else if (now - lastActiveTimestamp > maxIdleWithoutChangeMs) {
                        AppLog.d("SessionActivityProbe") { "会话 [$sessionId] 转录文件超过 20 秒无更新，自动释放活跃监听" }
                        onTurnDone()
                        break
                    }

                    val currentStatus = TranscriptTailScanner.scanStatus(file)
                    if (currentStatus == SessionTurnStatus.COMPLETED || currentStatus == SessionTurnStatus.ERROR_OR_ABORT) {
                        AppLog.d("SessionActivityProbe") { "会话 [$sessionId] 转录日志进入终态: $currentStatus，触发 onTurnDone" }
                        onTurnDone()
                        break
                    }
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
