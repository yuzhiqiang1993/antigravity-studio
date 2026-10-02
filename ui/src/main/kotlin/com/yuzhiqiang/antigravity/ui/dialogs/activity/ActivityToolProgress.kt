package com.yuzhiqiang.antigravity.ui.dialogs.activity

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityRequestPhase
import com.yuzhiqiang.antigravity.domain.model.HostToolExecution
import com.yuzhiqiang.antigravity.domain.model.HostToolStatus
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.utils.formatDuration
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter

private val toolTimeFormat = DateTimeFormatter.ofPattern("HH:mm:ss").withZone(ZoneId.systemDefault())

@Composable
internal fun ActivityToolProgress(
    log: ActivityLog,
    readExecutions: (suspend (ActivityLog) -> List<HostToolExecution>?)?
) {
    val s = strings()
    var executions by remember(log.id) { mutableStateOf<List<HostToolExecution>?>(null) }
    var observedAt by remember(log.id) { mutableLongStateOf(System.currentTimeMillis()) }
    val currentLog by rememberUpdatedState(log)
    val currentReader by rememberUpdatedState(readExecutions)
    val deliveredIds = log.toolCalls.filter { it.deliveredAtMillis != null }.mapNotNull { it.id }.toSet()
    LaunchedEffect(log.id, deliveredIds) {
        executions = null
        if (deliveredIds.isEmpty()) return@LaunchedEffect
        while (true) {
            val reader = currentReader ?: return@LaunchedEffect
            executions = try {
                reader(currentLog)
            } catch (error: Exception) {
                if (error is CancellationException) throw error
                null
            }
            observedAt = System.currentTimeMillis()
            val completed = executions.orEmpty().filter {
                it.status == HostToolStatus.COMPLETED || it.status == HostToolStatus.FAILED
            }.map { it.callId }.toSet()
            if (completed.containsAll(deliveredIds)) break
            // 只刷新当前可见详情；离开即取消。时间间隔不参与工具完成判断。
            delay(2.seconds)
        }
    }
    DetailSectionCard(s.activityToolProgressTitle) {
        Text(s.activityToolProgressExplanation, style = MaterialTheme.typography.bodySmall)
        log.toolCalls.forEach { tool ->
            Text(tool.name.ifBlank { "—" }, style = MaterialTheme.typography.labelLarge)
            tool.id?.let { Text(it, style = MaterialTheme.typography.bodySmall) }
            val deliveredAt = tool.deliveredAtMillis
            if (deliveredAt == null) {
                Text(if (log.isPending) s.activityRequestPhase(
                    if (log.requestPhase == ActivityRequestPhase.RETRYING) ActivityRequestPhase.RETRYING
                    else ActivityRequestPhase.PREPARING_TOOL
                ) else s.activityToolNotDelivered)
            } else {
                DetailItemRow(s.activityToolDelivered, toolTimeFormat.format(Instant.ofEpochMilli(deliveredAt)))
                val host = executions?.singleOrNull { it.callId == tool.id }
                Text(s.activityHostToolStatus(host?.status ?: HostToolStatus.UNKNOWN))
                val start = host?.startedAtMillis
                val end = host?.completedAtMillis ?: observedAt.takeIf { host?.status == HostToolStatus.RUNNING }
                if (start != null && end != null && end >= start) {
                    DetailItemRow(s.activityToolDuration, formatDuration(end - start))
                }
            }
        }
    }
}
