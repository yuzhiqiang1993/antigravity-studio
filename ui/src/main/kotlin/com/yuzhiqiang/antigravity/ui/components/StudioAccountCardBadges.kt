package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.hoverable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Autorenew
import androidx.compose.material.icons.outlined.Bolt
import androidx.compose.material.icons.outlined.Check
import com.yuzhiqiang.antigravity.domain.model.quota.AccountUrgencyDiagnosis
import com.yuzhiqiang.antigravity.domain.model.quota.FamilyCapacityReport
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaCapacityBenchmark
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.ui.i18n.LocalAppLanguage
import com.yuzhiqiang.antigravity.ui.screens.usage.UsageNumberFormatter
import androidx.compose.material.icons.outlined.Code
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.Lightbulb
import androidx.compose.material.icons.outlined.Link
import androidx.compose.material.icons.outlined.OpenInBrowser
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.WarningAmber
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TooltipAnchorPosition
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathMeasure
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.painter.Painter
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProxyConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.utils.copyToClipboard
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.animation.studioRotating
import com.yuzhiqiang.antigravity.ui.theme.StudioBadgeColors
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.statusColors
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive

/**
 * 账号卡片高品质轻量操作按钮 (支持 Hover 点亮，高对比度默认态，拒绝假禁用态)
 */
@Composable
internal fun StudioCardActionButton(
    icon: ImageVector? = null,
    painter: Painter? = null,
    tooltip: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    isDestructive: Boolean = false,
    rotating: Boolean = false,
    iconSize: Dp = StudioDesignTokens.Sizes.cardActionIconSize
) {
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()
    val baseTint = if (isDestructive) MaterialTheme.colorScheme.error.copy(alpha = 0.85f) else MaterialTheme.colorScheme.onSurfaceVariant
    val hoverTint = if (isDestructive) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.primary
    val animatedTint by animateColorAsState(
        if (isHovered && enabled) hoverTint else baseTint,
        tween(150),
        label = "CardActionTint"
    )

    StudioTooltip(text = tooltip) {
        IconButton(
            onClick = onClick,
            enabled = enabled,
            interactionSource = interactionSource,
            modifier = modifier.size(StudioDesignTokens.Sizes.cardActionSize)
        ) {
            val iconModifier = Modifier
                .size(iconSize)
                .then(if (rotating) Modifier.studioRotating(true) else Modifier)

            if (painter != null) {
                Icon(
                    painter = painter,
                    contentDescription = tooltip,
                    modifier = iconModifier,
                    tint = animatedTint
                )
            } else if (icon != null) {
                Icon(
                    imageVector = icon,
                    contentDescription = tooltip,
                    modifier = iconModifier,
                    tint = animatedTint
                )
            }
        }
    }
}

@Composable
internal fun servingBorder(
    primaryColor: Color = MaterialTheme.colorScheme.primary,
    accentColor: Color = MaterialTheme.colorScheme.tertiary
): Modifier {
    val infiniteTransition = rememberInfiniteTransition(label = "servingBorder")
    val phase by infiniteTransition.animateFloat(
        initialValue = 0f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = 3200, easing = LinearEasing),
            repeatMode = RepeatMode.Restart
        ),
        label = "servingBorderPhase"
    )
    val radius = StudioDesignTokens.CornerRadius.card
    return Modifier.drawWithCache {
        val coreStrokeWidth = 2.dp.toPx()
        val glowStrokeWidth = 7.dp.toPx()
        val inset = coreStrokeWidth / 2f
        val path = Path().apply {
            addRoundRect(
                RoundRect(
                    left = inset,
                    top = inset,
                    right = size.width - inset,
                    bottom = size.height - inset,
                    cornerRadius = CornerRadius((radius.toPx() - inset).coerceAtLeast(0f))
                )
            )
        }
        val measure = PathMeasure().apply { setPath(path, true) }
        val totalLength = measure.length

        // 流光长度占总周长比例 (约 24% 的大气彗尾)
        val beamRatio = 0.24f
        val totalBeamLength = totalLength * beamRatio
        // 无缝微元切片数 (连续采样，杜绝间断锯齿)
        val sliceCount = 32
        val sliceLength = totalBeamLength / sliceCount

        val segment = Path()

        onDrawWithContent {
            drawContent()

            fun drawSubPath(startDist: Float, endDist: Float, strokeColor: Color, strokeWidth: Float) {
                if (startDist < endDist) {
                    segment.reset()
                    measure.getSegment(startDist, endDist, segment)
                    drawPath(segment, strokeColor, style = Stroke(strokeWidth, cap = StrokeCap.Round))
                } else {
                    // 跨越终点无缝回到起点
                    segment.reset()
                    measure.getSegment(startDist, totalLength, segment)
                    drawPath(segment, strokeColor, style = Stroke(strokeWidth, cap = StrokeCap.Round))
                    segment.reset()
                    measure.getSegment(0f, endDist, segment)
                    drawPath(segment, strokeColor, style = Stroke(strokeWidth, cap = StrokeCap.Round))
                }
            }

            val head = (phase * totalLength) % totalLength

            // 顺时针巡航：从 tail (i=0) 到 head (i=sliceCount-1)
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

                // 1. 底层：环境柔和漫射光晕 (Ambient Glow)
                drawSubPath(
                    startDist = startDist,
                    endDist = endDist,
                    strokeColor = beamColor.copy(alpha = intensity * 0.35f),
                    strokeWidth = glowStrokeWidth
                )

                // 2. 顶层：清晰顺滑核心流光轨 (Core Beam)
                drawSubPath(
                    startDist = startDist,
                    endDist = endDist,
                    strokeColor = beamColor.copy(alpha = intensity * 0.95f),
                    strokeWidth = coreStrokeWidth
                )

                // 3. 彗核聚焦高光 (Head Sparkle): 最尖端叠加纯净微白亮辉
                if (i >= sliceCount - 2) {
                    val sparkleAlpha = (i - (sliceCount - 3)) / 2f
                    drawSubPath(
                        startDist = startDist,
                        endDist = endDist,
                        strokeColor = Color.White.copy(alpha = sparkleAlpha * 0.85f),
                        strokeWidth = coreStrokeWidth
                    )
                }
            }
        }
    }
}

/**
 * 账号卡片绑定的会话徽章（支持悬浮展示会话标题与点击跳转到会话管理高亮）
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun SessionBoundBadge(
    boundSessions: List<Pair<String, String>>,
    boundSessionCount: Int,
    isDark: Boolean,
    onNavigateToSession: ((String) -> Unit)?,
    s: Strings
) {
    val count = if (boundSessions.isNotEmpty()) boundSessions.size else boundSessionCount
    if (count <= 0) return

    val tooltipText = remember(boundSessions, count, s) {
        if (boundSessions.isEmpty()) {
            s.accountsBadgeSessionBoundTooltip(count)
        } else if (boundSessions.size == 1) {
            val (sid, title) = boundSessions.first()
            val displayTitle = title.takeIf { it.isNotBlank() } ?: sid
            if (onNavigateToSession != null) {
                "$displayTitle\n${s.accountsClickToViewSession}"
            } else {
                displayTitle
            }
        } else {
            buildString {
                append(s.accountsBadgeSessionBoundTooltip(count))
                append(":\n")
                boundSessions.take(5).forEach { (_, title) ->
                    append("• ")
                    append(title.take(30))
                    append("\n")
                }
                if (boundSessions.size > 5) {
                    append("... 等 ${boundSessions.size} 个会话\n")
                }
                if (onNavigateToSession != null) {
                    append(s.accountsClickToViewSession)
                }
            }.trimEnd()
        }
    }

    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()
    val isClickable = onNavigateToSession != null && boundSessions.isNotEmpty()

    val bg = if (isClickable && isHovered) {
        MaterialTheme.colorScheme.secondaryContainer.copy(alpha = if (isDark) 0.85f else 0.95f)
    } else {
        MaterialTheme.colorScheme.secondaryContainer.copy(alpha = if (isDark) 0.55f else 0.75f)
    }
    val border = if (isClickable && isHovered) {
        MaterialTheme.colorScheme.secondary.copy(alpha = 0.85f)
    } else {
        MaterialTheme.colorScheme.secondary.copy(alpha = 0.40f)
    }

    StudioTooltip(
        text = tooltipText,
        positioning = TooltipAnchorPosition.Below
    ) {
        Surface(
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
            color = bg,
            border = BorderStroke(1.dp, border),
            modifier = if (isClickable) {
                Modifier
                    .hoverable(interactionSource)
                    .pointerHoverIcon(PointerIcon.Hand)
                    .clickable(
                        interactionSource = interactionSource,
                        indication = null
                    ) {
                        onNavigateToSession(boundSessions.first().first)
                    }
            } else {
                Modifier.hoverable(interactionSource)
            }
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(3.dp),
                modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.5.dp)
            ) {
                Icon(
                    imageVector = Icons.Outlined.Link,
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.onSecondaryContainer,
                    modifier = Modifier.size(10.dp)
                )
                Text(
                    text = s.accountsBadgeSessionBound(count),
                    fontSize = 10.5.sp,
                    fontWeight = FontWeight.Bold,
                    color = MaterialTheme.colorScheme.onSecondaryContainer
                )
            }
        }
    }
}

/**
 * 负载均衡池成员徽章
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun RoundRobinPoolBadge(
    isDark: Boolean,
    s: Strings
) {
    StudioTooltip(
        text = s.accountsBadgeRoundRobinPoolTooltip,
        positioning = TooltipAnchorPosition.Below
    ) {
        Surface(
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
            color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.50f else 0.70f),
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.35f))
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(3.dp),
                modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.5.dp)
            ) {
                Icon(
                    imageVector = Icons.Outlined.Autorenew,
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.primary,
                    modifier = Modifier.size(10.dp)
                )
                Text(
                    text = s.accountsBadgeRoundRobinPool,
                    fontSize = 10.5.sp,
                    fontWeight = FontWeight.Bold,
                    color = MaterialTheme.colorScheme.primary
                )
            }
        }
    }
}

/**
 * 主备接力服务中徽章
 */
@Composable
internal fun RelayServingBadge(
    isDark: Boolean,
    s: Strings
) {
    val servingBadgeStyle = StudioBadgeColors.relayServingBadge(isDark)
    Surface(
        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
        color = servingBadgeStyle.bg,
        border = BorderStroke(1.dp, servingBadgeStyle.border)
    ) {
        Text(
            text = s.accountsBadgeRelayServing,
            fontSize = 10.5.sp,
            fontWeight = FontWeight.Bold,
            color = servingBadgeStyle.text,
            modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.5.dp)
        )
    }
}


/**
 * 账号专属代理配置微徽章 (点击可唤起代理配置弹窗)
 */
@Composable
internal fun ProxyConfigBadge(
    proxy: AccountProxyConfig,
    isDark: Boolean,
    s: Strings,
    onConfigureProxy: (() -> Unit)?
) {
    val proxyBadgeStyle = StudioBadgeColors.hostBadge(isDualActive = false, isIdeActive = true, isDark = isDark)
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    StudioTooltip(text = "${s.accountsProxyConfigTitle}: ${proxy.protocol.name}://${proxy.host}:${proxy.port}") {
        Surface(
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
            color = if (onConfigureProxy != null && isHovered) proxyBadgeStyle.bg.copy(alpha = 0.90f) else proxyBadgeStyle.bg,
            border = BorderStroke(1.dp, proxyBadgeStyle.border),
            modifier = if (onConfigureProxy != null) {
                Modifier
                    .hoverable(interactionSource)
                    .pointerHoverIcon(PointerIcon.Hand)
                    .clickable(
                        interactionSource = interactionSource,
                        indication = null
                    ) { onConfigureProxy() }
            } else {
                Modifier
            }
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(3.dp),
                modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.5.dp)
            ) {
                Icon(
                    imageVector = Icons.Outlined.Dns,
                    contentDescription = null,
                    tint = proxyBadgeStyle.text,
                    modifier = Modifier.size(10.dp)
                )
                Text(
                    text = "${proxy.protocol.name} ${proxy.port}",
                    fontSize = 10.5.sp,
                    fontWeight = FontWeight.Bold,
                    color = proxyBadgeStyle.text
                )
            }
        }
    }
}

/**
 * 开发者模式紧迫性得分微徽章 (Debug 模式专用：鼠标悬停查看各维度详细得分与梯队裁决)
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun UrgencyScoreBadge(
    diagnosis: AccountUrgencyDiagnosis,
    isDark: Boolean,
    modifier: Modifier = Modifier
) {
    val badgeStyle = StudioBadgeColors.debugUrgencyBadge(tier = diagnosis.tier, isDark = isDark)
    val tooltipText = remember(diagnosis) {
        buildString {
            append("【紧迫性评分与选举梯队诊断 (Debug)】\n")
            append("• 账号: ${diagnosis.email}\n")
            append("• 当前梯队: ${diagnosis.tier.label}\n")
            append("• 综合紧迫度得分: ${diagnosis.formattedCombinedScore()} 分 (总排序依据，越高越优先)\n")
            append("  - 5h冲刺分: ${diagnosis.formattedFiveHourScore()} 分 (5h倒计时: ${diagnosis.fiveHourResetSec?.let { "${it / 60}分钟" } ?: "无"})\n")
            append("  - 周消耗压力分: ${diagnosis.formattedWeeklyScore()} 分 (周倒计时: ${diagnosis.weeklyResetSec?.let { "${it / 3600}小时" } ?: "无"})\n")
            append("• 裁决说明: ${diagnosis.description}")
        }
    }

    StudioTooltip(
        text = tooltipText,
        positioning = TooltipAnchorPosition.Below
    ) {
        Surface(
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
            color = badgeStyle.bg,
            border = BorderStroke(0.5.dp, badgeStyle.border),
            modifier = modifier
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(3.5.dp),
                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
            ) {
                // 紧迫度指示微圆点 (根据紧迫梯队自适应色彩)
                Box(
                    modifier = Modifier
                        .size(5.dp)
                        .clip(CircleShape)
                        .background(badgeStyle.text)
                )

                // 核心分数值 (等宽数字加粗)
                Text(
                    text = diagnosis.formattedCombinedScore(),
                    fontSize = 11.5.sp,
                    fontFamily = FontFamily.Monospace,
                    fontWeight = FontWeight.Bold,
                    color = badgeStyle.text
                )

                // 单位弱化字样
                Text(
                    text = "分",
                    fontSize = 9.5.sp,
                    fontWeight = FontWeight.Normal,
                    color = badgeStyle.text.copy(alpha = 0.70f)
                )
            }
        }
    }
}

/**
 * 开发者模式容量与价值微徽章 (Debug 模式专用：展示该模型族 5h/周总额度与折算金额)
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun QuotaCapacityBadge(
    report: FamilyCapacityReport,
    isDark: Boolean,
    modifier: Modifier = Modifier
) {
    val language = LocalAppLanguage.current
    val isZh = language == AppLanguage.ZH_CN
    val s = strings()
    val badgeStyle = StudioBadgeColors.debugCapacityBadge(isDark = isDark)

    fun fmtTokens(tokens: Long): String = UsageNumberFormatter.formatTokens(tokens, language)
    fun fmtCost(costUsd: Double): String = FamilyCapacityReport.formatCostCompact(costUsd)

    val targetBucket = report.fiveHourEstimate ?: report.weeklyEstimate
    val compactText = if (targetBucket != null) {
        "~" + fmtTokens(targetBucket.remainingTokens) + " | ~" + fmtCost(targetBucket.remainingCostUsd)
    } else ""

    val tooltipText = remember(report, language) {
        buildString {
            val familyTitle = s.accountsModelFamily(if (report.family == "claude") "Claude" else "Gemini")
            append("【" + familyTitle + " 额度与价值诊断 (Debug)】\n")
            append("• 账号等级: " + report.tier.name + " (基准倍率: " + QuotaCapacityBenchmark.tierMultiplier(report.tier) + "x)\n")
            append("• 参考基准模型: " + report.benchmarkModelName + "\n")
            val perMillionUnit = if (isZh) "100 万 Tokens" else "1M Tokens"
            append("• 官方牌价 (8:2 I/O): $" + report.blendedPricePerMillionUsd + " / " + perMillionUnit + "\n")
            append("────────────────────────────\n")
            val fiveHour = report.fiveHourEstimate
            if (fiveHour != null) {
                append("• 5小时额度:\n")
                append("  - 满桶总容量: ~" + fmtTokens(fiveHour.totalTokens) + " Tokens (价值 ~" + fmtCost(fiveHour.totalCostUsd) + ")\n")
                append("  - 当前剩余量: ~" + fmtTokens(fiveHour.remainingTokens) + " Tokens (价值 ~" + fmtCost(fiveHour.remainingCostUsd) + ", 余量 " + fiveHour.percentage + "%)\n")
            }
            val weekly = report.weeklyEstimate
            if (weekly != null) {
                append("• 周总额度 (按周满桶比 13% 换算):\n")
                append("  - 满周总容量: ~" + fmtTokens(weekly.totalTokens) + " Tokens (价值 ~" + fmtCost(weekly.totalCostUsd) + ")\n")
                append("  - 当前剩余量: ~" + fmtTokens(weekly.remainingTokens) + " Tokens (价值 ~" + fmtCost(weekly.remainingCostUsd) + ", 余量 " + weekly.percentage + "%)\n")
            }
            append("────────────────────────────\n")
            append("注: 基于官方滑动窗口与公开牌价推算，非官方绝对下发")
        }
    }

    StudioTooltip(
        text = tooltipText,
        positioning = TooltipAnchorPosition.Below
    ) {
        Surface(
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
            color = badgeStyle.bg,
            border = BorderStroke(0.5.dp, badgeStyle.border),
            modifier = modifier
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(3.5.dp),
                modifier = Modifier.padding(horizontal = 5.dp, vertical = 2.dp)
            ) {
                Text(
                    text = compactText,
                    fontSize = 11.sp,
                    fontFamily = FontFamily.Monospace,
                    fontWeight = FontWeight.Medium,
                    color = badgeStyle.text
                )
            }
        }
    }
}

/**
 * 账号异常诊断信息模型
 */
internal data class AccountAnomaly(
    val badgeLabel: String,
    val title: String,
    val rawError: String,
    val suggestion: String,
    val verificationUrl: String? = null
)

private val anomalyJson = Json {
    ignoreUnknownKeys = true
    isLenient = true
}

private val validationFieldRegex = Regex(""""validation_?url"\s*:\s*"(https?://[^"]+)"""", RegexOption.IGNORE_CASE)
private val accountsUrlRegex = Regex("""https?://accounts\.google\.com/[^\s"'<>]+""", RegexOption.IGNORE_CASE)

private fun findValidationUrlInJson(element: JsonElement): String? {
    when (element) {
        is JsonObject -> {
            // 1. 优先检查当前层级是否有 validation_url, validationUrl, verify_url
            for ((key, value) in element) {
                if (key.equals("validation_url", ignoreCase = true) ||
                    key.equals("validationUrl", ignoreCase = true) ||
                    key.equals("verify_url", ignoreCase = true)
                ) {
                    val url = value.jsonPrimitive.contentOrNull?.trim()
                    if (!url.isNullOrBlank() && url.startsWith("http")) {
                        return url.replace("\\u0026", "&").replace("\\/", "/")
                    }
                }
            }
            // 2. 递归查找子节点
            for ((_, child) in element) {
                val found = findValidationUrlInJson(child)
                if (found != null) return found
            }
        }
        is JsonArray -> {
            for (child in element) {
                val found = findValidationUrlInJson(child)
                if (found != null) return found
            }
        }
        else -> Unit
    }
    return null
}

internal fun extractVerificationUrl(rawError: String): String? {
    if (rawError.isBlank()) return null
    try {
        val root = anomalyJson.parseToJsonElement(rawError.trim())

        // 1. 递归优先搜索 validation_url 字段
        findValidationUrlInJson(root)?.let { return it }

        // 2. 从 details[].links 数组中提取非 support.google.com 的验证链接
        if (root is JsonObject) {
            val errorObj = (root["error"] as? JsonObject) ?: root
            val details = errorObj["details"] as? JsonArray
            if (details != null) {
                for (detail in details) {
                    val detailObj = detail as? JsonObject ?: continue
                    val links = detailObj["links"] as? JsonArray ?: continue
                    for (link in links) {
                        val linkObj = link as? JsonObject ?: continue
                        val url = linkObj["url"]?.jsonPrimitive?.contentOrNull?.trim() ?: continue
                        val desc = linkObj["description"]?.jsonPrimitive?.contentOrNull.orEmpty()
                        if (url.startsWith("http") &&
                            !url.contains("support.google.com", ignoreCase = true) &&
                            !desc.equals("Learn more", ignoreCase = true)
                        ) {
                            return url.replace("\\u0026", "&").replace("\\/", "/")
                        }
                    }
                }
            }
        }
    } catch (_: Exception) {
        // Ignore JSON parse errors and fall back to regex
    }

    // 3. 正则优先提取 "validation_url" 字段
    validationFieldRegex.find(rawError)?.groupValues?.getOrNull(1)?.let { matched ->
        return matched.replace("\\u0026", "&").replace("\\/", "/")
    }

    // 4. 正则兜底：提取 accounts.google.com/signin 链接
    accountsUrlRegex.find(rawError)?.value?.let { matched ->
        return matched.replace("\\u0026", "&").replace("\\/", "/").trimEnd(',', '}', ']', '"')
    }

    return null
}

/**
 * 根据账号模型与实时配额快照，综合诊断账号异常状态
 */
internal fun resolveAccountAnomaly(
    account: AccountInfo,
    snapshot: AccountQuotaSnapshot?,
    s: Strings
): AccountAnomaly? {
    // 1. 优先判定 Google 403 Forbidden（安全验证/风控拦截）
    if (snapshot?.isForbidden == true) {
        val specificError = snapshot.errorMessage?.takeIf { it.isNotBlank() }
            ?: "HTTP 403 Forbidden"
        val verificationUrl = extractVerificationUrl(specificError)
        return AccountAnomaly(
            badgeLabel = s.accountsBadgeRestricted,
            title = s.accountsAnomalyRestrictedTitle,
            rawError = specificError,
            suggestion = s.accountsAnomalyRestrictedSuggestion,
            verificationUrl = verificationUrl
        )
    }

    // 2. 账号凭据失效 (401 / EXPIRED)
    val isExpiredToken = account.status == AccountStatus.EXPIRED ||
            snapshot?.errorMessage?.contains("401", ignoreCase = true) == true ||
            snapshot?.errorMessage?.contains("Token", ignoreCase = true) == true
    if (isExpiredToken) {
        val errorMsg = snapshot?.errorMessage ?: account.lastErrorMessage
            ?: "HTTP 401 Unauthorized"
        return AccountAnomaly(
            badgeLabel = s.accountsBadgeExpired,
            title = s.accountsAnomalyExpiredTitle,
            rawError = errorMsg,
            suggestion = s.accountsAnomalyExpiredSuggestion
        )
    }

    // 3. 通用配额拉取错误 / 网络异常 (isError / ERROR)
    if (snapshot?.isError == true || account.status == AccountStatus.ERROR) {
        val errorMsg = snapshot?.errorMessage ?: account.lastErrorMessage
            ?: s.commonFetchFailed
        return AccountAnomaly(
            badgeLabel = s.accountsBadgeError,
            title = s.accountsAnomalyErrorTitle,
            rawError = errorMsg,
            suggestion = s.accountsAnomalyErrorSuggestion
        )
    }

    return null
}

/**
 * 账号异常状态微徽章 (异常色 Tag，鼠标悬浮展示原始报错，点击唤起操作建议弹窗)
 */
@Composable
internal fun AccountAnomalyBadge(
    anomaly: AccountAnomaly,
    isDark: Boolean,
    s: Strings,
    onClick: () -> Unit
) {
    val badgeStyle = StudioBadgeColors.errorBadge(isDark)
    val contentColor = MaterialTheme.colorScheme.inverseOnSurface
    val hintColor = Color(0xFF60A5FA)

    StudioTooltip(
        tooltip = {
            Column(
                modifier = Modifier.padding(horizontal = 4.dp, vertical = 2.dp),
                verticalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Text(
                    text = anomaly.rawError,
                    style = MaterialTheme.typography.bodySmall.copy(
                        fontSize = 11.5.sp,
                        lineHeight = 16.sp
                    ),
                    color = contentColor,
                    maxLines = 6,
                    overflow = TextOverflow.Ellipsis
                )
                Text(
                    text = s.accountsAnomalyViewMoreHint,
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontSize = 10.5.sp,
                        fontWeight = FontWeight.Medium
                    ),
                    color = hintColor
                )
            }
        },
        positioning = TooltipAnchorPosition.Below,
        maxWidth = 360.dp
    ) {
        Surface(
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
            color = badgeStyle.bg,
            border = BorderStroke(1.dp, badgeStyle.border),
            modifier = Modifier
                .pointerHoverIcon(PointerIcon.Hand)
                .clickable(onClick = onClick)
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(3.dp),
                modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.5.dp)
            ) {
                Icon(
                    imageVector = Icons.Outlined.ErrorOutline,
                    contentDescription = null,
                    tint = badgeStyle.text,
                    modifier = Modifier.size(10.dp)
                )
                Text(
                    text = anomaly.badgeLabel,
                    fontSize = 10.5.sp,
                    fontWeight = FontWeight.Bold,
                    color = badgeStyle.text
                )
            }
        }
    }
}

/**
 * 账号异常详情与操作建议弹窗 (点击异常 Tag 唤起)
 */
@Composable
internal fun AccountAnomalyDialog(
    anomaly: AccountAnomaly,
    accountEmail: String,
    onDismiss: () -> Unit,
    onRefresh: (() -> Unit)? = null,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val coroutineScope = rememberCoroutineScope()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    var isErrorCopied by remember { mutableStateOf(false) }
    var isUrlCopied by remember { mutableStateOf(false) }

    val headerIcon = when {
        anomaly.rawError.contains("403") || anomaly.title.contains("403") -> Icons.Outlined.WarningAmber
        else -> Icons.Outlined.ErrorOutline
    }

    StudioDialogScaffold(
        title = anomaly.title,
        subtitle = accountEmail,
        icon = headerIcon,
        onDismiss = onDismiss,
        maxWidth = 540.dp,
        modifier = modifier,
        actions = {
            if (onRefresh != null) {
                StudioOutlinedButton(
                    text = s.accountsAnomalyRefreshAccount,
                    icon = Icons.Outlined.Refresh,
                    onClick = {
                        onRefresh()
                        onDismiss()
                    }
                )
                Spacer(Modifier.width(8.dp))
            }
            StudioButton(
                text = s.accountsAnomalyAcknowledge,
                onClick = onDismiss
            )
        }
    ) {
        Column(
            modifier = Modifier.fillMaxWidth(),
            verticalArrangement = Arrangement.spacedBy(14.dp)
        ) {
            // 1. 后续操作建议与验证链接卡片（合并为一个统一卡片）
            Surface(
                shape = RoundedCornerShape(10.dp),
                color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.20f else 0.32f),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.35f)),
                modifier = Modifier.fillMaxWidth()
            ) {
                Column(
                    modifier = Modifier.padding(12.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                        verticalAlignment = Alignment.Top
                    ) {
                        Box(
                            modifier = Modifier
                                .size(24.dp)
                                .clip(CircleShape)
                                .background(MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.18f else 0.10f)),
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.Lightbulb,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.primary,
                                modifier = Modifier.size(14.dp)
                            )
                        }
                        Column(
                            modifier = Modifier.weight(1f),
                            verticalArrangement = Arrangement.spacedBy(3.dp)
                        ) {
                            Text(
                                text = s.accountsAnomalySuggestionLabel,
                                style = MaterialTheme.typography.labelSmall.copy(
                                    fontWeight = FontWeight.Bold,
                                    fontSize = 11.5.sp
                                ),
                                color = MaterialTheme.colorScheme.onSurface
                            )
                            Text(
                                text = anomaly.suggestion,
                                style = MaterialTheme.typography.bodySmall.copy(
                                    fontSize = 12.sp,
                                    lineHeight = 18.sp
                                ),
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                    }

                    // 若存在验证链接，在此卡片内部直接提供链接行与复制按钮
                    if (!anomaly.verificationUrl.isNullOrBlank()) {
                        val url = anomaly.verificationUrl
                        Surface(
                            shape = RoundedCornerShape(8.dp),
                            color = MaterialTheme.colorScheme.surface.copy(alpha = if (isDark) 0.65f else 0.85f),
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)),
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(start = 10.dp, top = 6.dp, bottom = 6.dp, end = 6.dp)
                            ) {
                                SelectionContainer(modifier = Modifier.weight(1f)) {
                                    Text(
                                        text = url,
                                        style = MaterialTheme.typography.bodySmall.copy(
                                            fontFamily = FontFamily.Monospace,
                                            fontSize = 11.sp,
                                            lineHeight = 15.sp
                                        ),
                                        color = MaterialTheme.colorScheme.primary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }

                                // 复制链接按钮
                                Surface(
                                    shape = RoundedCornerShape(6.dp),
                                    color = if (isUrlCopied) MaterialTheme.statusColors.successContainer.copy(alpha = 0.5f) else MaterialTheme.colorScheme.primary,
                                    modifier = Modifier
                                        .pointerHoverIcon(PointerIcon.Hand)
                                        .clickable {
                                            if (copyToClipboard(url)) {
                                                isUrlCopied = true
                                                coroutineScope.launch {
                                                    delay(2000)
                                                    isUrlCopied = false
                                                }
                                            }
                                        }
                                ) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp)
                                    ) {
                                        Icon(
                                            imageVector = if (isUrlCopied) Icons.Outlined.Check else Icons.Outlined.ContentCopy,
                                            contentDescription = null,
                                            tint = if (isUrlCopied) MaterialTheme.statusColors.success else MaterialTheme.colorScheme.onPrimary,
                                            modifier = Modifier.size(13.dp)
                                        )
                                        Text(
                                            text = if (isUrlCopied) s.commonCopied else s.accountsAnomalyCopyVerificationUrl,
                                            style = MaterialTheme.typography.labelSmall.copy(
                                                fontSize = 11.sp,
                                                fontWeight = FontWeight.SemiBold
                                            ),
                                            color = if (isUrlCopied) MaterialTheme.statusColors.success else MaterialTheme.colorScheme.onPrimary
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
            }

            // 2. 接口原始报错框（顶部 Header 靠右放置复制按钮，内部文本独立滚动，绝不重叠）
            Surface(
                shape = RoundedCornerShape(10.dp),
                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.45f),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)),
                modifier = Modifier.fillMaxWidth()
            ) {
                Column(modifier = Modifier.fillMaxWidth()) {
                    // Header 顶栏
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.55f else 0.65f))
                            .padding(horizontal = 12.dp, vertical = 6.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.Code,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.size(14.dp)
                            )
                            Text(
                                text = s.accountsAnomalyRawErrorLabel,
                                style = MaterialTheme.typography.labelSmall.copy(
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = 11.5.sp
                                ),
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }

                        // 右上角精致复制按钮
                        Surface(
                            shape = RoundedCornerShape(5.dp),
                            color = if (isErrorCopied) MaterialTheme.statusColors.successContainer.copy(alpha = 0.5f) else MaterialTheme.colorScheme.surface.copy(alpha = 0.85f),
                            border = BorderStroke(
                                1.dp,
                                if (isErrorCopied) MaterialTheme.statusColors.success.copy(alpha = 0.5f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)
                            ),
                            modifier = Modifier
                                .pointerHoverIcon(PointerIcon.Hand)
                                .clickable {
                                    if (copyToClipboard(anomaly.rawError)) {
                                        isErrorCopied = true
                                        coroutineScope.launch {
                                            delay(2000)
                                            isErrorCopied = false
                                        }
                                    }
                                }
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 7.dp, vertical = 3.5.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                Icon(
                                    imageVector = if (isErrorCopied) Icons.Outlined.Check else Icons.Outlined.ContentCopy,
                                    contentDescription = null,
                                    tint = if (isErrorCopied) MaterialTheme.statusColors.success else MaterialTheme.colorScheme.onSurfaceVariant,
                                    modifier = Modifier.size(12.dp)
                                )
                                Text(
                                    text = if (isErrorCopied) s.commonCopied else s.accountsAnomalyCopyError,
                                    style = MaterialTheme.typography.labelSmall.copy(
                                        fontSize = 11.sp,
                                        fontWeight = FontWeight.Medium
                                    ),
                                    color = if (isErrorCopied) MaterialTheme.statusColors.success else MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                        }
                    }

                    HorizontalDivider(
                        color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f),
                        thickness = 1.dp
                    )

                    // 报错代码内容区 (可滚动，文本完整展示，零重叠)
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(12.dp)
                    ) {
                        SelectionContainer {
                            Text(
                                text = anomaly.rawError,
                                style = MaterialTheme.typography.bodySmall.copy(
                                    fontFamily = FontFamily.Monospace,
                                    fontSize = 11.sp,
                                    lineHeight = 16.sp
                                ),
                                color = MaterialTheme.colorScheme.onSurface,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .heightIn(min = 60.dp, max = 180.dp)
                                    .verticalScroll(rememberScrollState())
                            )
                        }
                    }
                }
            }
        }
    }
}
