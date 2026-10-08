package com.yuzhiqiang.antigravity.ui.session.components

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.produceState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType
import com.yuzhiqiang.antigravity.domain.model.session.SessionSummary
import com.yuzhiqiang.antigravity.domain.model.session.SessionTitleRules
import com.yuzhiqiang.antigravity.domain.model.session.WorkspacePathUtils
import com.yuzhiqiang.antigravity.ui.utils.formatLastRefreshedText
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.*

internal fun countWorkspaceSessions(
    sessions: List<SessionSummary>,
    sourceTab: SessionSourceType?
): Map<String, Int> {
    val targetSessions = if (sourceTab == null) sessions else sessions.filter { it.sourceType == sourceTab }
    val counts = mutableMapOf<String, Int>()
    for (session in targetSessions) {
        val workspaces = session.workspacePaths.ifEmpty { listOf(session.workspacePath) }
        for (workspace in workspaces) {
            val clean = WorkspacePathUtils.sanitizeWorkspacePath(workspace)
            if (clean.isNotBlank()) {
                counts[clean] = (counts[clean] ?: 0) + 1
            }
        }
    }
    return counts
}

/**
 * 全局共享时间驱动器：单例共享热流驱动相对时间（每 30 秒广播一次），
 * 仅在存在活跃订阅时运行，彻底消除冷流多协程死循环与不可变根状态时间戳污染。
 */
object TimeTickerProvider {
    private val tickerScope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

    val tickerFlow: SharedFlow<Long> = flow {
        while (true) {
            emit(System.currentTimeMillis())
            delay(30.seconds)
        }
    }.shareIn(
        scope = tickerScope,
        started = SharingStarted.WhileSubscribed(stopTimeoutMillis = 5000L),
        replay = 1
    )
}

/**
 * 局部相对时间文本组件：仅自身订阅时间心跳重组，不引发卡片整体及上层列表重绘。
 */
@Composable
fun SessionRelativeTimeText(
    updatedAtEpochMillis: Long,
    modifier: Modifier = Modifier
) {
    val currentTime by produceState(initialValue = System.currentTimeMillis()) {
        TimeTickerProvider.tickerFlow.collect { value = it }
    }
    Text(
        text = formatLastRefreshedText(updatedAtEpochMillis, now = currentTime),
        style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        maxLines = 1,
        modifier = modifier
    )
}

private val BYTE_UNITS = arrayOf("B", "KB", "MB", "GB", "TB")

/**
 * 格式化字节数大小为紧凑人类可读字符串 (B / KB / MB / GB)
 */
fun formatBytes(bytes: Long): String {
    if (bytes <= 0L) return "0 B"
    var value = bytes.toDouble()
    var unitIndex = 0
    while (value >= 1024.0 && unitIndex < BYTE_UNITS.lastIndex) {
        value /= 1024.0
        unitIndex++
    }
    return if (unitIndex == 0) "$bytes B" else "${(value * 10).toLong() / 10.0} ${BYTE_UNITS[unitIndex]}"
}

/**
 * 防御性会话标题清洗：全面基于 SessionTitleRules 清洗各类 XML/系统标签，
 * 杜绝裸 XML 标签在 UI 界面裸露呈现，空标题优雅回退。
 */
fun cleanDisplayTitle(
    rawTitle: String,
    sessionId: String,
    language: com.yuzhiqiang.antigravity.i18n.AppLanguage = com.yuzhiqiang.antigravity.i18n.AppLanguage.ZH_CN
): String {
    val cleaned = SessionTitleRules.cleanRawPrompt(rawTitle)
    val formatted = SessionTitleRules.formatCleanTitle(
        cleaned, maxLength = if (language == com.yuzhiqiang.antigravity.i18n.AppLanguage.EN_US) 60 else 45
    )
    val fallback = if (language == com.yuzhiqiang.antigravity.i18n.AppLanguage.ZH_CN) "研发任务 ${sessionId.take(8)}" else "Dev Task ${sessionId.take(8)}"
    return formatted.ifBlank { fallback }
}

/**
 * 路径紧凑格式化（将长用户根目录替换为 ~，便于在桌面紧凑空间中展示）
 */
fun formatDisplayPath(rawPath: String, userHome: String): String = WorkspacePathUtils.formatDisplayPath(rawPath, userHome)

/**
 * 格式化会话活跃耗时（毫秒跨度 -> 紧凑文字，如 "12m", "1h 24m", "45s"）
 */
fun formatDuration(durationMillis: Long): String {
    if (durationMillis <= 0L) return "< 1m"
    val seconds = durationMillis / 1000L
    val minutes = seconds / 60L
    val hours = minutes / 60L
    val days = hours / 24L

    return when {
        days > 0 -> "${days}d ${hours % 24}h"
        hours > 0 -> "${hours}h ${minutes % 60}m"
        minutes > 0 -> "${minutes}m"
        else -> "${seconds.coerceAtLeast(1)}s"
    }
}
