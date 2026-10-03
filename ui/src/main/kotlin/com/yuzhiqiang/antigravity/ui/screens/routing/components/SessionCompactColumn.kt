package com.yuzhiqiang.antigravity.ui.screens.routing.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.HourglassEmpty
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.LayoutCoordinates
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.routing.TargetAccountModelNodeState
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.ui.theme.AppTokens

/**
 * 右侧目标节点微卡列表（按 账号 + 模型 聚合，宽度 340dp，高度 52dp，自适应垂直居中）
 *
 * 核心逻辑：
 * 1. 同一个账号和模型只聚合展示一张卡片；多个并发会话共用该目标节点卡片；
 * 2. 只有不同账号，或同一个账号不同模型时，才分为多张卡片；
 * 3. 当有多个并发会话接入同一卡片时，卡片展示 [X 并发] 胶囊，左侧锚点支持多会话独立光缆平顺汇入。
 */
@Composable
fun SessionCompactColumn(
    cards: List<TargetAccountModelNodeState>,
    isDark: Boolean,
    onAnchorPositioned: (key: String, coordinates: LayoutCoordinates) -> Unit,
    onIdleAnchorPositioned: ((LayoutCoordinates) -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val s = LocalStrings.current

    Box(
        modifier = modifier.width(340.dp),
        contentAlignment = Alignment.Center
    ) {
        if (cards.isEmpty()) {
            // 静息待命待机框
            Surface(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(96.dp),
                shape = RoundedCornerShape(14.dp),
                color = if (isDark) Color(0xFF0F172A).copy(alpha = 0.40f) else Color(0xFFF8FAFC),
                border = BorderStroke(
                    1.dp,
                    if (isDark) Color(0xFF38BDF8).copy(alpha = 0.20f) else Color(0xFFE2E8F0)
                )
            ) {
                Row(
                    modifier = Modifier.fillMaxSize(),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    // 左边缘物理接入点
                    Box(
                        modifier = Modifier
                            .padding(start = 6.dp)
                            .size(14.dp)
                            .onGloballyPositioned { coordinates ->
                                onIdleAnchorPositioned?.invoke(coordinates)
                            },
                        contentAlignment = Alignment.Center
                    ) {
                        Box(
                            modifier = Modifier
                                .size(13.dp)
                                .clip(CircleShape)
                                .border(1.2.dp, if (isDark) Color(0xFF38BDF8).copy(alpha = 0.35f) else Color(0xFF94A3B8), CircleShape)
                        )
                        Box(
                            modifier = Modifier
                                .size(5.dp)
                                .clip(CircleShape)
                                .background(if (isDark) Color(0xFF38BDF8).copy(alpha = 0.45f) else Color(0xFF94A3B8))
                        )
                    }

                    Column(
                        modifier = Modifier
                            .fillMaxSize()
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.Center
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.HourglassEmpty,
                            contentDescription = "待命",
                            tint = if (isDark) Color(0xFF38BDF8).copy(alpha = 0.6f) else MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.6f),
                            modifier = Modifier.size(20.dp)
                        )
                        Spacer(Modifier.height(4.dp))
                        Text(
                            text = s.routingIdleTitle,
                            style = MaterialTheme.typography.bodyMedium.copy(
                                fontSize = 12.5.sp,
                                fontWeight = FontWeight.Medium,
                                color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.85f)
                            )
                        )
                        Spacer(Modifier.height(2.dp))
                        Text(
                            text = s.routingIdleDesc,
                            style = MaterialTheme.typography.labelSmall.copy(
                                fontSize = 10.5.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.65f),
                                textAlign = TextAlign.Center
                            )
                        )
                    }
                }
            }
        } else {
            // 目标账号模型卡片列表（自适应垂直居中）
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(8.dp),
                horizontalAlignment = Alignment.CenterHorizontally
            ) {
                cards.forEach { card ->
                    TargetCardItem(
                        state = card,
                        isDark = isDark,
                        onAnchorPositioned = { coords -> onAnchorPositioned(card.key, coords) }
                    )
                }
            }
        }
    }
}

@Composable
private fun TargetCardItem(
    state: TargetAccountModelNodeState,
    isDark: Boolean,
    onAnchorPositioned: (LayoutCoordinates) -> Unit,
    modifier: Modifier = Modifier
) {
    val borderColor by animateColorAsState(
        targetValue = when (state.phase) {
            com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED -> if (isDark) Color(0xFF34D399).copy(alpha = 0.90f) else Color(0xFF059669).copy(alpha = 0.85f)
            com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK -> if (isDark) Color(0xFF10B981).copy(alpha = 0.90f) else Color(0xFF047857).copy(alpha = 0.85f)
            com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING -> if (isDark) Color(0xFFFBBF24).copy(alpha = 0.85f) else Color(0xFFD97706).copy(alpha = 0.80f)
            com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING -> if (isDark) Color(0xFF38BDF8).copy(alpha = 0.90f) else Color(0xFF0284C7).copy(alpha = 0.85f)
        },
        animationSpec = tween(AppTokens.Motion.hover)
    )

    val cardBg = if (isDark) {
        when (state.phase) {
            com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED -> Color(0xFF072118).copy(alpha = 0.90f)
            com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK -> Color(0xFF09231A).copy(alpha = 0.92f)
            com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING -> Color(0xFF1C1917).copy(alpha = 0.90f)
            com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING -> Color(0xFF0C1929).copy(alpha = 0.92f)
        }
    } else {
        when (state.phase) {
            com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED -> Color(0xFFECFDF5)
            com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK -> Color(0xFFF0FDF4)
            com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING -> Color(0xFFFFFBEB)
            com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING -> Color(0xFFF0F9FF)
        }
    }

    val statusColor = when (state.phase) {
        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED -> if (isDark) Color(0xFF34D399) else Color(0xFF059669)
        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK -> if (isDark) Color(0xFF10B981) else Color(0xFF047857)
        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING -> if (isDark) Color(0xFFFBBF24) else Color(0xFFD97706)
        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING -> if (isDark) Color(0xFF38BDF8) else Color(0xFF0284C7)
    }

    val statusText = when (state.phase) {
        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED -> "已完成"
        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK -> "回传中"
        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING -> "思考中"
        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING -> "连接中"
    }

    // 提供商品牌色彩与标签
    val providerBrandColor = remember(state.accountEmailOrProvider, isDark) {
        val lower = state.accountEmailOrProvider.lowercase()
        when {
            lower.contains("openai") || lower.contains("codex") || lower.contains("gpt") -> if (isDark) Color(0xFF34D399) else Color(0xFF059669)
            lower.contains("grok") || lower.contains("x") -> if (isDark) Color(0xFFFBBF24) else Color(0xFFD97706)
            lower.contains("google") || lower.contains("gemini") || lower.contains("@gmail") -> if (isDark) Color(0xFF38BDF8) else Color(0xFF0284C7)
            else -> if (isDark) Color(0xFFA78BFA) else Color(0xFF7C3AED)
        }
    }

    // 推理级别色彩
    val inferenceColor = remember(state.inferenceTier, isDark) {
        val lower = state.inferenceTier.lowercase()
        when {
            lower.contains("fast") -> if (isDark) Color(0xFF34D399) else Color(0xFF059669)
            lower.contains("xhigh") || lower.contains("ultra") -> if (isDark) Color(0xFFF97316) else Color(0xFFEA580C)
            lower.contains("high") -> if (isDark) Color(0xFFFBBF24) else Color(0xFFD97706)
            else -> if (isDark) Color(0xFF38BDF8) else Color(0xFF0284C7)
        }
    }

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .height(52.dp)
            .graphicsLayer { alpha = state.exitAlpha },
        shape = RoundedCornerShape(12.dp),
        color = cardBg,
        border = BorderStroke(1.2.dp, borderColor)
    ) {
        Row(
            modifier = Modifier
                .fillMaxSize()
                .padding(horizontal = 10.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            // 1. 左边缘科技感同心发光圆环锚点 ◎（精准接入端点）
            Box(
                modifier = Modifier
                    .size(14.dp)
                    .onGloballyPositioned { coordinates ->
                        onAnchorPositioned(coordinates)
                    },
                contentAlignment = Alignment.Center
            ) {
                Box(
                    modifier = Modifier
                        .size(13.dp)
                        .clip(CircleShape)
                        .border(
                            width = 1.3.dp,
                            color = statusColor.copy(alpha = 0.90f),
                            shape = CircleShape
                        )
                )
                Box(
                    modifier = Modifier
                        .size(5.dp)
                        .clip(CircleShape)
                        .background(statusColor)
                )
            }

            Spacer(Modifier.width(9.dp))

            // 2. 主体内容：两行高质感现代科技排版
            Column(
                modifier = Modifier.weight(1f),
                verticalArrangement = Arrangement.Center
            ) {
                // 第一行：账号图标 + 账号名/邮箱 + 配额胶囊 + (并发数标签) === 耗时 + 状态胶囊
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    // 左半部分：图标 + 账号 + 配额标签 + 并发数
                    Row(
                        modifier = Modifier.weight(1f, fill = false),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        // 供应商小微标
                        Box(
                            modifier = Modifier
                                .size(16.dp)
                                .clip(RoundedCornerShape(4.dp))
                                .background(providerBrandColor.copy(alpha = if (isDark) 0.20f else 0.12f)),
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.AutoAwesome,
                                contentDescription = null,
                                tint = providerBrandColor,
                                modifier = Modifier.size(11.dp)
                            )
                        }

                        Spacer(Modifier.width(6.dp))

                        // 账号/邮箱名称
                        Text(
                            text = state.accountEmailOrProvider,
                            style = MaterialTheme.typography.bodyMedium.copy(
                                fontSize = 12.5.sp,
                                fontWeight = FontWeight.SemiBold
                            ),
                            color = MaterialTheme.colorScheme.onSurface,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )

                        // 配额或标签胶囊
                        if (state.quotaBadgeText.isNotEmpty()) {
                            Spacer(Modifier.width(6.dp))
                            Box(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(4.dp))
                                    .background(if (isDark) Color(0xFF1E293B) else Color(0xFFE2E8F0))
                                    .border(
                                        0.6.dp,
                                        if (isDark) Color(0xFF475569).copy(alpha = 0.6f) else Color(0xFFCBD5E1),
                                        RoundedCornerShape(4.dp)
                                    )
                                    .padding(horizontal = 4.5.dp, vertical = 1.dp)
                            ) {
                                Text(
                                    text = state.quotaBadgeText,
                                    style = MaterialTheme.typography.labelSmall.copy(
                                        fontSize = 9.5.sp,
                                        fontWeight = FontWeight.Medium,
                                        color = if (isDark) Color(0xFFCBD5E1) else Color(0xFF334155)
                                    ),
                                    maxLines = 1
                                )
                            }
                        }

                        // 若存在多会话并发，展示并发会话计数胶囊（例如 [2 并发]）
                        if (state.activeSessionCount > 1) {
                            Spacer(Modifier.width(6.dp))
                            Box(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(4.dp))
                                    .background(if (isDark) Color(0xFF0C4A6E).copy(alpha = 0.6f) else Color(0xFFE0F2FE))
                                    .border(
                                        0.6.dp,
                                        if (isDark) Color(0xFF38BDF8).copy(alpha = 0.6f) else Color(0xFF0284C7),
                                        RoundedCornerShape(4.dp)
                                    )
                                    .padding(horizontal = 4.5.dp, vertical = 1.dp)
                            ) {
                                Text(
                                    text = "${state.activeSessionCount} 并发",
                                    style = MaterialTheme.typography.labelSmall.copy(
                                        fontSize = 9.5.sp,
                                        fontWeight = FontWeight.Bold,
                                        color = if (isDark) Color(0xFF38BDF8) else Color(0xFF0284C7)
                                    ),
                                    maxLines = 1
                                )
                            }
                        }
                    }

                    Spacer(Modifier.width(8.dp))

                    // 右半部分：耗时 + 状态胶囊
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(
                            text = "${state.elapsedSeconds}s",
                            style = MaterialTheme.typography.labelSmall.copy(
                                fontFamily = FontFamily.Monospace,
                                fontSize = 10.5.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.85f)
                            )
                        )

                        Spacer(Modifier.width(6.dp))

                        // 状态胶囊（连接中 / 思考中 / 回传中 / 已完成）
                        Box(
                            modifier = Modifier
                                .clip(RoundedCornerShape(6.dp))
                                .background(
                                    when (state.phase) {
                                        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED -> if (isDark) Color(0xFF064E3B).copy(alpha = 0.65f) else Color(0xFFD1FAE5)
                                        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK -> if (isDark) Color(0xFF065F46).copy(alpha = 0.70f) else Color(0xFFD1FAE5)
                                        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING -> if (isDark) Color(0xFF78350F).copy(alpha = 0.70f) else Color(0xFFFEF3C7)
                                        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING -> if (isDark) Color(0xFF0369A1).copy(alpha = 0.55f) else Color(0xFFBAE6FD)
                                    }
                                )
                                .border(
                                    0.8.dp,
                                    statusColor.copy(alpha = 0.55f),
                                    RoundedCornerShape(6.dp)
                                )
                                .padding(horizontal = 6.dp, vertical = 1.5.dp)
                        ) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                if (state.phase != com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED) {
                                    Box(
                                        modifier = Modifier
                                            .size(5.dp)
                                            .clip(CircleShape)
                                            .background(statusColor)
                                    )
                                    Spacer(Modifier.width(3.5.dp))
                                }
                                Text(
                                    text = statusText,
                                    style = MaterialTheme.typography.labelSmall.copy(
                                        fontSize = 10.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = statusColor
                                    )
                                )
                            }
                        }
                    }
                }

                Spacer(Modifier.height(3.dp))

                // 第二行：模型名称芯片 + 推理等级胶囊 === Token 传输统计
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    // 左侧：模型胶囊 + 推理等级
                    Row(
                        modifier = Modifier.weight(1f, fill = false),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        // 模型名称微芯片
                        Box(
                            modifier = Modifier
                                .clip(RoundedCornerShape(4.dp))
                                .background(if (isDark) Color(0xFF020617).copy(alpha = 0.75f) else Color(0xFFF1F5F9))
                                .border(
                                    0.8.dp,
                                    if (isDark) Color(0xFF334155).copy(alpha = 0.6f) else Color(0xFFE2E8F0),
                                    RoundedCornerShape(4.dp)
                                )
                                .padding(horizontal = 5.dp, vertical = 1.dp)
                        ) {
                            Text(
                                text = state.modelName,
                                style = MaterialTheme.typography.labelSmall.copy(
                                    fontFamily = FontFamily.Monospace,
                                    fontSize = 10.5.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.90f)
                                ),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }

                        // 推理级别微胶囊
                        if (state.inferenceTier.isNotEmpty()) {
                            Spacer(Modifier.width(5.dp))
                            Box(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(4.dp))
                                    .background(inferenceColor.copy(alpha = if (isDark) 0.18f else 0.12f))
                                    .border(
                                        0.6.dp,
                                        inferenceColor.copy(alpha = 0.40f),
                                        RoundedCornerShape(4.dp)
                                    )
                                    .padding(horizontal = 4.dp, vertical = 1.dp)
                            ) {
                                Text(
                                    text = state.inferenceTier,
                                    style = MaterialTheme.typography.labelSmall.copy(
                                        fontSize = 9.5.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = inferenceColor
                                    ),
                                    maxLines = 1
                                )
                            }
                        }
                    }

                    Spacer(Modifier.width(8.dp))

                    // 右侧：四阶段 Token / 状态描述
                    val tokens = state.tokenCount
                    val tokenText = when (state.phase) {
                        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED -> if (tokens != null && tokens > 0) "$tokens tokens · 交付完成" else "交付完成"
                        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK -> if (tokens != null && tokens > 0) "传输 $tokens tokens" else "实时流回传中"
                        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING -> "云端组织语言中..."
                        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING -> "请求路由中..."
                    }

                    Text(
                        text = tokenText,
                        style = MaterialTheme.typography.labelSmall.copy(
                            fontSize = 10.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.70f)
                        ),
                        maxLines = 1
                    )
                }
            }
        }
    }
}
