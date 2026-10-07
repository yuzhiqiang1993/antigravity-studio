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
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens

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
    val s = LocalStrings.current

    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(16.dp),
        color = if (isDark) MaterialTheme.colorScheme.surfaceContainer.copy(alpha = 0.50f) else MaterialTheme.colorScheme.surfaceContainer,
        border = BorderStroke(1.dp, StudioGlassTokens.cleanBorderColor(isDark, false))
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
                        text = s.decisionTraceTitle,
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
                            text = s.decisionTraceRecordCount(traceLogs.size),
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
                        label = { Text(s.decisionTraceFilterAllHosts, fontSize = 11.sp) }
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
                        label = { Text(s.decisionTraceFilterAllStatuses, fontSize = 11.sp) }
                    )
                    FilterChip(
                        selected = selectedStatusFilter == "SUCCESS",
                        onClick = { onStatusFilterSelected("SUCCESS") },
                        label = { Text(s.decisionTraceFilterSuccess, fontSize = 11.sp) }
                    )
                    FilterChip(
                        selected = selectedStatusFilter == "ERROR",
                        onClick = { onStatusFilterSelected("ERROR") },
                        label = { Text(s.decisionTraceFilterError, fontSize = 11.sp) }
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
                Text(s.decisionTraceHeaderTime, modifier = Modifier.width(80.dp), style = HeaderStyle)
                Text(s.decisionTraceHeaderClient, modifier = Modifier.width(100.dp), style = HeaderStyle)
                Text(s.decisionTraceHeaderStrategy, modifier = Modifier.width(120.dp), style = HeaderStyle)
                Text(s.decisionTraceHeaderTargetAccount, modifier = Modifier.weight(1.2f), style = HeaderStyle)
                Text(s.decisionTraceHeaderModelTier, modifier = Modifier.weight(1.2f), style = HeaderStyle)
                Text(s.decisionTraceHeaderStatusCode, modifier = Modifier.width(80.dp), style = HeaderStyle)
                Text(s.decisionTraceHeaderDuration, modifier = Modifier.width(70.dp), style = HeaderStyle)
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
                        text = s.decisionTraceEmpty,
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
    val s = LocalStrings.current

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
        item.isPending -> MaterialTheme.colorScheme.primary
        item.statusCode in 200..299 -> if (isDark) Color(0xFF34D399) else Color(0xFF059669)
        else -> if (isDark) Color(0xFFF87171) else Color(0xFFDC2626)
    }

    val displayStrategy = remember(item.strategy, s) {
        val upper = item.strategy.uppercase()
        when {
            upper.contains("FAILOVER") || upper.contains("故障") -> s.accountsPoolStrategyRelay
            upper.contains("RESET") || upper.contains("重置") || upper.contains("EXPIRING") -> s.accountsPoolStrategyResetFirst
            upper.contains("STICKY") || upper.contains("粘性") -> s.accountsPoolStrategySticky
            upper.contains("ROUND") || upper.contains("均衡") || upper.contains("轮询") || upper.contains("SWRR") -> s.accountsPoolStrategyRoundRobin
            else -> item.strategy
        }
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
            text = item.clientSourceName,
            modifier = Modifier.width(100.dp),
            style = CellStyle.copy(fontWeight = FontWeight.Medium),
            maxLines = 1,
            overflow = TextOverflow.Ellipsis
        )

        // 路由策略
        Text(
            text = displayStrategy,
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
                text = if (item.isPending) s.decisionTraceStreaming else "${item.statusCode}",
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
