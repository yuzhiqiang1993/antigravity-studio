package com.yuzhiqiang.antigravity.ui.screens.routing.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.*
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.AltRoute
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.graphics.*
import androidx.compose.ui.graphics.drawscope.Stroke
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
import com.yuzhiqiang.antigravity.i18n.topologyPhaseLabel
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioThemeColors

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
    isPrivacy: Boolean = false,
    modifier: Modifier = Modifier
) {
    val s = LocalStrings.current

    Box(
        modifier = modifier.fillMaxHeight(),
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
                    if (isDark) MaterialTheme.colorScheme.outline.copy(alpha = 0.50f) else Color(0xFFE2E8F0)
                )
            ) {
                Row(
                    modifier = Modifier.fillMaxSize(),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    // 左边缘无形物理接入点
                    Box(
                        modifier = Modifier
                            .size(1.dp)
                            .onGloballyPositioned { coordinates ->
                                onIdleAnchorPositioned?.invoke(coordinates)
                            }
                    )

                    Column(
                        modifier = Modifier
                            .fillMaxSize()
                            .padding(horizontal = 14.dp, vertical = 12.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.Center
                    ) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Outlined.AltRoute,
                            contentDescription = s.routingIdleTitle,
                            tint = if (isDark) Color(0xFF38BDF8).copy(alpha = 0.80f) else MaterialTheme.colorScheme.primary.copy(alpha = 0.70f),
                            modifier = Modifier.size(24.dp)
                        )
                        Spacer(Modifier.height(6.dp))
                        Text(
                            text = s.routingIdleTitle,
                            style = MaterialTheme.typography.bodyMedium.copy(
                                fontSize = 14.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.90f)
                            )
                        )
                        Spacer(Modifier.height(4.dp))
                        Text(
                            text = s.routingIdleDesc,
                            style = MaterialTheme.typography.labelSmall.copy(
                                fontSize = 12.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f),
                                textAlign = TextAlign.Center
                            )
                        )
                    }
                }
            }
        } else {
            // 目标账号模型卡片列表（自适应垂直居中 + 平滑换序位移动画）
            LazyColumn(
                modifier = Modifier
                    .fillMaxWidth()
                    .wrapContentHeight(),
                verticalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterVertically),
                horizontalAlignment = Alignment.CenterHorizontally
            ) {
                items(
                    items = cards,
                    key = { it.key },
                    contentType = { "target_card" }
                ) { card ->
                    Box(
                        modifier = animateTopologyCard(Modifier.fillMaxWidth())
                    ) {
                        TargetCardItem(
                            state = card,
                            isDark = isDark,
                            isPrivacy = isPrivacy,
                            onAnchorPositioned = { coords -> onAnchorPositioned(card.key, coords) }
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun TargetCardItem(
    state: TargetAccountModelNodeState,
    isDark: Boolean,
    isPrivacy: Boolean,
    onAnchorPositioned: (LayoutCoordinates) -> Unit,
    modifier: Modifier = Modifier
) {
    val themePrimary = MaterialTheme.colorScheme.primary
    val modelColor = remember(state.modelName, isDark) {
        StudioThemeColors.modelBrandColor(state.modelName, isDark)
    }

    val borderColor by animateColorAsState(
        targetValue = when (state.phase) {
            com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED -> modelColor.copy(alpha = if (isDark) 0.55f else 0.35f)
            com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK -> if (isDark) Color(0xFF10B981).copy(alpha = 0.65f) else Color(0xFF047857).copy(alpha = 0.45f)
            com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING -> themePrimary.copy(alpha = if (isDark) 0.50f else 0.35f)
            com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING -> modelColor.copy(alpha = if (isDark) 0.50f else 0.30f)
            com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.FAILED,
            com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.INTERRUPTED -> MaterialTheme.colorScheme.error.copy(alpha = 0.4f)
            else -> MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.35f)
        },
        animationSpec = tween(AppTokens.Motion.hover)
    )

    // 浅色模式统一使用清透科技白底，深色模式统一使用面板深灰底，彻底杜绝大面积黄色便利贴感
    val cardBg = if (isDark) {
        Color(0xFF0F172A).copy(alpha = 0.90f)
    } else {
        Color.White
    }

    val statusColor = when (state.phase) {
        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED -> modelColor
        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK -> if (isDark) Color(0xFF10B981) else Color(0xFF047857)
        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING -> themePrimary
        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING -> modelColor
        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.FAILED,
        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.INTERRUPTED -> MaterialTheme.colorScheme.error
        else -> MaterialTheme.colorScheme.onSurfaceVariant
    }


    val isThinking = state.phase == com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING

    val infiniteTransition = rememberInfiniteTransition(label = "ThinkingAnim")

    // 顺时针跑马灯相位（周期舒缓放慢至 4500ms，优雅从容）
    val beamPhase by if (isThinking) {
        infiniteTransition.animateFloat(
            initialValue = 0f,
            targetValue = 1f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = 4500, easing = LinearEasing),
                repeatMode = RepeatMode.Restart
            ),
            label = "BorderBeamPhase"
        )
    } else {
        remember { mutableStateOf(0f) }
    }

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .defaultMinSize(minHeight = 68.dp)
            .wrapContentHeight()
            .onGloballyPositioned(onAnchorPositioned)
            .graphicsLayer { alpha = state.exitAlpha }
            .then(
                if (isThinking) {
                    Modifier.drawWithContent {
                        drawContent()

                        // 与账号卡片完全一致的顺时针巡航跑马灯流光算法
                        val coreStrokeWidth = 2.0.dp.toPx()
                        val glowStrokeWidth = 6.0.dp.toPx()
                        val inset = coreStrokeWidth / 2f
                        val cornerRadius = 12.dp.toPx()

                        val path = Path().apply {
                            addRoundRect(
                                RoundRect(
                                    left = inset,
                                    top = inset,
                                    right = size.width - inset,
                                    bottom = size.height - inset,
                                    cornerRadius = CornerRadius((cornerRadius - inset).coerceAtLeast(0f))
                                )
                            )
                        }
                        val measure = PathMeasure().apply { setPath(path, true) }
                        val totalLength = measure.length
                        if (totalLength > 0f) {
                            val beamRatio = 0.28f
                            val totalBeamLength = totalLength * beamRatio
                            val sliceCount = 28
                            val sliceLength = totalBeamLength / sliceCount

                            val segment = Path()
                            fun drawSubPath(startDist: Float, endDist: Float, strokeColor: Color, strokeWidth: Float) {
                                if (startDist < endDist) {
                                    segment.reset()
                                    measure.getSegment(startDist, endDist, segment)
                                    drawPath(segment, strokeColor, style = Stroke(strokeWidth, cap = StrokeCap.Round))
                                } else {
                                    segment.reset()
                                    measure.getSegment(startDist, totalLength, segment)
                                    drawPath(segment, strokeColor, style = Stroke(strokeWidth, cap = StrokeCap.Round))
                                    segment.reset()
                                    measure.getSegment(0f, endDist, segment)
                                    drawPath(segment, strokeColor, style = Stroke(strokeWidth, cap = StrokeCap.Round))
                                }
                            }

                            val head = (beamPhase * totalLength) % totalLength
                            val primaryColor = themePrimary
                            val accentColor = themePrimary.copy(alpha = 0.65f)

                            // 顺时针巡航：从 tail 到 head 翻转坐标映射
                            for (i in 0 until sliceCount) {
                                val progress = (i + 1f) / sliceCount
                                val intensity = progress * progress * progress
                                val beamColor = lerp(accentColor, primaryColor, progress)

                                val distFromHeadStart = (sliceCount - i) * sliceLength
                                val distFromHeadEnd = (sliceCount - 1 - i) * sliceLength

                                val origStart = ((head - distFromHeadStart) % totalLength + totalLength) % totalLength
                                val origEnd = ((head - distFromHeadEnd) % totalLength + totalLength) % totalLength

                                val startDist = ((totalLength - origEnd) % totalLength + totalLength) % totalLength
                                val endDist = ((totalLength - origStart) % totalLength + totalLength) % totalLength

                                // 1. 环境柔和光晕（浅色模式收敛透明度，保持素雅）
                                drawSubPath(startDist, endDist, beamColor.copy(alpha = intensity * if (isDark) 0.40f else 0.18f), glowStrokeWidth)
                                // 2. 核心流光轨
                                drawSubPath(startDist, endDist, beamColor.copy(alpha = intensity * if (isDark) 0.95f else 0.85f), coreStrokeWidth)
                                // 3. 彗核尖端高光
                                if (i >= sliceCount - 2) {
                                    drawSubPath(startDist, endDist, Color.White.copy(alpha = 0.95f), coreStrokeWidth)
                                }
                            }
                        }
                    }
                } else Modifier
            ),
        shape = RoundedCornerShape(12.dp),
        color = cardBg,
        border = BorderStroke(1.2.dp, borderColor)
    ) {
        Box(modifier = Modifier.fillMaxSize()) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 14.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                // 主体纯粹上下结构：上层聚焦账号/邮箱，下层聚焦模型名称（舒适间距 8dp）
                Column(
                    modifier = Modifier.weight(1f),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                // 【上层：账号/邮箱（左） + 阶段状态标签（右上角）】
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    val displayAccount = remember(state.accountEmailOrProvider, isPrivacy, state.isOfficial) {
                        if (isPrivacy && state.isOfficial) {
                            com.yuzhiqiang.antigravity.logging.AppLog.maskEmail(state.accountEmailOrProvider)
                        } else {
                            state.accountEmailOrProvider
                        }
                    }
                    // 左：账号/邮箱
                    Text(
                        text = displayAccount,
                        style = MaterialTheme.typography.bodyMedium.copy(
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold
                        ),
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )

                    Spacer(Modifier.width(8.dp))

                    // 右上角：阶段状态微标签
                    val phaseLabel = LocalStrings.current.topologyPhaseLabel(state.phase)
                    val phaseColor = when (state.phase) {
                        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING -> if (isDark) Color(0xFF38BDF8) else Color(0xFF0284C7)
                        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING -> themePrimary
                        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK -> if (isDark) Color(0xFF34D399) else Color(0xFF059669)
                        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED -> if (isDark) Color(0xFF34D399) else Color(0xFF059669)
                        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.FAILED,
        com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.INTERRUPTED -> MaterialTheme.colorScheme.error
        else -> MaterialTheme.colorScheme.onSurfaceVariant
                    }

                    Surface(
                        shape = RoundedCornerShape(4.dp),
                        color = phaseColor.copy(alpha = if (isDark) 0.15f else 0.10f),
                        border = BorderStroke(1.dp, phaseColor.copy(alpha = if (isDark) 0.40f else 0.25f))
                    ) {
                        Text(
                            text = phaseLabel,
                            style = MaterialTheme.typography.labelSmall.copy(
                                fontSize = 11.sp,
                                fontWeight = FontWeight.Bold
                            ),
                            color = phaseColor,
                            maxLines = 1,
                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                        )
                    }
                }

                // 【下层：模型名称 + 5小时额度 + 耗时】
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    val displayModelText = remember(state.modelName, state.inferenceTier) {
                        val rawTier = state.inferenceTier.trim()
                        val cleanTier = rawTier.replace("推理", "").trim()
                        when {
                            cleanTier.isBlank() ||
                                    cleanTier.equals("OFF", ignoreCase = true) ||
                                    cleanTier.equals("Fast", ignoreCase = true) ||
                                    cleanTier.equals("标准", ignoreCase = true) -> state.modelName
                            state.modelName.contains("($cleanTier)", ignoreCase = true) -> state.modelName
                            else -> "${state.modelName} ($cleanTier)"
                        }
                    }

                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        modifier = Modifier.weight(1f, fill = false)
                    ) {
                        Text(
                            text = if (state.clientSourceNames.isNotEmpty()) "${state.clientSourceNames.joinToString()} · $displayModelText" else displayModelText,
                            style = MaterialTheme.typography.bodyMedium.copy(
                                fontSize = 12.sp,
                                fontWeight = FontWeight.SemiBold
                            ),
                            color = modelColor,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )

                        // 官方模型展示 5 小时配额徽章
                        val quotaPercent = state.fiveHourQuotaPercent ?: run {
                            if (state.quotaBadgeText.startsWith("5h ")) {
                                state.quotaBadgeText.removePrefix("5h ").removeSuffix("%").trim().toIntOrNull()
                            } else null
                        }
                        if (state.isOfficial && quotaPercent != null) {
                            val quotaColor = when {
                                quotaPercent <= 20 -> if (isDark) Color(0xFFF87171) else Color(0xFFDC2626)
                                quotaPercent <= 50 -> if (isDark) Color(0xFFFBBF24) else Color(0xFFD97706)
                                else -> if (isDark) Color(0xFF34D399) else Color(0xFF059669)
                            }
                            Surface(
                                shape = RoundedCornerShape(3.dp),
                                color = quotaColor.copy(alpha = if (isDark) 0.15f else 0.10f),
                                border = BorderStroke(1.dp, quotaColor.copy(alpha = if (isDark) 0.35f else 0.25f))
                            ) {
                                Text(
                                    text = "5h $quotaPercent%",
                                    style = MaterialTheme.typography.labelSmall.copy(
                                        fontFamily = FontFamily.Monospace,
                                        fontSize = 10.sp,
                                        fontWeight = FontWeight.Medium
                                    ),
                                    color = quotaColor,
                                    maxLines = 1,
                                    modifier = Modifier.padding(horizontal = 4.dp, vertical = 1.dp)
                                )
                            }
                        }
                    }

                    Spacer(Modifier.width(8.dp))

                    // 右：耗时
                    val tokens = state.tokenCount
                    val subInfoText = if (tokens != null && tokens > 0) {
                        "${state.elapsedSeconds}s · $tokens tokens"
                    } else {
                        "${state.elapsedSeconds}s"
                    }

                    Text(
                        text = subInfoText,
                        style = MaterialTheme.typography.labelSmall.copy(
                            fontFamily = FontFamily.Monospace,
                            fontSize = 11.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.70f)
                        ),
                        maxLines = 1
                    )
                }
            }
        }
        }
    }
}
