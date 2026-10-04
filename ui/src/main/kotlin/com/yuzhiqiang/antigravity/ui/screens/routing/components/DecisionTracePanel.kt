package com.yuzhiqiang.antigravity.ui.screens.routing.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.HourglassTop
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.routing.DecisionTraceItem
import java.text.SimpleDateFormat
import java.util.*

/**
 * 底部实时路由决策流水日志面板组件
 */
@Composable
fun DecisionTracePanel(
    traceLogs: List<DecisionTraceItem>,
    selectedHostFilter: HostType?,
    selectedStatusFilter: String,
    hoveredLogId: String?,
    isDark: Boolean,
    onHostFilterSelected: (HostType?) -> Unit,
    onStatusFilterSelected: (String) -> Unit,
    onLogHovered: (String?) -> Unit,
    isPrivacy: Boolean = false,
    modifier: Modifier = Modifier
) {
    val listState = rememberLazyListState()

    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(16.dp),
        color = if (isDark) MaterialTheme.colorScheme.surfaceContainer.copy(alpha = 0.50f) else MaterialTheme.colorScheme.surfaceContainer,
        border = BorderStroke(1.dp, if (isDark) MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f) else MaterialTheme.colorScheme.outlineVariant)
    ) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(14.dp)
        ) {
            // 顶部标题与过滤器条
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        text = "实时调度决策流水",
                        style = MaterialTheme.typography.titleSmall.copy(
                            fontWeight = FontWeight.Bold,
                            fontSize = 14.sp
                        )
                    )
                    Spacer(Modifier.width(8.dp))
                    Box(
                        modifier = Modifier
                            .clip(CircleShape)
                            .background(if (isDark) Color(0xFF1E293B) else Color(0xFFE2E8F0))
                            .padding(horizontal = 8.dp, vertical = 2.dp)
                    ) {
                        Text(
                            text = "${traceLogs.size} 条记录",
                            style = MaterialTheme.typography.labelSmall.copy(
                                fontFamily = FontFamily.Monospace,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        )
                    }
                }

                // 筛选按钮组
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    FilterChip(
                        selected = selectedHostFilter == null,
                        onClick = { onHostFilterSelected(null) },
                        label = { Text("全部端", fontSize = 11.sp) }
                    )
                    FilterChip(
                        selected = selectedHostFilter == HostType.IDE,
                        onClick = { onHostFilterSelected(HostType.IDE) },
                        label = { Text("IDE", fontSize = 11.sp) }
                    )
                    FilterChip(
                        selected = selectedHostFilter == HostType.APP,
                        onClick = { onHostFilterSelected(HostType.APP) },
                        label = { Text("2.0 App", fontSize = 11.sp) }
                    )
                    FilterChip(
                        selected = selectedHostFilter == HostType.EXTENSION,
                        onClick = { onHostFilterSelected(HostType.EXTENSION) },
                        label = { Text("VS Code", fontSize = 11.sp) }
                    )

                    Spacer(Modifier.width(4.dp))

                    FilterChip(
                        selected = selectedStatusFilter == "ALL",
                        onClick = { onStatusFilterSelected("ALL") },
                        label = { Text("全状态", fontSize = 11.sp) }
                    )
                    FilterChip(
                        selected = selectedStatusFilter == "SUCCESS",
                        onClick = { onStatusFilterSelected("SUCCESS") },
                        label = { Text("成功", fontSize = 11.sp) }
                    )
                    FilterChip(
                        selected = selectedStatusFilter == "ERROR",
                        onClick = { onStatusFilterSelected("ERROR") },
                        label = { Text("异常", fontSize = 11.sp) }
                    )
                }
            }

            Spacer(Modifier.height(10.dp))

            // 表头栏
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(6.dp))
                    .background(if (isDark) Color(0xFF1E293B).copy(alpha = 0.5f) else Color(0xFFF1F5F9))
                    .padding(horizontal = 12.dp, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Text("时间", modifier = Modifier.width(80.dp), style = HeaderStyle)
                Text("发起端", modifier = Modifier.width(100.dp), style = HeaderStyle)
                Text("路由策略", modifier = Modifier.width(120.dp), style = HeaderStyle)
                Text("目标账号 / 供应商", modifier = Modifier.weight(1.2f), style = HeaderStyle)
                Text("承接模型与等级", modifier = Modifier.weight(1.2f), style = HeaderStyle)
                Text("状态码", modifier = Modifier.width(80.dp), style = HeaderStyle)
                Text("总耗时", modifier = Modifier.width(70.dp), style = HeaderStyle)
            }

            Spacer(Modifier.height(6.dp))

            // 日志列表
            if (traceLogs.isEmpty()) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f),
                    contentAlignment = Alignment.Center
                ) {
                    Text(
                        text = "暂无匹配的路由决策流水记录",
                        style = MaterialTheme.typography.bodySmall.copy(
                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.6f)
                        )
                    )
                }
            } else {
                LazyColumn(
                    state = listState,
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f),
                    verticalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    items(traceLogs, key = { it.id }) { log ->
                        DecisionTraceRow(
                            item = log,
                            isDark = isDark,
                            isHovered = hoveredLogId == log.id,
                            isPrivacy = isPrivacy,
                            onHoverChange = { hovered -> onLogHovered(if (hovered) log.id else null) }
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun DecisionTraceRow(
    item: DecisionTraceItem,
    isDark: Boolean,
    isHovered: Boolean,
    isPrivacy: Boolean = false,
    onHoverChange: (Boolean) -> Unit
) {
    val interactionSource = remember { MutableInteractionSource() }
    val hoveredByPointer by interactionSource.collectIsHoveredAsState()

    LaunchedEffect(hoveredByPointer) {
        onHoverChange(hoveredByPointer)
    }

    val timeFormat = remember { SimpleDateFormat("HH:mm:ss", Locale.getDefault()) }
    val timeText = remember(item.timestamp) { timeFormat.format(Date(item.timestamp)) }

    val rowBg = when {
        isHovered || hoveredByPointer -> if (isDark) Color(0xFF1E293B).copy(alpha = 0.75f) else Color(0xFFE2E8F0).copy(alpha = 0.6f)
        else -> Color.Transparent
    }

    val statusColor = when {
        item.isPending -> if (isDark) Color(0xFF38BDF8) else Color(0xFF0284C7)
        item.statusCode in 200..299 -> if (isDark) Color(0xFF34D399) else Color(0xFF059669)
        else -> if (isDark) Color(0xFFF87171) else Color(0xFFDC2626)
    }

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(6.dp))
            .background(rowBg)
            .hoverable(interactionSource = interactionSource)
            .padding(horizontal = 12.dp, vertical = 7.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        // 时间
        Text(
            text = timeText,
            modifier = Modifier.width(80.dp),
            style = CellStyle.copy(fontFamily = FontFamily.Monospace)
        )

        // 发起端
        Text(
            text = when (item.sourceHost) {
                HostType.IDE -> "Antigravity IDE"
                HostType.APP -> "Antigravity 2.0"
                HostType.CLI -> "Antigravity CLI"
                HostType.EXTENSION -> "VS Code"
            },
            modifier = Modifier.width(100.dp),
            style = CellStyle.copy(fontWeight = FontWeight.Medium),
            maxLines = 1,
            overflow = TextOverflow.Ellipsis
        )

        // 路由策略
        Text(
            text = item.strategy,
            modifier = Modifier.width(120.dp),
            style = CellStyle.copy(color = MaterialTheme.colorScheme.primary),
            maxLines = 1,
            overflow = TextOverflow.Ellipsis
        )

        // 目标账号/供应商
        val displayAccount = remember(item.accountOrProvider, isPrivacy, item.isOfficial) {
            if (isPrivacy && (item.isOfficial || item.accountOrProvider.contains("@"))) {
                com.yuzhiqiang.antigravity.logging.AppLog.maskEmail(item.accountOrProvider)
            } else {
                item.accountOrProvider
            }
        }
        Text(
            text = displayAccount,
            modifier = Modifier.weight(1.2f),
            style = CellStyle.copy(
                fontWeight = FontWeight.Medium,
                fontFamily = if (item.isOfficial) FontFamily.Default else FontFamily.Monospace
            ),
            maxLines = 1,
            overflow = TextOverflow.Ellipsis
        )

        // 承接模型与等级
        Text(
            text = "${item.modelName} (${item.inferenceTier})",
            modifier = Modifier.weight(1.2f),
            style = CellStyle,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis
        )

        // 状态码
        Row(
            modifier = Modifier.width(80.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Box(
                modifier = Modifier
                    .size(6.dp)
                    .clip(CircleShape)
                    .background(statusColor)
            )
            Spacer(Modifier.width(6.dp))
            Text(
                text = if (item.isPending) "发流中" else "${item.statusCode}",
                style = CellStyle.copy(color = statusColor, fontFamily = FontFamily.Monospace)
            )
        }

        // 耗时
        Text(
            text = if (item.durationMs > 0) "${item.durationMs}ms" else "--",
            modifier = Modifier.width(70.dp),
            style = CellStyle.copy(fontFamily = FontFamily.Monospace)
        )
    }
}

private val HeaderStyle = androidx.compose.ui.text.TextStyle(
    fontSize = 11.sp,
    fontWeight = FontWeight.SemiBold,
    color = Color.Gray
)

private val CellStyle = androidx.compose.ui.text.TextStyle(
    fontSize = 12.sp
)
