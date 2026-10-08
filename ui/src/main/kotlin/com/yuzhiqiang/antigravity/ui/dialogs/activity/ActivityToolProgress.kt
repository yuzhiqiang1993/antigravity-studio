package com.yuzhiqiang.antigravity.ui.dialogs.activity

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityRequestPhase
import com.yuzhiqiang.antigravity.domain.model.HostToolExecution
import com.yuzhiqiang.antigravity.domain.model.HostToolStatus
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.utils.formatDuration
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay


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
            delay(2.seconds)
        }
    }

    DetailSectionCard(s.activityToolProgressTitle) {
        log.toolCalls.forEachIndexed { index, tool ->
            if (index > 0) {
                HorizontalDivider(
                    color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.30f),
                    modifier = Modifier.padding(vertical = 4.dp)
                )
            }

            val actionType = com.yuzhiqiang.antigravity.domain.model.AgentActionClassifier.classify(tool.name)
            val friendlyAction = when (actionType) {
                com.yuzhiqiang.antigravity.domain.model.AgentActionType.COMMAND_EXEC -> s.activityEndpointCommandExec
                com.yuzhiqiang.antigravity.domain.model.AgentActionType.CODE_EDIT -> s.activityEndpointCodeEdit
                com.yuzhiqiang.antigravity.domain.model.AgentActionType.FILE_READ -> s.activityEndpointFileRead
                com.yuzhiqiang.antigravity.domain.model.AgentActionType.CODE_SEARCH -> s.activityEndpointCodeSearch
                com.yuzhiqiang.antigravity.domain.model.AgentActionType.WEB_SEARCH -> s.activityEndpointWebSearchTool
                com.yuzhiqiang.antigravity.domain.model.AgentActionType.SUBAGENT -> s.activityEndpointSubagent
                else -> tool.name
            }

            val lazyDigest = remember(tool.name, log.responseBody) {
                if (!log.responseBody.isNullOrBlank()) {
                    com.yuzhiqiang.antigravity.domain.model.ActivityToolDigestExtractor.extractFromJsonString(
                        tool.name,
                        log.responseBody.orEmpty()
                    )
                } else null
            }
            val target = tool.target ?: lazyDigest?.target
            val summary = tool.summary ?: lazyDigest?.summary

            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                // 1. 标题行：动作类别、原生工具名与调用 ID
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Text(
                            text = friendlyAction,
                            style = MaterialTheme.typography.titleSmall.copy(
                                fontWeight = FontWeight.SemiBold,
                                fontSize = 13.sp
                            ),
                            color = MaterialTheme.colorScheme.onSurface
                        )
                        if (tool.name.isNotBlank() && friendlyAction != tool.name) {
                            Text(
                                text = tool.name,
                                style = MaterialTheme.typography.bodySmall.copy(
                                    fontFamily = FontFamily.Monospace,
                                    fontSize = 11.sp
                                ),
                                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.60f)
                            )
                        }
                    }
                    tool.id?.takeIf { it.isNotBlank() }?.let { id ->
                        Text(
                            text = id,
                            style = MaterialTheme.typography.bodySmall.copy(
                                fontFamily = FontFamily.Monospace,
                                fontSize = 10.5.sp
                            ),
                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.45f)
                        )
                    }
                }

                // 2. 目标与内容（按工具类型差异化呈现，拒绝空旷死板大框与复读）
                when (actionType) {
                    com.yuzhiqiang.antigravity.domain.model.AgentActionType.COMMAND_EXEC -> {
                        if (!summary.isNullOrBlank()) {
                            Text(
                                text = summary,
                                style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.sp, lineHeight = 16.sp),
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                        if (!target.isNullOrBlank()) {
                            Surface(
                                shape = RoundedCornerShape(6.dp),
                                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f),
                                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.30f)),
                                modifier = Modifier.fillMaxWidth()
                            ) {
                                Row(
                                    modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    Text(
                                        text = "$",
                                        style = MaterialTheme.typography.bodySmall.copy(
                                            fontFamily = FontFamily.Monospace,
                                            fontSize = 11.5.sp,
                                            fontWeight = FontWeight.Bold
                                        ),
                                        color = MaterialTheme.colorScheme.primary.copy(alpha = 0.70f)
                                    )
                                    Text(
                                        text = target,
                                        style = MaterialTheme.typography.bodySmall.copy(
                                            fontFamily = FontFamily.Monospace,
                                            fontSize = 11.5.sp,
                                            lineHeight = 16.sp
                                        ),
                                        color = MaterialTheme.colorScheme.onSurface
                                    )
                                }
                            }
                        }
                    }

                    com.yuzhiqiang.antigravity.domain.model.AgentActionType.FILE_READ,
                    com.yuzhiqiang.antigravity.domain.model.AgentActionType.CODE_EDIT -> {
                        if (!target.isNullOrBlank()) {
                            Surface(
                                shape = RoundedCornerShape(4.dp),
                                color = MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.35f),
                                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f))
                            ) {
                                Row(
                                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                                ) {
                                    Text(text = "📄", fontSize = 11.sp)
                                    Text(
                                        text = target,
                                        style = MaterialTheme.typography.bodySmall.copy(
                                            fontFamily = FontFamily.Monospace,
                                            fontSize = 11.5.sp,
                                            fontWeight = FontWeight.Medium
                                        ),
                                        color = MaterialTheme.colorScheme.onSurface
                                    )
                                }
                            }
                        }
                        if (!summary.isNullOrBlank()) {
                            Text(
                                text = summary,
                                style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.sp, lineHeight = 16.sp),
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                    }

                    com.yuzhiqiang.antigravity.domain.model.AgentActionType.CODE_SEARCH,
                    com.yuzhiqiang.antigravity.domain.model.AgentActionType.WEB_SEARCH -> {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            if (!target.isNullOrBlank()) {
                                Surface(
                                    shape = RoundedCornerShape(4.dp),
                                    color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.30f),
                                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f))
                                ) {
                                    Row(
                                        modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                                    ) {
                                        Text(text = "🔍", fontSize = 11.sp)
                                        Text(
                                            text = target,
                                            style = MaterialTheme.typography.bodySmall.copy(
                                                fontFamily = FontFamily.Monospace,
                                                fontSize = 11.5.sp,
                                                fontWeight = FontWeight.Medium
                                            ),
                                            color = MaterialTheme.colorScheme.onSurface
                                        )
                                    }
                                }
                            }
                            if (!summary.isNullOrBlank()) {
                                Text(
                                    text = summary,
                                    style = MaterialTheme.typography.bodySmall.copy(
                                        fontFamily = FontFamily.Monospace,
                                        fontSize = 11.5.sp
                                    ),
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                        }
                    }

                    else -> {
                        if (!target.isNullOrBlank()) {
                            Surface(
                                shape = RoundedCornerShape(4.dp),
                                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.40f),
                                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f))
                            ) {
                                Text(
                                    text = target,
                                    style = MaterialTheme.typography.bodySmall.copy(
                                        fontFamily = FontFamily.Monospace,
                                        fontSize = 11.5.sp
                                    ),
                                    color = MaterialTheme.colorScheme.onSurface,
                                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp)
                                )
                            }
                        }
                        if (!summary.isNullOrBlank()) {
                            Text(
                                text = summary,
                                style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.sp, lineHeight = 16.sp),
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                    }
                }

                // 3. 底部执行状态（去除冷冰冰的“宿主”前缀和无意义的孤立时间戳）
                val isSuccessCompleted = !log.isPending && log.statusCode in 200..399
                val host = executions?.singleOrNull { it.callId == tool.id }
                val hostDurationText = if (host != null) {
                    val start = host.startedAtMillis
                    val end = host.completedAtMillis ?: observedAt.takeIf { host.status == HostToolStatus.RUNNING }
                    if (start != null && end != null && end >= start) formatDuration(end - start) else null
                } else null

                val statusText = when {
                    host != null -> s.activityHostToolStatus(host.status)
                    isSuccessCompleted -> "执行完成"
                    log.isPending -> s.activityRequestPhase(log.requestPhase ?: ActivityRequestPhase.PREPARING_TOOL)
                    else -> "已发送"
                }
                val statusColor = when {
                    host?.status == HostToolStatus.FAILED || log.statusCode >= 400 -> MaterialTheme.colorScheme.error
                    host?.status == HostToolStatus.RUNNING || log.isPending -> MaterialTheme.colorScheme.primary
                    else -> MaterialTheme.colorScheme.secondary
                }

                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp),
                    modifier = Modifier.padding(top = 1.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .size(6.dp)
                            .clip(CircleShape)
                            .background(statusColor)
                    )
                    Text(
                        text = statusText,
                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp, fontWeight = FontWeight.Medium),
                        color = statusColor
                    )
                    if (hostDurationText != null) {
                        Text(
                            text = "· 耗时 $hostDurationText",
                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.sp),
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                }
            }
        }
    }
}

